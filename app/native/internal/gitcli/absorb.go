package gitcli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

type AbsorbHunk struct {
	Path       string `json:"path"`
	Header     string `json:"header"`
	Patch      string `json:"patch"`
	TargetSHA  string `json:"targetSHA,omitempty"`
	TargetSubj string `json:"targetSubject,omitempty"`
	Reason     string `json:"reason,omitempty"` // matched, ambiguous, pushed, new-file
}

type AbsorbPlan struct {
	Hunks        []AbsorbHunk `json:"hunks"`
	MatchedCount int          `json:"matchedCount"`
	SkippedCount int          `json:"skippedCount"`
}

type AbsorbResult struct {
	CreatedCommits int  `json:"createdCommits"`
	Rebased        bool `json:"rebased"`
}

// PlanAbsorb inspects staged hunks and maps each hunk to the unique unpushed
// ancestor commit that last touched its replaced/surrounding lines.
func (r *Repository) PlanAbsorb(ctx context.Context) (AbsorbPlan, error) {
	diffOut, err := r.Run(ctx, nil, "-c", "core.quotePath=false", "diff", "--cached", "--no-color", "--no-ext-diff", "-U0")
	if err != nil {
		return AbsorbPlan{}, err
	}
	if len(bytes.TrimSpace(diffOut)) == 0 {
		return AbsorbPlan{}, nil
	}

	// Candidate unpushed commits: @{u}..HEAD when upstream exists, else last 30 commits on HEAD.
	rangeSpec := "HEAD~30..HEAD"
	if _, err := r.Run(ctx, nil, "rev-parse", "--verify", "@{u}"); err == nil {
		rangeSpec = "@{u}..HEAD"
	} else if _, err := r.Run(ctx, nil, "rev-parse", "--verify", "HEAD~30"); err != nil {
		rangeSpec = "HEAD"
	}
	unpushed := map[string]string{}
	if logOut, err := r.Run(ctx, nil, "log", "--no-merges", "--pretty=format:%H%x1f%s", rangeSpec); err == nil {
		for _, line := range strings.Split(strings.TrimSpace(string(logOut)), "\n") {
			if line == "" {
				continue
			}
			sha, subj, ok := strings.Cut(line, "\x1f")
			if ok && sha != "" {
				unpushed[sha] = subj
			}
		}
	}

	hunks := splitPatchIntoHunks(string(diffOut))
	plan := AbsorbPlan{}
	for _, h := range hunks {
		if h.oldCount == 0 && h.oldStart == 0 {
			plan.Hunks = append(plan.Hunks, AbsorbHunk{Path: h.path, Header: h.header, Patch: h.patch, Reason: "new-file"})
			plan.SkippedCount++
			continue
		}
		start := h.oldStart
		count := h.oldCount
		if count == 0 {
			// Pure insertion: anchor on the preceding line if present.
			if start < 1 {
				start = 1
			}
			count = 1
		}
		end := start + count - 1
		blameOut, bErr := r.Run(ctx, nil, "blame", "--porcelain", "-L", fmt.Sprintf("%d,%d", start, end), "HEAD", "--", h.path)
		if bErr != nil {
			plan.Hunks = append(plan.Hunks, AbsorbHunk{Path: h.path, Header: h.header, Patch: h.patch, Reason: "new-file"})
			plan.SkippedCount++
			continue
		}
		owners := map[string]bool{}
		for _, line := range strings.Split(string(blameOut), "\n") {
			fields := strings.Fields(line)
			if len(fields) >= 3 && len(fields[0]) == 40 && isHex40(fields[0]) {
				owners[fields[0]] = true
			}
		}
		if len(owners) != 1 {
			plan.Hunks = append(plan.Hunks, AbsorbHunk{Path: h.path, Header: h.header, Patch: h.patch, Reason: "ambiguous"})
			plan.SkippedCount++
			continue
		}
		var target string
		for sha := range owners {
			target = sha
		}
		subj, ok := unpushed[target]
		if !ok {
			plan.Hunks = append(plan.Hunks, AbsorbHunk{Path: h.path, Header: h.header, Patch: h.patch, Reason: "pushed"})
			plan.SkippedCount++
			continue
		}
		plan.Hunks = append(plan.Hunks, AbsorbHunk{
			Path:       h.path,
			Header:     h.header,
			Patch:      h.patch,
			TargetSHA:  target,
			TargetSubj: subj,
			Reason:     "matched",
		})
		plan.MatchedCount++
	}
	return plan, nil
}

