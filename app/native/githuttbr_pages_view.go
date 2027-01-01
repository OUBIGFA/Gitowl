package main

import (
	"context"
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/OUBIGFA/Gitowl/app/native/internal/backend"
	"github.com/OUBIGFA/Gitowl/app/native/internal/gitcli"
	"github.com/OUBIGFA/Gitowl/app/native/locales"
	"github.com/egoist/mygo/ui"
)

func workbenchPageMeta(c *ui.Context, page string) (icon, label string) {
	switch page {
	case wbPageGraph:
		return "git-branch", wbLabel(c, "workbench.tabGraph")
	case wbPageEditor:
		return "file-text", wbLabel(c, "workbench.tabEditor")
	case wbPageMission:
		return "server", wbLabel(c, "workbench.tabMissionControl")
	case wbPageRadar:
		return "shield-check", wbLabel(c, "workbench.tabConflictRadar")
	case wbPageCleanup:
		return "git-branch", wbLabel(c, "workbench.tabBranchCleanup")
	case wbPageCompare:
		return "file-code", wbLabel(c, "workbench.tabCompare")
	case wbPageTimeMachine:
		return "history", wbLabel(c, "workbench.tabTimeMachine")
	case wbPageAbsorb:
		return "arrow-down", wbLabel(c, "workbench.tabAbsorb")
	case wbPageSearch:
		return "search", wbLabel(c, "workbench.tabCodeSearch")
	case wbPageInsights:
		return "circle-check", wbLabel(c, "workbench.tabInsights")
	case wbPageMaintenance:
		return "settings", wbLabel(c, "workbench.tabMaintenance")
	default:
		return "git-branch", page
	}
}

// githuttbrCenterView renders the 40 DIP sub-page tab bar (Graph pinned +
// closeable dynamic tool/editor tabs) and the active center page content.
func (a *app) githuttbrCenterView(c *ui.Context, tx locales.Messages, colors workspaceColors, availWidth float32) {
	t := c.Theme()
	ui.Column(c.Key("wb-center")).Fill().MinWidth(0).MinHeight(0).Background(t.Background).Children(func() {
		// 36 DIP sub-page tab bar aligned with right inspector header.
		ui.Row(c.Key("wb-page-tabs")).FillWidth().Height(44).Shrink(0).Padding(0, 12).Gap(4).
			AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(colors.hairline).Children(func() {
			pages := append([]string{wbPageGraph}, a.wb.openPages...)
			if a.wb.activePage != "" && a.wb.activePage != wbPageGraph {
				found := false
				for _, p := range pages {
					if p == a.wb.activePage {
						found = true
						break
					}
				}
				if !found {
					pages = append(pages, a.wb.activePage)
				}
			}
			ui.ScrollHorizontal(c.Key("tool-tabs")).Grow(1).MinWidth(0).Height(40).Children(func() {
				ui.Row(c).Height(40).AlignItems(ui.Center).Gap(4).Children(func() {
					for _, p := range pages {
						page := p
						icon, label := workbenchPageMeta(c, page)
						active := a.wb.activePage == page
						tab := ui.Row(c.Key("ptab:"+page)).Height(compactHeight).Padding(0, 8).Gap(4).
							AlignItems(ui.Center).Radius(radiusControl).Cursor(ui.CursorPointer)
						if active {
							tab.Radius(0).Height(40).BorderWidth(0, 0, 2, 0).BorderColor(t.Accent)
						} else if tab.Hovered() {
							tab.Background(t.SurfaceHover)
						}
						tab.Children(func() {
							btn := ui.ButtonBase(c.Key("ptab-btn:"+page)).Height(compactHeight).Padding(0, 4).Gap(8).
								AlignItems(ui.Center).Label(label)
							if active {
								btn.TextColor(t.Text).FontWeight(600)
							} else {
								btn.TextColor(t.TextMuted)
							}
							btn.Children(func() {
								iconCol := t.TextMuted
								if active {
									iconCol = t.Accent
								}
								ui.Icon(c, icons[icon]).FontSize(14).TextColor(iconCol).Shrink(0)
								ui.Text(c, label).FontSize(t.Rem(textSecondary / textBody)).NoWrap()
							}).OnClick(func() { a.wb.activePage = page })
							if page != wbPageGraph {
								closeBtn := iconButton(c.Key("ptab-close:"+page), tx.Close(), "x").
									Size(24, 24).Padding(4).OnClick(func() { a.closeWorkbenchPage(page) })
								if !active {
									revealContextAction(tab, closeBtn)
								}
							}
						})
					}
					if a.wb.activePage != wbPageEditor && a.wb.activePage != wbPageMission && a.repo != nil {
						hasEditor := false
						for _, p := range pages {
							if p == wbPageEditor {
								hasEditor = true
								break
							}
						}
						if !hasEditor {
							quietButton(c.Key("wb-open-editor-quick"), wbLabel(c, "workbench.tabEditor"), "file-text").
								Height(compactHeight).Padding(0, 8).OnClick(func() { a.openWorkbenchPage(wbPageEditor) })
						}
					}
				})
			})
			if a.wb.activePage == wbPageGraph && a.repo != nil {
				if availWidth >= 480 {
					searchW := float32(180)
					if availWidth < 660 {
						searchW = 132
					}
					ui.TextInput(c.Key("wb-graph-search"), &a.wb.graphQuery).
						Width(searchW).Height(compactHeight).Padding(4, 8).
						Placeholder(wbLabel(c, "workbench.searchCommits")).
						Label(wbLabel(c, "workbench.searchCommits"))
				}
				focusLabel := wbLabel(c, "workbench.focusAll")
				switch a.wb.graphFocus {
				case graphFocusLinear:
					focusLabel = wbLabel(c, "workbench.focusLinear")
				case graphFocusHideMerged:
					focusLabel = wbLabel(c, "workbench.focusHideMerged")
				case graphFocusSolo:
					focusLabel = wbLabel(c, "workbench.focusSolo")
				}
				var focusAnchor ui.Element
				if availWidth < 520 {
					focusAnchor = iconButton(c.Key("wb-focus-btn"), focusLabel, "chevron-down").
						Size(compactHeight, compactHeight).Padding(8).OnClick(func() { a.wb.focusMenuOpen = !a.wb.focusMenuOpen })
				} else {
					focusAnchor = quietButton(c.Key("wb-focus-btn"), focusLabel, "chevron-down").
						Height(compactHeight).Padding(0, 8).OnClick(func() { a.wb.focusMenuOpen = !a.wb.focusMenuOpen })
				}
				ui.Popover(c.Key("wb-focus-popover"), focusAnchor, &a.wb.focusMenuOpen, func() {
					ui.Column(c).Width(200).Padding(8).Gap(4).Children(func() {
						modes := []struct {
							mode  graphFocusMode
							label string
						}{
							{graphFocusAll, wbLabel(c, "workbench.focusAll")},
							{graphFocusLinear, wbLabel(c, "workbench.focusLinear")},
							{graphFocusHideMerged, wbLabel(c, "workbench.focusHideMerged")},
							{graphFocusSolo, wbLabel(c, "workbench.focusSolo")},
						}
						for _, m := range modes {
							choice := m
							btn := quietButton(c.Key("fm:"+string(choice.mode)), choice.label, "").
								FillWidth().Height(compactHeight).Padding(0, 8).Justify(ui.Start)
							if a.wb.graphFocus == choice.mode {
								btn.Background(colors.selected).FontWeight(600)
							}
							btn.OnClick(func() {
								a.wb.graphFocus = choice.mode
								a.wb.focusMenuOpen = false
							})
						}
					})
				})
				iconButton(c.Key("wb-tb-refresh"), wbLabel(c, "workbench.refresh"), "refresh-cw").
					Size(compactHeight, compactHeight).Padding(8).OnClick(func() {
					a.refreshGitHuttBrGraph()
					if a.core == nil {
						a.refresh()
					}
				})
			}
		})

		// Active center page body.
		ui.Column(c.Key("wb-page-body:" + a.wb.activePage)).Grow(1).MinHeight(0).FillWidth().Children(func() {
			switch a.wb.activePage {
			case wbPageEditor:
				a.renderWorkbenchEditorPage(c, tx, colors, availWidth)
			case wbPageMission:
				a.renderMissionControlPage(c, tx, colors)
			case wbPageRadar:
				a.renderConflictRadarPage(c, tx, colors)
			case wbPageCleanup:
				a.renderBranchCleanupPage(c, tx, colors)
			case wbPageCompare:
				a.renderCompareRefsPage(c, tx, colors)
			case wbPageTimeMachine:
				a.renderTimeMachinePage(c, tx, colors)
			case wbPageAbsorb:
				a.renderAbsorbPage(c, tx, colors)
			case wbPageSearch:
				a.renderCodeSearchPage(c, tx, colors)
			case wbPageInsights:
				a.renderInsightsPage(c, tx, colors)
			case wbPageMaintenance:
				a.renderMaintenancePage(c, tx, colors)
			default:
				a.githuttbrGraphView(c, tx, colors, availWidth)
			}
		})
	})
}

