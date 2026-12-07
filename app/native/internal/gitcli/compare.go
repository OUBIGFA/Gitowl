package gitcli

import (
	"context"
	"errors"
	"strconv"
	"strings"
)

type CompareFile struct {
	Path    string `json:"path"`
	OldPath string `json:"oldPath,omitempty"`
	Status  string `json:"status"`
	Added   int    `json:"added"`
	Deleted int    `json:"deleted"`
}

type CompareResult struct {
	Base    string        `json:"base"`
	Head    string        `json:"head"`
	Commits []GraphCommit `json:"commits"`
	Files   []CompareFile `json:"files"`
	Ahead   int           `json:"ahead"`
	Behind  int           `json:"behind"`
}

type RangeDiffEntry struct {
	OldIndex string `json:"oldIndex"`
	OldSHA   string `json:"oldSHA"`
	Relation string `json:"relation"` // =, !, <, >
	NewIndex string `json:"newIndex"`
	NewSHA   string `json:"newSHA"`
	Subject  string `json:"subject"`
}

type CommitEditPreview struct {
	SHA            string        `json:"sha"`
	Subject        string        `json:"subject"`
	Body           string        `json:"body"`
	IsHead         bool          `json:"isHead"`
	Descendants    []GraphCommit `json:"descendants"`
	HasMergeAbove  bool          `json:"hasMergeAbove"`
	RewritableSafe bool          `json:"rewritableSafe"`
}

// CompareRefs compares any two refs (branches, tags, SHAs), returning the
// commit range, ahead/behind counts and changed file summaries.
func (r *Repository) CompareRefs(ctx context.Context, baseRef, headRef string) (CompareResult, error) {
	if strings.TrimSpace(baseRef) == "" || strings.TrimSpace(headRef) == "" {
		return CompareResult{}, errors.New("both base and head refs are required")
	}
	res := CompareResult{Base: baseRef, Head: headRef}
	if abOut, err := r.Run(ctx, nil, "rev-list", "--left-right", "--count", baseRef+"..."+headRef); err == nil {
		fields := strings.Fields(string(abOut))
		if len(fields) == 2 {
			res.Behind, _ = strconv.Atoi(fields[0])
			res.Ahead, _ = strconv.Atoi(fields[1])
		}
	}
	if logOut, err := r.Run(ctx, nil, "log", "--max-count=300",
		"--pretty=format:%H%x1f%P%x1f%an%x1f%ae%x1f%at%x1f%D%x1f%s%x1f%x1f%x1f%x1e",
		baseRef+".."+headRef); err == nil {
		res.Commits = parseGraphCommits(string(logOut))
	}
	numstats := diffNumstatMap(r, ctx, baseRef, headRef)
	nameStatusOut, err := r.Run(ctx, nil, "-c", "core.quotePath=false", "diff", "--name-status", "-z", baseRef, headRef)
	if err != nil {
		return CompareResult{}, err
	}
	parts := strings.Split(string(nameStatusOut), "\x00")
	for i := 0; i < len(parts); i++ {
		code := parts[i]
		if code == "" {
			continue
		}
		if (strings.HasPrefix(code, "R") || strings.HasPrefix(code, "C")) && i+2 < len(parts) {
			oldP, newP := parts[i+1], parts[i+2]
			i += 2
			st := numstats[newP]
			res.Files = append(res.Files, CompareFile{Path: newP, OldPath: oldP, Status: string(code[0]), Added: st[0], Deleted: st[1]})
		} else if i+1 < len(parts) {
			p := parts[i+1]
			i++
			st := numstats[p]
			res.Files = append(res.Files, CompareFile{Path: p, Status: string(code[0]), Added: st[0], Deleted: st[1]})
		}
	}
	return res, nil
}

// CompareFileDiff reads the unified diff of a single file between two refs.
func (r *Repository) CompareFileDiff(ctx context.Context, baseRef, headRef, path string) (string, error) {
	out, err := r.Run(ctx, nil, "-c", "core.quotePath=false", "diff", "--no-color", "--no-ext-diff", baseRef, headRef, "--", path)
	return string(out), err
}

