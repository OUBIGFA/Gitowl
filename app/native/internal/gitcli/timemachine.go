package gitcli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

const snapshotRefPrefix = "refs/gitowl/snapshots/"

type SnapshotInfo struct {
	Ref       string `json:"ref"`
	SHA       string `json:"sha"`
	Kind      string `json:"kind"` // manual, pre-reset, pre-rebase, pre-discard, pre-clean, pre-delete
	Label     string `json:"label"`
	Branch    string `json:"branch"`
	Timestamp int64  `json:"timestamp"`
}

type ReflogEntry struct {
	SHA       string `json:"sha"`
	Selector  string `json:"selector"`
	Action    string `json:"action"`
	Subject   string `json:"subject"`
	Timestamp int64  `json:"timestamp"`
}

type BisectStatus struct {
	Active     bool     `json:"active"`
	CurrentSHA string   `json:"currentSHA,omitempty"`
	Remaining  int      `json:"remaining"`
	Good       []string `json:"good,omitempty"`
	Bad        []string `json:"bad,omitempty"`
	Skipped    []string `json:"skipped,omitempty"`
	LogText    string   `json:"logText,omitempty"`
}

type GitLockFile struct {
	RelPath  string `json:"relPath"`
	Size     int64  `json:"size"`
	Modified int64  `json:"modified"`
}

// CreateSnapshot captures the entire working tree (tracked + untracked files)
// into a temporary index and writes a commit anchored under refs/gitowl/snapshots/
// without altering the user's real index or refs/stash.
func (r *Repository) CreateSnapshot(ctx context.Context, kind, label string, maxKeep int) (SnapshotInfo, error) {
	r.mutation.Lock()
	defer r.mutation.Unlock()
	if kind == "" {
		kind = "manual"
	}
	if maxKeep <= 0 {
		maxKeep = 50
	}
	headOut, _ := r.Run(ctx, nil, "rev-parse", "--verify", "HEAD")
	headSHA := strings.TrimSpace(string(headOut))
	branchOut, _ := r.Run(ctx, nil, "symbolic-ref", "--short", "HEAD")
	branch := strings.TrimSpace(string(branchOut))

	tmpDir, err := os.MkdirTemp("", "gitowl-snap-*")
	if err != nil {
		return SnapshotInfo{}, err
	}
	defer os.RemoveAll(tmpDir)
	tmpIndex := filepath.Join(tmpDir, "index")
	env := []string{"GIT_INDEX_FILE=" + tmpIndex}

	if headSHA != "" {
		if _, err := r.RunWithEnvironment(ctx, env, "read-tree", headSHA); err != nil {
			return SnapshotInfo{}, err
		}
	}
	if _, err := r.RunWithEnvironment(ctx, env, "add", "-A"); err != nil {
		return SnapshotInfo{}, err
	}
	treeOut, err := r.RunWithEnvironment(ctx, env, "write-tree")
	if err != nil {
		return SnapshotInfo{}, err
	}
	treeSHA := strings.TrimSpace(string(treeOut))
	now := time.Now().Unix()
	msg := fmt.Sprintf("gitowl-snapshot:%s:%s:%s\n", kind, branch, strings.ReplaceAll(label, "\n", " "))
	args := []string{"commit-tree", treeSHA}
	if headSHA != "" {
		args = append(args, "-p", headSHA)
	}
	commitOut, err := r.Run(ctx, bytes.NewReader([]byte(msg)), args...)
	if err != nil {
		return SnapshotInfo{}, err
	}
	sha := strings.TrimSpace(string(commitOut))
	refName := fmt.Sprintf("%s%d-%s", snapshotRefPrefix, time.Now().UnixNano(), sanitizeRefSegment(kind))
	if _, err := r.Run(ctx, nil, "update-ref", refName, sha); err != nil {
		return SnapshotInfo{}, err
	}
	r.pruneSnapshotsLocked(ctx, maxKeep)
	return SnapshotInfo{
		Ref:       refName,
		SHA:       sha,
		Kind:      kind,
		Label:     label,
		Branch:    branch,
		Timestamp: now,
	}, nil
}

