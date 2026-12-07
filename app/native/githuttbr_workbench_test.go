package main

import (
	"fmt"
	"testing"
	"time"

	"github.com/OUBIGFA/Gitowl/app/native/internal/backend"
	"github.com/OUBIGFA/Gitowl/app/native/internal/gitcli"
	"github.com/OUBIGFA/Gitowl/app/native/locales"
	"github.com/egoist/mygo/ui"
)

func populateRichWorkbenchState(a *app, now time.Time) {
	a.ensureWorkbenchInitialized()
	commits := []gitcli.GraphCommit{
		{
			Hash: "9f2c1ab4d05e6f708192a3b4c5d6e7f809112233", ShortHash: "9f2c1ab",
			Parents: []string{"4aabcd8e1f20314253647586978a9bacbdcedf01", "88bbccddeeff00112233445566778899aabbccdd"},
			Refs:    []string{"HEAD -> main", "origin/main", "tag: v1.4.0"},
			Subject: ":sparkles: Merge feature/graph-ui into main",
			Body:    "Adopt multi-lane commit DAG, real staged/unstaged split, and restrained deep-purple visual system",
			Author:  "林清", Timestamp: now.Add(-2 * time.Hour).Unix(),
		},
		{
			Hash: "88bbccddeeff00112233445566778899aabbccdd", ShortHash: "88bbccd",
			Parents: []string{"14b9eae77aa0b1c2d3e4f5061728394a5b6c7d8e"},
			Refs:    []string{"feature/graph-ui"},
			Subject: "feat(graph): add multi-lane Bezier rails and focus modes",
			Author:  "Morgan Reyes", Timestamp: now.Add(-4 * time.Hour).Unix(),
		},
		{
			Hash: "4aabcd8e1f20314253647586978a9bacbdcedf01", ShortHash: "4aabcd8",
			Parents: []string{"14b9eae77aa0b1c2d3e4f5061728394a5b6c7d8e"},
			Refs:    []string{"fix/auth-timeout"},
			Subject: ":bug: fix(auth): preserve pending credential prompt",
			Author:  "Morgan Reyes", Timestamp: now.Add(-5 * time.Hour).Unix(),
		},
		{
			Hash: "14b9eae77aa0b1c2d3e4f5061728394a5b6c7d8e", ShortHash: "14b9eae",
			Parents: []string{"77c0ffee00112233445566778899aabbccddeeff"},
			Refs:    []string{"release/1.4"},
			Subject: "refactor(backend): decouple graph snapshot from UI lock",
			Author:  "Gitowl Acceptance", Timestamp: now.Add(-26 * time.Hour).Unix(),
		},
		{
			Hash: "77c0ffee00112233445566778899aabbccddeeff", ShortHash: "77c0ffe",
			Parents: []string{"0d15ea5e00112233445566778899aabbccddeeff"},
			Subject: "perf(gitcli): stream porcelain status and cache objects",
			Author:  "林清", Timestamp: now.Add(-52 * time.Hour).Unix(),
		},
		{
			Hash: "0d15ea5e00112233445566778899aabbccddeeff", ShortHash: "0d15ea5",
			Refs:    []string{"tag: v1.0.0"},
			Subject: "chore(init): bootstrap Gitowl native workspace",
			Author:  "Morgan Reyes", Timestamp: now.Add(-9 * 24 * time.Hour).Unix(),
		},
	}
	stashes := []gitcli.GraphStash{
		{Ref: "stash@{0}", Hash: "55aa55aa55aa55aa55aa55aa55aa55aa55aa55aa", ParentHash: "9f2c1ab4d05e6f708192a3b4c5d6e7f809112233", Message: "WIP: explore conflict radar filtering", Timestamp: now.Add(-45 * time.Minute).Unix()},
	}
	layout := gitcli.LayoutGraph(commits, nil, gitcli.GraphTopologyFull, commits[0].Hash)
	a.wb.graphRepoPath = a.repo.Path
	if a.coreSnapshot != nil {
		a.wb.graphRevision = a.coreSnapshot.Revision
	}
	a.wb.graphSnap = &backend.KernelGraphSnapshot{
		RepoPath: a.repo.Path,
		Graph: gitcli.GraphLogResult{
			Commits: commits,
			Layout:  layout,
			Branches: []gitcli.GraphBranch{
				{Name: "main", FullName: "refs/heads/main", Hash: commits[0].Hash, IsCurrent: true, Ahead: 2, Behind: 1},
				{Name: "feature/graph-ui", FullName: "refs/heads/feature/graph-ui", Hash: commits[1].Hash, Ahead: 1},
				{Name: "feature/radar", FullName: "refs/heads/feature/radar", Hash: commits[1].Hash},
				{Name: "fix/auth-timeout", FullName: "refs/heads/fix/auth-timeout", Hash: commits[2].Hash},
				{Name: "release/1.4", FullName: "refs/heads/release/1.4", Hash: commits[3].Hash},
				{Name: "origin/main", FullName: "refs/remotes/origin/main", Remote: "origin", Hash: commits[0].Hash, IsRemote: true},
			},
			Remotes: []string{"origin"},
			Tags: []gitcli.GraphTag{
				{Name: "v1.4.0", Hash: commits[0].Hash, Annotated: true},
				{Name: "v1.0.0", Hash: commits[5].Hash},
			},
			Stashes:       stashes,
			HeadSHA:       commits[0].Hash,
			CurrentBranch: "main",
		},
		Working: gitcli.WorkingTreeSplit{
			Staged: []gitcli.SplitFileStatus{
				{Path: "docs/routes/lake-district.md", Status: "M", Staged: true},
				{Path: "budget.csv", Status: "A", Staged: true},
			},
			Unstaged: []gitcli.SplitFileStatus{
				{Path: "archive/old-route.md", Status: "D"},
				{Path: "photos/day-one/lakeside-viewpoint.jpg", Status: "M"},
			},
		},
		Undo: backend.UndoState{CanUndo: true, UndoLabel: "Stage budget.csv"},
	}
	a.wb.missionReport = &backend.MissionControlReport{
		BlockedCount: 1, SyncCount: 1, DirtyCount: 1, CleanCount: 1,
		Entries: []backend.MissionControlEntry{
			{RepositoryID: 1, Name: "merge-conflict", Path: "E:/repos/merge-conflict", Urgency: "blocked", Pulse: gitcli.RepoPulse{Branch: "main", MergeState: "merge", Conflicted: 3, Staged: 1, LatestTag: "v0.4.0", LastCommitAt: now.Add(-12 * time.Minute).Unix()}},
			{RepositoryID: 2, Name: "travel-notes", Path: a.repo.Path, Urgency: "sync", Pulse: gitcli.RepoPulse{Branch: "main", Ahead: 2, Behind: 1, Staged: 2, Unstaged: 2, LatestTag: "v1.4.0", LastCommitAt: now.Add(-2 * time.Hour).Unix()}},
			{RepositoryID: 3, Name: "site", Path: "E:/repos/site", Urgency: "dirty", Pulse: gitcli.RepoPulse{Branch: "feat/theme", Unstaged: 4, LatestTag: "v2.1.0", LastCommitAt: now.Add(-6 * time.Hour).Unix()}},
			{RepositoryID: 4, Name: "docs-archive", Path: "E:/repos/docs-archive", Urgency: "clean", Pulse: gitcli.RepoPulse{Branch: "main", LatestTag: "v1.0.2", LastCommitAt: now.Add(-48 * time.Hour).Unix()}},
		},
	}
	a.wb.radarBase = "main"
	a.wb.radarPreview = &gitcli.MergePreviewResult{
		Base: "main", BaseSHA: commits[0].Hash,
		Entries: []gitcli.MergePreviewEntry{
			{Ref: "fix/auth-timeout", Risk: gitcli.MergeRiskHigh, ConflictCount: 2, ConflictedFiles: []string{"auth/session.go", "auth/token.go"}, ChangedFiles: 4},
			{Ref: "feature/radar", Risk: gitcli.MergeRiskMedium, ChangedFiles: 3},
			{Ref: "feature/graph-ui", Risk: gitcli.MergeRiskSafe, ChangedFiles: 6},
		},
	}
	a.wb.radarBranch = "fix/auth-timeout"
	a.wb.radarPair = &gitcli.RadarPairResult{
		Source: "fix/auth-timeout", Target: "main", HasConflicts: true,
		Files: []gitcli.RadarFile{
			{Path: "auth/session.go", Risk: gitcli.MergeRiskHigh, BothTouched: true, SourceAdded: 18, SourceDel: 6},
			{Path: "auth/token.go", Risk: gitcli.MergeRiskHigh, BothTouched: true, SourceAdded: 9, SourceDel: 4},
			{Path: "auth/retry.go", Risk: gitcli.MergeRiskSafe, SourceAdded: 24, SourceDel: 0},
		},
	}
}

