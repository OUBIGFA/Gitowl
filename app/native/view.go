package main

import (
	"path"
	"strings"
	"time"

	"github.com/OUBIGFA/Gitowl/app/native/internal/backend"
	"github.com/OUBIGFA/Gitowl/app/native/locales"
	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// view is the production workspace, shared by real windows and ui.NewTester.
// Changes and history keep their overview beside the same native diff pane.
func (a *app) view(c *ui.Context) {
	a.beginCorePresentation()
	a.applyCoreZoom(c)
	a.applyCoreAppearance(c)
	colors := setWorkspaceTheme(c)
	tx := locales.In(c.Locale())
	if a.core != nil && a.coreSnapshot != nil && a.coreSnapshot.Welcome && a.coreSnapshot.Onboarding != nil {
		renderKernelOnboarding(c, tx, a.coreSnapshot.Onboarding, a.coreSnapshot.SignIn, &a.coreOnboardingForm, a.onboardingActions())
		a.coreAuthenticationView(c, tx)
		if a.syncMenu != nil {
			a.syncMenu()
		}
		return
	}
	if a.core != nil {
		a.githuttbrWorkbenchView(c, tx, colors)
		return
	}
	width, height := c.Size()
	fileWorkspace := a.isFileWorkspace()
	expandedDiff := fileWorkspace && a.reviewingFile
	editorWorkspace := a.core != nil && a.repo != nil
	verticalPadding := float32(20)
	if height < 700 {
		verticalPadding = 12
	}
	padding := float32(32)
	if width < 1100 {
		padding = 24
	}
	headerPadding := padding
	if editorWorkspace {
		headerPadding = 16
	}
	canvasWidth := width - a.nativeRailWidth(c)
	inlineRemote := editorWorkspace && canvasWidth-c.TitleBar().Right >= 680
	available := min(float32(1440), canvasWidth) - 2*padding
	if expandedDiff {
		available = canvasWidth - padding
	}
	a.nativeRailWidth(c)
	// The rail's divider is MyGo's own splitter: drag, arrow keys once focused,
	// and a double click back to the default width.
	rail := ui.Split(c.Key("workspace-rail-split"), &a.workspaceRailSplit, func() {
		a.projectRail(c, tx, colors)
	}, func() {
		ui.Column(c.Key("workspace-canvas")).Fill().MinWidth(0).Children(func() {
			a.workspaceTitleBar(c, tx, colors, headerPadding, inlineRemote)
			if a.repo != nil && !inlineRemote {
				a.workspaceTaskBar(c, tx, colors, headerPadding)
			}
			content := ui.Column(c.Key("workspace-content")).Grow(1).MinHeight(0).FillWidth()
			if editorWorkspace {
				content.Padding(12, 16, 16, 16)
			} else if expandedDiff {
				// The diff pane owns everything right of the overview: it runs to
				// the window's right and bottom edges instead of a centered column.
				content.Padding(verticalPadding, 0, 0, padding)
			} else {
				content.MaxWidth(1440).AlignSelf(ui.Center).Padding(verticalPadding, padding, 16, padding)
			}
			content.Children(func() {
				a.workspaceNotices(c, tx)
				ui.Column(c.Key("workspace-page")).Grow(1).MinHeight(0).FillWidth().Children(func() {
					switch {
					case a.repo == nil:
						a.noProject(c, tx)
					case editorWorkspace:
						a.notebookView(c, tx, colors, width-a.nativeRailWidth(c)-32)
					case fileWorkspace:
						a.fileWorkspace(c, tx, colors, available)
					case a.workspaceStashView(c):
					case a.reviewingFile:
						a.diffPane(c, tx, min(1440, width-a.nativeRailWidth(c))-2*padding)
					case a.tab == historyTab:
						a.historyPage(c, tx)
					default:
						a.changesOverview(c, tx, colors)
					}
				})
				// File changes own their stable composer inside the split's first
				// pane. Other changes flows, such as stash review, retain this one.
				if a.repo != nil && a.tab == changesTab && a.commitCapable && !fileWorkspace && !editorWorkspace {
					a.commitForm(c, tx)
				}
			})
		})
	}).Fill().FontWeight(400).SplitReset(projectRailWidth)
	if !rail.Changed() {
		a.saveWorkspaceLayout()
	}
	a.openDialog(c, tx)
	a.notebookDialogs(c)
	a.conflictDialog(c)
	a.workbenchActionsDialog(c)
	a.settingsDialog(c, tx)
	a.generationConsentDialog(c, tx)
	a.pollCopilotLogin(c)
	a.coreAuthenticationView(c, tx)
	a.finishCorePresentation(c)
	if a.syncMenu != nil {
		a.syncMenu()
	}
}

// githuttbrWorkbenchView is Gitowl's primary native workbench rebuilt on
// GitHuttBr's Git-first architecture: multi-repo tab bar, dedicated Git action
// toolbar with Undo/Redo & Tools menu, [Git | Files] sidebar with unified
// section filtering, multi-lane GPU commit DAG + specialized tool pages,
// contextual right inspector (WIP staging/composer, commit/stash details),
// command palette (Ctrl+K), quick repo switcher (Ctrl+J), and status bar.
func (a *app) githuttbrWorkbenchView(c *ui.Context, tx locales.Messages, colors workspaceColors) {
	a.ensureWorkbenchInitialized()
	a.syncGitHuttBrGraph()
	if c.Shortcut(ui.Cmd, ui.KeyK) {
		a.wb.paletteOpen = true
		a.wb.paletteQuery = ""
		a.wb.paletteIndex = 0
	}
	if c.Shortcut(ui.Cmd, ui.KeyJ) {
		a.executeWorkbenchAction("show-repository-list")
	}
	width, _ := c.Size()
	railW := a.nativeRailWidth(c)
	canvasWidth := max(float32(360), width-railW)

	ui.Column(c.Key("wb-root")).Fill().FontWeight(400).Children(func() {
		rail := ui.Split(c.Key("workspace-rail-split"), &a.workspaceRailSplit, func() {
			a.githuttbrSidebarView(c, tx, colors)
		}, func() {
			ui.Column(c.Key("workspace-canvas")).Fill().MinWidth(0).Children(func() {
				a.githuttbrRepoTabBar(c, tx, colors, canvasWidth)
				if a.repo != nil {
					a.githuttbrActionToolbar(c, tx, colors, canvasWidth)
				}
				a.workspaceNotices(c, tx)
				ui.Column(c.Key("wb-main-body")).Grow(1).MinHeight(0).FillWidth().Children(func() {
					switch {
					case a.repo == nil && a.wb.activePage != wbPageMission:
						ui.Column(c).Fill().Padding(24).Children(func() {
							a.noProject(c, tx)
						})
					case a.wb.activePage == wbPageMission:
						// Project overview is a home for every user, not a tool tab.
						a.renderMissionControlPage(c, tx, colors)
					case !a.wb.proOpen:
						// Basic workbench: changes, save and history beside the
						// diff and editor. The graph and tool pages stay folded.
						ui.Column(c.Key("wb-editor-host")).Fill().Padding(4, 12, 8, 12).Children(func() {
							a.notebookView(c, tx, colors, max(float32(360), canvasWidth-24))
						})
					case a.wb.inspectorOpen && a.wb.activePage == wbPageGraph && canvasWidth >= wbInspectorMinCanvas:
						a.githuttbrGraphWithInspector(c, tx, colors, canvasWidth)
					default:
						a.githuttbrCenterView(c, tx, colors, canvasWidth)
					}
				})
				a.githuttbrStatusBar(c, tx, colors)
			})
		}).Fill().SplitReset(workbenchRailWidth).SplitLimits(ui.SplitLimits{FirstMin: 200, FirstMax: a.workspaceRailMaximum})
		if !rail.Changed() {
			a.saveWorkspaceLayout()
		}
	})

	a.githuttbrOverlays(c, tx)
	a.openDialog(c, tx)
	a.notebookDialogs(c)
	a.conflictDialog(c)
	a.workbenchActionsDialog(c)
	a.settingsDialog(c, tx)
	a.generationConsentDialog(c, tx)
	a.pollCopilotLogin(c)
	a.coreAuthenticationView(c, tx)
	a.finishCorePresentation(c)
	if a.syncMenu != nil {
		a.syncMenu()
	}
}

// githuttbrGraphWithInspector shows the commit graph beside the contextual
// inspector. *size measures the inspector (SplitSecond) and SplitLimits bound
// both panes, so the window and rail can change without resetting the width
// and a drag past a limit stops at it instead of snapping back to a default.
func (a *app) githuttbrGraphWithInspector(c *ui.Context, tx locales.Messages, colors workspaceColors, canvasWidth float32) {
	target := wbInspectorDefault
	if canvasWidth < 760 {
		target = 296
	} else if canvasWidth >= 1400 {
		target = 400
	}
	width := a.wb.inspectorWidth
	if width <= 0 {
		width = target
	}
	shown := max(wbInspectorMin, min(width, wbInspectorMax, canvasWidth-wbGraphPaneMin))
	split := ui.Split(c.Key("wb-inspector-split"), &width, func() {
		a.githuttbrCenterView(c, tx, colors, canvasWidth-shown)
	}, func() {
		a.githuttbrInspectorView(c, tx, colors, shown)
	}).SplitSecond().SplitLimits(ui.SplitLimits{FirstMin: wbGraphPaneMin, SecondMin: wbInspectorMin, SecondMax: wbInspectorMax}).
		SplitReset(target).Fill()
	if split.Changed() {
		a.wb.inspectorWidth = width
	}
}

func (a *app) projectRail(c *ui.Context, tx locales.Messages, colors workspaceColors) {
	bar := c.TitleBar()
	ui.Column(c.Key("project-rail")).Fill().Background(colors.rail).Children(func() {
		ui.Row(c.Key("brand-titlebar")).Height(max(48, bar.Height)).Padding(0, 16, 0, 16+bar.Left).
			AlignItems(ui.Center).Gap(8).DragWindow().Children(func() {
			if a.logo != nil {
				ui.Image(c, a.logo).Size(24, 24).Fit(ui.Contain).Label(tx.AppName()).Shrink(0)
			}
			ui.Text(c, tx.AppName()).FontSize(c.Theme().Rem(16.0 / 15)).FontWeight(600).NoWrap()
		})
		ui.Column(c).Grow(1).MinHeight(0).Padding(8, 12, 0, 12).Gap(4).Children(func() {
			quietButton(c.Key("open-repository"), tx.OpenRepository(), "plus").Height(controlHeight).Padding(4, 8).FillWidth().Justify(ui.Start).
				Disabled(!a.ready || a.savingVersion).OnClick(a.showOpen)
			if a.core != nil && a.repo != nil {
				a.notebookRail(c, tx, colors)
			} else {
				a.coreProjectList(c, tx, colors)
			}
			if a.repo != nil {
				// Native launches already show the authoritative project list.
				// A second current-project heading would duplicate context and
				// push the task navigation away from the chosen project.
				if a.core == nil {
					ui.Row(c.Key("current-project")).Height(44).Padding(0, 8).Margin(20, 0, 8, 0).Gap(12).AlignItems(ui.Center).
						Tooltip(a.repo.Path).Children(func() {
						ui.Icon(c, icons["folder-open"]).FontSize(18).Shrink(0).TextColor(c.Theme().TextMuted)
						ui.Text(c, a.repo.Name).FontWeight(500).SingleLine().Grow(1).MinWidth(0)
					})
				}
			}
		})
		ui.Column(c).Padding(12, 12, 12, 12).Gap(8).BorderWidth(1, 0, 0, 0).BorderColor(colors.hairline).Children(func() {
			quietButton(c.Key("all-actions"), bookLabel(c, "Actions"), "ellipsis").FillWidth().Height(controlHeight).OnClick(func() { a.executeWorkbenchAction("all-actions") })
			if a.core == nil && !a.commitCapable {
				ui.Text(c, tx.ReadOnly()).FontSize(c.Theme().Rem(textSecondary/textBody)).TextColor(c.Theme().TextMuted).Padding(0, 8)
			}
			quietButton(c.Key("settings"), tx.Settings(), "settings").Height(controlHeight).Padding(4, 8).FillWidth().Justify(ui.Start).
				OnClick(func() { a.showSettings(settingsInterface) })
		})
	})
}

// Task navigation belongs to the selected project. Keeping it out of the
// repository collection gives each selection one unambiguous meaning.
func (a *app) workspaceTaskBar(c *ui.Context, tx locales.Messages, colors workspaceColors, padding float32) {
	ui.Column(c.Key("workspace-taskbar")).FillWidth().Shrink(0).Padding(4, padding, 8, padding).
		BorderWidth(0, 0, 1, 0).BorderColor(colors.hairline).Gap(8).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			if a.core == nil {
				a.reviewTabs(c, tx, colors)
			}

			ui.Spacer(c)
			if a.core != nil {
				a.coreRemoteControls(c, tx)
			}
		})
	})
}

