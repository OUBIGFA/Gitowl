package main

import (
	"context"

	"github.com/OUBIGFA/Gitowl/app/native/internal/backend"
	"github.com/OUBIGFA/Gitowl/app/native/locales"
	"github.com/egoist/mygo/ui"
)

func (a *app) githuttbrRepoTabBar(c *ui.Context, tx locales.Messages, colors workspaceColors, canvasWidth float32) {
	t := c.Theme()
	bar := c.TitleBar()
	availBar := (canvasWidth - bar.Right - bar.Left - 32) / max(1, c.Preferences().TextScale)
	maxTabs := max(1, min(6, int((availBar-432)/128)))
	ui.Row(c.Key("wb-repo-tabbar")).Height(max(52, bar.Height)).FillWidth().Shrink(0).Padding(0, bar.Right+12, 0, bar.Left+12).Gap(4).AlignItems(ui.Center).Background(colors.rail).DragWindow().Children(func() {
		mcActive := a.wb.activePage == wbPageMission
		if a.logo != nil {
			ui.Image(c, a.logo).Size(20, 20).Fit(ui.Contain).Label(tx.AppName()).Shrink(0).Margin(0, 8, 0, 0)
		}
		mission := iconButton(c.Key("wb-top-mission"), wbLabel(c, "workbench.tabMissionControl"), "server").OnClick(func() { a.openWorkbenchPage(wbPageMission) })
		if mcActive {
			mission.Background(colors.selected).Value(tx.CurrentPage())
		}

		var repos []backend.KernelRepository
		if a.coreSnapshot != nil {
			repos = a.coreSnapshot.Repositories
		}

		ui.Row(c.Key("repo-track")).Grow(1).MinWidth(0).Justify(ui.Center).AlignItems(ui.Center).Gap(4).Padding(0, 8).Children(func() {
			shown := min(len(repos), maxTabs)
			selectedPath := a.wb.pendingRepoPath
			if selectedPath == "" && a.repo != nil {
				selectedPath = a.repo.Path
			}
			first := min(a.wb.firstRepoTab, len(repos)-shown)
			for index, repo := range repos {
				if samePath(repo.Path, selectedPath) {
					first = max(index-shown+1, min(index, first))
					break
				}
			}
			a.wb.firstRepoTab = first
			for _, repo := range repos[first : first+shown] {
				active := !mcActive && samePath(repo.Path, selectedPath)
				tab := ui.ButtonBase(c.Key("repotab:"+repo.Path)).Height(36).MaxWidth(168).MinWidth(0).Shrink(1).
					Padding(0, 10).Gap(6).AlignItems(ui.Center).Radius(radiusControl).Label(repo.Name).Tooltip(repo.Path)
				quietSurface(c, tab)
				if active {
					tab.Background(colors.selected).TextColor(t.Text).FontWeight(600).Value(tx.CurrentPage())
				} else {
					tab.TextColor(t.TextMuted)
				}
				tab.Children(func() {
					ui.Text(c, repo.Name).SingleLine().MinWidth(0).Shrink(1).FontSize(t.Rem(textSecondary / textBody))
					if repo.Local != nil && repo.Local.ChangedFiles > 0 {
						countText(c, repo.Local.ChangedFiles, t.Accent)
					}
				}).OnClick(func() {
					a.selectCoreRepository(repo.KernelRepositoryReference)
				})
			}
		})
		if len(repos) > 0 {
			iconButton(c.Key("wb-add-repo-tab"), tx.OpenRepository(), "plus").Disabled(!a.ready || a.savingVersion).OnClick(a.showOpen)
		}
		if len(repos) > 1 {
			iconButton(c.Key("wb-repo-switch-btn"), wbLabel(c, "workbench.repoSwitcher"), "folder-open").OnClick(func() { a.wb.repoSwitcherOpen = true; a.wb.repoSwitcherQuery = "" })
		}
		iconButton(c.Key("wb-top-palette"), wbLabel(c, "workbench.commandPalette"), "search").
			Size(compactHeight, compactHeight).Padding(8).OnClick(func() {
			a.wb.paletteOpen = true
			a.wb.paletteQuery = ""
			a.wb.paletteIndex = 0
		})
		iconButton(c.Key("settings"), tx.Settings(), "settings").OnClick(func() { a.showSettings(settingsInterface) })
		if a.repo != nil {
			a.coreRemoteControls(c, tx)
		}
	})
}

