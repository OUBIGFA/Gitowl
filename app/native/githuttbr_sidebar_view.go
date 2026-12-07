package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/OUBIGFA/Gitowl/app/native/internal/backend"
	"github.com/OUBIGFA/Gitowl/app/native/internal/gitcli"
	"github.com/OUBIGFA/Gitowl/app/native/locales"
	"github.com/egoist/mygo/ui"
)

const workbenchRailWidth float32 = 248

// githuttbrSidebarView renders the left workbench rail with a native [Git | Files]
// segmented switch, unified section filter, hierarchical local branches, remotes,
// tags, stashes, worktrees, submodules, and the anchored Actions/Settings footer.
func (a *app) githuttbrSidebarView(c *ui.Context, tx locales.Messages, colors workspaceColors) {
	t := c.Theme()
	bar := c.TitleBar()
	ui.Column(c.Key("wb-sidebar")).Fill().Background(colors.rail).Children(func() {
		// Brand header aligned with the top repository tab bar.
		ui.Row(c.Key("wb-brand-header")).Height(max(48, bar.Height)).Shrink(0).
			Padding(0, 12, 0, 16+bar.Left).AlignItems(ui.Center).Gap(8).DragWindow().
			BorderWidth(0, 0, 1, 0).BorderColor(colors.hairline).Children(func() {
			if a.logo != nil {
				ui.Image(c, a.logo).Size(24, 24).Fit(ui.Contain).Label(tx.AppName()).Shrink(0)
			}
			ui.Text(c, tx.AppName()).FontSize(t.Rem(16.0 / textBody)).FontWeight(600).NoWrap().Grow(1).MinWidth(0)
		})

		if a.repo == nil {
			ui.Column(c).Grow(1).MinHeight(0).Padding(12, 12, 0, 12).Gap(8).Children(func() {
				quietButton(c.Key("open-repository"), tx.OpenRepository(), "plus").Height(controlHeight).
					Padding(4, 8).FillWidth().Justify(ui.Start).Disabled(!a.ready || a.savingVersion).OnClick(a.showOpen)
				a.coreProjectList(c, tx, colors)
			})
		} else {
			// Mode switch: Projects and Files for everyone, plus the Git
			// reference tree while the professional workbench is expanded.
			modes := []int{wbSidebarProjects, wbSidebarFiles}
			labels := []string{tx.Projects(), wbLabel(c, "workbench.sidebarFiles")}
			if a.wb.proOpen {
				modes = []int{wbSidebarProjects, wbSidebarGit, wbSidebarFiles}
				labels = []string{tx.Projects(), wbLabel(c, "workbench.sidebarGit"), wbLabel(c, "workbench.sidebarFiles")}
			}
			segment := 0
			for i, mode := range modes {
				if mode == a.wb.sidebarMode {
					segment = i
				}
			}
			a.wb.sidebarMode = modes[segment]
			ui.Column(c.Key("wb-sidebar-top")).FillWidth().Shrink(0).Padding(12, 12, 8, 12).Gap(8).Children(func() {
				// The radio segments apply a click while they are built.
				workspaceSegmented(c.Key("wb-sidebar-mode"), &segment, labels...).
					FillWidth().Label(wbLabel(c, "workbench.sidebarView"))
				a.wb.sidebarMode = modes[segment]
				if a.wb.sidebarMode == wbSidebarGit {
					ui.TextInput(c.Key("wb-sidebar-filter"), &a.wb.sidebarFilter).
						FillWidth().Height(compactHeight).Padding(4, 8).
						Placeholder(wbLabel(c, "workbench.filterSections")).
						Label(wbLabel(c, "workbench.filterSections"))
				}
			})

			switch a.wb.sidebarMode {
			case wbSidebarGit:
				a.renderGitSidebarSections(c, tx, colors)
			case wbSidebarFiles:
				ui.Column(c.Key("wb-sidebar-files")).Grow(1).MinHeight(0).FillWidth().Padding(0, 12, 0, 12).Children(func() {
					a.notebookRail(c, tx, colors)
				})
			default:
				ui.Column(c.Key("wb-sidebar-projects")).Grow(1).MinHeight(0).FillWidth().Padding(0, 12, 0, 12).Children(func() {
					a.coreProjectList(c, tx, colors)
				})
			}
		}

		// Footer anchored to the bottom of the rail.
		ui.Row(c.Key("wb-sidebar-footer")).FillWidth().Shrink(0).Padding(8, 12).Gap(4).
			AlignItems(ui.Center).BorderWidth(1, 0, 0, 0).BorderColor(colors.hairline).Children(func() {
			quietButton(c.Key("wb-rail-palette"), wbLabel(c, "workbench.commandPalette"), "search").
				Height(controlHeight).Padding(4, 8).Grow(1).MinWidth(0).Justify(ui.Start).
				OnClick(func() {
					a.wb.paletteOpen = true
					a.wb.paletteQuery = ""
					a.wb.paletteIndex = 0
				})
			iconButton(c.Key("settings"), tx.Settings(), "settings").
				Size(controlHeight, controlHeight).Padding(8).
				OnClick(func() { a.showSettings(settingsInterface) })
		})
	})
}