func (a *app) reviewTabs(c *ui.Context, tx locales.Messages, colors workspaceColors) {
	for _, nav := range []struct {
		label string
		tab   int
	}{{tx.Changes(), changesTab}, {tx.History(), historyTab}} {
		button := ui.ButtonBase(c.Key(nav.tab)).Height(compactHeight).Padding(4, 12).Gap(8).AlignItems(ui.Center).Label(nav.label)
		quietSurface(c, button)
		if a.tab == nav.tab {
			button.Background(colors.selected).TextColor(c.Theme().Text).FontWeight(600).Value(tx.CurrentPage())
		} else {
			button.TextColor(c.Theme().TextMuted)
		}
		button.Children(func() {
			ui.Text(c, nav.label).NoWrap()
			if nav.tab == changesTab && a.status != nil {
				ui.Text(c, i18n.FormatNumber(c.Locale(), len(a.status.Files), i18n.NumberOptions{})).FontSize(c.Theme().Rem(textSecondary / textBody)).FontFeatures("tnum").TextColor(c.Theme().TextMuted)
			}
		}).OnClick(func() { a.navigateWorkspace(nav.tab) })
	}
}

func (a *app) workspaceTitleBar(c *ui.Context, tx locales.Messages, colors workspaceColors, padding float32, inlineRemote bool) {
	bar := c.TitleBar()
	// MyGo/system owns the caption buttons. The entire otherwise quiet top
	// band drags the window, and real controls stay clear of its reserved room.
	row := ui.Row(c.Key("workspace-titlebar")).Height(max(48, bar.Height)).Shrink(0).
		Padding(0, bar.Right+padding, 0, padding).AlignItems(ui.Center).Gap(8).DragWindow()
	if a.repo == nil || inlineRemote {
		row.BorderWidth(0, 0, 1, 0).BorderColor(colors.hairline)
	}
	row.Children(func() {
		if a.repo != nil {
			ui.Text(c, a.repo.Name).SingleLine().MinWidth(0).MaxWidth(260).Shrink(1).FontWeight(600).Tooltip(a.repo.Path)
			if a.core != nil {
				ui.Text(c, "/").TextColor(c.Theme().TextMuted).Shrink(0)
				a.workspaceTitleControls(c, true, false)
			}
			ui.Spacer(c)
			if inlineRemote {
				a.coreRemoteControls(c, tx)
			} else if a.status != nil && a.core == nil {
				branch := tx.NoBranch()
				if a.status.Branch != nil {
					branch = *a.status.Branch
				}
				anchor := ui.ButtonBase(c.Key("branch-details")).Height(compactHeight).MaxWidth(200).Shrink(1).
					Padding(4, 8).Gap(8).Label(tx.BranchDetails()).Tooltip(branch)
				quietSurface(c, anchor).Children(func() {
					ui.Icon(c, icons["git-branch"]).FontSize(16).Shrink(0).TextColor(c.Theme().TextMuted)
					ui.Text(c, branch).SingleLine().MinWidth(0).Grow(1)
				}).OnClick(func() { a.branchDetailsOpen = !a.branchDetailsOpen })
				ui.Popover(c.Key("branch-popover"), anchor, &a.branchDetailsOpen, func() {
					label := tx.NoBranch()
					if a.status.Branch != nil {
						label = tx.BranchLabel(*a.status.Branch)
					}
					ui.Text(c, label).FontWeight(500)
					if a.status.Upstream != nil {
						ui.Text(c, tx.UpstreamLabel(*a.status.Upstream, a.status.Ahead, a.status.Behind)).TextColor(c.Theme().TextMuted)
					}
					if a.status.Operation != nil && *a.status.Operation != "" {
						ui.Text(c, operationLabel(tx, *a.status.Operation)).TextColor(c.Theme().Warning)
					}
					if a.status.Conflicted {
						ui.Text(c, tx.Conflicted()).TextColor(c.Theme().Danger)
					}
				}).Width(320).Padding(16).Gap(12)
			}
			if a.core == nil {
				iconButton(c.Key("refresh"), tx.Refresh(), "refresh-cw").Disabled(!a.ready || a.composerLocked() || a.opening || a.loadingStatus).OnClick(a.refresh)
			}
		} else {
			ui.Spacer(c)
		}
	})
}

