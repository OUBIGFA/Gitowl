package gitcli

import (
	"bytes"
	"context"
	"errors"
	"strconv"
	"strings"
)

// MergeRiskKind matches GitHuttBr's zero-checkout conflict radar verdicts.
type MergeRiskKind string

const (
	MergeRiskSafe      MergeRiskKind = "safe"
	MergeRiskMedium    MergeRiskKind = "medium"
	MergeRiskHigh      MergeRiskKind = "high"
	MergeRiskUnrelated MergeRiskKind = "unrelated"
	MergeRiskError     MergeRiskKind = "error"
)

type MergePreviewEntry struct {
	Ref             string        `json:"ref"`
	Risk            MergeRiskKind `json:"risk"`
	ConflictCount   int           `json:"conflictCount"`
	ConflictedFiles []string      `json:"conflictedFiles,omitempty"`
	ChangedFiles    int           `json:"changedFiles"`
	UpdatedAt       int64         `json:"updatedAt,omitempty"`
	Author          string        `json:"author,omitempty"`
	Error           string        `json:"error,omitempty"`
}

type MergePreviewResult struct {
	Base    string              `json:"base"`
	BaseSHA string              `json:"baseSHA"`
	Entries []MergePreviewEntry `json:"entries"`
}

type RadarFile struct {
	Path        string        `json:"path"`
	Risk        MergeRiskKind `json:"risk"`
	BothTouched bool          `json:"bothTouched"`
	SourceAdded int           `json:"sourceAdded"`
	SourceDel   int           `json:"sourceDeleted"`
	TargetAdded int           `json:"targetAdded"`
	TargetDel   int           `json:"targetDeleted"`
}

type RadarPairResult struct {
	Source          string      `json:"source"`
	Target          string      `json:"target"`
	MergeBase       string      `json:"mergeBase"`
	HasConflicts    bool        `json:"hasConflicts"`
	ConflictedFiles []string    `json:"conflictedFiles,omitempty"`
	Files           []RadarFile `json:"files"`
}

type RebaseSimStep struct {
	Hash      string   `json:"hash"`
	Subject   string   `json:"subject"`
	Conflicts []string `json:"conflicts,omitempty"`
	Clean     bool     `json:"clean"`
}

type RebaseSimResult struct {
	Source string          `json:"source"`
	Target string          `json:"target"`
	Steps  []RebaseSimStep `json:"steps"`
	Clean  bool            `json:"clean"`
}

// MergePreview evaluates which refs would conflict with base entirely inside
// Git's object database via `git merge-tree --write-tree`, touching neither the
// working tree nor the index.
func (r *Repository) MergePreview(ctx context.Context, base string, refs []string) (MergePreviewResult, error) {
	baseOut, err := r.Run(ctx, nil, "rev-parse", "--verify", base)
	if err != nil {
		return MergePreviewResult{}, err
	}
	baseSHA := strings.TrimSpace(string(baseOut))
	res := MergePreviewResult{Base: base, BaseSHA: baseSHA}

	type refMeta struct {
		at     int64
		author string
	}
	metaByRef := map[string]refMeta{}
	if out, err := r.Run(ctx, nil, "for-each-ref", "--format=%(refname:short)%00%(committerdate:unix)%00%(authorname)", "refs/heads", "refs/remotes"); err == nil {
		for _, line := range strings.Split(string(out), "\n") {
			parts := strings.Split(strings.TrimSuffix(line, "\r"), "\x00")
			if len(parts) >= 3 && parts[0] != "" {
				at, _ := strconv.ParseInt(parts[1], 10, 64)
				metaByRef[parts[0]] = refMeta{at: at, author: parts[2]}
			}
		}
	}

	seen := map[string]bool{}
	for _, ref := range refs {
		ref = strings.TrimSpace(ref)
		if ref == "" || seen[ref] || strings.ContainsAny(ref, " \t\r\n") {
			continue
		}
		seen[ref] = true
		meta := metaByRef[ref]
		entry := MergePreviewEntry{
			Ref:       ref,
			Risk:      MergeRiskSafe,
			UpdatedAt: meta.at,
			Author:    meta.author,
		}
		out, err := r.Run(ctx, nil, "-c", "core.quotePath=false", "merge-tree", "--write-tree", "--name-only", baseSHA, ref)
		if err != nil {
			var cmdErr *CommandError
			if errors.As(err, &cmdErr) && cmdErr.ExitCode == 1 {
				// Exit code 1 from merge-tree --write-tree signals merge conflicts.
				conflicts := parseMergeTreeConflicts(out)
				entry.Risk = MergeRiskHigh
				entry.ConflictCount = len(conflicts)
				entry.ConflictedFiles = conflicts
			} else if errors.As(err, &cmdErr) && strings.Contains(strings.ToLower(cmdErr.Stderr), "unrelated histories") {
				entry.Risk = MergeRiskUnrelated
				entry.Error = strings.TrimSpace(cmdErr.Stderr)
			} else {
				entry.Risk = MergeRiskError
				entry.Error = err.Error()
			}
		} else {
			// Clean merge tree: check if both sides touched the same file (medium risk).
			if mbOut, mbErr := r.Run(ctx, nil, "merge-base", baseSHA, ref); mbErr == nil {
				mb := strings.TrimSpace(string(mbOut))
				if mb != "" {
					baseFiles := diffNameSet(r, ctx, mb, baseSHA)
					refFiles := diffNameSet(r, ctx, mb, ref)
					entry.ChangedFiles = len(refFiles)
					overlap := 0
					for p := range refFiles {
						if baseFiles[p] {
							overlap++
						}
					}
					if overlap > 0 {
						entry.Risk = MergeRiskMedium
					}
				}
			}
		}
		res.Entries = append(res.Entries, entry)
	}
	return res, nil
}