func (a *app) renderWorkbenchEditorPage(c *ui.Context, tx locales.Messages, colors workspaceColors, availWidth float32) {
	t := c.Theme()
	if a.wb.diffPath != "" {
		ui.Column(c.Key("wb-working-diff")).Fill().Padding(16).Gap(12).Children(func() {
			ui.Row(c).FillWidth().Height(compactHeight).AlignItems(ui.Center).Gap(8).Children(func() {
				kind := wbLabel(c, "workbench.unstagedChanges")
				if a.wb.diffStaged {
					kind = wbLabel(c, "workbench.stagedChanges")
				}
				renderRefPill(c, kind, "head", false)
				ui.Text(c, a.wb.diffPath).FontWeight(600).SingleLine().Grow(1).MinWidth(0)
				quietButton(c.Key("wb-diff-open-file"), wbLabel(c, "workbench.openFile"), "file-text").
					Height(compactHeight).Padding(0, 8).OnClick(func() {
					p := a.wb.diffPath
					a.wb.diffPath = ""
					a.openNote(p)
				})
				quietButton(c.Key("wb-diff-clear"), tx.Close(), "x").
					Height(compactHeight).Padding(0, 8).OnClick(func() {
					a.wb.diffPath = ""
					a.wb.diffText = ""
				})
			})
			if a.wb.diffLoading {
				ui.Text(c, tx.LoadingRepository()).TextColor(t.TextMuted)
			} else if strings.TrimSpace(a.wb.diffText) == "" {
				emptyStateIcon(c, "file-text", tx.NoChanges())
			} else {
				diffCopy := a.wb.diffText
				ui.TextArea(c.Key("wb-working-diff-text"), &diffCopy).ReadOnly(true).FillWidth().Grow(1).MinHeight(0).
					Font(workspaceCodeFont()).FontSize(t.Rem(13.0 / textBody)).KeepScrollbars(true).Label(a.wb.diffPath)
			}
		})
		return
	}
	// Full Gitowl native ArcMD + Code editor + Diff review workbench.
	ui.Column(c.Key("wb-editor-host")).Fill().Children(func() {
		a.notebookView(c, tx, colors, max(float32(360), availWidth))
	})
}