func (a *app) githuttbrActionToolbar(c *ui.Context, tx locales.Messages, colors workspaceColors, canvasWidth float32) {
	snap := a.wb.graphSnap
	pro := a.wb.proOpen
	compact := canvasWidth/max(1, c.Preferences().TextScale) < 1100
	veryNarrow := canvasWidth/max(1, c.Preferences().TextScale) < 960

	ui.Row(c.Key("wb-action-toolbar")).FillWidth().Height(40).Shrink(0).Padding(0, 12).Gap(4).
		AlignItems(ui.Center).Background(colors.rail).BorderWidth(1, 0, 0, 0).BorderColor(colors.hairline).Children(func() {
		// Active branch & worktree controls.
		if a.core != nil {
			a.workspaceTitleControls(c, pro, veryNarrow)
		} else if snap != nil && snap.Graph.CurrentBranch != "" {
			renderRefPill(c, snap.Graph.CurrentBranch, "head", false)
		}

		// Undo / Redo (professional operations record them).
		if pro {
			canUndo := snap != nil && snap.Undo.CanUndo
			canRedo := snap != nil && snap.Undo.CanRedo
			undoTip := wbLabel(c, "workbench.toolbarUndo")
			if canUndo && snap.Undo.UndoLabel != "" {
				undoTip += ": " + snap.Undo.UndoLabel
			}
			redoTip := wbLabel(c, "workbench.toolbarRedo")
			if canRedo && snap.Undo.RedoLabel != "" {
				redoTip += ": " + snap.Undo.RedoLabel
			}
			iconButton(c.Key("wb-undo"), undoTip, "arrow-left").Size(compactHeight, compactHeight).Padding(8).
				Disabled(!canUndo).OnClick(func() {
				a.runGitHuttBrMutation(wbLabel(c, "workbench.toolbarUndo"), func(ctx context.Context, k *backend.Kernel, rp string) error {
					_, err := k.RunUndo(ctx, rp)
					return err
				})
			})
			iconButton(c.Key("wb-redo"), redoTip, "arrow-up-right").Size(compactHeight, compactHeight).Padding(8).
				Disabled(!canRedo).OnClick(func() {
				a.runGitHuttBrMutation(wbLabel(c, "workbench.toolbarRedo"), func(ctx context.Context, k *backend.Kernel, rp string) error {
					_, err := k.RunRedo(ctx, rp)
					return err
				})
			})
		}

		// Quick Branch / Stash / Pop buttons.
		if pro && !compact {
			quietButton(c.Key("wb-tb-branch"), wbLabel(c, "workbench.toolbarBranch"), "git-branch").
				Height(compactHeight).Padding(0, 8).OnClick(func() {
				if snap != nil {
					a.wb.quickBranchStart = snap.Graph.CurrentBranch
				}
				a.wb.quickBranchName = ""
				a.wb.quickBranchOpen = true
			})
			quietButton(c.Key("wb-tb-stash"), wbLabel(c, "workbench.toolbarStash"), "history").
				Height(compactHeight).Padding(0, 8).OnClick(func() {
				a.wb.quickStashMsg = ""
				a.wb.quickStashOpen = true
			})
			hasStash := snap != nil && len(snap.Graph.Stashes) > 0
			quietButton(c.Key("wb-tb-pop"), wbLabel(c, "workbench.toolbarPop"), "download").
				Height(compactHeight).Padding(0, 8).Disabled(!hasStash).OnClick(func() {
				a.runGitHuttBrMutation(wbLabel(c, "workbench.popStash"), func(ctx context.Context, k *backend.Kernel, rp string) error {
					return k.StashAction(ctx, rp, "pop", "stash@{0}", "")
				})
			})
		}

		// Tools Popover Menu (every GitHuttBr workbench module).
		if pro {
			var toolsAnchor ui.Element
			if veryNarrow {
				toolsAnchor = iconButton(c.Key("wb-tb-tools"), wbLabel(c, "workbench.toolbarTools"), "sliders-horizontal").
					Size(compactHeight, compactHeight).Padding(8).OnClick(func() { a.wb.toolsMenuOpen = !a.wb.toolsMenuOpen })
			} else {
				toolsAnchor = quietButton(c.Key("wb-tb-tools"), wbLabel(c, "workbench.toolbarTools"), "sliders-horizontal").
					Height(compactHeight).Padding(0, 8).OnClick(func() { a.wb.toolsMenuOpen = !a.wb.toolsMenuOpen })
			}
			ui.Popover(c.Key("wb-tools-popover"), toolsAnchor, &a.wb.toolsMenuOpen, func() {
				ui.Column(c).Width(240).Padding(8).Gap(4).Children(func() {
					toolItems := []struct {
						page  string
						icon  string
						label string
					}{
						{wbPageMission, "server", wbLabel(c, "workbench.tabMissionControl")},
						{wbPageRadar, "shield-check", wbLabel(c, "workbench.tabConflictRadar")},
						{wbPageCleanup, "git-branch", wbLabel(c, "workbench.tabBranchCleanup")},
						{wbPageCompare, "file-code", wbLabel(c, "workbench.tabCompare")},
						{wbPageTimeMachine, "history", wbLabel(c, "workbench.tabTimeMachine")},
						{wbPageAbsorb, "arrow-down", wbLabel(c, "workbench.tabAbsorb")},
						{wbPageSearch, "search", wbLabel(c, "workbench.tabCodeSearch")},
						{wbPageInsights, "circle-check", wbLabel(c, "workbench.tabInsights")},
						{wbPageMaintenance, "settings", wbLabel(c, "workbench.tabMaintenance")},
						{wbPageEditor, "file-text", wbLabel(c, "workbench.tabEditor")},
					}
					for _, item := range toolItems {
						it := item
						btn := quietButton(c.Key("tool:"+it.page), it.label, it.icon).
							FillWidth().Height(compactHeight).Padding(0, 8).Justify(ui.Start)
						btn.OnClick(func() {
							a.wb.toolsMenuOpen = false
							a.openWorkbenchPage(it.page)
						})
					}
				})
			})
		}

		a.githuttbrStatusBar(c, tx)

		// One toggle folds or expands the commit graph and tool pages.
		proLabel := wbLabel(c, "workbench.proView")
		proTip := wbLabel(c, "workbench.proViewShow")
		if pro {
			proTip = wbLabel(c, "workbench.proViewHide")
		}
		var proBtn ui.Element
		if veryNarrow {
			proBtn = iconButton(c.Key("wb-tb-pro"), proLabel, "git-branch").Size(compactHeight, compactHeight).Padding(8)
		} else {
			proBtn = quietButton(c.Key("wb-tb-pro"), proLabel, "git-branch").Height(compactHeight).Padding(0, 8)
		}
		proBtn.Tooltip(proTip).Expanded(pro).OnClick(func() { a.setProWorkbench(!pro) })
		if pro {
			proBtn.Background(colors.selected)
		}
		if !pro {
			return
		}

		// Toggle Right Inspector (when viewing Commit Graph).
		inspIcon := "panel-left-open"
		if a.wb.inspectorOpen {
			inspIcon = "panel-left-close"
		}
		inspBtn := iconButton(c.Key("wb-tb-inspector"), wbLabel(c, "workbench.toolbarInspector"), inspIcon).
			Size(compactHeight, compactHeight).Padding(8)
		if a.wb.inspectorOpen {
			inspBtn.Background(colors.selected)
		}
		inspBtn.OnClick(func() { a.wb.inspectorOpen = !a.wb.inspectorOpen })
	})
}