func (a *app) workspaceNotices(c *ui.Context, tx locales.Messages) {
	if a.coreSnapshot != nil && a.coreSnapshot.CurrentPopup == nil {
		renderCopilotRuntimeNotice(c, a.coreSnapshot.CopilotRuntime, a.cancelCopilotRuntime)
	}
	if a.nativeWorkspace() != nil {
		a.workspaceOverlayView(c)
		a.workspaceConflictControls(c)
	}
	a.quitPendingView(c, tx)
	if a.serviceErr != nil {
		showError(c, tx.FailedService(a.serviceErr.Error()))
	} else if a.coreSnapshot != nil && a.coreSnapshot.Welcome {
		ui.Text(c, tx.WelcomePending()).TextColor(c.Theme().Warning).Margin(0, 0, 16, 0).Role(ui.RoleStatus)
	} else if !a.ready {
		label := tx.Connecting()
		if a.core != nil {
			label = tx.KernelConnecting()
		}
		ui.Text(c, label).TextColor(c.Theme().TextMuted).Margin(0, 0, 16, 0).Role(ui.RoleStatus)
	}
	if a.logoErr != nil {
		showError(c, tx.FailedLogo(a.logoErr.Error()))
	}
	if a.legacyCleanupErr != nil {
		ui.Text(c, tx.FailedLegacyCleanup(a.legacyCleanupErr.Error())).TextColor(c.Theme().Warning).
			Margin(0, 0, 12, 0).Role(ui.RoleStatus)
	}
	if a.openErr != nil && !a.openModal {
		showError(c, tx.FailedOpen(a.openErr.Error()))
	}
	// Remote failures also belong to the workspace while History is selected.
	// Render the empty state too so an identical failure after retry alerts again.
	statusMessage := ""
	if a.statusErr != nil {
		statusMessage = tx.FailedStatus(a.statusErr.Error())
	}
	showError(c.Key("status-error"), statusMessage)
}