// ScanConflictPair compares source against target file by file inside the
// object database, returning high (conflicting), medium (same file touched by
// both sides without merge conflict) and safe entries.
func (r *Repository) ScanConflictPair(ctx context.Context, source, target string) (RadarPairResult, error) {
	srcSHAOut, err := r.Run(ctx, nil, "rev-parse", "--verify", source)
	if err != nil {
		return RadarPairResult{}, err
	}
	tgtSHAOut, err := r.Run(ctx, nil, "rev-parse", "--verify", target)
	if err != nil {
		return RadarPairResult{}, err
	}
	srcSHA := strings.TrimSpace(string(srcSHAOut))
	tgtSHA := strings.TrimSpace(string(tgtSHAOut))
	mbOut, err := r.Run(ctx, nil, "merge-base", tgtSHA, srcSHA)
	if err != nil {
		return RadarPairResult{}, err
	}
	mb := strings.TrimSpace(string(mbOut))

	conflicts := map[string]bool{}
	var conflictList []string
	out, mErr := r.Run(ctx, nil, "-c", "core.quotePath=false", "merge-tree", "--write-tree", "--name-only", tgtSHA, srcSHA)
	if mErr != nil {
		var cmdErr *CommandError
		if errors.As(mErr, &cmdErr) && cmdErr.ExitCode == 1 {
			conflictList = parseMergeTreeConflicts(out)
			for _, p := range conflictList {
				conflicts[p] = true
			}
		}
	}

	srcStats := diffNumstatMap(r, ctx, mb, srcSHA)
	tgtStats := diffNumstatMap(r, ctx, mb, tgtSHA)
	allPaths := map[string]bool{}
	for p := range srcStats {
		allPaths[p] = true
	}
	for p := range conflicts {
		allPaths[p] = true
	}

	var files []RadarFile
	for p := range allPaths {
		ss := srcStats[p]
		ts, inTarget := tgtStats[p]
		risk := MergeRiskSafe
		if conflicts[p] {
			risk = MergeRiskHigh
		} else if inTarget {
			risk = MergeRiskMedium
		}
		files = append(files, RadarFile{
			Path:        p,
			Risk:        risk,
			BothTouched: inTarget || conflicts[p],
			SourceAdded: ss[0],
			SourceDel:   ss[1],
			TargetAdded: ts[0],
			TargetDel:   ts[1],
		})
	}

	return RadarPairResult{
		Source:          source,
		Target:          target,
		MergeBase:       mb,
		HasConflicts:    len(conflictList) > 0,
		ConflictedFiles: conflictList,
		Files:           files,
	}, nil
}