// ApplyAbsorb creates `fixup!` commits for each matched target in plan, leaving
// unmatched staged hunks untouched in the index, and optionally folds them via
// non-interactive `git rebase -i --autosquash`.
func (r *Repository) ApplyAbsorb(ctx context.Context, autosquash bool) (AbsorbResult, error) {
	r.mutation.Lock()
	defer r.mutation.Unlock()

	plan, err := r.PlanAbsorb(ctx)
	if err != nil {
		return AbsorbResult{}, err
	}
	if plan.MatchedCount == 0 {
		return AbsorbResult{}, errors.New("no staged hunks match an unpushed commit")
	}
	// Group matched patches by target SHA.
	byTarget := map[string][]string{}
	var order []string
	var unmatched []string
	for _, h := range plan.Hunks {
		if h.Reason == "matched" && h.TargetSHA != "" {
			if _, exists := byTarget[h.TargetSHA]; !exists {
				order = append(order, h.TargetSHA)
			}
			byTarget[h.TargetSHA] = append(byTarget[h.TargetSHA], h.Patch)
		} else {
			unmatched = append(unmatched, h.Patch)
		}
	}

	// Reset index to HEAD, then apply & commit each target group cleanly.
	if _, err := r.Run(ctx, nil, "reset", "-q", "HEAD"); err != nil {
		return AbsorbResult{}, err
	}
	created := 0
	for _, target := range order {
		combined := strings.Join(byTarget[target], "\n") + "\n"
		if _, err := r.Run(ctx, strings.NewReader(combined), "apply", "--cached", "--unidiff-zero"); err != nil {
			return AbsorbResult{CreatedCommits: created}, err
		}
		if _, err := r.Run(ctx, nil, "commit", "--fixup="+target); err != nil {
			return AbsorbResult{CreatedCommits: created}, err
		}
		created++
	}
	// Re-stage any unmatched hunks so no staged work is dropped.
	if len(unmatched) > 0 {
		combined := strings.Join(unmatched, "\n") + "\n"
		_, _ = r.Run(ctx, strings.NewReader(combined), "apply", "--cached", "--unidiff-zero")
	}
	rebased := false
	if autosquash && created > 0 && len(unmatched) == 0 {
		base := "@{u}"
		if _, err := r.Run(ctx, nil, "rev-parse", "--verify", base); err != nil {
			base = order[len(order)-1] + "~1"
		}
		if _, err := r.RunWithEnvironment(ctx, []string{"GIT_SEQUENCE_EDITOR=true"}, "rebase", "-i", "--autosquash", "--autostash", base); err == nil {
			rebased = true
		}
	}
	return AbsorbResult{CreatedCommits: created, Rebased: rebased}, nil
}

type parsedHunk struct {
	path     string
	header   string
	patch    string
	oldStart int
	oldCount int
}

func splitPatchIntoHunks(diffText string) []parsedHunk {
	lines := strings.Split(strings.ReplaceAll(diffText, "\r\n", "\n"), "\n")
	var out []parsedHunk
	var fileHeader []string
	var curPath string
	var curHunk []string
	var curHeader string
	var oldStart, oldCount int

	flush := func() {
		if len(curHunk) == 0 || curPath == "" {
			return
		}
		patch := strings.Join(append(append([]string{}, fileHeader...), curHunk...), "\n")
		out = append(out, parsedHunk{
			path:     curPath,
			header:   curHeader,
			patch:    patch,
			oldStart: oldStart,
			oldCount: oldCount,
		})
		curHunk = nil
	}

	for _, line := range lines {
		if strings.HasPrefix(line, "diff --git ") {
			flush()
			fileHeader = []string{line}
			curPath = ""
			continue
		}
		if strings.HasPrefix(line, "@@ ") {
			flush()
			curHeader = line
			oldStart, oldCount = parseHunkOldRange(line)
			curHunk = []string{line}
			continue
		}
		if len(curHunk) > 0 {
			curHunk = append(curHunk, line)
		} else if len(fileHeader) > 0 {
			fileHeader = append(fileHeader, line)
			if strings.HasPrefix(line, "+++ b/") {
				curPath = strings.TrimPrefix(line, "+++ b/")
			} else if strings.HasPrefix(line, "--- a/") && curPath == "" {
				curPath = strings.TrimPrefix(line, "--- a/")
			}
		}
	}
	flush()
	return out
}

func parseHunkOldRange(header string) (int, int) {
	// Format: @@ -oldStart,oldCount +newStart,newCount @@
	rest, ok := strings.CutPrefix(header, "@@ -")
	if !ok {
		return 0, 0
	}
	token, _, _ := strings.Cut(rest, " ")
	if a, b, hasComma := strings.Cut(token, ","); hasComma {
		start, _ := strconv.Atoi(a)
		count, _ := strconv.Atoi(b)
		return start, count
	}
	start, _ := strconv.Atoi(token)
	return start, 1
}

func isHex40(s string) bool {
	if len(s) != 40 {
		return false
	}
	for i := 0; i < 40; i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}