type workspaceErrorDialog struct {
	message string
	open    bool
}

func showError(c *ui.Context, message string) {
	tx := locales.In(c.Locale())
	notice := ui.Column(c).FillWidth().Margin(0, 0, 12, 0)
	state := ui.Local(notice, "diagnostic", func() workspaceErrorDialog { return workspaceErrorDialog{} })
	// Alert once per failure, keep an explicit way back after dismissal, and
	// leave the operation's error intact so it cannot become a false success.
	if state.message != message {
		state.message, state.open = message, message != ""
	}
	if message == "" {
		notice.Hidden(true)
		return
	}
	notice.Children(func() {
		quietButton(c.Key("error-details"), tx.ErrorDetails(), "").Height(compactHeight).
			AlignSelf(ui.Start).TextColor(c.Theme().Danger).OnClick(func() { state.open = true })
		ui.DialogBase(c.Key("error-dialog"), &state.open, func(back, panel ui.Element) {
			back.Background(ui.RGBA(0, 0, 0, 0.3))
			workspaceDialogChrome(c, panel).Width(760).Height(560).MaxWidthPercent(94).MaxHeightPercent(90).
				Padding(24).Gap(16).Clip().Label(tx.PopupErrorTitle())
			ui.Text(c, tx.PopupErrorTitle()).FontSize(c.Theme().Rem(textHeading / textBody)).FontWeight(600).
				Role(ui.RoleHeading).Level(1).Shrink(0)
			// The complete external diagnostic remains selectable and scrollable;
			// only this field scrolls, keeping Close visible at the minimum size.
			ui.TextArea(c.Key("error-output"), &message).ReadOnly(true).FillWidth().Grow(1).MinHeight(0).
				Font(workspaceCodeFont()).KeepScrollbars(true).Label(tx.FullErrorDetails()).AutoFocus()
			ui.Row(c).FillWidth().Justify(ui.End).Shrink(0).Children(func() {
				quietButton(c.Key("close-error"), tx.Close(), "").Description(tx.ErrorDetails()).OnClick(func() { state.open = false })
			})
		})
	})
}

func emptyState(c *ui.Context, message string) { emptyStateIcon(c, "", message) }

// A resting state of a whole page gets one quiet icon, so an empty canvas
// reads as an answer rather than as missing content.
func emptyStateIcon(c *ui.Context, icon, message string) {
	ui.Column(c).Grow(1).MinHeight(0).FillWidth().Center().Padding(24).Gap(12).Children(func() {
		if icon != "" {
			ui.Icon(c, icons[icon]).FontSize(28).TextColor(c.Theme().TextMuted.Alpha(0.7))
		}
		ui.Text(c, message).TextColor(c.Theme().TextMuted)
	})
}

func (a *app) noProject(c *ui.Context, tx locales.Messages) {
	if a.coreSnapshot != nil && a.coreSnapshot.CloningRepository != nil {
		clone := a.coreSnapshot.CloningRepository
		taskTitle(c, tx.CloningProject(clone.Repository.Name), "")
		ui.Column(c).Grow(1).FillWidth().Justify(ui.Center).Gap(16).Padding(24).Children(func() {
			progress := clone.Progress.Value
			if progress == 0 {
				progress = -1
			}
			ui.Progress(c, progress).FillWidth().Label(tx.CloningProject(clone.Repository.Name))
			if clone.Progress.Description != nil {
				ui.Text(c, *clone.Progress.Description).FillWidth().TextColor(c.Theme().TextMuted).Role(ui.RoleStatus)
			}
		})
		return
	}
	if a.missingRepositoryView(c) {
		return
	}
	taskTitle(c, tx.Projects(), "")
	ui.Column(c).Grow(1).Center().Gap(16).Padding(24).Children(func() {
		message := tx.NoRepository()
		if a.opening {
			message = tx.LoadingRepository()
		}
		ui.Text(c, message).TextColor(c.Theme().TextMuted)
		quietButton(c.Key("empty-open"), tx.ChooseProject(), "folder-open").Disabled(!a.ready || a.opening).
			OnClick(a.showOpen)
	})
}

func (a *app) changesOverview(c *ui.Context, tx locales.Messages, colors workspaceColors) {
	// The selected tab already names this page and shows its file count.
	a.workspaceNavigationView(c)
	if a.loadingStatus {
		ui.Text(c, tx.LoadingStatus()).TextColor(c.Theme().TextMuted).Margin(0, 0, 12, 0).Role(ui.RoleStatus)
	}
	if a.status == nil {
		ui.Spacer(c)
		return
	}
	if len(a.status.Files) == 0 {
		if !a.loadingStatus && a.statusErr == nil {
			emptyStateIcon(c, "circle-check", tx.NoChanges())
		} else {
			ui.Spacer(c)
		}
		return
	}
	ui.Row(c).Height(controlHeight).Padding(0, 4, 0, 12).Gap(12).AlignItems(ui.Center).Margin(0, 0, 4, 0).Children(func() {
		if a.commitCapable {
			all := a.allFileCheckState()
			// The native checkbox acts on the complete real collection, not
			// just the virtualized rows MyGo has built in this viewport.
			ui.CheckboxState(c.Key("include-all"), &all, tx.IncludeAll()).Disabled(a.composerLocked() || !a.ready).
				OnChange(func() { a.changeAllIncluded(all == ui.CheckOn) })
		}
		ui.Spacer(c)
		// With saving available, the composer beside Save states the scope
		// and each row's chevron says how to open it.
		if !a.commitCapable {
			ui.Text(c, tx.ReviewFilesHint()).FontSize(c.Theme().Rem(textSecondary / textBody)).TextColor(c.Theme().TextMuted).NoWrap()
		}
	})
	a.fileList(c, tx, a.status.Files, a.changesList.list(), colors)
}