func (r *Repository) pruneSnapshotsLocked(ctx context.Context, maxKeep int) {
	out, err := r.Run(ctx, nil, "for-each-ref", "--sort=-committerdate", "--format=%(refname)", snapshotRefPrefix)
	if err != nil {
		return
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	for i := maxKeep; i < len(lines); i++ {
		ref := strings.TrimSpace(lines[i])
		if strings.HasPrefix(ref, snapshotRefPrefix) {
			_, _ = r.Run(ctx, nil, "update-ref", "-d", ref)
		}
	}
}

// ListSnapshots returns saved WIP snapshots newest first.
func (r *Repository) ListSnapshots(ctx context.Context) ([]SnapshotInfo, error) {
	out, err := r.Run(ctx, nil, "for-each-ref", "--sort=-committerdate",
		"--format=%(refname)%00%(objectname)%00%(committerdate:unix)%00%(subject)",
		snapshotRefPrefix)
	if err != nil {
		return nil, err
	}
	var list []SnapshotInfo
	for _, line := range strings.Split(strings.ReplaceAll(string(out), "\r\n", "\n"), "\n") {
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\x00")
		if len(parts) < 4 {
			continue
		}
		ts, _ := strconv.ParseInt(parts[2], 10, 64)
		kind, branch, label := parseSnapshotSubject(parts[3])
		list = append(list, SnapshotInfo{
			Ref:       parts[0],
			SHA:       parts[1],
			Kind:      kind,
			Branch:    branch,
			Label:     label,
			Timestamp: ts,
		})
	}
	return list, nil
}

// RestoreSnapshot restores either specific files or the entire tree from a snapshot commit.
func (r *Repository) RestoreSnapshot(ctx context.Context, sha string, files []string) error {
	r.mutation.Lock()
	defer r.mutation.Unlock()
	if strings.TrimSpace(sha) == "" {
		return errors.New("snapshot sha is required")
	}
	if len(files) > 0 {
		args := append([]string{"checkout", sha, "--"}, files...)
		_, err := r.Run(ctx, nil, args...)
		return err
	}
	_, err := r.Run(ctx, nil, "checkout", sha, "--", ".")
	return err
}

// Reflog reads the reflog for ref (default HEAD).
func (r *Repository) Reflog(ctx context.Context, ref string, maxCount int) ([]ReflogEntry, error) {
	if strings.TrimSpace(ref) == "" {
		ref = "HEAD"
	}
	if maxCount <= 0 {
		maxCount = 200
	}
	out, err := r.Run(ctx, nil, "reflog", "show", "--max-count="+strconv.Itoa(maxCount),
		"--pretty=format:%H%x1f%gd%x1f%gs%x1f%s%x1f%ct%x1e", ref)
	if err != nil {
		return nil, err
	}
	var entries []ReflogEntry
	for _, rec := range strings.Split(string(out), "\x1e") {
		rec = strings.TrimSpace(rec)
		if rec == "" {
			continue
		}
		parts := strings.Split(rec, "\x1f")
		if len(parts) < 5 {
			continue
		}
		ts, _ := strconv.ParseInt(parts[4], 10, 64)
		entries = append(entries, ReflogEntry{
			SHA:       parts[0],
			Selector:  parts[1],
			Action:    parts[2],
			Subject:   parts[3],
			Timestamp: ts,
		})
	}
	return entries, nil
}

// BisectStatus inspects whether a git bisect session is active in this worktree.
func (r *Repository) BisectStatus(ctx context.Context) (BisectStatus, error) {
	st := BisectStatus{}
	startPath := filepath.Join(r.GitDir, "BISECT_START")
	if _, err := os.Stat(startPath); err != nil {
		return st, nil
	}
	st.Active = true
	if head, err := r.Run(ctx, nil, "rev-parse", "--verify", "HEAD"); err == nil {
		st.CurrentSHA = strings.TrimSpace(string(head))
	}
	if logOut, err := r.Run(ctx, nil, "bisect", "log"); err == nil {
		st.LogText = string(logOut)
	}
	if refsOut, err := r.Run(ctx, nil, "for-each-ref", "--format=%(refname)%00%(objectname)", "refs/bisect"); err == nil {
		for _, line := range strings.Split(strings.TrimSpace(string(refsOut)), "\n") {
			name, sha, ok := strings.Cut(line, "\x00")
			if !ok {
				continue
			}
			switch {
			case strings.HasPrefix(name, "refs/bisect/bad"):
				st.Bad = append(st.Bad, sha)
			case strings.HasPrefix(name, "refs/bisect/good"):
				st.Good = append(st.Good, sha)
			case strings.HasPrefix(name, "refs/bisect/skip"):
				st.Skipped = append(st.Skipped, sha)
			}
		}
	}
	if len(st.Bad) > 0 && len(st.Good) > 0 {
		args := []string{"rev-list", "--count", st.Bad[0]}
		for _, g := range st.Good {
			args = append(args, "^"+g)
		}
		if cntOut, err := r.Run(ctx, nil, args...); err == nil {
			st.Remaining, _ = strconv.Atoi(strings.TrimSpace(string(cntOut)))
		}
	}
	return st, nil
}

func (r *Repository) BisectStart(ctx context.Context, bad, good string) (BisectStatus, error) {
	r.mutation.Lock()
	defer r.mutation.Unlock()
	args := []string{"bisect", "start"}
	if strings.TrimSpace(bad) != "" && strings.TrimSpace(good) != "" {
		args = append(args, bad, good)
	}
	if _, err := r.Run(ctx, nil, args...); err != nil {
		return BisectStatus{}, err
	}
	return r.BisectStatus(ctx)
}

func (r *Repository) BisectMark(ctx context.Context, term, rev string) (BisectStatus, error) {
	r.mutation.Lock()
	defer r.mutation.Unlock()
	if term != "good" && term != "bad" && term != "skip" {
		return BisectStatus{}, fmt.Errorf("invalid bisect mark %q", term)
	}
	args := []string{"bisect", term}
	if strings.TrimSpace(rev) != "" {
		args = append(args, rev)
	}
	if _, err := r.Run(ctx, nil, args...); err != nil {
		return BisectStatus{}, err
	}
	return r.BisectStatus(ctx)
}

func (r *Repository) BisectReset(ctx context.Context) error {
	r.mutation.Lock()
	defer r.mutation.Unlock()
	_, err := r.Run(ctx, nil, "bisect", "reset")
	return err
}

// FindLockFiles scans GitDir for stale `.lock` files left behind by a crashed git.
func (r *Repository) FindLockFiles(_ context.Context) ([]GitLockFile, error) {
	var locks []GitLockFile
	err := filepath.WalkDir(r.GitDir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if d.IsDir() {
			name := d.Name()
			if name == "objects" || name == "logs" {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(d.Name(), ".lock") {
			rel, err := filepath.Rel(r.GitDir, p)
			if err != nil {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return nil
			}
			locks = append(locks, GitLockFile{
				RelPath:  filepath.ToSlash(rel),
				Size:     info.Size(),
				Modified: info.ModTime().Unix(),
			})
		}
		return nil
	})
	slices.SortFunc(locks, func(a, b GitLockFile) int { return strings.Compare(a.RelPath, b.RelPath) })
	return locks, err
}

// RemoveLockFile deletes one verified `.lock` file strictly inside GitDir.
func (r *Repository) RemoveLockFile(_ context.Context, relPath string) error {
	r.mutation.Lock()
	defer r.mutation.Unlock()
	clean := filepath.Clean(filepath.FromSlash(relPath))
	if !strings.HasSuffix(clean, ".lock") || filepath.IsAbs(clean) || strings.HasPrefix(clean, "..") {
		return errors.New("invalid git lock file path")
	}
	target := filepath.Join(r.GitDir, clean)
	rel, err := filepath.Rel(r.GitDir, target)
	if err != nil || strings.HasPrefix(rel, "..") {
		return errors.New("lock file outside git directory")
	}
	return os.Remove(target)
}

func sanitizeRefSegment(s string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "manual"
	}
	return b.String()
}

func parseSnapshotSubject(subj string) (kind, branch, label string) {
	if rest, ok := strings.CutPrefix(subj, "gitowl-snapshot:"); ok {
		parts := strings.SplitN(rest, ":", 3)
		if len(parts) == 3 {
			return parts[0], parts[1], parts[2]
		}
	}
	return "manual", "", subj
}
