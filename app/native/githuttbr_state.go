package main

import (
	"context"
	"path/filepath"
	"strings"
	"time"

	"github.com/OUBIGFA/Gitowl/app/native/internal/backend"
	"github.com/OUBIGFA/Gitowl/app/native/internal/gitcli"
	"github.com/egoist/mygo/ui"
)

const (
	wbPageGraph       = "graph"
	wbPageEditor      = "editor"
	wbPageMission     = "mission"
	wbPageRadar       = "radar"
	wbPageCleanup     = "cleanup"
	wbPageCompare     = "compare"
	wbPageTimeMachine = "timemachine"
	wbPageAbsorb      = "absorb"
	wbPageSearch      = "search"
	wbPageInsights    = "insights"
	wbPageMaintenance = "maintenance"
)

// Left sidebar content. Projects and Files serve every user; the Git
// reference tree belongs to the expanded professional workbench.
const (
	wbSidebarGit      = 0
	wbSidebarFiles    = 1
	wbSidebarProjects = 2
)

// Default and minimum widths of the commit inspector beside the graph, and
// the narrowest graph it may leave. The divider stops at these limits.
const (
	wbInspectorDefault   float32 = 356
	wbInspectorMin       float32 = 280
	wbInspectorMax       float32 = 560
	wbGraphPaneMin       float32 = 340
	wbInspectorMinCanvas float32 = 620
)

type githuttbrWorkbenchState struct {
	initialized bool

	// proOpen expands the professional workbench: commit graph, tool pages,
	// reference tree and advanced toolbar actions. It starts folded so the
	// first screen is the plain save-and-sync flow; the choice is remembered.
	proOpen bool

	// Left sidebar (Projects / Git / Files segmented toggle + unified filter).
	sidebarMode      int
	sidebarFilter    string
	secLocalOpen     bool
	secRemotesOpen   bool
	secTagsOpen      bool
	secStashesOpen   bool
	secWorktreesOpen bool
	secSubmodOpen    bool
	collapsedPrefix  map[string]bool

	// Center page navigation.
	activePage string
	openPages  []string

	// Right contextual inspector panel.
	inspectorOpen bool
	// inspectorWidth is the width the user gave the commit inspector, 0 for
	// the default. It is kept as is when the window or rail changes; the split
	// fits it within its limits for display, so a drag never snaps back.
	inspectorWidth float32
	selectedKind   string // "wip" | "commit" | "stash"
	selectedSHA    string
	selectedStash  string

	// Graph data & filters.
	graphRepoPath string
	graphRevision int64
	graphStamp    string
	graphSeq      int
	graphCancel   context.CancelFunc
	graphLoading  bool
	graphErr      string
	graphSnap     *backend.KernelGraphSnapshot
	graphFocus    graphFocusMode
	graphQuery    string
	graphList     ui.ListState
	graphView     graphViewCache

	// pendingRepoPath is the repository tab the user just chose. It shows as
	// selected at once while the backend switches, so a click never looks
	// ignored; the arriving snapshot (or a failure) clears it.
	pendingRepoPath string
	firstRepoTab    int

	// Commit composer helpers.
	composerScope string
	composerAmend bool
	composerView  int // 0 = Path, 1 = Tree
	gitmojiOpen   bool
	focusMenuOpen bool
	toolsMenuOpen bool

	// Active staged/unstaged file diff preview.
	diffPath     string
	diffStaged   bool
	diffText     string
	diffLoading  bool
	statusNotice string

	// Mission Control.
	missionReport  *backend.MissionControlReport
	missionFilter  string // "" | "blocked" | "sync" | "dirty" | "clean"
	missionLoading bool
	missionErr     string

	// Conflict Radar.
	radarBase    string
	radarPreview *gitcli.MergePreviewResult
	radarPair    *gitcli.RadarPairResult
	radarBranch  string
	radarLoading bool
	radarErr     string

	// Branch Cleanup.
	cleanupScan    *gitcli.BranchCleanupScan
	cleanupChecked map[string]bool
	cleanupLoading bool
	cleanupErr     string

	// Compare Refs.
	compareBase    string
	compareHead    string
	compareResult  *gitcli.CompareResult
	compareFile    string
	compareDiff    string
	compareLoading bool
	compareErr     string

	// Time Machine (Reflog + WIP Snapshots + Locks).
	tmTab       int
	tmReflog    []gitcli.ReflogEntry
	tmSnapshots []gitcli.SnapshotInfo
	tmLocks     []gitcli.GitLockFile
	tmLoading   bool
	tmErr       string

	// Absorb.
	absorbPlan    *gitcli.AbsorbPlan
	absorbStatus  string
	absorbLoading bool
	absorbErr     string

	// Code Search.
	searchQuery   string
	searchMode    int // 0 = grep, 1 = pickaxe
	searchHits    []gitcli.CodeSearchHit
	searchLoading bool
	searchErr     string

	// Insights.
	insightsDays    int
	insightsReport  *gitcli.InsightsReport
	insightsLoading bool
	insightsErr     string

	// Maintenance.
	maintStats   *gitcli.MaintenanceStats
	maintOutput  string
	maintLoading bool
	maintErr     string

	// Quick modal inputs.
	quickBranchOpen  bool
	quickBranchName  string
	quickBranchStart string
	quickTagOpen     bool
	quickTagName     string
	quickTagTarget   string
	quickTagMsg      string
	quickStashOpen   bool
	quickStashMsg    string

	// Command palette (Ctrl+K) & Repo Switcher (Ctrl+J).
	paletteOpen       bool
	paletteQuery      string
	paletteIndex      int
	paletteList       ui.ListState
	repoSwitcherOpen  bool
	repoSwitcherQuery string
}