func (a *app) fileList(c *ui.Context, tx locales.Messages, files []backend.File, state *ui.ListState, colors workspaceColors) {
	if a.workspaceChangesList(c) {
		return
	}
	state.Key = func(i int) any { return files[i].Path }
	// Rows do not select themselves: including a whole file and opening it
	// are separate native controls, never a blue List selection side effect.
	state.Selected, state.Label = nil, nil
	scrollbarWidth := c.Theme().ScrollbarStyle.Resolve(c.Theme()).TrackWidth
	ui.List(c.Key("files"), state, len(files), func(i int) {
		file := files[i]
		row := ui.Row(c).Height(48).Padding(0, 4).Gap(4).AlignItems(ui.Center).Radius(radiusControl)
		if a.tab == changesTab && a.included[file.Path] {
			row.Background(colors.selected.Alpha(0.55))
		}
		row.Children(func() {
			if a.tab == changesTab && a.commitCapable {
				included := a.fileCheckState(file.Path)
				ui.CheckboxState(c.Key("include-file"), &included, "").Size(32, 32).Padding(8).
					Label(tx.IncludeFile(file.Path)).Tooltip(tx.IncludeFile(file.Path)).Disabled(a.composerLocked() || !a.ready).
					OnChange(func() { a.changeIncluded(file.Path, included == ui.CheckOn) })
			}
			button := ui.ButtonBase(c.Key("open-file")).Height(48).Grow(1).Shrink(1).MinWidth(0).
				Padding(8, 12).Gap(12).Label(tx.OpenFile(file.Path)).Tooltip(file.Path).Disabled(!a.ready)
			quietSurface(c, button).Children(func() {
				ui.Icon(c, icons[fileIcon(file.Path, file.IsSubmodule)]).FontSize(18).Shrink(0).TextColor(c.Theme().TextMuted)
				ui.Text(c, file.Path).SingleLine().Grow(1).MinWidth(0)
				fileStatusPill(c, tx, file.Status, file.IsSubmodule)
				ui.Icon(c, icons["chevron-right"]).FontSize(18).Shrink(0).TextColor(c.Theme().TextMuted)
			}).OnClick(func() {
				if a.tab == changesTab {
					a.selectFile(i)
				} else {
					a.reviewFile(i)
				}
			})
		})
	}).Grow(1).MinHeight(0).FillWidth().Gap(4).Padding(8, scrollbarWidth, 0, 0).
		BorderWidth(1, 0, 0, 0).BorderColor(colors.hairline).Label(tx.ChangedFiles())
}

func (a *app) historyPage(c *ui.Context, tx locales.Messages) {
	if a.nativeWorkspace() != nil {
		a.workspaceHistoryPage(c)
		return
	}
	if a.viewingCommit && a.commitIndex >= 0 && a.commitIndex < len(a.commits) {
		quietButton(c.Key("back-to-history"), tx.BackToHistory(), "arrow-left").AlignSelf(ui.Start).Margin(0, 0, 16, 0).
			OnClick(func() { a.viewingCommit = false })
		commit := a.commits[a.commitIndex]
		taskTitle(c, commit.Summary, "")
		ui.Text(c, commitDetails(c, tx, commit)).TextColor(c.Theme().TextMuted).Margin(0, 0, 16, 0)
		if commit.Body != "" {
			ui.TextArea(c.Key(commit.SHA), &commit.Body).ReadOnly(true).FillWidth().Lines(1, 3).
				Background(c.Theme().Background).BorderWidth(0).Label(tx.VersionDescription()).Margin(0, 0, 12, 0)
		}
		if len(commit.Tags) > 0 {
			ui.Text(c, tx.CommitTags(strings.Join(commit.Tags, ", "))).TextColor(c.Theme().TextMuted).Margin(0, 0, 12, 0)
		}
		if a.loadingCommit {
			ui.Text(c, tx.LoadingChangeset()).TextColor(c.Theme().TextMuted).Role(ui.RoleStatus)
		}
		if a.commitErr != nil {
			showError(c, tx.FailedChangeset(a.commitErr.Error()))
		}
		if a.changeset == nil {
			ui.Spacer(c)
			return
		}
		ui.Row(c).Gap(12).Margin(12, 0, 12, 0).Children(func() {
			ui.Text(c, tx.FileCount(len(a.changeset.Files))).FontWeight(500).Grow(1)
			ui.Text(c, tx.CommitStats(a.changeset.LinesAdded, a.changeset.LinesDeleted)).TextColor(c.Theme().TextMuted)
		})
		if len(a.changeset.Files) == 0 {
			emptyState(c, tx.NoCommitFiles())
		} else {
			a.fileList(c, tx, a.changeset.Files, a.commitFilesList.list(), workspaceColors{hairline: c.Theme().Border})
		}
		return
	}
	a.workspaceNavigationView(c)
	if a.loadingHistory {
		ui.Text(c, tx.LoadingHistory()).TextColor(c.Theme().TextMuted).Margin(0, 0, 12, 0).Role(ui.RoleStatus)
	}
	if a.historyErr != nil {
		showError(c, tx.FailedHistory(a.historyErr.Error()))
	}
	if a.nativeWorkspace() != nil {
		a.workspaceHistoryList(c)
		return
	}
	commits := a.commits
	a.commitsList.list().Key = func(i int) any { return commits[i].SHA }
	a.commitsList.list().Selected, a.commitsList.list().Label = nil, nil
	ui.List(c.Key("commits"), a.commitsList.list(), len(commits), func(i int) {
		button := ui.ButtonBase(c).Height(68).FillWidth().Padding(12, 12).Gap(16).Label(commits[i].Summary).Disabled(!a.ready)
		quietSurface(c, button).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(8).Children(func() {
				ui.Text(c, commits[i].Summary).SingleLine().FontWeight(500)
				ui.Text(c, commitDetails(c, tx, commits[i])).SingleLine().FontSize(c.Theme().Rem(textSecondary / textBody)).TextColor(c.Theme().TextMuted)
			})
			ui.Icon(c, icons["chevron-right"]).FontSize(18).TextColor(c.Theme().TextMuted)
		}).OnClick(func() { a.openVersion(i) })
	}).Grow(1).MinHeight(0).FillWidth().Gap(4).Label(tx.SavedVersions())
	if a.historyLoaded && len(commits) == 0 && a.historyErr == nil {
		emptyState(c, tx.NoHistory())
	}
	if a.historyMore {
		quietButton(c.Key("load-history"), tx.LoadMore(), "chevron-down").AlignSelf(ui.Center).Margin(16, 0, 0, 0).
			Disabled(a.loadingHistory || !a.ready).OnClick(func() { a.loadHistory(true) })
	}
}