func (a *app) githuttbrStatusBar(c *ui.Context, tx locales.Messages) {
	t := c.Theme()
	ui.Row(c.Key("wb-status-bar")).Grow(1).MinWidth(0).Padding(0, 8).Gap(12).AlignItems(ui.Center).Children(func() {
		if a.wb.statusNotice == "" {
			ui.Text(c, a.repo.Path).SingleLine().MinWidth(0).Shrink(1).TruncateMiddle().FontSize(t.Rem(textSecondary / textBody)).TextColor(t.TextMuted).Tooltip(a.repo.Path)
		}
		if a.wb.graphSnap != nil && a.wb.graphSnap.Operation != "" {
			ui.Box(c).Padding(4, 8).Radius(radiusPill).Background(t.Warning.Alpha(0.14)).Children(func() {
				ui.Text(c, operationLabel(tx, a.wb.graphSnap.Operation)).
					FontSize(t.Rem(12.0 / textBody)).FontWeight(600).TextColor(t.Warning).NoWrap()
			})
		}
		if a.wb.statusNotice != "" {
			ui.Text(c, a.wb.statusNotice).SingleLine().FontSize(t.Rem(12.0 / textBody)).TextColor(t.Accent).Shrink(1).MinWidth(0)
		}
		ui.Spacer(c)
		quietButton(c.Key("wb-status-ai"), wbLabel(c, "workbench.statusAI"), "bot").
			Height(24).Padding(0, 8).OnClick(func() { a.showSettings(settingsProviders) })
	})
}