func (a *app) renderMissionControlPage(c *ui.Context, tx locales.Messages, colors workspaceColors) {
	t := c.Theme()
	ui.Column(c.Key("wb-mc-page")).Fill().Padding(16, 20).Gap(12).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Text(c, wbLabel(c, "workbench.tabMissionControl")).FontSize(t.Rem(textHeading / textBody)).FontWeight(600).Grow(1)
			quietButton(c.Key("mc-refresh"), wbLabel(c, "workbench.refresh"), "refresh-cw").
				Height(controlHeight).Padding(0, 12).Disabled(a.wb.missionLoading).OnClick(a.loadMissionControl)
		})
		if a.wb.missionErr != "" {
			showError(c.Key("mc-err"), a.wb.missionErr)
		}
		report := a.wb.missionReport
		if report == nil {
			if a.wb.missionLoading {
				ui.Text(c, tx.LoadingRepository()).TextColor(t.TextMuted)
			} else {
				emptyStateIcon(c, "server", wbLabel(c, "workbench.emptyResults"))
			}
			return
		}

		// Urgency filter pills (worst-first triage).
		ui.Row(c.Key("mc-filters")).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			pills := []struct {
				key   string
				label string
				count int
				color ui.Color
			}{
				{"", wbLabel(c, "workbench.mcAll"), len(report.Entries), t.Text},
				{"blocked", wbLabel(c, "workbench.mcBlocked"), report.BlockedCount, t.Danger},
				{"sync", wbLabel(c, "workbench.mcSync"), report.SyncCount, t.Accent},
				{"dirty", wbLabel(c, "workbench.mcDirty"), report.DirtyCount, t.Warning},
				{"clean", wbLabel(c, "workbench.mcClean"), report.CleanCount, t.Success},
			}
			for _, pill := range pills {
				pl := pill
				active := a.wb.missionFilter == pl.key
				btn := ui.ButtonBase(c.Key("mcf:"+pl.key)).Height(compactHeight).Padding(0, 12).Gap(8).
					Radius(radiusPill).AlignItems(ui.Center).Label(pl.label)
				quietSurface(c, btn)
				if active {
					btn.Background(colors.selected).FontWeight(600)
				}
				btn.Children(func() {
					ui.Text(c, pl.label).FontSize(t.Rem(textSecondary / textBody))
					countText(c, pl.count, pl.color)
				}).OnClick(func() { a.wb.missionFilter = pl.key })
			}
		})

		ui.Scroll(c.Key("mc-list")).Grow(1).MinHeight(0).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Gap(4).Children(func() {
				now := time.Now()
				shown := 0
				for _, entry := range report.Entries {
					if a.wb.missionFilter != "" && entry.Urgency != a.wb.missionFilter {
						continue
					}
					shown++
					e := entry
					row := ui.Row(c.Key("mce:"+e.Path)).FillWidth().Height(48).Padding(0, 12).Gap(12).
						AlignItems(ui.Center).Radius(radiusControl).BorderWidth(0, 0, 1, 0).BorderColor(colors.hairline)
					if row.Hovered() {
						row.Background(t.SurfaceHover)
					}
					row.Children(func() {
						ui.Column(c).Width(200).Shrink(0).Children(func() {
							ui.Text(c, e.Name).FontWeight(600).SingleLine()
							ui.Text(c, e.Pulse.Branch).FontSize(t.Rem(12.0 / textBody)).TextColor(t.TextMuted).SingleLine()
						})
						ui.Row(c).Grow(1).MinWidth(0).Gap(8).AlignItems(ui.Center).Children(func() {
							if e.Pulse.MergeState != "" {
								renderRefPill(c, operationLabel(tx, e.Pulse.MergeState), "tag", false)
							}
							if e.Pulse.Conflicted > 0 {
								ui.Text(c, fmt.Sprintf("%s %d", wbLabel(c, "workbench.mcBlocked"), e.Pulse.Conflicted)).
									FontSize(t.Rem(12.0 / textBody)).FontWeight(600).TextColor(t.Danger)
							}
							if e.Pulse.Ahead > 0 || e.Pulse.Behind > 0 {
								ui.Text(c, fmt.Sprintf("↑%d ↓%d", e.Pulse.Ahead, e.Pulse.Behind)).
									FontSize(t.Rem(12.0 / textBody)).FontFeatures("tnum").TextColor(t.Accent)
							}
							dirty := e.Pulse.Staged + e.Pulse.Unstaged + e.Pulse.Untracked
							if dirty > 0 {
								ui.Text(c, fmt.Sprintf("%s %d", wbLabel(c, "workbench.mcDirty"), dirty)).
									FontSize(t.Rem(12.0 / textBody)).TextColor(t.Warning)
							}
							if e.Pulse.LatestTag != "" {
								renderRefPill(c, e.Pulse.LatestTag, "tag", false)
							}
						})
						if e.Pulse.LastCommitAt > 0 {
							ui.Text(c, formatShortRelativeTime(c.Locale(), e.Pulse.LastCommitAt, now)).
								Width(72).Shrink(0).FontSize(t.Rem(textSecondary / textBody)).TextColor(t.TextMuted)
						}
						quietButton(c.Key("mc-open:"+e.Path), wbLabel(c, "workbench.mcOpen"), "").
							Height(compactHeight).Padding(0, 12).OnClick(func() {
							a.wb.activePage = wbPageGraph
							if e.RepositoryID > 0 {
								a.selectCoreRepository(backend.KernelRepositoryReference{ID: e.RepositoryID, Path: e.Path})
							} else {
								a.openRepository(e.Path)
							}
						})
					})
				}
				if shown == 0 {
					emptyStateIcon(c, "server", wbLabel(c, "workbench.emptyResults"))
				}
			})
		})
	})
}