func (a *app) diffPane(c *ui.Context, tx locales.Messages, width float32) {
	file, revision, selected := a.currentFile()
	_, height := c.Size()
	inline := a.isFileWorkspace()
	compact := height < 700 || inline
	label := tx.DiffTitle()
	if selected {
		label = file.Path
	}
	back := tx.BackToOverview()
	if a.tab == historyTab {
		back = tx.BackToVersion()
	}
	title := func() {
		// The file name leads; its folder is quiet context and its change size
		// follows, as in the file list the review was opened from.
		ui.Row(c.Key("review-title")).Grow(1).MinWidth(0).Gap(12).AlignItems(ui.Center).Children(func() {
			name, directory := label, ""
			if selected {
				name = path.Base(file.Path)
				if d := path.Dir(file.Path); d != "." {
					directory = d
				}
			}
			ui.Text(c, name).FontSize(c.Theme().Rem(17.0 / 15)).FontWeight(600).SingleLine().Shrink(1).MinWidth(0).Tooltip(label).Role(ui.RoleHeading).Level(1).Label(label)
			if directory != "" && width >= 420 {
				ui.Text(c, directory).FontSize(c.Theme().Rem(textSecondary / textBody)).TextColor(c.Theme().TextMuted).SingleLine().Shrink(3).MinWidth(0).Tooltip(label)
			}
			if added, deleted := patchStats(a.preview); added+deleted > 0 && !a.loadingDiff {
				changeStats(c, tx, added, deleted)
			}
			ui.Spacer(c)
		})
	}
	inclusion := func() {
		if a.tab == changesTab && a.commitCapable && selected {
			included := a.fileCheckState(file.Path)
			ui.CheckboxState(c.Key("include-reviewed-file"), &included, tx.IncludeForSave()).Label(tx.IncludeFile(file.Path)).
				Disabled(a.composerLocked() || !a.ready).OnChange(func() { a.changeIncluded(file.Path, included == ui.CheckOn) })
		}
	}
	optionsControls := func() {
		if a.preview != nil && len(a.preview.patches) > 0 {
			layout := a.diffLayout
			if w := a.nativeWorkspace(); w != nil {
				layout = int(editor.DiffUnified)
				if w.SideBySide {
					layout = int(editor.DiffSplit)
				}
			}
			// Show the effective narrow layout without losing the saved
			// preference or hiding settings behind a popover.
			if width < 760 {
				layout = int(editor.DiffUnified)
			}
			control := workspaceSegmented(c.Key("diff-layout"), &layout, tx.SideBySide(), tx.Unified()).Label(tx.DiffLayout()).Disabled(width < 760).OnChange(func() {
				if a.nativeWorkspace() != nil {
					a.workspaceAction(backend.KernelWorkspaceAction{Type: "diff.option", Option: "sideBySide", Value: layout == int(editor.DiffSplit)})
				} else {
					a.diffLayout = layout
				}
			})
			if width < 760 {
				control.Tooltip(tx.NarrowDiffLayout()).Description(tx.NarrowDiffLayout())
			}
			ui.Checkbox(c.Key("wrap-lines"), &a.wrap, tx.WrapLines())
		}
	}
	if inline {
		ui.Row(c.Key("diff-heading")).FillWidth().MinHeight(controlHeight).Gap(8).AlignItems(ui.Center).Margin(0, 0, 8, 0).Children(func() {
			title()
			if a.core != nil && a.repo != nil && selected {
				editLabel := bookLabel(c, "Edit")
				open := func() { a.openNote(file.Path) }
				if a.tab == historyTab {
					editLabel = bookLabel(c, "Version")
					open = func() { a.inspectNote(&notebookDocument{root: a.repo.Path, name: file.Path}, "version", revision) }
				}
				if width < 520 {
					iconButton(c.Key("edit-review-file"), editLabel, "file-code").Size(32, 32).Padding(8).OnClick(open)
				} else {
					quietButton(c.Key("edit-review-file"), editLabel, "file-code").Height(compactHeight).MinHeight(compactHeight).Padding(4, 12).Gap(8).FontSize(c.Theme().Rem(textSecondary / textBody)).OnClick(open)
				}
			}
			a.workspaceDiffToggle(c, tx)
		})
		ui.Row(c.Key("diff-controls")).FillWidth().Gap(12).AlignItems(ui.Center).Wrap().Margin(0, 0, 12, 0).Children(func() {
			inclusion()
			a.nativeDiffControls(c, true)
			optionsControls()
		})
	} else {
		ui.Row(c.Key("diff-heading")).Gap(12).AlignItems(ui.Center).Margin(0, 0, 8, 0).Children(func() {
			iconButton(c.Key("back-to-overview"), back, "arrow-left").OnClick(a.backFromReview)
			title()
			inclusion()
			if compact {
				a.nativeDiffControls(c, true)
			}
		})
	}
	if selected && file.OldPath != "" {
		ui.Text(c, tx.PreviousPath(file.OldPath)).TextColor(c.Theme().TextMuted).Margin(0, 0, 12, 0)
	}
	if selected {
		a.diffNavigation(c)
	}
	if !inline && a.preview != nil && len(a.preview.patches) > 0 {
		ui.Row(c.Key("review-options")).FillWidth().Gap(12).AlignItems(ui.Center).Wrap().Margin(0, 0, 8, 0).Children(optionsControls)
	}
	if a.diffErr != nil {
		showError(c, tx.FailedDiff(a.diffErr.Error()))
		ui.Spacer(c)
	} else if a.loadingDiff {
		emptyState(c, tx.LoadingDiff())
	} else if a.preview != nil {
		// Count only the actual central canvas, excluding the project rail
		// and page padding, when choosing the responsive native diff layout.
		a.previewView(c, tx, width)
	} else {
		emptyState(c, tx.SelectFile())
	}
}