func (a *app) renderGitSidebarSections(c *ui.Context, tx locales.Messages, colors workspaceColors) {
	t := c.Theme()
	snap := a.wb.graphSnap
	filter := strings.TrimSpace(a.wb.sidebarFilter)
	lowerFilter := strings.ToLower(filter)

	ui.Scroll(c.Key("wb-git-sections")).Grow(1).MinHeight(0).FillWidth().Children(func() {
		ui.Column(c).FillWidth().Padding(4, 8, 16, 8).Gap(8).Children(func() {
			if snap == nil {
				ui.Text(c, tx.LoadingRepository()).FontSize(t.Rem(textSecondary/textBody)).TextColor(t.TextMuted).Padding(8, 8)
				return
			}

			// 1. Local Branches (hierarchical folder groups by '/').
			var totalLocal int
			for _, b := range snap.Graph.Branches {
				if !b.IsRemote {
					totalLocal++
				}
			}
			topBranches, branchGroups := groupLocalBranches(snap.Graph.Branches, filter)
			matchedLocal := len(topBranches)
			for _, g := range branchGroups {
				matchedLocal += len(g.Branches)
			}
			if filter == "" || matchedLocal > 0 {
				a.renderSidebarSectionHeader(c, "sec-local", wbLabel(c, "workbench.sectionLocal"),
					matchedLocal, totalLocal, filter != "", &a.wb.secLocalOpen,
					func() {
						a.wb.quickBranchStart = snap.Graph.CurrentBranch
						a.wb.quickBranchName = ""
						a.wb.quickBranchOpen = true
					})
				if a.wb.secLocalOpen || filter != "" {
					for _, br := range topBranches {
						a.renderSidebarBranchRow(c, br, br.Name, 0, colors)
					}
					for _, grp := range branchGroups {
						prefix := grp.Prefix
						collapsed := a.wb.collapsedPrefix[prefix] && filter == ""
						chev := "chevron-down"
						if collapsed {
							chev = "chevron-right"
						}
						folderRow := ui.ButtonBase(c.Key("brgrp:"+prefix)).FillWidth().Height(compactHeight).
							Padding(0, 8).Gap(4).AlignItems(ui.Center).Justify(ui.Start).Label(prefix)
						quietSurface(c, folderRow).Children(func() {
							ui.Icon(c, icons[chev]).FontSize(14).TextColor(t.TextMuted).Shrink(0)
							ui.Icon(c, icons["folder"]).FontSize(14).TextColor(t.TextMuted).Shrink(0)
							ui.Text(c, prefix).SingleLine().Grow(1).MinWidth(0).FontSize(t.Rem(textSecondary / textBody)).TextColor(t.TextMuted)
							countText(c, len(grp.Branches), t.TextMuted)
						}).OnClick(func() {
							a.wb.collapsedPrefix[prefix] = !a.wb.collapsedPrefix[prefix]
						})
						if !collapsed {
							for _, br := range grp.Branches {
								shortName := strings.TrimPrefix(br.Name, prefix+"/")
								a.renderSidebarBranchRow(c, br, shortName, 16, colors)
							}
						}
					}
				}
			}

			// 2. Remotes.
			var allRemotes, matchedRemotes []gitcli.GraphBranch
			for _, b := range snap.Graph.Branches {
				if !b.IsRemote {
					continue
				}
				allRemotes = append(allRemotes, b)
				if lowerFilter == "" || strings.Contains(strings.ToLower(b.Name), lowerFilter) {
					matchedRemotes = append(matchedRemotes, b)
				}
			}
			if filter == "" || len(matchedRemotes) > 0 {
				a.renderSidebarSectionHeader(c, "sec-remotes", wbLabel(c, "workbench.sectionRemotes"),
					len(matchedRemotes), len(allRemotes), filter != "", &a.wb.secRemotesOpen, nil)
				if a.wb.secRemotesOpen || filter != "" {
					for _, rb := range matchedRemotes {
						branch := rb
						row := ui.ButtonBase(c.Key("rbr:"+branch.Name)).FillWidth().Height(compactHeight).
							Padding(0, 8).Gap(8).AlignItems(ui.Center).Justify(ui.Start).Label(branch.Name)
						quietSurface(c, row).Children(func() {
							ui.Icon(c, icons["cloud-upload"]).FontSize(14).TextColor(t.TextMuted).Shrink(0)
							ui.Text(c, branch.Name).SingleLine().Grow(1).MinWidth(0).FontSize(t.Rem(textSecondary / textBody)).TextColor(t.TextMuted)
						}).OnClick(func() {
							a.wb.selectedKind = "commit"
							a.wb.selectedSHA = branch.Hash
							a.wb.inspectorOpen = true
							a.openWorkbenchPage(wbPageGraph)
						})
					}
				}
			}

			// 3. Tags.
			var matchedTags []gitcli.GraphTag
			for _, tag := range snap.Graph.Tags {
				if lowerFilter == "" || strings.Contains(strings.ToLower(tag.Name), lowerFilter) {
					matchedTags = append(matchedTags, tag)
				}
			}
			if filter == "" || len(matchedTags) > 0 {
				a.renderSidebarSectionHeader(c, "sec-tags", wbLabel(c, "workbench.sectionTags"),
					len(matchedTags), len(snap.Graph.Tags), filter != "", &a.wb.secTagsOpen,
					func() {
						a.wb.quickTagTarget = snap.Graph.HeadSHA
						a.wb.quickTagName = ""
						a.wb.quickTagMsg = ""
						a.wb.quickTagOpen = true
					})
				if a.wb.secTagsOpen || filter != "" {
					for _, tg := range matchedTags {
						tag := tg
						row := ui.ButtonBase(c.Key("tag:"+tag.Name)).FillWidth().Height(compactHeight).
							Padding(0, 8).Gap(8).AlignItems(ui.Center).Justify(ui.Start).Label(tag.Name)
						quietSurface(c, row).Children(func() {
							ui.Icon(c, icons["tag"]).FontSize(14).TextColor(t.Warning).Shrink(0)
							ui.Text(c, tag.Name).SingleLine().Grow(1).MinWidth(0).FontSize(t.Rem(textSecondary / textBody))
						}).OnClick(func() {
							a.wb.selectedKind = "commit"
							a.wb.selectedSHA = tag.Hash
							a.wb.inspectorOpen = true
							a.openWorkbenchPage(wbPageGraph)
						})
					}
				}
			}

			// 4. Stashes.
			var matchedStashes []gitcli.GraphStash
			for _, st := range snap.Graph.Stashes {
				if lowerFilter == "" || strings.Contains(strings.ToLower(st.Ref+" "+st.Message), lowerFilter) {
					matchedStashes = append(matchedStashes, st)
				}
			}
			if filter == "" || len(matchedStashes) > 0 {
				a.renderSidebarSectionHeader(c, "sec-stashes", wbLabel(c, "workbench.sectionStashes"),
					len(matchedStashes), len(snap.Graph.Stashes), filter != "", &a.wb.secStashesOpen,
					func() {
						a.wb.quickStashMsg = ""
						a.wb.quickStashOpen = true
					})
				if a.wb.secStashesOpen || filter != "" {
					for _, st := range matchedStashes {
						stash := st
						selected := a.wb.selectedKind == "stash" && a.wb.selectedStash == stash.Ref
						row := ui.ButtonBase(c.Key("st:"+stash.Ref)).FillWidth().Height(compactHeight).
							Padding(0, 8).Gap(8).AlignItems(ui.Center).Justify(ui.Start).Label(stash.Ref)
						quietSurface(c, row)
						if selected {
							row.Background(colors.selected)
						}
						row.Children(func() {
							ui.Icon(c, icons["history"]).FontSize(14).TextColor(t.TextMuted).Shrink(0)
							ui.Text(c, stash.Message).SingleLine().Grow(1).MinWidth(0).FontSize(t.Rem(textSecondary / textBody)).Tooltip(stash.Ref)
						}).OnClick(func() {
							a.wb.selectedKind = "stash"
							a.wb.selectedStash = stash.Ref
							a.wb.inspectorOpen = true
							a.openWorkbenchPage(wbPageGraph)
						})
					}
				}
			}

			// 5. Worktrees.
			var worktrees []backend.KernelWorkspaceWorktree
			if a.coreSnapshot != nil && a.coreSnapshot.Workspace != nil {
				for _, wt := range a.coreSnapshot.Workspace.Worktrees {
					if lowerFilter == "" || strings.Contains(strings.ToLower(wt.Name+" "+wt.Path), lowerFilter) {
						worktrees = append(worktrees, wt)
					}
				}
			}
			totalWT := 0
			if a.coreSnapshot != nil && a.coreSnapshot.Workspace != nil {
				totalWT = len(a.coreSnapshot.Workspace.Worktrees)
			}
			if (filter == "" && totalWT > 0) || len(worktrees) > 0 {
				a.renderSidebarSectionHeader(c, "sec-wt", wbLabel(c, "workbench.sectionWorktrees"),
					len(worktrees), totalWT, filter != "", &a.wb.secWorktreesOpen, nil)
				if a.wb.secWorktreesOpen || filter != "" {
					for _, wt := range worktrees {
						item := wt
						row := ui.ButtonBase(c.Key("wt:"+item.Path)).FillWidth().Height(compactHeight).
							Padding(0, 8).Gap(8).AlignItems(ui.Center).Justify(ui.Start).Label(item.Name).Tooltip(item.Path)
						quietSurface(c, row)
						if item.Current {
							row.Background(colors.selected)
						}
						row.Children(func() {
							ui.Icon(c, icons["folder-open"]).FontSize(14).TextColor(t.TextMuted).Shrink(0)
							ui.Text(c, item.Name).SingleLine().Grow(1).MinWidth(0).FontSize(t.Rem(textSecondary / textBody))
						}).OnClick(func() {
							a.openRepository(item.Path)
						})
					}
				}
			}

			// 6. Submodules.
			var matchedSub []gitcli.GraphSubmodule
			for _, sm := range snap.Graph.Submodules {
				if lowerFilter == "" || strings.Contains(strings.ToLower(sm.Path), lowerFilter) {
					matchedSub = append(matchedSub, sm)
				}
			}
			if (filter == "" && len(snap.Graph.Submodules) > 0) || len(matchedSub) > 0 {
				a.renderSidebarSectionHeader(c, "sec-sub", wbLabel(c, "workbench.sectionSubmodules"),
					len(matchedSub), len(snap.Graph.Submodules), filter != "", &a.wb.secSubmodOpen, nil)
				if a.wb.secSubmodOpen || filter != "" {
					for _, sm := range matchedSub {
						sub := sm
						ui.Row(c.Key("sub:"+sub.Path)).FillWidth().Height(compactHeight).Padding(0, 8).Gap(8).
							AlignItems(ui.Center).Children(func() {
							ui.Icon(c, icons["plug"]).FontSize(14).TextColor(t.TextMuted).Shrink(0)
							ui.Text(c, sub.Path).SingleLine().Grow(1).MinWidth(0).FontSize(t.Rem(textSecondary / textBody))
							ui.Text(c, sub.Status).FontSize(t.Rem(12.0 / textBody)).TextColor(t.TextMuted).Shrink(0)
						})
					}
				}
			}
		})
	})
}

