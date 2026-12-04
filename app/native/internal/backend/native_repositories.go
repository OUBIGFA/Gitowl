package backend

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/OUBIGFA/Gitowl/app/native/internal/gitcli"
)

func (n *NativeOwner) repositoryOrganize(ref KernelRepositoryReference) error {
	i := slices.IndexFunc(n.state.Repositories, func(r KernelRepository) bool { return r.KernelRepositoryReference == ref })
	if i < 0 {
		return errors.New("repository is no longer registered")
	}
	r := n.state.Repositories[i]
	alias := ""
	if r.Alias != nil {
		alias = *r.Alias
	}
	n.form("NativeRepositoryOrganize", "native.organizeRepository", []KernelDialogField{{ID: "path", LabelKey: "repositoryDialog.path", Kind: "readonly", ReadOnly: true, Text: r.Path, Value: r.Path}, nativeField("alias", "native.repositoryAlias", alias), nativeField("groups", "native.repositoryGroups", strings.Join(r.Groups, ","))})
	// This form owns its explicit registration, not the active worktree.
	n.formTarget = nil
	return nil
}

func (n *NativeOwner) saveRepositoryOrganization(ctx context.Context, p *KernelPopupPresentation, reply KernelPopupReply) error {
	path, _ := p.Fields[0].Value.(string)
	i := slices.IndexFunc(n.state.Repositories, func(r KernelRepository) bool { return r.Path == path })
	if i < 0 {
		return errors.New("repository is no longer registered")
	}
	r := n.state.Repositories[i]
	alias, _ := reply.Values["alias"].(string)
	alias = strings.TrimSpace(alias)
	r.Alias = textPointer(alias)
	groups, _ := reply.Values["groups"].(string)
	r.Groups = nil
	for _, group := range strings.Split(groups, ",") {
		group = strings.TrimSpace(group)
		if group != "" && !slices.Contains(r.Groups, group) {
			r.Groups = append(r.Groups, group)
		}
	}
	if err := n.store.SaveRepository(ctx, r); err != nil {
		return err
	}
	n.state.Repositories[i] = r
	if n.state.Selected != nil && n.state.Selected.Repository.KernelRepositoryReference == r.KernelRepositoryReference {
		n.state.Selected.Repository = r
	}
	return nil
}

// Limit the board's simultaneous fetches to two. Each worker captures its own
// repository/account and reports independently; it never selects a repository
// or replaces a draft. Explicit user initiation is required for each batch.
func (n *NativeOwner) fetchRepositories(ctx context.Context, group string) error {
	type job struct {
		ref    KernelRepository
		repo   *gitcli.Repository
		env    []string
		err    error
		status gitcli.Status
	}
	var jobs []*job
	for _, ref := range n.state.Repositories {
		if group != "" && !slices.Contains(ref.Groups, group) {
			continue
		}
		j := &job{ref: ref}
		j.repo, j.err = n.git.Open(ctx, ref.Path)
		if j.err == nil {
			if n.fetching[j.repo] {
				continue
			}
			j.env, j.err = n.gitCredentialEnvironment(ctx, j.repo, ref.Account)
		}
		jobs = append(jobs, j)
	}
	if n.fetching == nil {
		n.fetching = map[*gitcli.Repository]bool{}
	}
	for _, j := range jobs {
		if j.err == nil {
			n.fetching[j.repo] = true
			if n.current == j.repo && n.state.Selected != nil {
				n.state.Selected.RemoteInProgress = true
			}
		}
	}
	n.publish()
	n.remoteWorkers.Add(1)
	defer n.remoteWorkers.Done()
	n.mu.Unlock()
	sem := make(chan struct{}, 2)
	var workers sync.WaitGroup
	for _, j := range jobs {
		if j.err != nil {
			continue
		}
		workers.Go(func() {
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				j.err = ctx.Err()
				return
			}
			defer func() { <-sem }()
			env := append(slices.Clone(j.env), "GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=Never")
			_, j.err = j.repo.RunWithEnvironment(ctx, env, "fetch", "--all")
			if j.err == nil {
				j.status, j.err = j.repo.Status(ctx)
			}
		})
	}
	workers.Wait()
	n.mu.Lock()
	var failures []error
	for _, j := range jobs {
		delete(n.fetching, j.repo)
		if n.current == j.repo && n.state.Selected != nil {
			n.state.Selected.RemoteInProgress = false
		}
		if j.err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", j.ref.Name, j.err))
			continue
		}
		for i, r := range n.state.Repositories {
			if r.KernelRepositoryReference == j.ref.KernelRepositoryReference {
				local := &KernelRepositoryLocal{ChangedFiles: len(j.status.Files)}
				if j.status.Upstream != "" {
					local.Ahead = &j.status.Ahead
					local.Behind = &j.status.Behind
				}
				n.state.Repositories[i].Local = local
			}
		}
	}
	if !n.closed && n.current != nil {
		_, err := n.refresh(ctx, true)
		if err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

func (n *NativeOwner) discoverRepositories(ctx context.Context, path string) error {
	var found []string
	repository := n.current
	n.remoteWorkers.Add(1)
	defer n.remoteWorkers.Done()
	// Do not follow links or scan dependency/cache trees. Stop at discovered
	// Git roots and let the user approve the exact list before registration.
	n.mu.Unlock()
	err := filepath.WalkDir(path, func(current string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		if !d.IsDir() {
			return nil
		}
		if current != path && slices.Contains([]string{".git", "node_modules", "target", ".local", "_temp", ".venv", "vendor"}, d.Name()) {
			return filepath.SkipDir
		}
		if current == path {
			return nil
		}
		if filepath.Base(current) == ".git" {
			return filepath.SkipDir
		}
		if _, e := os.Lstat(filepath.Join(current, ".git")); e == nil {
			if repository, e := n.git.Open(ctx, current); e == nil && filepath.Clean(repository.Path) == filepath.Clean(current) {
				found = append(found, current)
				return filepath.SkipDir
			}
		}
		return nil
	})
	n.mu.Lock()
	if n.closed || n.current != repository {
		return context.Canceled
	}
	if err != nil {
		return err
	}
	if len(found) == 0 {
		return errors.New("no nested repositories were found")
	}
	fields := []KernelDialogField{}
	for _, path := range found {
		fields = append(fields, KernelDialogField{ID: path, Kind: "checkbox", LabelKey: "repositoryDialog.path", Label: path, Value: true})
	}
	n.form("NativeDiscoveredRepositories", "menu.discover-repositories", fields)
	n.formTarget = nil
	return nil
}