func (a *app) ensureWorkbenchInitialized() {
	if a.wb.initialized {
		return
	}
	a.wb.initialized = true
	a.wb.activePage = wbPageGraph
	if a.reviewingFile || (a.repo != nil && len(a.notes().docs) > 0) {
		a.wb.activePage = wbPageEditor
		a.wb.openPages = []string{wbPageEditor}
	}
	a.wb.secLocalOpen = true
	a.wb.secRemotesOpen = false
	a.wb.secTagsOpen = false
	a.wb.secStashesOpen = true
	a.wb.secWorktreesOpen = false
	a.wb.secSubmodOpen = false
	a.wb.inspectorOpen = true
	a.wb.proOpen = a.windowPreferences.ProWorkbench
	a.wb.inspectorWidth = a.windowPreferences.GraphInspectorWidth
	a.wb.sidebarMode = wbSidebarProjects
	a.wb.selectedKind = "wip"
	a.wb.graphFocus = graphFocusAll
	a.wb.insightsDays = 90
	a.wb.collapsedPrefix = make(map[string]bool)
	a.wb.cleanupChecked = make(map[string]bool)
}

func wbLabel(c *ui.Context, key string) string {
	return nativeDialogLabel(c.Locale(), key)
}

// isProWorkbenchPage reports the pages that live in the professional
// workbench. Project overview and the editor belong to the basic workbench.
func isProWorkbenchPage(page string) bool {
	return page != wbPageMission && page != wbPageEditor
}

// setProWorkbench folds or expands the professional workbench and remembers
// the choice. A failed preference write keeps the visible state for this run.
func (a *app) setProWorkbench(open bool) {
	a.ensureWorkbenchInitialized()
	if a.wb.proOpen == open {
		return
	}
	a.wb.proOpen = open
	if !open && a.wb.sidebarMode == wbSidebarGit {
		a.wb.sidebarMode = wbSidebarProjects
	}
	a.saveWorkspaceLayout()
}