func (a *app) renderSidebarSectionHeader(c *ui.Context, key, title string, matched, total int, filtering bool, open *bool, onAdd func()) {
	t := c.Theme()
	ui.Row(c.Key(key)).FillWidth().Height(compactHeight).Padding(0, 4).Gap(4).AlignItems(ui.Center).Children(func() {
		chev := "chevron-right"
		if *open || filtering {
			chev = "chevron-down"
		}
		toggle := ui.ButtonBase(c.Key(key+":toggle")).Grow(1).MinWidth(0).Height(compactHeight).
			Padding(0, 4).Gap(4).AlignItems(ui.Center).Justify(ui.Start).Label(title)
		quietSurface(c, toggle).Children(func() {
			ui.Icon(c, icons[chev]).FontSize(14).TextColor(t.TextMuted).Shrink(0)
			ui.Text(c, title).SingleLine().Grow(1).MinWidth(0).FontSize(t.Rem(12.0 / textBody)).FontWeight(600).TextColor(t.TextMuted)
			badge := fmt.Sprintf("%d", total)
			if filtering && matched != total {
				badge = fmt.Sprintf("%d/%d", matched, total)
			}
			ui.Text(c, badge).FontSize(t.Rem(12.0 / textBody)).FontFeatures("tnum").TextColor(t.TextMuted).Shrink(0)
		}).OnClick(func() { *open = !*open })
		if onAdd != nil {
			iconButton(c.Key(key+":add"), title, "plus").Size(24, 24).Padding(4).OnClick(onAdd)
		}
	})
}

