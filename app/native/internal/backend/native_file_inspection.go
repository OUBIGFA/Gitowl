package backend

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"

	"github.com/OUBIGFA/Gitowl/app/native/internal/gitcli"
)

type KernelBlameLine struct {
	Commit  string `json:"commit"`
	Author  string `json:"author"`
	Summary string `json:"summary"`
	Text    string `json:"text"`
	Line    int    `json:"line"`
}

type KernelFileInspection struct {
	Path     string            `json:"path"`
	Revision string            `json:"revision"`
	Exists   bool              `json:"exists"`
	Content  []byte            `json:"content"`
	History  []Commit          `json:"history,omitempty"`
	Blame    []KernelBlameLine `json:"blame,omitempty"`
}

func (k *Kernel) InspectFile(ctx context.Context, repository KernelRepositoryReference, path, revision, mode string) (KernelResult, error) {
	return k.command(ctx, map[string]any{"name": "file.inspect", "repository": repository, "text": path, "identity": revision, "mode": mode})
}

// Inspection is a read belonging to its originating worktree and immutable
// revision, as GitHalo's version/file tabs. It never changes global selection
// or drafts, and disk/Git work does not hold the state owner's mutex.
func (n *NativeOwner) inspectFile(ctx context.Context, command nativeCommand) (KernelResult, error) {
	path := filepath.ToSlash(command.Text)
	if n.current == nil || !filepath.IsLocal(command.Text) || strings.ContainsRune(path, 0) {
		return KernelResult{}, errors.New("select a file within the repository")
	}
	for _, part := range strings.Split(path, "/") {
		if strings.EqualFold(part, ".git") {
			return KernelResult{}, errors.New("Git metadata is not an editable project file")
		}
	}
	if !slices.Contains([]string{"base", "version", "history", "blame"}, command.Mode) {
		return KernelResult{}, errors.New("unknown file inspection mode")
	}
	revision := command.Identity
	if revision == "" {
		revision = n.status.Head
	}
	if revision != "" {
		if len(revision) != 40 && len(revision) != 64 {
			return KernelResult{}, errors.New("a full commit object ID is required")
		}
		for _, c := range revision {
			if !strings.ContainsRune("0123456789abcdef", c) {
				return KernelResult{}, errors.New("invalid commit object ID")
			}
		}
	}
	repository := n.current
	head := n.status.Head
	n.summaryWorkers.Add(1)
	defer n.summaryWorkers.Done()
	n.mu.Unlock()
	defer n.mu.Lock()
	inspection := &KernelFileInspection{Path: path, Revision: revision}
	result := KernelResult{FileInspection: inspection, Snapshot: n.snapshot()}
	if revision != "" {
		content, err := repository.Blob(ctx, revision, path, 8<<20)
		if errors.Is(err, gitcli.ErrObjectMissing) && command.Identity != "" && head != "" {
			previous, pathErr := repository.HistoricalPath(ctx, head, revision, path)
			if pathErr != nil {
				return result, pathErr
			}
			if previous != path {
				path = previous
				inspection.Path = path
				content, err = repository.Blob(ctx, revision, path, 8<<20)
			}
		}
		if err != nil && !errors.Is(err, gitcli.ErrObjectMissing) {
			return result, err
		}
		inspection.Exists = err == nil
		inspection.Content = content
		if command.Mode == "history" {
			history, err := repository.FileHistory(ctx, revision, path)
			if err != nil {
				return result, err
			}
			for _, c := range history {
				inspection.History = append(inspection.History, Commit{SHA: c.ID, ShortSHA: c.ID[:7], Summary: c.Subject, Body: c.Body, AuthorName: c.AuthorName, AuthorEmail: c.AuthorEmail, Date: c.Date})
			}
		} else if command.Mode == "blame" && inspection.Exists {
			lines, err := repository.Blame(ctx, revision, path)
			if err != nil {
				return result, err
			}
			for _, line := range lines {
				inspection.Blame = append(inspection.Blame, KernelBlameLine{line.Commit, line.Author, line.Summary, line.Text, line.Line})
			}
		}
	}
	result.Snapshot = n.snapshot()
	return result, ctx.Err()
}