func (a *app) previewView(c *ui.Context, tx locales.Messages, width float32) {
	p := a.preview
	switch p.kind {
	case "text", "large-text":
		if len(p.patches) == 0 {
			message := tx.DiffEmpty()
			if p.kind == "large-text" {
				message = tx.DiffLarge()
			}
			emptyState(c, message)
			return
		}
		if _, height := c.Size(); height >= 700 && !a.isFileWorkspace() {
			a.nativeDiffControls(c, false)
		}
		layout := editor.DiffLayout(a.diffLayout)
		if w := a.nativeWorkspace(); w != nil {
			layout = editor.DiffUnified
			if w.SideBySide {
				layout = editor.DiffSplit
			}
		}
		if width < 760 {
			layout = editor.DiffUnified
		}
		// Split columns need their before/after names; the unified layout's
		// red and green lines explain themselves.
		if layout == editor.DiffSplit {
			ui.Row(c.Key("diff-context")).Shrink(0).FillWidth().MinHeight(24).Margin(0, 0, 8, 0).Children(func() {
				if layout == editor.DiffSplit {
					for _, label := range []string{tx.ImageBefore(), tx.ImageAfter()} {
						ui.Text(c, label).Grow(1).Basis(0).MinWidth(0).Padding(0, 12).
							FontSize(c.Theme().FontSize * 14 / 15).FontWeight(500).TextColor(c.Theme().TextMuted)
					}
				} else {
					ui.Text(c, tx.UnifiedDiffHint()).Padding(0, 12).FontSize(c.Theme().FontSize * 14 / 15).TextColor(c.Theme().TextMuted)
				}
			})
		}
		for i, patch := range p.patches {
			a.configureNativeDiffSelection(c, i, patch.state)
			patch.state.Layout, patch.state.Wrap = layout, a.wrap
			patch.state.KeepScrollbars = true
			if a.coreSnapshot != nil && a.coreSnapshot.Appearance != nil {
				patch.state.TabSize = a.coreSnapshot.Appearance.TabSize
			}
			patch.state.Font = ui.Font{Family: workspaceCodeFont(), Size: c.Theme().FontSize}
			patch.state.Theme = workspaceDiffTheme(c.Theme())
			a.configureNativeDiffExpansion(patch.state)
			patch.state.FitContent = len(p.patches) > 1
		}
		if len(p.patches) == 1 {
			patch := p.patches[0]
			if len(patch.file.Hunks) == 0 {
				if patch.file.OldMode != "" || patch.file.NewMode != "" {
					ui.Text(c, tx.ModeChange(patch.file.OldMode, patch.file.NewMode)).Padding(12)
				}
				emptyState(c, tx.DiffEmpty())
			} else {
				diffElement := editor.DiffView(c.Key("patch"), patch.state).Grow(1).MinHeight(0).FillWidth().Label(tx.DiffTitle())
				if layout == editor.DiffUnified {
					// Assistive technology still hears how the single column reads.
					diffElement.Description(tx.UnifiedDiffHint())
				}
				a.workspaceDiffContextMenu(c, diffElement)
			}
		} else {
			ui.List(c, a.patchList.list(), len(p.patches), func(i int) {
				ui.Text(c, p.patches[i].file.NewName).Padding(12, 12).SingleLine()
				editor.DiffView(c.Key(i), p.patches[i].state).FillWidth()
			}).Grow(1).MinHeight(0).FillWidth().Label(tx.DiffTitle())
		}
	case "image":
		if a.core != nil {
			var onMode func(nativeImageDiffType)
			if a.ready {
				onMode = func(mode nativeImageDiffType) {
					core, ctx := a.core, a.ctx
					a.runCoreTask(func() (backend.KernelResult, error) { return core.ChangeImageDiffType(ctx, int(mode)) }, func(_ backend.KernelResult, err error) { a.openErr = err })
				}
			}
			a.nativeImageDiffView(c, &a.nativeImageDiffState, onMode)
		} else {
			ui.Row(c).Grow(1).MinHeight(0).FillWidth().AlignItems(ui.Stretch).Children(func() {
				imageSide(c, tx, tx.ImageBefore(), p.previous, p.before)
				imageSide(c, tx, tx.ImageAfter(), p.current, p.after)
			})
		}
	case "submodule":
		a.nativeSubmoduleView(c, tx, p.submodule, true)
	case "binary":
		ui.Column(c).Grow(1).MinHeight(0).FillWidth().Center().Padding(24).Gap(12).Children(func() {
			ui.Text(c, tx.DiffBinary()).TextColor(c.Theme().TextMuted)
			file, _, selected := a.currentFile()
			workspace := a.nativeWorkspace()
			if !selected || workspace == nil || workspace.Stash != nil && workspace.Stash.Selected {
				return
			}
			kind := "file"
			if a.tab == historyTab {
				kind = "historyFile"
			}
			menu := workspaceMenu(workspace, kind, file.Path)
			if menu == nil {
				return
			}
			for index, item := range menu.Items {
				if item.LabelKey == "native.revealFile" && item.Enabled {
					quietButton(c.Key("binary-reveal"), workspaceLabel(c.Locale(), item.LabelKey), "folder-open").OnClick(func() {
						a.workspaceAction(backend.KernelWorkspaceAction{Type: "menu", Target: menu.Target, Lease: menu.Lease, MenuPath: []int{index}})
					})
					break
				}
			}
		})
	case "unrenderable":
		emptyState(c, tx.DiffUnrenderable())
	}
}

