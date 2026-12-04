package backend

import (
	"context"
	"errors"
	"slices"
	"strings"
)

func (n *NativeOwner) stashEntries(ctx context.Context) ([]KernelWorkspaceStash, error) {
	data, err := n.current.Run(ctx, nil, "stash", "list", "--format=%H%x00%gs%x00")
	if err != nil {
		return nil, err
	}
	fields := strings.Split(string(data), "\x00")
	var entries []KernelWorkspaceStash
	for i := 0; i+1 < len(fields); i += 2 {
		sha := strings.TrimSpace(fields[i])
		if sha == "" {
			continue
		}
		entries = append(entries, KernelWorkspaceStash{SHA: sha, Branch: fields[i+1], Layer: "working", LoadState: "NotLoaded", Files: []KernelFile{}})
	}
	return entries, nil
}

func (n *NativeOwner) selectStash(ctx context.Context, sha string) error {
	entries, err := n.stashEntries(ctx)
	if err != nil {
		return err
	}
	index := slices.IndexFunc(entries, func(s KernelWorkspaceStash) bool { return s.SHA == sha })
	if index < 0 {
		return errors.New("stash no longer exists")
	}
	n.state.Workspace.Stashes = entries
	selected := entries[index]
	n.state.Workspace.Stash = &selected
	n.clearDiff()
	return n.showStash(ctx)
}

// A stash records base, index and optionally untracked trees separately.
// Compare their exact objects, as GitHalo's layered stash reader does; using
// only stash^..stash silently hides files from the third parent.
func (n *NativeOwner) stashDiffArgs(ctx context.Context, s *KernelWorkspaceStash) ([]string, error) {
	base, tip := s.SHA+"^1", s.SHA
	switch s.Layer {
	case "index":
		tip = s.SHA + "^2"
	case "untracked":
		if _, err := n.current.Run(ctx, nil, "rev-parse", "--verify", s.SHA+"^3"); err != nil {
			return nil, nil
		}
		empty, err := n.current.Run(ctx, strings.NewReader(""), "hash-object", "-t", "tree", "--stdin")
		if err != nil {
			return nil, err
		}
		base, tip = strings.TrimSpace(string(empty)), s.SHA+"^3"
	case "working", "":
		base = s.SHA + "^2"
	default:
		return nil, errors.New("unknown stash layer")
	}
	return []string{base, tip}, nil
}

func (n *NativeOwner) stashFile(ctx context.Context, sha, path string) error {
	s := n.state.Workspace.Stash
	if s == nil || s.SHA != sha {
		return errors.New("stash file selection changed")
	}
	i := slices.IndexFunc(s.Files, func(f KernelFile) bool { return f.ID == path })
	if i < 0 {
		return errors.New("stash file selection changed")
	}
	endpoints, err := n.stashDiffArgs(ctx, s)
	if err != nil {
		return err
	}
	args := append([]string{"--literal-pathspecs", "diff", "--no-ext-diff", "--no-textconv", "--no-color", "--src-prefix=a/", "--dst-prefix=b/", "-M"}, endpoints...)
	args = append(args, "--", path)
	// Rename detection needs both sides of the path filter. Restricting Git
	// to the destination turns the same entry into a misleading full addition.
	if old := s.Files[i].OldPath; old != nil {
		args = append(args, *old)
	}
	data, err := n.current.Run(ctx, nil, args...)
	if err != nil {
		return err
	}
	n.clearDiff()
	text := string(data)
	kind := "text"
	if strings.Contains(text, "Binary files ") {
		kind = "binary"
	}
	s.FileID = &path
	n.state.Selected.Diff = &Diff{Kind: kind, Text: &text}
	return nil
}

func (n *NativeOwner) restoreStash(ctx context.Context, sha string, pop bool) error {
	entries, err := n.stashEntries(ctx)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(entries, func(s KernelWorkspaceStash) bool { return s.SHA == sha }) {
		return errors.New("stash no longer exists")
	}
	if err = n.runRemote(context.WithoutCancel(ctx), "stash", "apply", "--index", sha); err != nil {
		return err
	}
	if pop {
		return n.dropStash(ctx, sha)
	}
	return nil
}

func (n *NativeOwner) dropStash(ctx context.Context, sha string) error {
	data, err := n.current.Run(ctx, nil, "stash", "list", "--format=%gd%x00%H")
	if err != nil {
		return err
	}
	for _, line := range strings.Split(string(data), "\n") {
		ref, id, ok := strings.Cut(line, "\x00")
		if ok && id == sha {
			_, err = n.current.Run(ctx, nil, "stash", "drop", ref)
			return err
		}
	}
	return errors.New("stash no longer exists")
}