func TestGitHuttBrWorkbenchVisualAndLayoutMatrix(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	for _, size := range [][2]int{{900, 620}, {1180, 760}, {1920, 1080}} {
		for _, locale := range []string{"zh-Hans", "en"} {
			for _, dark := range []bool{false, true} {
				t.Run(fmt.Sprintf("%dx%d/%s/dark=%v", size[0], size[1], locale, dark), func(t *testing.T) {
					a := designEvidenceApp(t, now, "changes")
					populateRichWorkbenchState(a, now)
					tt := designEvidenceTester(a, size[0], size[1], locale, dark)
					tx := locales.In(locale)

					// 1. Primary Graph + Sidebar + WIP Inspector must fit without clipping.
					visibleControl(t, tt, tx.SaveVersion(), size[0], size[1])
					visibleControl(t, tt, tx.SaveOptions(), size[0], size[1])
					visibleControl(t, tt, tx.Settings(), size[0], size[1])
					saveDesignEvidence(t, tt, fmt.Sprintf("githuttbr-graph-%s-%dx%d-dark-%v.png", locale, size[0], size[1], dark))

					// 2. Capture additional key views on standard 1180x760 zh-Hans.
					if size[0] == 1180 && locale == "zh-Hans" {
						a.wb.selectedKind = "commit"
						a.wb.selectedSHA = a.wb.graphSnap.Graph.Commits[0].Hash
						tt.Frame()
						saveDesignEvidence(t, tt, fmt.Sprintf("githuttbr-commit-detail-dark-%v.png", dark))

						a.openWorkbenchPage(wbPageMission)
						tt.Frame()
						saveDesignEvidence(t, tt, fmt.Sprintf("githuttbr-mission-control-dark-%v.png", dark))

						a.openWorkbenchPage(wbPageRadar)
						tt.Frame()
						saveDesignEvidence(t, tt, fmt.Sprintf("githuttbr-conflict-radar-dark-%v.png", dark))

						a.wb.activePage = wbPageGraph
						a.wb.paletteOpen = true
						tt.Frame()
						saveDesignEvidence(t, tt, fmt.Sprintf("githuttbr-command-palette-dark-%v.png", dark))
					}
				})
			}
		}
	}
}