func (a *app) openWorkbenchPage(page string) {
	a.ensureWorkbenchInitialized()
	a.wb.activePage = page
	// Opening any graph or tool page from a menu, the palette or the sidebar
	// expands the professional workbench that shows it.
	if isProWorkbenchPage(page) {
		a.setProWorkbench(true)
	}
	if page != wbPageGraph && page != wbPageMission {
		exists := false
		for _, p := range a.wb.openPages {
			if p == page {
				exists = true
				break
			}
		}
		if !exists {
			a.wb.openPages = append(a.wb.openPages, page)
		}
	}
	switch page {
	case wbPageMission:
		a.loadMissionControl()
	case wbPageRadar:
		a.loadConflictRadar()
	case wbPageCleanup:
		a.loadBranchCleanup()
	case wbPageTimeMachine:
		a.loadTimeMachine()
	case wbPageInsights:
		a.loadInsights()
	case wbPageMaintenance:
		a.loadMaintenance()
	case wbPageAbsorb:
		a.loadAbsorbPlan()
	}
}

func (a *app) closeWorkbenchPage(page string) {
	if page == wbPageGraph {
		return
	}
	out := a.wb.openPages[:0]
	for _, p := range a.wb.openPages {
		if p != page {
			out = append(out, p)
		}
	}
	a.wb.openPages = out
	if a.wb.activePage == page {
		if len(out) > 0 {
			a.wb.activePage = out[len(out)-1]
		} else {
			a.wb.activePage = wbPageGraph
		}
	}
}

func (a *app) currentRepoPath() string {
	if a.repo != nil && a.repo.Path != "" {
		return a.repo.Path
	}
	if a.coreSnapshot != nil && a.coreSnapshot.Selected != nil {
		return a.coreSnapshot.Selected.Repository.Path
	}
	return ""
}

// syncGitHuttBrGraph keeps the GraphSnapshot synchronized with the active
// repository, falling back cleanly to synthetic snapshot data when rendered
// inside offscreen UI tests without a live Git engine. With a live backend it
// reloads only when the repository or its Git state stamp changes: draft
// edits, inclusion toggles and other snapshot revisions do not touch Git, and
// nothing loads while the professional workbench is folded.
func (a *app) syncGitHuttBrGraph() {
	a.ensureWorkbenchInitialized()
	repoPath := a.currentRepoPath()
	if repoPath == "" {
		return
	}
	sameRepo := samePath(a.wb.graphRepoPath, repoPath)
	if a.core == nil {
		var rev int64
		if a.coreSnapshot != nil {
			rev = a.coreSnapshot.Revision
		}
		if a.wb.graphSnap != nil && sameRepo && a.wb.graphRevision == rev {
			return
		}
		a.wb.graphRepoPath = repoPath
		a.wb.graphRevision = rev
		a.wb.graphSnap = a.buildFallbackGraphSnapshot(repoPath)
		return
	}
	// The folded basic workbench shows no graph data. Skip the Git reads until
	// it expands; the stamp check below then loads the current repository.
	if !a.wb.proOpen || a.wb.pendingRepoPath != "" && !samePath(a.wb.pendingRepoPath, repoPath) {
		return
	}
	if a.coreSnapshot != nil && a.coreSnapshot.Selected != nil && a.coreSnapshot.Selected.Refreshing {
		if a.wb.graphSnap == nil || !samePath(a.wb.graphSnap.RepoPath, repoPath) {
			a.wb.graphSnap = a.buildFallbackGraphSnapshot(repoPath)
			a.wb.graphList = ui.ListState{}
		}
		return
	}
	stamp := ""
	if a.coreSnapshot != nil && a.coreSnapshot.Selected != nil {
		stamp = a.coreSnapshot.Selected.StateStamp
	}
	if sameRepo && a.wb.graphStamp == stamp {
		return
	}
	a.wb.graphRepoPath = repoPath
	a.wb.graphStamp = stamp
	if a.wb.graphSnap == nil || !samePath(a.wb.graphSnap.RepoPath, repoPath) {
		// Show the new repository's known branch and changes at once while the
		// real graph loads; never keep the previous repository's rows.
		a.wb.graphSnap = a.buildFallbackGraphSnapshot(repoPath)
		a.wb.graphList = ui.ListState{}
	}
	a.refreshGitHuttBrGraph()
}

