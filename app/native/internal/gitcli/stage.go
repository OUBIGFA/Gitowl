package gitcli

import (
	"context"
	"strconv"
	"strings"
)

// SplitFileStatus represents one entry in either the Staged, Unstaged, or
// Conflicted file list for the GitHuttBr-style commit composer.
type SplitFileStatus struct {
	Path        string `json:"path"`
	OldPath     string `json:"oldPath,omitempty"`
	Status      string `json:"status"`
	Staged      bool   `json:"staged"`
	Conflicted  bool   `json:"conflicted,omitempty"`
	IsSubmodule bool   `json:"isSubmodule,omitempty"`
}

// WorkingTreeSplit separates porcelain status entries into explicit staged,
// unstaged (including untracked), and conflicted groups. A file edited both in
// the index and working tree appears in both staged and unstaged lists.
type WorkingTreeSplit struct {
	Staged     []SplitFileStatus `json:"staged"`
	Unstaged   []SplitFileStatus `json:"unstaged"`
	Conflicted []SplitFileStatus `json:"conflicted"`
}

// SplitWorkingTree partitions a porcelain v2 Status snapshot into Git's true
// index vs working-tree sections.
func SplitWorkingTree(status Status) WorkingTreeSplit {
	var split WorkingTreeSplit
	for _, f := range status.Files {
		sub := f.Submodule != "" && f.Submodule[0] == 'S'
		if f.Conflict {
			split.Conflicted = append(split.Conflicted, SplitFileStatus{
				Path:        f.Path,
				OldPath:     f.OldPath,
				Status:      "U",
				Conflicted:  true,
				IsSubmodule: sub,
			})
			continue
		}
		if f.Index == "?" && f.Worktree == "?" {
			split.Unstaged = append(split.Unstaged, SplitFileStatus{
				Path:        f.Path,
				Status:      "?",
				Staged:      false,
				IsSubmodule: sub,
			})
			continue
		}
		if f.Index != "" && f.Index != "." && f.Index != "?" {
			split.Staged = append(split.Staged, SplitFileStatus{
				Path:        f.Path,
				OldPath:     f.OldPath,
				Status:      f.Index,
				Staged:      true,
				IsSubmodule: sub,
			})
		}
		if f.Worktree != "" && f.Worktree != "." {
			split.Unstaged = append(split.Unstaged, SplitFileStatus{
				Path:        f.Path,
				OldPath:     f.OldPath,
				Status:      f.Worktree,
				Staged:      false,
				IsSubmodule: sub,
			})
		}
	}
	return split
}

// StageFiles adds the given paths to the Git index (handling modifications,
// additions, and deletions via `git add -A --`).
func (r *Repository) StageFiles(ctx context.Context, paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	r.mutation.Lock()
	defer r.mutation.Unlock()
	args := append([]string{"add", "-A", "--"}, paths...)
	_, err := r.Run(ctx, nil, args...)
	return err
}

// StageAll stages all working-tree changes, additions, and deletions.
func (r *Repository) StageAll(ctx context.Context) error {
	r.mutation.Lock()
	defer r.mutation.Unlock()
	_, err := r.Run(ctx, nil, "--no-literal-pathspecs", "add", "-A")
	return err
}

// UnstageFiles removes the given paths from the index while preserving working
// tree edits. Handles unborn HEAD repositories via `git rm --cached`.
func (r *Repository) UnstageFiles(ctx context.Context, paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	r.mutation.Lock()
	defer r.mutation.Unlock()
	if _, err := r.Run(ctx, nil, "rev-parse", "--verify", "HEAD"); err != nil {
		args := append([]string{"rm", "--cached", "-f", "--ignore-unmatch", "--"}, paths...)
		_, err = r.Run(ctx, nil, args...)
		return err
	}
	args := append([]string{"reset", "-q", "HEAD", "--"}, paths...)
	_, err := r.Run(ctx, nil, args...)
	return err
}

// UnstageAll resets the entire index back to HEAD (or clears the index on an
// unborn branch) without touching the working tree.
func (r *Repository) UnstageAll(ctx context.Context) error {
	r.mutation.Lock()
	defer r.mutation.Unlock()
	if _, err := r.Run(ctx, nil, "rev-parse", "--verify", "HEAD"); err != nil {
		_, err = r.Run(ctx, nil, "--no-literal-pathspecs", "rm", "--cached", "-r", "-f", "--ignore-unmatch", ".")
		return err
	}
	_, err := r.Run(ctx, nil, "reset", "-q", "HEAD")
	return err
}

// StagePatch applies a unified diff patch directly to the index.
func (r *Repository) StagePatch(ctx context.Context, patch string) error {
	if strings.TrimSpace(patch) == "" {
		return nil
	}
	r.mutation.Lock()
	defer r.mutation.Unlock()
	_, err := r.Run(ctx, strings.NewReader(patch), "apply", "--cached", "--unidiff-zero", "-")
	return err
}

// UnstagePatch reverses a unified diff patch out of the index.
func (r *Repository) UnstagePatch(ctx context.Context, patch string) error {
	if strings.TrimSpace(patch) == "" {
		return nil
	}
	r.mutation.Lock()
	defer r.mutation.Unlock()
	_, err := r.Run(ctx, strings.NewReader(patch), "apply", "--cached", "--reverse", "--unidiff-zero", "-")
	return err
}

// CommitStaged creates a commit directly from the current Git index without
// altering unstaged files. Supports amend and optional explicit message.
func (r *Repository) CommitStaged(ctx context.Context, message string, amend bool) (string, error) {
	r.mutation.Lock()
	defer r.mutation.Unlock()
	args := []string{"commit", "-F", "-"}
	if amend {
		args = append(args, "--amend")
	}
	if _, err := r.Run(ctx, strings.NewReader(message), args...); err != nil {
		return "", err
	}
	shaOut, err := r.Run(ctx, nil, "rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(shaOut)), nil
}

// DiffStagedFile returns the unified diff between HEAD and the index for path.
func (r *Repository) DiffStagedFile(ctx context.Context, path string, contextLines int) (string, error) {
	if contextLines < 0 {
		contextLines = 3
	}
	args := []string{"-c", "color.ui=false", "-c", "diff.external=", "diff", "--cached", "--no-ext-diff", "-U" + strconv.Itoa(contextLines), "--", path}
	out, err := r.Run(ctx, nil, args...)
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// DiffUnstagedFile returns the unified diff between the index and working tree
// for path.
func (r *Repository) DiffUnstagedFile(ctx context.Context, path string, contextLines int) (string, error) {
	if contextLines < 0 {
		contextLines = 3
	}
	args := []string{"-c", "color.ui=false", "-c", "diff.external=", "diff", "--no-ext-diff", "-U" + strconv.Itoa(contextLines), "--", path}
	out, err := r.Run(ctx, nil, args...)
	if err != nil {
		return "", err
	}
	return string(out), nil
}
