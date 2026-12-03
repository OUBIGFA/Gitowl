package backend

import (
	"context"
	"slices"
	"strings"

	"github.com/OUBIGFA/Gitowl/app/native/internal/gitcli"
)

// Statistics decorate history rows and never own presentation state. Keep the
// repository and request identity under mu, then let visible work proceed while
// Git runs. Shutdown drains these readers before releasing owned resources.
func (n *NativeOwner) historySummaries(ctx context.Context, shas []string) (KernelResult, error) {
	if n.summaryCancel != nil {
		n.summaryCancel()
	}
	ctx, cancel := context.WithCancel(ctx)
	n.summaryCancel = cancel
	n.summaryGeneration++
	generation, repository := n.summaryGeneration, n.current
	n.summaryWorkers.Add(1)
	defer n.summaryWorkers.Done()
	defer cancel()
	n.mu.Unlock()
	summaries, err := repository.Summaries(ctx, shas)
	n.mu.Lock()
	if generation == n.summaryGeneration {
		n.summaryCancel = nil
	}
	result := KernelResult{Snapshot: n.snapshot()}
	if n.closed || repository != n.current || generation != n.summaryGeneration {
		return result, context.Canceled
	}
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	if err != nil {
		return result, err
	}
	for _, summary := range summaries {
		result.HistorySummaries = append(result.HistorySummaries, KernelHistorySummary{summary.ID, summary.Files, summary.Added, summary.Deleted})
	}
	return result, nil
}

func (n *NativeOwner) history(ctx context.Context, skip int) error {
	if n.status.Head == "" {
		n.state.Selected.History = []Commit{}
		return nil
	}
	ref := n.status.Head
	if compare := n.state.Workspace.Compare; compare.Ref != nil && compare.Mode != "history" {
		if compare.Mode == "ahead" {
			ref = *compare.Ref + ".." + n.status.Head
		} else {
			ref = n.status.Head + ".." + *compare.Ref
		}
	}
	commits, err := n.current.History(ctx, ref, skip, 100)
	if err != nil {
		return err
	}
	if skip == 0 {
		n.state.Selected.History = []Commit{}
	}
	for _, c := range commits {
		n.state.Selected.History = append(n.state.Selected.History, Commit{SHA: c.ID, ShortSHA: c.ID[:7], Summary: c.Subject, Body: c.Body, AuthorName: c.AuthorName, AuthorEmail: c.AuthorEmail, Date: c.Date, Tags: append([]string{}, n.tags[c.ID]...)})
	}
	return nil
}
func (n *NativeOwner) historyFiles(ctx context.Context) error {
	// Both the typed command and the native workspace action reach this path.
	if n.summaryCancel != nil {
		n.summaryCancel()
	}
	s := n.state.Selected
	s.HistoryFiles = []KernelFile{}
	s.HistoryFileID = nil
	n.clearDiff()
	s.HistoryLinesAdded, s.HistoryLinesDeleted = 0, 0
	n.state.Workspace.HistorySelectionContiguous = true
	n.historyBase, n.historyTip = "", ""
	if len(s.HistorySelection) == 0 {
		return nil
	}
	if len(s.HistorySelection) > 1 {
		// Native selection order can follow Ctrl-click order. Compare the
		// oldest selected commit's first parent with the newest selected tree.
		ordered := []string{}
		first, last := -1, -1
		for i, commit := range s.History {
			if slices.Contains(s.HistorySelection, commit.SHA) {
				if first < 0 {
					first = i
				}
				last = i
				ordered = append(ordered, commit.SHA)
			}
		}
		if len(ordered) != len(s.HistorySelection) || last-first+1 != len(ordered) {
			n.state.Workspace.HistorySelectionContiguous = false
			return nil
		}
		s.HistorySelection = ordered
		parents, err := n.current.Run(ctx, nil, "rev-list", "--parents", "-n", "1", ordered[len(ordered)-1], "--")
		if err != nil {
			return err
		}
		if ids := strings.Fields(string(parents)); len(ids) > 1 {
			n.historyBase = ids[1]
		} else {
			// Ask this repository's Git for the empty tree's object-format ID.
			empty, err := n.current.Run(ctx, strings.NewReader(""), "hash-object", "-t", "tree", "--stdin")
			if err != nil {
				return err
			}
			n.historyBase = strings.TrimSpace(string(empty))
		}
	}
	n.historyTip = s.HistorySelection[0]
	changes, err := n.current.ChangesBetween(ctx, n.historyBase, n.historyTip)
	if err != nil {
		return err
	}
	for _, file := range changes {
		s.HistoryFiles = append(s.HistoryFiles, KernelFile{ID: file.Path, Path: file.Path, OldPath: textPointer(file.OldPath), Status: fileStatus(gitcli.File{Index: file.Status})})
	}
	_, s.HistoryLinesAdded, s.HistoryLinesDeleted, err = n.current.SummaryBetween(ctx, n.historyBase, n.historyTip)
	return err
}