// SimulateRebase replays source commits onto target in the object database
// using `git merge-tree --merge-base=<parent> <ontoTree> <commit>` to predict
// which commit in a rebase would conflict.
func (r *Repository) SimulateRebase(ctx context.Context, source, target string) (RebaseSimResult, error) {
	tgtOut, err := r.Run(ctx, nil, "rev-parse", "--verify", target)
	if err != nil {
		return RebaseSimResult{}, err
	}
	onto := strings.TrimSpace(string(tgtOut))
	logOut, err := r.Run(ctx, nil, "log", "--reverse", "--no-merges", "--pretty=format:%H%x1f%P%x1f%s", target+".."+source)
	if err != nil {
		return RebaseSimResult{}, err
	}
	res := RebaseSimResult{Source: source, Target: target, Clean: true}
	for _, line := range strings.Split(strings.TrimSpace(string(logOut)), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "\x1f", 3)
		if len(parts) < 3 {
			continue
		}
		sha, parents, subject := parts[0], strings.Fields(parts[1]), parts[2]
		if len(parents) == 0 {
			continue
		}
		out, err := r.Run(ctx, nil, "-c", "core.quotePath=false", "merge-tree", "--write-tree", "--name-only", "--merge-base="+parents[0], onto, sha)
		step := RebaseSimStep{Hash: sha, Subject: subject, Clean: true}
		if err != nil {
			var cmdErr *CommandError
			if errors.As(err, &cmdErr) && cmdErr.ExitCode == 1 {
				step.Clean = false
				step.Conflicts = parseMergeTreeConflicts(out)
				res.Clean = false
				res.Steps = append(res.Steps, step)
				break
			}
			return RebaseSimResult{}, err
		}
		lines := strings.Split(strings.TrimSpace(string(out)), "\n")
		if len(lines) > 0 && len(lines[0]) >= 40 {
			// Advance virtual onto commit with the resulting tree so subsequent
			// commits see earlier changes.
			if commitOut, cErr := r.Run(ctx, bytes.NewReader([]byte(subject+"\n")), "commit-tree", strings.TrimSpace(lines[0]), "-p", onto); cErr == nil {
				onto = strings.TrimSpace(string(commitOut))
			}
		}
		res.Steps = append(res.Steps, step)
	}
	return res, nil
}

func parseMergeTreeConflicts(out []byte) []string {
	// Format of `git merge-tree --write-tree --name-only`:
	// line 0: <tree-oid>
	// lines 1..k: conflicted file paths
	// blank line
	// informational messages
	lines := strings.Split(strings.ReplaceAll(string(out), "\r\n", "\n"), "\n")
	var files []string
	seen := map[string]bool{}
	for i := 1; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			break
		}
		if !seen[line] {
			seen[line] = true
			files = append(files, line)
		}
	}
	return files
}

func diffNameSet(r *Repository, ctx context.Context, a, b string) map[string]bool {
	out, err := r.Run(ctx, nil, "-c", "core.quotePath=false", "diff", "--name-only", "-z", a, b)
	if err != nil {
		return nil
	}
	set := map[string]bool{}
	for _, item := range strings.Split(string(out), "\x00") {
		if item != "" {
			set[item] = true
		}
	}
	return set
}

func diffNumstatMap(r *Repository, ctx context.Context, a, b string) map[string][2]int {
	out, err := r.Run(ctx, nil, "-c", "core.quotePath=false", "diff", "--numstat", "-z", a, b)
	if err != nil {
		return nil
	}
	stats := map[string][2]int{}
	parts := strings.Split(string(out), "\x00")
	for i := 0; i < len(parts); i++ {
		entry := parts[i]
		if entry == "" {
			continue
		}
		fields := strings.SplitN(entry, "\t", 3)
		if len(fields) < 3 {
			continue
		}
		added, _ := strconv.Atoi(fields[0])
		deleted, _ := strconv.Atoi(fields[1])
		path := fields[2]
		if path == "" && i+2 < len(parts) {
			// Rename in -z numstat emits empty third field followed by old\0new.
			path = parts[i+2]
			i += 2
		}
		if path != "" {
			stats[path] = [2]int{added, deleted}
		}
	}
	return stats
}