func (a *app) renderConflictRadarPage(c *ui.Context, tx locales.Messages, colors workspaceColors) {
	t := c.Theme()
	ui.Column(c.Key("wb-radar-page")).Fill().Padding(16, 20).Gap(12).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, wbLabel(c, "workbench.tabConflictRadar")).FontSize(t.Rem(textHeading / textBody)).FontWeight(600).Grow(1)
			ui.TextInput(c.Key("radar-base"), &a.wb.radarBase).Width(160).Height(controlHeight).Padding(4, 12).
				Placeholder("main").Label("Base")
			ui.PrimaryButton(c.Key("radar-scan"), wbLabel(c, "workbench.radarRun")).Height(controlHeight).Padding(0, 16).
				Disabled(a.wb.radarLoading).OnClick(a.loadConflictRadar)
		})
		if a.wb.radarErr != "" {
			showError(c.Key("radar-err"), a.wb.radarErr)
		}
		if a.wb.radarPreview == nil {
			if a.wb.radarLoading {
				ui.Text(c, tx.LoadingRepository()).TextColor(t.TextMuted)
			} else {
				emptyStateIcon(c, "shield-check", wbLabel(c, "workbench.radarRun"))
			}
			return
		}
		ui.Scroll(c.Key("radar-results")).Grow(1).MinHeight(0).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Gap(8).Children(func() {
				for _, entry := range a.wb.radarPreview.Entries {
					e := entry
					riskLabel := wbLabel(c, "workbench.radarSafe")
					riskCol := t.Success
					switch e.Risk {
					case gitcli.MergeRiskHigh:
						riskLabel = wbLabel(c, "workbench.radarHigh")
						riskCol = t.Danger
					case gitcli.MergeRiskMedium:
						riskLabel = wbLabel(c, "workbench.radarMedium")
						riskCol = t.Warning
					}
					selected := a.wb.radarBranch == e.Ref
					row := ui.Row(c.Key("rad:"+e.Ref)).FillWidth().Height(40).Padding(0, 12).Gap(12).
						AlignItems(ui.Center).Radius(radiusControl).Cursor(ui.CursorPointer)
					if selected {
						row.Background(colors.selected)
					} else if row.Hovered() {
						row.Background(t.SurfaceHover)
					}
					row.OnClick(func() { a.loadConflictRadarPair(e.Ref) })
					row.Children(func() {
						ui.Icon(c, icons["git-branch"]).FontSize(14).TextColor(t.TextMuted).Shrink(0)
						ui.Text(c, e.Ref).FontWeight(500).SingleLine().Grow(1).MinWidth(0)
						ui.Text(c, riskLabel).FontSize(t.Rem(12.0 / textBody)).FontWeight(600).TextColor(riskCol).Shrink(0)
						if e.ConflictCount > 0 {
							countText(c, e.ConflictCount, t.Danger)
						}
					})
				}
				if a.wb.radarPair != nil && len(a.wb.radarPair.Files) > 0 {
					ui.Column(c.Key("radar-pair-files")).FillWidth().Padding(12, 0, 0, 0).Gap(4).
						BorderWidth(1, 0, 0, 0).BorderColor(colors.hairline).Children(func() {
						ui.Text(c, fmt.Sprintf("%s → %s", a.wb.radarPair.Source, a.wb.radarPair.Target)).FontWeight(600)
						for _, rf := range a.wb.radarPair.Files {
							col := t.TextMuted
							if rf.Risk == gitcli.MergeRiskHigh {
								col = t.Danger
							} else if rf.BothTouched {
								col = t.Warning
							}
							ui.Row(c.Key("rpf:"+rf.Path)).FillWidth().Height(compactHeight).Padding(0, 8).Gap(8).AlignItems(ui.Center).Children(func() {
								ui.Text(c, rf.Path).SingleLine().Grow(1).MinWidth(0).FontSize(t.Rem(textSecondary / textBody)).TextColor(col)
								ui.Text(c, fmt.Sprintf("+%d −%d", rf.SourceAdded, rf.SourceDel)).
									FontSize(t.Rem(12.0 / textBody)).FontFeatures("tnum").TextColor(t.TextMuted).Shrink(0)
							})
						}
					})
				}
			})
		})
	})
}

func (a *app) renderBranchCleanupPage(c *ui.Context, tx locales.Messages, colors workspaceColors) {
	t := c.Theme()
	ui.Column(c.Key("wb-cleanup-page")).Fill().Padding(16, 20).Gap(12).Children(func() {
		selectedCount := 0
		for _, checked := range a.wb.cleanupChecked {
			if checked {
				selectedCount++
			}
		}
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, wbLabel(c, "workbench.tabBranchCleanup")).FontSize(t.Rem(textHeading / textBody)).FontWeight(600).Grow(1)
			quietButton(c.Key("cl-scan"), wbLabel(c, "workbench.cleanupScan"), "refresh-cw").
				Height(controlHeight).Padding(0, 12).Disabled(a.wb.cleanupLoading).OnClick(a.loadBranchCleanup)
			ui.PrimaryButton(c.Key("cl-delete"), fmt.Sprintf("%s (%d)", wbLabel(c, "workbench.cleanupDelete"), selectedCount)).
				Height(controlHeight).Padding(0, 16).Disabled(selectedCount == 0 || a.wb.cleanupScan == nil).OnClick(func() {
				var reqs []gitcli.BranchDeleteRequest
				for _, cand := range a.wb.cleanupScan.Candidates {
					if a.wb.cleanupChecked[cand.Name] {
						reqs = append(reqs, gitcli.BranchDeleteRequest{Name: cand.Name, SHA: cand.SHA, Force: !cand.Merged})
					}
				}
				a.runGitHuttBrMutation(wbLabel(c, "workbench.cleanupDelete"), func(ctx context.Context, k *backend.Kernel, rp string) error {
					_, err := k.ExecuteBranchCleanup(ctx, rp, reqs)
					return err
				})
				a.loadBranchCleanup()
			})
		})
		if a.wb.cleanupErr != "" {
			showError(c.Key("cl-err"), a.wb.cleanupErr)
		}
		if a.wb.cleanupScan == nil || len(a.wb.cleanupScan.Candidates) == 0 {
			emptyStateIcon(c, "git-branch", wbLabel(c, "workbench.emptyResults"))
			return
		}
		ui.Scroll(c.Key("cl-list")).Grow(1).MinHeight(0).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Gap(4).Children(func() {
				for _, cand := range a.wb.cleanupScan.Candidates {
					item := cand
					checked := a.wb.cleanupChecked[item.Name]
					ui.Row(c.Key("clb:"+item.Name)).FillWidth().Height(44).Padding(0, 12).Gap(12).
						AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(colors.hairline).Children(func() {
						ui.Checkbox(c.Key("clchk:"+item.Name), &checked, "").OnChange(func() {
							a.wb.cleanupChecked[item.Name] = checked
						})
						ui.Column(c).Grow(1).MinWidth(0).Children(func() {
							ui.Text(c, item.Name).FontWeight(500).SingleLine()
							ui.Text(c, item.Reason).FontSize(t.Rem(12.0 / textBody)).TextColor(t.TextMuted).SingleLine()
						})
						if item.Safe {
							ui.Text(c, wbLabel(c, "workbench.radarSafe")).FontSize(t.Rem(12.0 / textBody)).TextColor(t.Success).Shrink(0)
						} else {
							ui.Text(c, fmt.Sprintf("%d", item.UnmergedCount)).FontSize(t.Rem(12.0 / textBody)).TextColor(t.Warning).Shrink(0)
						}
					})
				}
			})
		})
	})
}

