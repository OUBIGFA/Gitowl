package gitcli

import (
	"bytes"
	"context"
	"strings"
)

type BranchCleanupCandidate struct {
	Name           string `json:"name"`
	SHA            string `json:"sha"`
	Upstream       string `json:"upstream,omitempty"`
	UpstreamGone   bool   `json:"upstreamGone"`
	Merged         bool   `json:"merged"`
	SquashMerged   bool   `json:"squashMerged"`
	Safe           bool   `json:"safe"`
	Reason         string `json:"reason"`
	UnmergedCount  int    `json:"unmergedCount"`
	WorktreePath   string `json:"worktreePath,omitempty"`
	LastCommitTime int64  `json:"lastCommitTime,omitempty"`
	LastSubject    string `json:"lastSubject,omitempty"`
}

type BranchCleanupScan struct {
	Base       string                   `json:"base"`
	Candidates []BranchCleanupCandidate `json:"candidates"`
}

type BranchDeleteRequest struct {
	Name  string `json:"name"`
	SHA   string `json:"sha"`
	Force bool   `json:"force"`
}

type BranchDeleteResult struct {
	Name    string `json:"name"`
	SHA     string `json:"sha"`
	Deleted bool   `json:"deleted"`
	Error   string `json:"error,omitempty"`
}

// ScanBranchCleanup identifies local branches whose upstream is gone or whose
// commits are already in base (regular or squash-merged), explaining why each
// is safe or unsafe to delete.
func (r *Repository) ScanBranchCleanup(ctx context.Context, base string) (BranchCleanupScan, error) {
	if strings.TrimSpace(base) == "" {
		for _, candidate := range []string{"main", "master"} {
			if _, err := r.Run(ctx, nil, "rev-parse", "--verify", "refs/heads/"+candidate); err == nil {
				base = candidate
				break
			}
		}
	}
	if base == "" {
		if head, err := r.Run(ctx, nil, "symbolic-ref", "--short", "HEAD"); err == nil {
			base = strings.TrimSpace(string(head))
		}
	}
	res := BranchCleanupScan{Base: base}
	if base == "" {
		return res, nil
	}

	headRef, _ := r.Run(ctx, nil, "symbolic-ref", "--short", "HEAD")
	current := strings.TrimSpace(string(headRef))

	// Map branch -> linked worktree path so callers know when a branch is checked out elsewhere.
	wtByBranch := map[string]string{}
	if wtOut, err := r.Run(ctx, nil, "worktree", "list", "--porcelain"); err == nil {
		var curPath string
		for _, line := range strings.Split(strings.ReplaceAll(string(wtOut), "\r\n", "\n"), "\n") {
			if strings.HasPrefix(line, "worktree ") {
				curPath = strings.TrimSpace(strings.TrimPrefix(line, "worktree "))
			} else if strings.HasPrefix(line, "branch refs/heads/") {
				b := strings.TrimPrefix(line, "branch refs/heads/")
				if curPath != "" && curPath != r.Path {
					wtByBranch[b] = curPath
				}
			} else if line == "" {
				curPath = ""
			}
		}
	}

	out, err := r.Run(ctx, nil, "for-each-ref",
		"--format=%(refname:short)%00%(objectname)%00%(upstream:short)%00%(upstream:track)%00%(committerdate:unix)%00%(subject)",
		"refs/heads")
	if err != nil {
		return BranchCleanupScan{}, err
	}

	for _, line := range strings.Split(strings.ReplaceAll(string(out), "\r\n", "\n"), "\n") {
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\x00")
		if len(parts) < 6 {
			continue
		}
		name, sha, upstream, track, subject := parts[0], parts[1], parts[2], parts[3], parts[5]
		if name == "" || name == base || name == current {
			continue
		}
		gone := strings.Contains(track, "gone")
		merged := false
		if _, err := r.Run(ctx, nil, "merge-base", "--is-ancestor", sha, base); err == nil {
			merged = true
		}
		squashMerged := false
		if !merged {
			squashMerged = r.isSquashMerged(ctx, base, name)
		}
		if !gone && !merged && !squashMerged {
			continue
		}
		unmerged := 0
		if !merged {
			if cntOut, err := r.Run(ctx, nil, "rev-list", "--count", base+".."+sha); err == nil {
				for _, ch := range strings.TrimSpace(string(cntOut)) {
					if ch >= '0' && ch <= '9' {
						unmerged = unmerged*10 + int(ch-'0')
					}
				}
			}
		}
		safe := merged || squashMerged
		reason := "upstream-gone"
		switch {
		case merged:
			reason = "merged"
		case squashMerged:
			reason = "squash-merged"
		}
		res.Candidates = append(res.Candidates, BranchCleanupCandidate{
			Name:          name,
			SHA:           sha,
			Upstream:      upstream,
			UpstreamGone:  gone,
			Merged:        merged,
			SquashMerged:  squashMerged,
			Safe:          safe,
			Reason:        reason,
			UnmergedCount: unmerged,
			WorktreePath:  wtByBranch[name],
			LastSubject:   subject,
		})
	}
	return res, nil
}