func TestGitHuttBrWorkbenchInteractionsAndShortcuts(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	a := designEvidenceApp(t, now, "changes")
	populateRichWorkbenchState(a, now)
	tt := designEvidenceTester(a, 1180, 760, "en", false)

	// Ctrl+K opens Command Palette.
	tt.Key(ui.Ctrl, ui.KeyK)
	tt.Frame()
	if !a.wb.paletteOpen {
		t.Fatal("Ctrl+K did not open Command Palette")
	}
	a.wb.paletteOpen = false
	tt.Frame()

	// Ctrl+J opens Quick Repository Switcher.
	tt.Key(ui.Ctrl, ui.KeyJ)
	tt.Frame()
	if !a.wb.repoSwitcherOpen {
		t.Fatal("Ctrl+J did not open Quick Repository Switcher")
	}
	a.wb.repoSwitcherOpen = false
	tt.Frame()

	// Switching sidebar to Files exposes file tree, and opening a file switches to Editor tab.
	if err := tt.Click("Files"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.wb.sidebarMode != 1 {
		t.Fatalf("sidebarMode = %d, want 1 (Files)", a.wb.sidebarMode)
	}
	a.openNote("budget.csv")
	tt.Frame()
	if a.wb.activePage != wbPageEditor {
		t.Fatalf("activePage = %q, want %q", a.wb.activePage, wbPageEditor)
	}

	// Opening Mission Control via top bar switches page cleanly.
	a.openWorkbenchPage(wbPageMission)
	tt.Frame()
	visibleControl(t, tt, "merge-conflict", 1180, 760)
}