func (a *app) renderCompareRefsPage(c *ui.Context, tx locales.Messages, colors workspaceColors) {
	t := c.Theme()
	ui.Column(c.Key("wb-compare-page")).Fill().Padding(16, 20).Gap(12).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, wbLabel(c, "workbench.tabCompare")).FontSize(t.Rem(textHeading / textBody)).FontWeight(600).Grow(1)
			ui.TextInput(c.Key("cmp-base"), &a.wb.compareBase).Width(148).Height(controlHeight).Padding(4, 8).Placeholder("main").Label("Base")
			ui.Text(c, "→").TextColor(t.TextMuted)
			ui.TextInput(c.Key("cmp-head"), &a.wb.compareHead).Width(148).Height(controlHeight).Padding(4, 8).Placeholder("HEAD").Label("Head")
			ui.PrimaryButton(c.Key("cmp-run"), wbLabel(c, "workbench.compareRun")).Height(controlHeight).Padding(0, 16).
				Disabled(a.wb.compareLoading).OnClick(a.loadCompareRefs)
		})
		if a.wb.compareErr != "" {
			showError(c.Key("cmp-err"), a.wb.compareErr)
		}
		res := a.wb.compareResult
		if res == nil {
			emptyStateIcon(c, "file-code", wbLabel(c, "workbench.compareRun"))
			return
		}
		ui.Row(c).FillWidth().Gap(16).AlignItems(ui.Center).Children(func() {
			ui.Text(c, fmt.Sprintf("%s ... %s", res.Base, res.Head)).FontWeight(600)
			ui.Text(c, fmt.Sprintf("↑%d ↓%d", res.Ahead, res.Behind)).FontFeatures("tnum").TextColor(t.Accent)
			ui.Text(c, fmt.Sprintf("%d %s", len(res.Files), wbLabel(c, "workbench.changedFiles"))).TextColor(t.TextMuted)
		})
		ui.Row(c).Grow(1).MinHeight(0).FillWidth().Gap(12).Children(func() {
			ui.Scroll(c.Key("cmp-files")).Width(280).Shrink(0).FillHeight().
				BorderWidth(0, 1, 0, 0).BorderColor(colors.hairline).Children(func() {
				ui.Column(c).FillWidth().Padding(0, 8, 0, 0).Gap(4).Children(func() {
					for _, f := range res.Files {
						file := f
						active := a.wb.compareFile == file.Path
						row := ui.Row(c.Key("cmpf:"+file.Path)).FillWidth().Height(compactHeight).Padding(0, 8).Gap(8).
							AlignItems(ui.Center).Radius(radiusControl).Cursor(ui.CursorPointer)
						if active {
							row.Background(colors.selected)
						} else if row.Hovered() {
							row.Background(t.SurfaceHover)
						}
						row.OnClick(func() { a.loadCompareFileDiff(file.Path) })
						row.Children(func() {
							ui.Text(c, path.Base(file.Path)).SingleLine().Grow(1).MinWidth(0).FontSize(t.Rem(textSecondary / textBody))
							ui.Text(c, fmt.Sprintf("+%d −%d", file.Added, file.Deleted)).
								FontSize(t.Rem(12.0 / textBody)).FontFeatures("tnum").TextColor(t.TextMuted).Shrink(0)
						})
					}
				})
			})
			ui.Column(c).Grow(1).MinWidth(0).FillHeight().Children(func() {
				diffText := a.wb.compareDiff
				if strings.TrimSpace(diffText) == "" {
					emptyStateIcon(c, "file-code", wbLabel(c, "workbench.openDiff"))
				} else {
					ui.TextArea(c.Key("cmp-diff-view"), &diffText).ReadOnly(true).FillWidth().Grow(1).MinHeight(0).
						Font(workspaceCodeFont()).FontSize(t.Rem(13.0 / textBody)).KeepScrollbars(true).Label(a.wb.compareFile)
				}
			})
		})
	})
}