func imageSide(c *ui.Context, tx locales.Messages, label string, image ui.ImageSource, blob *backend.Blob) {
	ui.Column(c).Grow(1).Basis(0).MinWidth(0).Padding(12).Gap(12).Children(func() {
		ui.Text(c, label).FontWeight(500)
		if image == nil {
			emptyState(c, tx.ImageMissing())
		} else {
			ui.Image(c, image).Grow(1).FillWidth().MinHeight(0).Fit(ui.Contain).Label(label)
			ui.Text(c, tx.ImageInfo(blob.MediaType, blob.Bytes)).SingleLine().FontSize(c.Theme().Rem(textSecondary / textBody)).TextColor(c.Theme().TextMuted)
		}
	})
}

func (a *app) openDialog(c *ui.Context, tx locales.Messages) {
	if ui.Modal(c.Key("open-dialog"), &a.openModal, func() {
		ui.Text(c, tx.OpenRepository()).FontSize(c.Theme().Rem(textHeading / textBody)).FontWeight(600)
		if a.core != nil && !a.opening {
			// One clear entry point, followed by the original three workflows.
			// Repository creation/clone/add and their recovery stay in the kernel.
			for _, option := range []struct{ action, title, detail, icon string }{
				{"clone-repository", "CloneRepository", "openCloneDetail", "download"},
				{"new-repository", "CreateRepository", "openCreateDetail", "plus"},
				{"add-local-repository", "AddRepository", "openAddDetail", "folder-open"},
			} {
				label := nativeDialogLabel(c.Locale(), "repositoryDialog."+option.title)
				item, available := nativeMenuAction(a.coreSnapshot.Menu.Items, option.action)
				button := ui.ButtonBase(c.Key(option.action)).FillWidth().Padding(16, 12).Gap(12).Border(1, workspaceHairline(c)).Background(c.Theme().Surface).Label(label).Disabled(!a.ready || !available || !item.Enabled)
				quietSurface(c, button).Children(func() {
					ui.Icon(c, icons[option.icon]).FontSize(20).Shrink(0).TextColor(c.Theme().TextMuted)
					ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
						ui.Text(c, label).FontWeight(500)
						ui.Text(c, nativeDialogLabel(c.Locale(), "repositoryDialog."+option.detail)).TextColor(c.Theme().TextMuted).FontSize(c.Theme().Rem(textSecondary / textBody))
					})
					ui.Icon(c, icons["chevron-right"]).FontSize(16).Shrink(0).TextColor(c.Theme().TextMuted)
				}).OnClick(func() {
					a.cancelOpen()
					core, ctx := a.core, a.ctx
					a.runCoreTask(func() (backend.KernelResult, error) { return core.ExecuteMenu(ctx, option.action) }, func(_ backend.KernelResult, err error) { a.openErr = err })
				})
			}
			quietButton(c.Key("cancel-open-project"), tx.Cancel(), "").AlignSelf(ui.End).OnClick(a.cancelOpen)
			return
		}
		ui.Text(c, tx.RepositoryPath())
		ui.Row(c).Gap(8).Children(func() {
			if ui.TextInput(c.Key("repository-path"), &a.pathDraft).Grow(1).MinWidth(0).Height(actionHeight).
				Placeholder(tx.RepositoryPathPlaceholder()).Label(tx.RepositoryPath()).AutoFocus().Submitted() {
				a.openRepository(a.pathDraft)
			}
			quietButton(c, tx.Browse(), "folder-open").Height(actionHeight).Disabled(a.browsing || a.chooseDirectory == nil).
				OnClick(func() { a.browse(tx.OpenRepository()) })
		})
		if a.browseErr != nil {
			showError(c, tx.FailedBrowse(a.browseErr.Error()))
		}
		if a.openErr != nil {
			showError(c, tx.FailedOpen(a.openErr.Error()))
		}
		if a.opening {
			ui.Text(c, tx.LoadingRepository()).TextColor(c.Theme().TextMuted).Role(ui.RoleStatus)
		}
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			quietButton(c, tx.Cancel(), "").OnClick(a.cancelOpen)
			ui.PrimaryButton(c, tx.Open()).Height(actionHeight).Padding(8, 20).FontWeight(500).
				Disabled(!a.ready || strings.TrimSpace(a.pathDraft) == "").OnClick(func() { a.openRepository(a.pathDraft) })
		})
	}).Width(560).MaxWidthPercent(90).Padding(24).Gap(16).Label(tx.OpenRepository()).Dismissed() {
		a.cancelOpen()
	}
}

func commitDetails(c *ui.Context, tx locales.Messages, commit backend.Commit) string {
	return tx.CommitDetails(commit.AuthorName, commit.ShortSHA, commitDate(c, commit))
}

func commitDate(c *ui.Context, commit backend.Commit) string {
	date := commit.Date
	if label, ok := commit.DateLabels[c.Locale()]; ok {
		date = label.Text
	} else if parsed, err := time.Parse(time.RFC3339, date); err == nil {
		date = i18n.FormatDate(c.Region().FormatLocale(c.Locale()), parsed.Local(), i18n.DateOptions{Date: i18n.ShortStyle, Time: i18n.ShortStyle})
	}
	return date
}

func fileStatus(tx locales.Messages, status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "new", "added", "a":
		return tx.FileAdded()
	case "modified", "m":
		return tx.FileModified()
	case "deleted", "d":
		return tx.FileDeleted()
	case "renamed", "r":
		return tx.FileRenamed()
	case "copied", "c":
		return tx.FileCopied()
	case "conflicted", "u":
		return tx.FileConflicted()
	case "untracked", "?", "??":
		return tx.FileUntracked()
	default:
		return tx.FileChanged()
	}
}

func operationLabel(tx locales.Messages, operation string) string {
	switch strings.ToLower(operation) {
	case "merge":
		return tx.OperationMerge()
	case "rebase":
		return tx.OperationRebase()
	case "cherry-pick", "cherrypick":
		return tx.OperationCherryPick()
	case "revert":
		return tx.OperationRevert()
	case "bisect":
		return tx.OperationBisect()
	default:
		return tx.OperationOther(operation)
	}
}