func (a *app) renderSidebarBranchRow(c *ui.Context, br gitcli.GraphBranch, label string, indent float32, colors workspaceColors) {
	t := c.Theme()
	branch := br
	row := ui.ButtonBase(c.Key("lbr:"+branch.Name)).FillWidth().Height(compactHeight).
		Padding(0, 8, 0, 8+indent).Gap(8).AlignItems(ui.Center).Justify(ui.Start).Label(branch.Name).Tooltip(branch.Name)
	quietSurface(c, row)
	if branch.IsCurrent {
		row.Background(t.Accent.Alpha(0.12))
	}
	row.Children(func() {
		iconCol := t.TextMuted
		textCol := t.Text
		weight := 400
		if branch.IsCurrent {
			iconCol = t.Accent
			textCol = t.Accent
			weight = 600
		}
		ui.Icon(c, icons["git-branch"]).FontSize(14).TextColor(iconCol).Shrink(0)
		ui.Text(c, label).SingleLine().Grow(1).MinWidth(0).FontSize(t.Rem(textSecondary / textBody)).FontWeight(weight).TextColor(textCol)
		if branch.Ahead > 0 {
			ui.Text(c, fmt.Sprintf("↑%d", branch.Ahead)).FontSize(t.Rem(12.0 / textBody)).FontFeatures("tnum").TextColor(t.Accent).Shrink(0)
		}
		if branch.Behind > 0 {
			ui.Text(c, fmt.Sprintf("↓%d", branch.Behind)).FontSize(t.Rem(12.0 / textBody)).FontFeatures("tnum").TextColor(t.Warning).Shrink(0)
		}
	}).OnClick(func() {
		if branch.IsCurrent {
			a.wb.selectedKind = "commit"
			a.wb.selectedSHA = branch.Hash
			a.wb.inspectorOpen = true
			return
		}
		a.runGitHuttBrMutation(branch.Name, func(ctx context.Context, k *backend.Kernel, rp string) error {
			return k.CheckoutRef(ctx, rp, branch.Name)
		})
	})
}