func samePath(a, b string) bool {
	return a != "" && b != "" && strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

// refreshGitHuttBrGraph loads the graph for the current repository. A newer
// load cancels the previous one, so a repository switch never waits behind or
// competes with the old repository's Git processes, and a late result from a
// superseded load is dropped instead of replacing the current graph.
func (a *app) refreshGitHuttBrGraph() {
	if a.core == nil || a.closed {
		return
	}
	repoPath := a.currentRepoPath()
	if repoPath == "" {
		return
	}
	if a.wb.graphCancel != nil {
		a.wb.graphCancel()
	}
	a.wb.graphSeq++
	seq := a.wb.graphSeq
	ctx, cancel := context.WithCancel(a.ctx)
	a.wb.graphCancel = cancel
	a.wb.graphLoading = true
	a.wb.graphErr = ""
	core := a.core
	go func() {
		defer cancel()
		snap, err := core.GraphSnapshot(ctx, repoPath, 300, true, gitcli.GraphTopologyFull)
		a.update(func() {
			if a.closed || seq != a.wb.graphSeq {
				return
			}
			a.wb.graphLoading = false
			a.wb.graphCancel = nil
			if err != nil {
				if ctx.Err() == nil {
					a.wb.graphErr = err.Error()
				}
				return
			}
			a.wb.graphSnap = &snap
			if a.wb.radarBase == "" {
				a.wb.radarBase = snap.Graph.CurrentBranch
			}
			if a.wb.compareBase == "" {
				a.wb.compareBase = snap.Graph.CurrentBranch
			}
		})
	}()
}

// buildFallbackGraphSnapshot constructs a deterministic KernelGraphSnapshot from
// the app's existing snapshot/commits/status fields so offscreen UI tests and
// initial frames render a complete Commit DAG Graph before Git I/O completes.
func (a *app) buildFallbackGraphSnapshot(repoPath string) *backend.KernelGraphSnapshot {
	branch := "main"
	ahead, behind := 0, 0
	if a.status != nil {
		if a.status.Branch != nil && *a.status.Branch != "" {
			branch = *a.status.Branch
		}
		ahead, behind = a.status.Ahead, a.status.Behind
	} else if a.coreSnapshot != nil && a.coreSnapshot.Selected != nil && a.coreSnapshot.Selected.Branch != nil {
		branch = *a.coreSnapshot.Selected.Branch
		ahead, behind = a.coreSnapshot.Selected.Ahead, a.coreSnapshot.Selected.Behind
	}
	commits := make([]gitcli.GraphCommit, 0, len(a.commits))
	for i, cm := range a.commits {
		var parents []string
		if i+1 < len(a.commits) {
			parents = append(parents, a.commits[i+1].SHA)
		}
		var refs []string
		if i == 0 {
			refs = append(refs, "HEAD -> "+branch)
		}
		for _, tag := range cm.Tags {
			refs = append(refs, "tag: "+tag)
		}
		ts := time.Now().Add(-time.Duration(i+1) * time.Hour).Unix()
		if parsed, err := time.Parse(time.RFC3339, cm.Date); err == nil {
			ts = parsed.Unix()
		}
		short := cm.ShortSHA
		if short == "" && len(cm.SHA) >= 7 {
			short = cm.SHA[:7]
		}
		commits = append(commits, gitcli.GraphCommit{
			Hash:        cm.SHA,
			ShortHash:   short,
			Parents:     parents,
			Refs:        refs,
			Subject:     cm.Summary,
			Body:        cm.Body,
			Author:      cm.AuthorName,
			AuthorEmail: cm.AuthorEmail,
			Timestamp:   ts,
		})
	}
	headSHA := ""
	if len(commits) > 0 {
		headSHA = commits[0].Hash
	}
	var staged, unstaged []gitcli.SplitFileStatus
	if a.status != nil {
		for _, f := range a.status.Files {
			code := "M"
			switch strings.ToLower(f.Status) {
			case "new", "untracked", "added":
				code = "A"
			case "deleted":
				code = "D"
			case "renamed":
				code = "R"
			}
			if a.included[f.Path] {
				staged = append(staged, gitcli.SplitFileStatus{Path: f.Path, OldPath: f.OldPath, Status: code, Staged: true})
			} else {
				unstaged = append(unstaged, gitcli.SplitFileStatus{Path: f.Path, OldPath: f.OldPath, Status: code, Staged: false})
			}
		}
	}
	var branches []gitcli.GraphBranch
	branches = append(branches, gitcli.GraphBranch{
		Name:      branch,
		FullName:  branch,
		Hash:      headSHA,
		IsCurrent: true,
		Ahead:     ahead,
		Behind:    behind,
	})
	if a.coreSnapshot != nil && a.coreSnapshot.Workspace != nil {
		for _, grp := range a.coreSnapshot.Workspace.Branches {
			isRemote := strings.EqualFold(grp.Group, "remote")
			for _, b := range grp.Items {
				if b.Name == branch {
					continue
				}
				branches = append(branches, gitcli.GraphBranch{
					Name:     b.Name,
					FullName: b.Name,
					Hash:     b.Tip,
					IsRemote: isRemote,
				})
			}
		}
	}
	var tags []gitcli.GraphTag
	for _, cm := range a.commits {
		for _, tag := range cm.Tags {
			tags = append(tags, gitcli.GraphTag{Name: tag, Hash: cm.SHA})
		}
	}
	layout := gitcli.LayoutGraph(commits, nil, gitcli.GraphTopologyFull, headSHA)
	return &backend.KernelGraphSnapshot{
		RepoPath: repoPath,
		Graph: gitcli.GraphLogResult{
			Commits:       commits,
			Layout:        layout,
			Branches:      branches,
			Tags:          tags,
			HeadSHA:       headSHA,
			CurrentBranch: branch,
		},
		Working: gitcli.WorkingTreeSplit{
			Staged:   staged,
			Unstaged: unstaged,
		},
	}
}

func (a *app) runGitHuttBrMutation(notice string, fn func(context.Context, *backend.Kernel, string) error) {
	if a.core == nil || a.closed || a.opening || a.coreSnapshot != nil && a.coreSnapshot.Selected != nil && a.coreSnapshot.Selected.Refreshing {
		return
	}
	repoPath := a.currentRepoPath()
	if repoPath == "" {
		return
	}
	core, ctx := a.core, a.ctx
	go func() {
		err := fn(ctx, core, repoPath)
		a.update(func() {
			if a.closed {
				return
			}
			if err != nil {
				a.openErr = err
				return
			}
			a.openErr = nil
			if notice != "" {
				a.wb.statusNotice = notice
			}
			a.refreshGitHuttBrGraph()
		})
	}()
}

func (a *app) loadMissionControl() {
	if a.core == nil || a.closed {
		return
	}
	a.wb.missionLoading = true
	a.wb.missionErr = ""
	core, ctx := a.core, a.ctx
	go func() {
		report, err := core.ScanMissionControl(ctx)
		a.update(func() {
			if a.closed {
				return
			}
			a.wb.missionLoading = false
			if err != nil {
				a.wb.missionErr = err.Error()
				return
			}
			a.wb.missionReport = &report
		})
	}()
}

func (a *app) loadConflictRadar() {
	if a.core == nil || a.closed {
		return
	}
	repoPath := a.currentRepoPath()
	if repoPath == "" {
		return
	}
	base := a.wb.radarBase
	if base == "" && a.wb.graphSnap != nil {
		base = a.wb.graphSnap.Graph.CurrentBranch
	}
	var refs []string
	if a.wb.graphSnap != nil {
		for _, b := range a.wb.graphSnap.Graph.Branches {
			if !b.IsRemote && b.Name != base {
				refs = append(refs, b.Name)
			}
		}
	}
	a.wb.radarLoading = true
	a.wb.radarErr = ""
	core, ctx := a.core, a.ctx
	go func() {
		preview, err := core.ConflictRadarPreview(ctx, repoPath, base, refs)
		a.update(func() {
			if a.closed {
				return
			}
			a.wb.radarLoading = false
			if err != nil {
				a.wb.radarErr = err.Error()
				return
			}
			a.wb.radarPreview = &preview
		})
	}()
}

func (a *app) loadConflictRadarPair(branch string) {
	if a.core == nil || a.closed {
		return
	}
	repoPath := a.currentRepoPath()
	base := a.wb.radarBase
	if base == "" && a.wb.graphSnap != nil {
		base = a.wb.graphSnap.Graph.CurrentBranch
	}
	a.wb.radarBranch = branch
	a.wb.radarLoading = true
	core, ctx := a.core, a.ctx
	go func() {
		pair, err := core.ConflictRadarPair(ctx, repoPath, branch, base)
		a.update(func() {
			if a.closed {
				return
			}
			a.wb.radarLoading = false
			if err != nil {
				a.wb.radarErr = err.Error()
				return
			}
			a.wb.radarPair = &pair
		})
	}()
}

func (a *app) loadBranchCleanup() {
	if a.core == nil || a.closed {
		return
	}
	repoPath := a.currentRepoPath()
	if repoPath == "" {
		return
	}
	a.wb.cleanupLoading = true
	a.wb.cleanupErr = ""
	core, ctx := a.core, a.ctx
	go func() {
		scan, err := core.ScanBranchCleanup(ctx, repoPath, "")
		a.update(func() {
			if a.closed {
				return
			}
			a.wb.cleanupLoading = false
			if err != nil {
				a.wb.cleanupErr = err.Error()
				return
			}
			a.wb.cleanupScan = &scan
			a.wb.cleanupChecked = make(map[string]bool)
			for _, item := range scan.Candidates {
				if item.Safe {
					a.wb.cleanupChecked[item.Name] = true
				}
			}
		})
	}()
}

func (a *app) loadCompareRefs() {
	if a.core == nil || a.closed {
		return
	}
	repoPath := a.currentRepoPath()
	base := strings.TrimSpace(a.wb.compareBase)
	head := strings.TrimSpace(a.wb.compareHead)
	if repoPath == "" || base == "" || head == "" {
		return
	}
	a.wb.compareLoading = true
	a.wb.compareErr = ""
	core, ctx := a.core, a.ctx
	go func() {
		res, err := core.CompareRefs(ctx, repoPath, base, head)
		a.update(func() {
			if a.closed {
				return
			}
			a.wb.compareLoading = false
			if err != nil {
				a.wb.compareErr = err.Error()
				return
			}
			a.wb.compareResult = &res
			a.wb.compareFile = ""
			a.wb.compareDiff = ""
		})
	}()
}

func (a *app) loadCompareFileDiff(path string) {
	if a.core == nil || a.closed {
		return
	}
	repoPath := a.currentRepoPath()
	a.wb.compareFile = path
	core, ctx := a.core, a.ctx
	base, head := a.wb.compareBase, a.wb.compareHead
	go func() {
		diffText, err := core.CompareFileDiff(ctx, repoPath, base, head, path)
		a.update(func() {
			if a.closed {
				return
			}
			if err != nil {
				a.wb.compareErr = err.Error()
				return
			}
			a.wb.compareDiff = diffText
		})
	}()
}

func (a *app) loadTimeMachine() {
	if a.core == nil || a.closed {
		return
	}
	repoPath := a.currentRepoPath()
	if repoPath == "" {
		return
	}
	a.wb.tmLoading = true
	a.wb.tmErr = ""
	core, ctx := a.core, a.ctx
	go func() {
		reflog, err1 := core.ReadReflog(ctx, repoPath, "HEAD", 80)
		snaps, _ := core.ListSnapshots(ctx, repoPath)
		locks, _ := core.FindLockFiles(ctx, repoPath)
		a.update(func() {
			if a.closed {
				return
			}
			a.wb.tmLoading = false
			if err1 != nil {
				a.wb.tmErr = err1.Error()
			}
			a.wb.tmReflog = reflog
			a.wb.tmSnapshots = snaps
			a.wb.tmLocks = locks
		})
	}()
}

func (a *app) loadAbsorbPlan() {
	if a.core == nil || a.closed {
		return
	}
	repoPath := a.currentRepoPath()
	if repoPath == "" {
		return
	}
	a.wb.absorbLoading = true
	a.wb.absorbErr = ""
	core, ctx := a.core, a.ctx
	go func() {
		plan, err := core.PlanAbsorb(ctx, repoPath)
		a.update(func() {
			if a.closed {
				return
			}
			a.wb.absorbLoading = false
			if err != nil {
				a.wb.absorbErr = err.Error()
				return
			}
			a.wb.absorbPlan = &plan
		})
	}()
}

func (a *app) runCodeSearch() {
	if a.core == nil || a.closed {
		return
	}
	repoPath := a.currentRepoPath()
	query := strings.TrimSpace(a.wb.searchQuery)
	if repoPath == "" || query == "" {
		a.wb.searchHits = nil
		return
	}
	mode := "grep"
	if a.wb.searchMode == 1 {
		mode = "pickaxe"
	}
	a.wb.searchLoading = true
	a.wb.searchErr = ""
	core, ctx := a.core, a.ctx
	go func() {
		hits, err := core.SearchCode(ctx, repoPath, query, mode, 150)
		a.update(func() {
			if a.closed {
				return
			}
			a.wb.searchLoading = false
			if err != nil {
				a.wb.searchErr = err.Error()
				return
			}
			a.wb.searchHits = hits
		})
	}()
}

func (a *app) loadInsights() {
	if a.core == nil || a.closed {
		return
	}
	repoPath := a.currentRepoPath()
	if repoPath == "" {
		return
	}
	days := a.wb.insightsDays
	if days <= 0 {
		days = 90
	}
	a.wb.insightsLoading = true
	a.wb.insightsErr = ""
	core, ctx := a.core, a.ctx
	go func() {
		report, err := core.ReadInsights(ctx, repoPath, days)
		a.update(func() {
			if a.closed {
				return
			}
			a.wb.insightsLoading = false
			if err != nil {
				a.wb.insightsErr = err.Error()
				return
			}
			a.wb.insightsReport = &report
		})
	}()
}

func (a *app) loadMaintenance() {
	if a.core == nil || a.closed {
		return
	}
	repoPath := a.currentRepoPath()
	if repoPath == "" {
		return
	}
	a.wb.maintLoading = true
	a.wb.maintErr = ""
	core, ctx := a.core, a.ctx
	go func() {
		stats, err := core.MaintenanceStats(ctx, repoPath)
		a.update(func() {
			if a.closed {
				return
			}
			a.wb.maintLoading = false
			if err != nil {
				a.wb.maintErr = err.Error()
				return
			}
			a.wb.maintStats = &stats
		})
	}()
}

func (a *app) loadWorkingFileDiff(path string, staged bool) {
	a.wb.diffPath = path
	a.wb.diffStaged = staged
	a.openWorkbenchPage(wbPageEditor)
	if a.core != nil && a.coreSnapshot != nil && a.coreSnapshot.Selected != nil {
		for i, f := range a.coreSnapshot.Selected.Files {
			if f.Path == path {
				a.selectCoreFile(i)
				break
			}
		}
	}
	if a.core == nil || a.closed {
		return
	}
	repoPath := a.currentRepoPath()
	if repoPath == "" {
		return
	}
	a.wb.diffLoading = true
	core, ctx := a.core, a.ctx
	go func() {
		text, err := core.DiffStagedOrUnstaged(ctx, repoPath, path, staged)
		a.update(func() {
			if a.closed {
				return
			}
			a.wb.diffLoading = false
			if err == nil {
				a.wb.diffText = text
			}
		})
	}()
}