func (a *app) historyTrack(c *ui.Context, tx locales.Messages, colors workspaceColors) {
	if a.tab != historyTab || a.wb.activePage == wbPageMission || a.wb.proOpen && (a.wb.activePage != wbPageEditor || a.wb.diffPath != "") {
		return
	}
	w := a.nativeWorkspace()
	if w == nil || w.Repository == nil || w.Compare.Mode != "history" || a.wb.pendingRepoPath != "" || !samePath(w.Repository.Path, a.repo.Path) || a.coreSnapshot.Selected == nil || !samePath(a.coreSnapshot.Selected.Repository.Path, a.repo.Path) {
		return
	}
	selected := a.coreSnapshot.Selected
	t := c.Theme()
	trackHeight := max(float32(52), t.Rem(3.5))
	ui.ScrollHorizontal(c.Key("history-track:" + a.repo.Path)).FillWidth().Height(trackHeight + 20).Shrink(0).Background(t.Surface).Label(tx.History()).Children(func() {
		ui.Row(c).Padding(8, 12).Gap(4).Children(func() {
			if len(a.commits) == 0 {
				label := tx.NoHistory()
				if a.loadingHistory {
					label = tx.LoadingHistory()
				}
				ui.Text(c, label).TextColor(t.TextMuted).Padding(12)
				return
			}
			for index, commit := range a.commits[:min(32, len(a.commits))] {
				sha := commit.SHA
				active := len(selected.HistorySelection) == 1 && selected.HistorySelection[0] == sha
				row := ui.ButtonBase(c.Key("moment:"+sha)).Column().Width(max(float32(184), t.Rem(13))).Height(trackHeight).Padding(4, 10).Gap(2).AlignItems(ui.Start).Justify(ui.Center).Label(commit.Summary + " · " + sha).Tooltip(commit.Summary + " · " + sha + " · " + commitDate(c, commit)).Disabled(!a.ready || a.loadingCommit || len(selected.HistorySelection) > 1 || len(w.ReorderSelection) > 0)
				quietSurface(c, row).Background(colors.rail)
				if active {
					row.Background(colors.selected).BorderWidth(0, 0, 2, 0).BorderColor(t.Accent).Value(tx.CurrentPage())
				} else if row.Hovered() {
					row.Background(t.SurfaceHover)
				}
				row.Children(func() {
					ui.Text(c, commit.Summary).SingleLine().FillWidth().FontWeight(500)
					when, _ := historyTimeLabel(c, commit)
					ui.Text(c, sha[:min(7, len(sha))]+"  ·  "+when).FontSize(t.Rem(textSecondary / textBody)).TextColor(t.TextMuted).SingleLine().FillWidth()
				}).OnClick(func() {
					a.reviewingFile = false
					a.workspaceHistoryFilesSHA = sha
					for rowIndex, entry := range a.workspaceHistoryRows {
						if entry.commit == index {
							a.workspaceHistoryCursor = rowIndex
							a.commitsList.list().ScrollIntoView(rowIndex)
							break
						}
					}
					if !active {
						a.workspaceAction(backend.KernelWorkspaceAction{Type: "history.select", SHAs: []string{sha}})
					}
				})
			}
		})
	})
}
