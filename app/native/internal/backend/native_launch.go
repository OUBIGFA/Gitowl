package backend

import (
	"context"
	"errors"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/OUBIGFA/Gitowl/app/native/internal/hosting"
)

func (n *NativeOwner) githubPage(remote string) string {
	var servers []hosting.HostServer
	for _, account := range n.accounts {
		if origin, err := htmlEndpoint(account.Endpoint); err == nil {
			servers = append(servers, hosting.HostServer{Kind: hosting.ProviderGitHub, BaseURL: origin})
		}
	}
	target, ok := hosting.ParseRemote(remote, servers)
	if !ok || target.Kind != hosting.ProviderGitHub || strings.ContainsAny(target.Owner+target.Repo, "/\\?# \r\n\t") {
		return ""
	}
	for _, part := range []string{target.Owner, target.Repo} {
		if part == "" || part == "." || part == ".." {
			return ""
		}
	}
	return "https://" + target.Host + "/" + url.PathEscape(target.Owner) + "/" + url.PathEscape(target.Repo)
}

func (n *NativeOwner) githubDestination(action string) (string, string) {
	if n.state.Selected == nil || n.state.Selected.Refreshing {
		return "", ""
	}
	remote, branch, tracked := strings.Cut(n.status.Upstream, "/")
	branchAction := action == "branch-on-github" || action == "compare-on-github"
	if branchAction {
		if !tracked || branch == "" || n.status.Branch == "" || n.status.Head == "" {
			return "", ""
		}
	} else if !tracked {
		remote = "origin"
		if names := strings.Fields(string(n.metadata.remotes)); len(names) == 1 {
			remote = names[0]
		}
	}
	page := n.metadata.github[remote]
	if page == "" {
		return "", ""
	}
	switch action {
	case "create-issue-in-repository-on-github":
		page += "/issues/new/choose"
	case "branch-on-github":
		page += "/tree/" + url.PathEscape(branch)
	case "compare-on-github":
		page += "/compare/" + url.PathEscape(branch)
	}
	return remote, page
}

func (n *NativeOwner) repositoryForm(kind string, fields []KernelDialogField) {
	if len(n.accounts) > 0 {
		choices := []KernelDialogChoice{{ID: "", Label: "settings.option.unassigned"}}
		for _, account := range n.accounts {
			choices = append(choices, KernelDialogChoice{ID: account.Endpoint + "\n" + account.Login, Label: account.Login + " · " + account.Endpoint})
		}
		fields = append(fields, KernelDialogField{ID: "account", LabelKey: "settings.account", Kind: "select", Value: "", Choices: choices})
	}
	n.form(kind, "repositoryDialog."+kind, fields)
}

func (n *NativeOwner) cloneForm(remote, branch string) {
	n.repositoryForm("CloneRepository", []KernelDialogField{nativeField("url", "repositoryDialog.url", remote), nativeField("path", "repositoryDialog.path", ""), nativeField("branch", "native.cloneBranch", branch)})
}

func (n *NativeOwner) repositoryAccount(assignment string) (*KernelAccountIdentity, error) {
	if assignment == "" {
		return nil, nil
	}
	for _, account := range n.accounts {
		if assignment == account.Endpoint+"\n"+account.Login {
			return &KernelAccountIdentity{Endpoint: account.Endpoint, Login: account.Login}, nil
		}
	}
	return nil, errors.New("assigned account requires sign-in")
}

func (n *NativeOwner) clone(ctx context.Context, remote, path, branch string, identity *KernelAccountIdentity) error {
	env, err := n.gitCredentialEnvironment(ctx, nil, identity)
	if err != nil {
		return err
	}
	args := []string{"clone"}
	if branch != "" {
		if _, err := n.git.Global(ctx, "check-ref-format", "--branch", branch); err != nil {
			return err
		}
		args = append(args, "--branch", branch)
	}
	args = append(args, "--", remote, path)
	err = n.withGitAskpass(ctx, env, func(ctx context.Context, env []string) error {
		_, err := n.git.GlobalWithEnvironment(ctx, env, args...)
		return err
	})
	return err
}

// Keep Desktop's documented openRepo/branch/PR URL shape. Resolve registered
// repositories first; otherwise show an editable clone form before any fetch.
func (n *NativeOwner) launchURL(ctx context.Context, raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return errors.New("invalid application URL")
	}
	if strings.EqualFold(u.Host, "oauth") {
		return n.finishSignIn(ctx, raw)
	}
	if !strings.EqualFold(u.Host, "openrepo") {
		return errors.New("unknown application URL action")
	}
	remote := strings.TrimPrefix(u.Path, "/")
	location, err := url.Parse(remote)
	if err != nil || location.Host == "" || (location.Scheme != "https" && location.Scheme != "ssh") || location.User != nil {
		return errors.New("application link requires an HTTPS or SSH repository URL without embedded credentials")
	}
	branch := u.Query().Get("branch")
	if branch != "" {
		if _, err = n.git.Global(ctx, "check-ref-format", "--branch", branch); err != nil {
			return err
		}
	}
	pr := u.Query().Get("pr")
	if pr != "" {
		number, err := strconv.Atoi(pr)
		if err != nil || number <= 0 || (branch != "" && branch != "pr/"+pr) {
			return errors.New("invalid pull request link")
		}
	}
	for _, record := range n.state.Repositories {
		r, err := n.git.Open(ctx, record.Path)
		if err != nil {
			continue
		}
		origin, err := r.Run(ctx, nil, "remote", "get-url", "origin")
		if err != nil {
			continue
		}
		if strings.TrimSuffix(strings.TrimSpace(string(origin)), ".git") != strings.TrimSuffix(remote, ".git") {
			continue
		}
		if err = n.selectRepository(ctx, record.KernelRepositoryReference); err != nil {
			return err
		}
		if pr != "" {
			if err = n.runRemote(ctx, "fetch", "origin", "refs/pull/"+pr+"/head"); err != nil {
				return err
			}
			_, err = n.current.Run(ctx, nil, "switch", "-c", "pr/"+pr, "FETCH_HEAD")
		} else if branch != "" {
			_, err = n.current.Run(ctx, nil, "switch", "--", branch)
		}
		if err != nil {
			return err
		}
		if file := u.Query().Get("filepath"); file != "" {
			if !filepath.IsLocal(file) {
				return errors.New("linked file leaves the repository")
			}
			if _, err = n.platform(ctx, "show-item-in-folder", filepath.Join(r.Path, file)); err != nil {
				return err
			}
		}
		_, err = n.refresh(ctx, true)
		return err
	}
	if pr != "" {
		return errors.New("clone this repository first, then open the pull request link")
	}
	n.cloneForm(remote, branch)
	return nil
}