// RangeDiff runs `git range-diff` to pair commits before and after a force-push or rebase.
func (r *Repository) RangeDiff(ctx context.Context, oldRev, newRev string) ([]RangeDiffEntry, error) {
	out, err := r.Run(ctx, nil, "range-diff", "--no-color", "--no-patch", oldRev, newRev)
	if err != nil {
		return nil, err
	}
	var entries []RangeDiffEntry
	for _, line := range strings.Split(strings.ReplaceAll(string(out), "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		// Typical format: "1:  abc1234 = 1:  def5678 Commit subject"
		// or              "-:  ------- > 2:  def5678 New commit"
		fields := strings.Fields(line)
		if len(fields) < 5 {
			continue
		}
		oldIdx := strings.TrimSuffix(fields[0], ":")
		oldSHA := fields[1]
		rel := fields[2]
		newIdx := strings.TrimSuffix(fields[3], ":")
		newSHA := fields[4]
		subject := ""
		if len(fields) > 5 {
			subject = strings.Join(fields[5:], " ")
		}
		entries = append(entries, RangeDiffEntry{
			OldIndex: oldIdx,
			OldSHA:   oldSHA,
			Relation: rel,
			NewIndex: newIdx,
			NewSHA:   newSHA,
			Subject:  subject,
		})
	}
	return entries, nil
}

// PreviewCommitEdit inspects a commit and all descendants on HEAD that would be
// replayed if the commit is edited.
func (r *Repository) PreviewCommitEdit(ctx context.Context, sha string) (CommitEditPreview, error) {
	fullOut, err := r.Run(ctx, nil, "rev-parse", "--verify", sha)
	if err != nil {
		return CommitEditPreview{}, err
	}
	fullSHA := strings.TrimSpace(string(fullOut))
	headOut, err := r.Run(ctx, nil, "rev-parse", "--verify", "HEAD")
	if err != nil {
		return CommitEditPreview{}, err
	}
	headSHA := strings.TrimSpace(string(headOut))
	msgOut, err := r.Run(ctx, nil, "show", "-s", "--format=%s%x1f%b", fullSHA)
	if err != nil {
		return CommitEditPreview{}, err
	}
	subj, body, _ := strings.Cut(string(msgOut), "\x1f")
	p := CommitEditPreview{
		SHA:            fullSHA,
		Subject:        strings.TrimSpace(subj),
		Body:           strings.TrimSpace(body),
		IsHead:         fullSHA == headSHA,
		RewritableSafe: true,
	}
	if !p.IsHead {
		if _, err := r.Run(ctx, nil, "merge-base", "--is-ancestor", fullSHA, headSHA); err != nil {
			p.RewritableSafe = false
			return p, nil
		}
		if logOut, err := r.Run(ctx, nil, "log", "--pretty=format:%H%x1f%P%x1f%an%x1f%ae%x1f%at%x1f%D%x1f%s%x1f%x1f%x1f%x1e", fullSHA+".."+headSHA); err == nil {
			p.Descendants = parseGraphCommits(string(logOut))
			for _, d := range p.Descendants {
				if len(d.Parents) > 1 {
					p.HasMergeAbove = true
					p.RewritableSafe = false
				}
			}
		}
	}
	return p, nil
}

// ApplyPatchAction applies a unified diff patch to either the index ("index")
// or the working tree ("worktree"), optionally in reverse. Used for undoable
// hunk and line stage, unstage, discard, revert and apply operations.
func (r *Repository) ApplyPatchAction(ctx context.Context, patchText string, target string, reverse bool) error {
	r.mutation.Lock()
	defer r.mutation.Unlock()
	args := []string{"apply", "--unidiff-zero", "--whitespace=nowarn"}
	if target == "index" {
		args = append(args, "--cached")
	}
	if reverse {
		args = append(args, "--reverse")
	}
	_, err := r.Run(ctx, strings.NewReader(patchText), args...)
	return err
}
