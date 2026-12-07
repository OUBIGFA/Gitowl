package gitcli

import (
	"context"
	"sort"
	"strconv"
	"strings"
)

// CodeSearchHit represents one match from working-tree grep or history pickaxe.
type CodeSearchHit struct {
	Path    string `json:"path"`
	Line    int    `json:"line"`
	Column  int    `json:"column,omitempty"`
	Text    string `json:"text"`
	Commit  string `json:"commit,omitempty"`
	Subject string `json:"subject,omitempty"`
}

// InsightsDay counts commits on a calendar day (YYYY-MM-DD).
type InsightsDay struct {
	Date  string `json:"date"`
	Count int    `json:"count"`
}

// InsightsContributor aggregates commit count per author.
type InsightsContributor struct {
	Name    string `json:"name"`
	Email   string `json:"email"`
	Commits int    `json:"commits"`
}

// InsightsHotspot counts touches on a repository file path.
type InsightsHotspot struct {
	Path    string `json:"path"`
	Touches int    `json:"touches"`
}

// InsightsReport aggregates repository activity for the Insights view.
type InsightsReport struct {
	Days         int                   `json:"days"`
	TotalCommits int                   `json:"totalCommits"`
	Daily        []InsightsDay         `json:"daily"`
	Contributors []InsightsContributor `json:"contributors"`
	Hotspots     []InsightsHotspot     `json:"hotspots"`
}

// SearchCode searches either the working tree (`grep`) or commit history
// (`pickaxe` via `git log -S`).
func (r *Repository) SearchCode(ctx context.Context, query, mode string, limit int) ([]CodeSearchHit, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, nil
	}
	if limit <= 0 {
		limit = 150
	}
	if mode == "pickaxe" {
		format := graphRecordSep + "%h" + graphFieldSep + "%s"
		data, err := r.Run(ctx, nil, "log", "-S", query, "--max-count="+strconv.Itoa(limit), "--name-only", "--format="+format)
		if err != nil {
			return nil, err
		}
		var hits []CodeSearchHit
		for _, rec := range strings.Split(string(data), graphRecordSep) {
			rec = strings.TrimSpace(rec)
			if rec == "" {
				continue
			}
			lines := strings.Split(rec, "\n")
			header := strings.SplitN(lines[0], graphFieldSep, 2)
			if len(header) < 2 {
				continue
			}
			for _, p := range lines[1:] {
				p = strings.TrimSpace(p)
				if p == "" {
					continue
				}
				hits = append(hits, CodeSearchHit{
					Path:    p,
					Commit:  header[0],
					Subject: header[1],
					Text:    header[1],
				})
				if len(hits) >= limit {
					return hits, nil
				}
			}
		}
		return hits, nil
	}

	data, err := r.Run(ctx, nil, "-c", "color.ui=false", "grep", "-n", "-I", "--column", "-F", "--", query)
	if err != nil {
		var cmdErr *CommandError
		if errAsCommand(err, &cmdErr) && cmdErr.ExitCode == 1 {
			return nil, nil
		}
		return nil, err
	}
	var hits []CodeSearchHit
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			continue
		}
		p1 := strings.IndexByte(line, ':')
		if p1 <= 0 {
			continue
		}
		rest1 := line[p1+1:]
		p2 := strings.IndexByte(rest1, ':')
		if p2 <= 0 {
			continue
		}
		rest2 := rest1[p2+1:]
		p3 := strings.IndexByte(rest2, ':')
		if p3 <= 0 {
			continue
		}
		lineNum, _ := strconv.Atoi(rest1[:p2])
		colNum, _ := strconv.Atoi(rest2[:p3])
		hits = append(hits, CodeSearchHit{
			Path:   line[:p1],
			Line:   lineNum,
			Column: colNum,
			Text:   strings.TrimSpace(rest2[p3+1:]),
		})
		if len(hits) >= limit {
			break
		}
	}
	return hits, nil
}