func (a *app) renderTimeMachinePage(c *ui.Context, tx locales.Messages, colors workspaceColors) {
	t := c.Theme()
	ui.Column(c.Key("wb-tm-page")).Fill().Padding(16, 20).Gap(12).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Text(c, wbLabel(c, "workbench.tabTimeMachine")).FontSize(t.Rem(textHeading / textBody)).FontWeight(600).Grow(1)
			workspaceSegmented(c.Key("tm-tabs"), &a.wb.tmTab,
				wbLabel(c, "workbench.reflogTab"), wbLabel(c, "workbench.snapshotsTab")).
				Label(wbLabel(c, "workbench.tabTimeMachine"))
			quietButton(c.Key("tm-capture"), wbLabel(c, "workbench.createSnapshot"), "plus").
				Height(controlHeight).Padding(0, 12).OnClick(func() {
				a.runGitHuttBrMutation(wbLabel(c, "workbench.createSnapshot"), func(ctx context.Context, k *backend.Kernel, rp string) error {
					_, err := k.CreateSnapshot(ctx, rp, "manual", "Manual snapshot")
					return err
				})
				a.loadTimeMachine()
			})
			iconButton(c.Key("tm-refresh"), wbLabel(c, "workbench.refresh"), "refresh-cw").
				Size(controlHeight, controlHeight).Padding(8).OnClick(a.loadTimeMachine)
		})
		if a.wb.tmErr != "" {
			showError(c.Key("tm-err"), a.wb.tmErr)
		}
		if len(a.wb.tmLocks) > 0 {
			ui.Row(c.Key("tm-locks")).FillWidth().Padding(8, 12).Gap(8).Radius(radiusControl).
				Background(t.Warning.Alpha(0.12)).AlignItems(ui.Center).Children(func() {
				lock := a.wb.tmLocks[0]
				ui.Text(c, lock.RelPath).Font(workspaceCodeFont()).Grow(1).MinWidth(0)
				quietButton(c.Key("tm-rm-lock"), wbLabel(c, "workbench.removeLock"), "x").
					Height(compactHeight).Padding(0, 12).OnClick(func() {
					a.runGitHuttBrMutation(wbLabel(c, "workbench.removeLock"), func(ctx context.Context, k *backend.Kernel, rp string) error {
						return k.RemoveLockFile(ctx, rp, lock.RelPath)
					})
					a.loadTimeMachine()
				})
			})
		}
		ui.Scroll(c.Key("tm-list")).Grow(1).MinHeight(0).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Gap(4).Children(func() {
				now := time.Now()
				if a.wb.tmTab == 0 {
					for idx, entry := range a.wb.tmReflog {
						e := entry
						ui.Row(c.Key(fmt.Sprintf("rf:%d:%s", idx, e.SHA))).FillWidth().Height(40).Padding(0, 12).Gap(12).
							AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(colors.hairline).Children(func() {
							ui.Text(c, e.Selector).Width(92).Shrink(0).Font(workspaceCodeFont()).FontSize(t.Rem(12.0 / textBody)).TextColor(t.Accent)
							ui.Text(c, e.Subject).SingleLine().Grow(1).MinWidth(0)
							ui.Text(c, formatShortRelativeTime(c.Locale(), e.Timestamp, now)).Width(72).Shrink(0).FontSize(t.Rem(textSecondary / textBody)).TextColor(t.TextMuted)
							quietButton(c.Key(fmt.Sprintf("rf-rst:%d", idx)), wbLabel(c, "workbench.resetSoft"), "").
								Height(compactHeight).Padding(0, 8).OnClick(func() {
								a.runGitHuttBrMutation(wbLabel(c, "workbench.resetSoft"), func(ctx context.Context, k *backend.Kernel, rp string) error {
									return k.ResetSoft(ctx, rp, e.SHA)
								})
							})
						})
					}
				} else {
					for _, snap := range a.wb.tmSnapshots {
						s := snap
						ui.Row(c.Key("sn:"+s.SHA)).FillWidth().Height(44).Padding(0, 12).Gap(12).
							AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(colors.hairline).Children(func() {
							ui.Column(c).Grow(1).MinWidth(0).Children(func() {
								ui.Text(c, s.Label).FontWeight(500).SingleLine()
								ui.Text(c, fmt.Sprintf("%s · %s", s.Kind, formatShortRelativeTime(c.Locale(), s.Timestamp, now))).
									FontSize(t.Rem(12.0 / textBody)).TextColor(t.TextMuted)
							})
							quietButton(c.Key("sn-rest:"+s.SHA), wbLabel(c, "workbench.restoreSnapshot"), "").
								Height(compactHeight).Padding(0, 12).OnClick(func() {
								a.runGitHuttBrMutation(wbLabel(c, "workbench.restoreSnapshot"), func(ctx context.Context, k *backend.Kernel, rp string) error {
									return k.RestoreSnapshot(ctx, rp, s.SHA, nil)
								})
							})
						})
					}
				}
			})
		})
	})
}

func (a *app) renderAbsorbPage(c *ui.Context, tx locales.Messages, colors workspaceColors) {
	t := c.Theme()
	ui.Column(c.Key("wb-absorb-page")).Fill().Padding(16, 20).Gap(12).Children(func() {
		matched := 0
		if a.wb.absorbPlan != nil {
			matched = a.wb.absorbPlan.MatchedCount
		}
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, wbLabel(c, "workbench.tabAbsorb")).FontSize(t.Rem(textHeading / textBody)).FontWeight(600).Grow(1)
			quietButton(c.Key("abs-plan"), wbLabel(c, "workbench.absorbPlan"), "refresh-cw").
				Height(controlHeight).Padding(0, 12).Disabled(a.wb.absorbLoading).OnClick(a.loadAbsorbPlan)
			ui.PrimaryButton(c.Key("abs-apply"), wbLabel(c, "workbench.absorbApply")).
				Height(controlHeight).Padding(0, 16).Disabled(matched == 0).OnClick(func() {
				a.runGitHuttBrMutation(wbLabel(c, "workbench.absorbApply"), func(ctx context.Context, k *backend.Kernel, rp string) error {
					res, err := k.ApplyAbsorb(ctx, rp, false)
					if err == nil {
						a.wb.absorbStatus = fmt.Sprintf("fixup! ×%d", res.CreatedCommits)
					}
					return err
				})
				a.loadAbsorbPlan()
			})
		})
		if a.wb.absorbErr != "" {
			showError(c.Key("abs-err"), a.wb.absorbErr)
		}
		if a.wb.absorbStatus != "" {
			ui.Text(c, a.wb.absorbStatus).TextColor(t.Success).FontWeight(500)
		}
		if a.wb.absorbPlan == nil || len(a.wb.absorbPlan.Hunks) == 0 {
			emptyStateIcon(c, "arrow-down", wbLabel(c, "workbench.emptyResults"))
			return
		}
		ui.Scroll(c.Key("abs-list")).Grow(1).MinHeight(0).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Gap(4).Children(func() {
				for idx, h := range a.wb.absorbPlan.Hunks {
					ui.Row(c.Key(fmt.Sprintf("absh:%d", idx))).FillWidth().Height(44).Padding(0, 12).Gap(12).
						AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(colors.hairline).Children(func() {
						ui.Column(c).Grow(1).MinWidth(0).Children(func() {
							ui.Text(c, h.Path).FontWeight(500).SingleLine()
							ui.Text(c, h.Header).Font(workspaceCodeFont()).FontSize(t.Rem(12.0 / textBody)).TextColor(t.TextMuted).SingleLine()
						})
						if h.TargetSHA != "" {
							short := h.TargetSHA
							if len(short) > 7 {
								short = short[:7]
							}
							ui.Text(c, fmt.Sprintf("→ %s %s", short, h.TargetSubj)).SingleLine().MaxWidth(260).
								FontSize(t.Rem(textSecondary / textBody)).TextColor(t.Accent)
						} else {
							ui.Text(c, h.Reason).FontSize(t.Rem(12.0 / textBody)).TextColor(t.TextMuted).Shrink(0)
						}
					})
				}
			})
		})
	})
}

