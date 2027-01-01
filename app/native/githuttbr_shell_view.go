package main

import (
	"context"

	"github.com/OUBIGFA/Gitowl/app/native/internal/backend"
	"github.com/OUBIGFA/Gitowl/app/native/locales"
	"github.com/egoist/mygo/ui"
)

// githuttbrRepoTabBar renders the top 48 DIP window titlebar containing the
// Mission Control button, open repository tabs, quick switcher, and open-repo
// trigger while keeping clear of the native system caption buttons.
func (a *app) githuttbrRepoTabBar(c *ui.Context, tx locales.Messages, colors workspaceColors, canvasWidth float32) {
	t := c.Theme()
	bar := c.TitleBar()
	availBar := (canvasWidth - bar.Right - 24) / max(1, c.Preferences().TextScale)
	narrowBar := availBar < 560
	maxTabs := 6
	tabMaxW := float32(180)
	if narrowBar {
		maxTabs = 2
		tabMaxW = 128
	} else if availBar < 860 {
		maxTabs = 3
		tabMaxW = 152
	}
	ui.Row(c.Key("wb-repo-tabbar")).Height(max(48, bar.Height)).FillWidth().Shrink(0).
		Padding(0, bar.Right+12, 0, 12).Gap(4).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(colors.hairline).DragWindow().Children(func() {
		// Mission Control pill.
		mcActive := a.wb.activePage == wbPageMission
		mcPad := float32(12)
		if narrowBar {
			mcPad = 8
		}
		mcBtn := ui.ButtonBase(c.Key("wb-top-mission")).Height(compactHeight).Padding(0, mcPad).Gap(8).
			AlignItems(ui.Center).Radius(radiusControl).Label(wbLabel(c, "workbench.tabMissionControl"))
		quietSurface(c, mcBtn)
		if mcActive {
			mcBtn.Background(t.Accent.Alpha(0.14)).TextColor(t.Accent).FontWeight(600)
		} else {
			mcBtn.TextColor(t.TextMuted)
		}
		mcBtn.Children(func() {
			iconCol := t.TextMuted
			if mcActive {
				iconCol = t.Accent
			}
			ui.Icon(c, icons["server"]).FontSize(14).TextColor(iconCol).Shrink(0)
			ui.Text(c, wbLabel(c, "workbench.tabMissionControl")).FontSize(t.Rem(textSecondary / textBody)).NoWrap()
		}).OnClick(func() { a.openWorkbenchPage(wbPageMission) })

		// Tracked repository tabs (up to 6 visible pills + quick switcher).
		var repos []backend.KernelRepository
		if a.coreSnapshot != nil {
			repos = a.coreSnapshot.Repositories
		}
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
			tab := ui.ButtonBase(c.Key("repotab:"+repo.Path)).Height(compactHeight).MaxWidth(tabMaxW).MinWidth(0).Shrink(1).
				Padding(0, mcPad).Gap(8).AlignItems(ui.Center).Radius(radiusControl).Label(repo.Name).Tooltip(repo.Path)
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

		// Add / Open Repository trigger.
		iconButton(c.Key("wb-add-repo-tab"), tx.OpenRepository(), "plus").
			Size(compactHeight, compactHeight).Padding(8).
			Disabled(!a.ready || a.savingVersion).OnClick(a.showOpen)

		ui.Spacer(c)

		// Quick Repository Switcher (Ctrl+J) + Command Palette (Ctrl+K).
		if len(repos) > 1 {
			if availBar < 640 {
				iconButton(c.Key("wb-repo-switch-btn"), wbLabel(c, "workbench.repoSwitcher"), "folder-open").
					Size(compactHeight, compactHeight).Padding(8).OnClick(func() {
					a.wb.repoSwitcherOpen = true
					a.wb.repoSwitcherQuery = ""
				})
			} else {
				quietButton(c.Key("wb-repo-switch-btn"), wbLabel(c, "workbench.repoSwitcher"), "folder-open").
					MinHeight(compactHeight).Height(compactHeight).Padding(0, 8).OnClick(func() {
					a.wb.repoSwitcherOpen = true
					a.wb.repoSwitcherQuery = ""
				})
			}
		}
		iconButton(c.Key("wb-top-palette"), wbLabel(c, "workbench.commandPalette"), "search").
			Size(compactHeight, compactHeight).Padding(8).OnClick(func() {
			a.wb.paletteOpen = true
			a.wb.paletteQuery = ""
			a.wb.paletteIndex = 0
		})
	})
}

// githuttbrActionToolbar renders the 44 DIP Git action strip directly below the
// repository tab bar. The basic workbench shows only the branch menu, sync
// actions and the professional view toggle; expanding it adds worktrees,
// Undo/Redo, Branch/Stash/Pop, the Tools popover and the inspector toggle.
func (a *app) githuttbrActionToolbar(c *ui.Context, tx locales.Messages, colors workspaceColors, canvasWidth float32) {
	snap := a.wb.graphSnap
	pro := a.wb.proOpen
	compact := canvasWidth < 1020
	veryNarrow := canvasWidth < 760

	ui.Row(c.Key("wb-action-toolbar")).FillWidth().Height(44).Shrink(0).Padding(0, 12).Gap(4).
		AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(colors.hairline).Children(func() {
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

		// Remote Fetch / Pull / Push controls (reusing Gitowl's verified remote pipeline).
		if a.core != nil {
			a.coreRemoteControls(c, tx)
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

		ui.Spacer(c)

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

// githuttbrStatusBar renders the quiet 32 DIP footer strip with repository path,
// active operation state, status notice, and AI provider quick access.
func (a *app) githuttbrStatusBar(c *ui.Context, tx locales.Messages, colors workspaceColors) {
	t := c.Theme()
	ui.Row(c.Key("wb-status-bar")).FillWidth().Height(compactHeight).Shrink(0).Padding(0, 12).Gap(12).
		AlignItems(ui.Center).Background(colors.rail).BorderWidth(1, 0, 0, 0).BorderColor(colors.hairline).Children(func() {
		if a.repo != nil {
			ui.Text(c, a.repo.Path).SingleLine().Shrink(1).MinWidth(0).
				FontSize(t.Rem(12.0 / textBody)).TextColor(t.TextMuted).Tooltip(a.repo.Path)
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
		if a.wb.graphSnap != nil && a.wb.graphSnap.Graph.CurrentBranch != "" {
			ui.Text(c, a.wb.graphSnap.Graph.CurrentBranch).SingleLine().
				FontSize(t.Rem(12.0 / textBody)).FontWeight(500).TextColor(t.TextMuted).Shrink(0)
		}
		quietButton(c.Key("wb-status-ai"), wbLabel(c, "workbench.statusAI"), "bot").
			Height(24).Padding(0, 8).OnClick(func() { a.showSettings(settingsProviders) })
	})
}