// ReadInsights aggregates daily commit counts, top contributors, and file
// hotspots over the last `days` days in a single git log invocation.
func (r *Repository) ReadInsights(ctx context.Context, days int) (InsightsReport, error) {
	if days <= 0 {
		days = 90
	}
	report := InsightsReport{Days: days}
	format := graphRecordSep + "%ad" + graphFieldSep + "%an" + graphFieldSep + "%ae"
	data, err := r.Run(ctx, nil, "log", "--since="+strconv.Itoa(days)+".days", "--date=short", "--name-only", "--max-count=1000", "--format="+format)
	if err != nil {
		var cmdErr *CommandError
		if errAsCommand(err, &cmdErr) && strings.Contains(cmdErr.Stderr, "does not have any commits") {
			return report, nil
		}
		return report, err
	}

	dailyMap := make(map[string]int)
	contribMap := make(map[string]*InsightsContributor)
	hotspotMap := make(map[string]int)

	for _, rec := range strings.Split(string(data), graphRecordSep) {
		rec = strings.TrimSpace(rec)
		if rec == "" {
			continue
		}
		lines := strings.Split(rec, "\n")
		fields := strings.Split(lines[0], graphFieldSep)
		if len(fields) < 3 {
			continue
		}
		report.TotalCommits++
		date := strings.TrimSpace(fields[0])
		name := strings.TrimSpace(fields[1])
		email := strings.TrimSpace(fields[2])
		dailyMap[date]++
		key := strings.ToLower(email)
		if key == "" {
			key = strings.ToLower(name)
		}
		if c, ok := contribMap[key]; ok {
			c.Commits++
		} else {
			contribMap[key] = &InsightsContributor{Name: name, Email: email, Commits: 1}
		}
		for _, p := range lines[1:] {
			p = strings.TrimSpace(p)
			if p != "" {
				hotspotMap[p]++
			}
		}
	}

	for date, count := range dailyMap {
		report.Daily = append(report.Daily, InsightsDay{Date: date, Count: count})
	}
	sort.Slice(report.Daily, func(i, j int) bool { return report.Daily[i].Date < report.Daily[j].Date })

	for _, c := range contribMap {
		report.Contributors = append(report.Contributors, *c)
	}
	sort.Slice(report.Contributors, func(i, j int) bool {
		if report.Contributors[i].Commits != report.Contributors[j].Commits {
			return report.Contributors[i].Commits > report.Contributors[j].Commits
		}
		return report.Contributors[i].Name < report.Contributors[j].Name
	})
	if len(report.Contributors) > 15 {
		report.Contributors = report.Contributors[:15]
	}

	for path, touches := range hotspotMap {
		report.Hotspots = append(report.Hotspots, InsightsHotspot{Path: path, Touches: touches})
	}
	sort.Slice(report.Hotspots, func(i, j int) bool {
		if report.Hotspots[i].Touches != report.Hotspots[j].Touches {
			return report.Hotspots[i].Touches > report.Hotspots[j].Touches
		}
		return report.Hotspots[i].Path < report.Hotspots[j].Path
	})
	if len(report.Hotspots) > 20 {
		report.Hotspots = report.Hotspots[:20]
	}

	return report, nil
}

// CheckoutRef switches HEAD to a local branch, remote branch, tag, or commit.
func (r *Repository) CheckoutRef(ctx context.Context, ref string) error {
	r.mutation.Lock()
	defer r.mutation.Unlock()
	_, err := r.Run(ctx, nil, "checkout", ref)
	return err
}

// CreateBranchAt creates a new branch starting at startPoint (or HEAD if empty)
// and optionally checks it out.
func (r *Repository) CreateBranchAt(ctx context.Context, name, startPoint string, checkout bool) error {
	r.mutation.Lock()
	defer r.mutation.Unlock()
	if checkout {
		args := []string{"checkout", "-b", name}
		if strings.TrimSpace(startPoint) != "" {
			args = append(args, startPoint)
		}
		_, err := r.Run(ctx, nil, args...)
		return err
	}
	args := []string{"branch", name}
	if strings.TrimSpace(startPoint) != "" {
		args = append(args, startPoint)
	}
	_, err := r.Run(ctx, nil, args...)
	return err
}

// CherryPickCommit applies a commit onto current HEAD.
func (r *Repository) CherryPickCommit(ctx context.Context, sha string) error {
	r.mutation.Lock()
	defer r.mutation.Unlock()
	_, err := r.Run(ctx, nil, "cherry-pick", sha)
	return err
}

// RevertCommit creates a revert commit for sha without launching an editor.
func (r *Repository) RevertCommit(ctx context.Context, sha string) error {
	r.mutation.Lock()
	defer r.mutation.Unlock()
	_, err := r.Run(ctx, nil, "revert", "--no-edit", sha)
	return err
}

// ResetSoft moves HEAD to target while keeping staged/working-tree changes.
func (r *Repository) ResetSoft(ctx context.Context, target string) error {
	r.mutation.Lock()
	defer r.mutation.Unlock()
	_, err := r.Run(ctx, nil, "reset", "--soft", target)
	return err
}

// RestoreFileFromRef restores a file in the working tree from any ref or SHA.
func (r *Repository) RestoreFileFromRef(ctx context.Context, ref, path string) error {
	r.mutation.Lock()
	defer r.mutation.Unlock()
	_, err := r.Run(ctx, nil, "checkout", ref, "--", path)
	return err
}

// StashApply applies a stash entry by ref without dropping it.
func (r *Repository) StashApply(ctx context.Context, ref string) error {
	r.mutation.Lock()
	defer r.mutation.Unlock()
	if strings.TrimSpace(ref) == "" {
		ref = "stash@{0}"
	}
	_, err := r.Run(ctx, nil, "stash", "apply", ref)
	return err
}

// StashPop applies and removes a stash entry by ref.
func (r *Repository) StashPop(ctx context.Context, ref string) error {
	r.mutation.Lock()
	defer r.mutation.Unlock()
	if strings.TrimSpace(ref) == "" {
		ref = "stash@{0}"
	}
	_, err := r.Run(ctx, nil, "stash", "pop", ref)
	return err
}

// StashDrop drops a stash entry by ref.
func (r *Repository) StashDrop(ctx context.Context, ref string) error {
	r.mutation.Lock()
	defer r.mutation.Unlock()
	if strings.TrimSpace(ref) == "" {
		ref = "stash@{0}"
	}
	_, err := r.Run(ctx, nil, "stash", "drop", ref)
	return err
}

// StashToBranch turns a stash entry into a new branch and pops it.
func (r *Repository) StashToBranch(ctx context.Context, branch, ref string) error {
	r.mutation.Lock()
	defer r.mutation.Unlock()
	if strings.TrimSpace(ref) == "" {
		ref = "stash@{0}"
	}
	_, err := r.Run(ctx, nil, "stash", "branch", branch, ref)
	return err
}