func (a *app) renderCodeSearchPage(c *ui.Context, tx locales.Messages, colors workspaceColors) {
	t := c.Theme()
	ui.Column(c.Key("wb-search-page")).Fill().Padding(16, 20).Gap(12).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, wbLabel(c, "workbench.tabCodeSearch")).FontSize(t.Rem(textHeading / textBody)).FontWeight(600).Grow(1)
			workspaceSegmented(c.Key("srch-mode"), &a.wb.searchMode,
				wbLabel(c, "workbench.searchGrep"), wbLabel(c, "workbench.searchPickaxe")).
				Label(wbLabel(c, "workbench.tabCodeSearch"))
		})
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			if ui.TextInput(c.Key("srch-query"), &a.wb.searchQuery).Grow(1).MinWidth(0).Height(actionHeight).Padding(8, 12).
				Placeholder(wbLabel(c, "workbench.searchPlaceholder")).Label(wbLabel(c, "workbench.tabCodeSearch")).Submitted() {
				a.runCodeSearch()
			}
			ui.PrimaryButton(c.Key("srch-go"), wbLabel(c, "workbench.tabCodeSearch")).Height(actionHeight).Padding(0, 16).
				Disabled(a.wb.searchLoading || strings.TrimSpace(a.wb.searchQuery) == "").OnClick(a.runCodeSearch)
		})
		if a.wb.searchErr != "" {
			showError(c.Key("srch-err"), a.wb.searchErr)
		}
		if len(a.wb.searchHits) == 0 {
			emptyStateIcon(c, "search", wbLabel(c, "workbench.emptyResults"))
			return
		}
		ui.Scroll(c.Key("srch-list")).Grow(1).MinHeight(0).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Gap(4).Children(func() {
				for idx, hit := range a.wb.searchHits {
					h := hit
					row := ui.Row(c.Key(fmt.Sprintf("sh:%d", idx))).FillWidth().Height(40).Padding(0, 12).Gap(12).
						AlignItems(ui.Center).Radius(radiusControl).Cursor(ui.CursorPointer)
					if row.Hovered() {
						row.Background(t.SurfaceHover)
					}
					row.OnClick(func() {
						if h.Path != "" {
							a.wb.diffPath = ""
							a.openWorkbenchPage(wbPageEditor)
							a.openNote(h.Path)
						}
					})
					row.Children(func() {
						loc := h.Path
						if h.Line > 0 {
							loc = fmt.Sprintf("%s:%d", h.Path, h.Line)
						} else if h.Commit != "" {
							loc = fmt.Sprintf("%s · %s", h.Commit, h.Path)
						}
						ui.Text(c, loc).Width(240).Shrink(0).SingleLine().Font(workspaceCodeFont()).FontSize(t.Rem(12.0 / textBody)).TextColor(t.Accent)
						snippet := h.Text
						if snippet == "" {
							snippet = h.Subject
						}
						ui.Text(c, snippet).SingleLine().Grow(1).MinWidth(0).Font(workspaceCodeFont()).FontSize(t.Rem(12.0 / textBody)).TextColor(t.TextMuted)
					})
				}
			})
		})
	})
}