// isSquashMerged checks whether squashing branch onto its merge-base with base
// produces a patch already present in base via `git commit-tree` + `git cherry`.
func (r *Repository) isSquashMerged(ctx context.Context, base, branch string) bool {
	mbOut, err := r.Run(ctx, nil, "merge-base", base, branch)
	if err != nil {
		return false
	}
	mb := strings.TrimSpace(string(mbOut))
	treeOut, err := r.Run(ctx, nil, "rev-parse", branch+"^{tree}")
	if err != nil {
		return false
	}
	tree := strings.TrimSpace(string(treeOut))
	tempCommit, err := r.Run(ctx, bytes.NewReader([]byte("squash check\n")), "commit-tree", tree, "-p", mb)
	if err != nil {
		return false
	}
	cherryOut, err := r.Run(ctx, nil, "cherry", base, strings.TrimSpace(string(tempCommit)))
	if err != nil {
		return false
	}
	return strings.HasPrefix(strings.TrimSpace(string(cherryOut)), "-")
}

// DeleteBranches deletes selected local branches only if their tip still matches
// the expected SHA, returning deleted branch SHAs so the operation can be undone.
func (r *Repository) DeleteBranches(ctx context.Context, reqs []BranchDeleteRequest) []BranchDeleteResult {
	r.mutation.Lock()
	defer r.mutation.Unlock()
	results := make([]BranchDeleteResult, 0, len(reqs))
	for _, req := range reqs {
		res := BranchDeleteResult{Name: req.Name, SHA: req.SHA}
		if req.SHA != "" {
			if cur, err := r.Run(ctx, nil, "rev-parse", "--verify", "refs/heads/"+req.Name); err != nil {
				res.Error = err.Error()
				results = append(results, res)
				continue
			} else if strings.TrimSpace(string(cur)) != req.SHA {
				res.Error = "branch tip changed since scan"
				results = append(results, res)
				continue
			}
		}
		flag := "-d"
		if req.Force {
			flag = "-D"
		}
		if _, err := r.Run(ctx, nil, "branch", flag, "--", req.Name); err != nil {
			res.Error = err.Error()
		} else {
			res.Deleted = true
		}
		results = append(results, res)
	}
	return results
}

// RestoreBranches recreates previously deleted local branches at their saved SHAs.
func (r *Repository) RestoreBranches(ctx context.Context, reqs []BranchDeleteRequest) error {
	r.mutation.Lock()
	defer r.mutation.Unlock()
	for _, req := range reqs {
		if req.Name == "" || req.SHA == "" {
			continue
		}
		if _, err := r.Run(ctx, nil, "branch", "--", req.Name, req.SHA); err != nil {
			return err
		}
	}
	return nil
}