func (a *app) renderInsightsPage(c *ui.Context, tx locales.Messages, colors workspaceColors) {
	t := c.Theme()
	ui.Column(c.Key("wb-insights-page")).Fill().Padding(16, 20).Gap(12).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Text(c, wbLabel(c, "workbench.tabInsights")).FontSize(t.Rem(textHeading / textBody)).FontWeight(600).Grow(1)
			periodIdx := 1
			switch a.wb.insightsDays {
			case 30:
				periodIdx = 0
			case 365:
				periodIdx = 2
			}
			workspaceSegmented(c.Key("ins-days"), &periodIdx, "30d", "90d", "365d").Label(wbLabel(c, "workbench.tabInsights")).OnChange(func() {
				switch periodIdx {
				case 0:
					a.wb.insightsDays = 30
				case 2:
					a.wb.insightsDays = 365
				default:
					a.wb.insightsDays = 90
				}
				a.loadInsights()
			})
		})
		if a.wb.insightsErr != "" {
			showError(c.Key("ins-err"), a.wb.insightsErr)
		}
		rep := a.wb.insightsReport
		if rep == nil {
			emptyStateIcon(c, "circle-check", wbLabel(c, "workbench.emptyResults"))
			return
		}
		ui.Row(c).FillWidth().Gap(24).Padding(12, 0).BorderWidth(0, 0, 1, 0).BorderColor(colors.hairline).Children(func() {
			ui.Column(c).Gap(4).Children(func() {
				ui.Text(c, wbLabel(c, "workbench.insightsCommits")).FontSize(t.Rem(12.0 / textBody)).TextColor(t.TextMuted)
				ui.Text(c, fmt.Sprintf("%d", rep.TotalCommits)).FontSize(t.Rem(textHeading / textBody)).FontWeight(600).FontFeatures("tnum").TextColor(t.Accent)
			})
			ui.Column(c).Gap(4).Children(func() {
				ui.Text(c, wbLabel(c, "workbench.insightsContributors")).FontSize(t.Rem(12.0 / textBody)).TextColor(t.TextMuted)
				ui.Text(c, fmt.Sprintf("%d", len(rep.Contributors))).FontSize(t.Rem(textHeading / textBody)).FontWeight(600).FontFeatures("tnum")
			})
			ui.Column(c).Gap(4).Children(func() {
				ui.Text(c, wbLabel(c, "workbench.insightsHotspots")).FontSize(t.Rem(12.0 / textBody)).TextColor(t.TextMuted)
				ui.Text(c, fmt.Sprintf("%d", len(rep.Hotspots))).FontSize(t.Rem(textHeading / textBody)).FontWeight(600).FontFeatures("tnum")
			})
		})
		ui.Scroll(c.Key("ins-scroll")).Grow(1).MinHeight(0).FillWidth().Children(func() {
			ui.Row(c).FillWidth().Gap(24).Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Gap(8).Children(func() {
					ui.Text(c, wbLabel(c, "workbench.insightsContributors")).FontWeight(600)
					maxC := 1
					for _, ct := range rep.Contributors {
						if ct.Commits > maxC {
							maxC = ct.Commits
						}
					}
					for idx, ct := range rep.Contributors {
						if idx >= 12 {
							break
						}
						ui.Row(c.Key(fmt.Sprintf("ct:%d", idx))).FillWidth().Height(compactHeight).AlignItems(ui.Center).Gap(8).Children(func() {
							ui.Text(c, ct.Name).Width(140).Shrink(0).SingleLine().FontSize(t.Rem(textSecondary / textBody))
							ui.Progress(c, float64(ct.Commits)/float64(maxC)).Grow(1).Height(8).TextColor(t.Accent)
							ui.Text(c, fmt.Sprintf("%d", ct.Commits)).Width(40).Shrink(0).FontFeatures("tnum").TextColor(t.TextMuted)
						})
					}
				})
				ui.Column(c).Grow(1).MinWidth(0).Gap(8).Children(func() {
					ui.Text(c, wbLabel(c, "workbench.insightsHotspots")).FontWeight(600)
					for idx, hs := range rep.Hotspots {
						if idx >= 12 {
							break
						}
						ui.Row(c.Key(fmt.Sprintf("hs:%d", idx))).FillWidth().Height(compactHeight).AlignItems(ui.Center).Gap(8).Children(func() {
							ui.Text(c, hs.Path).Grow(1).MinWidth(0).SingleLine().Font(workspaceCodeFont()).FontSize(t.Rem(12.0 / textBody))
							countText(c, hs.Touches, t.Accent)
						})
					}
				})
			})
		})
	})
}

func (a *app) renderMaintenancePage(c *ui.Context, tx locales.Messages, colors workspaceColors) {
	t := c.Theme()
	ui.Column(c.Key("wb-maint-page")).Fill().Padding(16, 20).Gap(12).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, wbLabel(c, "workbench.tabMaintenance")).FontSize(t.Rem(textHeading / textBody)).FontWeight(600).Grow(1)
			quietButton(c.Key("mt-refresh"), wbLabel(c, "workbench.refresh"), "refresh-cw").
				Height(controlHeight).Padding(0, 12).OnClick(a.loadMaintenance)
		})
		if a.wb.maintErr != "" {
			showError(c.Key("mt-err"), a.wb.maintErr)
		}
		if st := a.wb.maintStats; st != nil {
			ui.Row(c).FillWidth().Gap(24).Padding(12, 0).BorderWidth(0, 0, 1, 0).BorderColor(colors.hairline).Children(func() {
				ui.Column(c).Gap(4).Children(func() {
					ui.Text(c, "Loose").FontSize(t.Rem(12.0 / textBody)).TextColor(t.TextMuted)
					ui.Text(c, fmt.Sprintf("%d (%s)", st.LooseCount, st.LooseSize)).FontWeight(600).FontFeatures("tnum")
				})
				ui.Column(c).Gap(4).Children(func() {
					ui.Text(c, "Packed").FontSize(t.Rem(12.0 / textBody)).TextColor(t.TextMuted)
					ui.Text(c, fmt.Sprintf("%d (%s)", st.PackedCount, st.PackSize)).FontWeight(600).FontFeatures("tnum")
				})
				ui.Column(c).Gap(4).Children(func() {
					ui.Text(c, "Packs").FontSize(t.Rem(12.0 / textBody)).TextColor(t.TextMuted)
					ui.Text(c, fmt.Sprintf("%d", st.PackFiles)).FontWeight(600).FontFeatures("tnum")
				})
			})
		}
		ui.Row(c).FillWidth().Gap(8).Children(func() {
			runMaint := func(task, label string) {
				a.runGitHuttBrMutation(label, func(ctx context.Context, k *backend.Kernel, rp string) error {
					out, err := k.RunMaintenance(ctx, rp, task)
					if err == nil {
						a.wb.maintOutput = out
					}
					return err
				})
				a.loadMaintenance()
			}
			ui.PrimaryButton(c.Key("mt-gc"), wbLabel(c, "workbench.maintRunGC")).Height(controlHeight).Padding(0, 16).
				OnClick(func() { runMaint("gc", wbLabel(c, "workbench.maintRunGC")) })
			quietButton(c.Key("mt-prune"), wbLabel(c, "workbench.maintRunPrune"), "").Height(controlHeight).Padding(0, 12).
				OnClick(func() { runMaint("prune", wbLabel(c, "workbench.maintRunPrune")) })
			quietButton(c.Key("mt-fsck"), wbLabel(c, "workbench.maintRunFsck"), "").Height(controlHeight).Padding(0, 12).
				OnClick(func() { runMaint("fsck", wbLabel(c, "workbench.maintRunFsck")) })
		})
		if out := strings.TrimSpace(a.wb.maintOutput); out != "" {
			ui.TextArea(c.Key("mt-output"), &out).ReadOnly(true).FillWidth().Grow(1).MinHeight(0).
				Font(workspaceCodeFont()).FontSize(t.Rem(12.0 / textBody)).Label(wbLabel(c, "workbench.tabMaintenance"))
		}
	})
}
