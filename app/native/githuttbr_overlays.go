package main

import (
	"context"
	"sort"
	"strings"

	"github.com/OUBIGFA/Gitowl/app/native/internal/backend"
	"github.com/OUBIGFA/Gitowl/app/native/locales"
	"github.com/egoist/mygo/ui"
)

type paletteItem struct {
	id       string
	icon     string
	title    string
	subtitle string
	score    int
	action   func()
}

// githuttbrOverlays renders the Command Palette (Ctrl+K), Quick Repository
// Switcher (Ctrl+J), and quick Create Branch / Create Tag / Create Stash dialogs.
func (a *app) githuttbrOverlays(c *ui.Context, tx locales.Messages) {
	a.renderCommandPaletteDialog(c, tx)
	a.renderRepoSwitcherDialog(c, tx)
	a.renderQuickGitDialogs(c, tx)
}

func (a *app) renderCommandPaletteDialog(c *ui.Context, tx locales.Messages) {
	if !a.wb.paletteOpen {
		return
	}
	t := c.Theme()
	var candidates []paletteItem
	addItem := func(id, icon, title, subtitle string, fn func()) {
		score := fuzzyMatchScore(a.wb.paletteQuery, title+" "+subtitle)
		if score >= 0 {
			candidates = append(candidates, paletteItem{id: id, icon: icon, title: title, subtitle: subtitle, score: score, action: fn})
		}
	}

	// Pages & tools.
	for _, page := range []string{
		wbPageGraph, wbPageEditor, wbPageMission, wbPageRadar, wbPageCleanup,
		wbPageCompare, wbPageTimeMachine, wbPageAbsorb, wbPageSearch, wbPageInsights, wbPageMaintenance,
	} {
		p := page
		icon, label := workbenchPageMeta(c, p)
		addItem("page:"+p, icon, label, "", func() { a.openWorkbenchPage(p) })
	}
	proKey := "workbench.proViewShow"
	if a.wb.proOpen {
		proKey = "workbench.proViewHide"
	}
	addItem("act:pro", "git-branch", wbLabel(c, proKey), wbLabel(c, "workbench.proView"), func() { a.setProWorkbench(!a.wb.proOpen) })
	addItem("act:branch", "git-branch", wbLabel(c, "workbench.toolbarBranch"), "", func() {
		a.wb.quickBranchName = ""
		a.wb.quickBranchOpen = true
	})
	addItem("act:tag", "tag", wbLabel(c, "workbench.createTag"), "", func() {
		a.wb.quickTagName = ""
		a.wb.quickTagOpen = true
	})
	addItem("act:stash", "history", wbLabel(c, "workbench.toolbarStash"), "", func() {
		a.wb.quickStashMsg = ""
		a.wb.quickStashOpen = true
	})
	addItem("act:settings", "settings", tx.Settings(), "", func() { a.showSettings(settingsInterface) })
	addItem("act:open", "folder-open", tx.OpenRepository(), "", a.showOpen)

	// Local branches from current graph snapshot.
	if a.wb.graphSnap != nil {
		for _, br := range a.wb.graphSnap.Graph.Branches {
			if br.IsRemote {
				continue
			}
			branch := br
			addItem("br:"+branch.Name, "git-branch", branch.Name, wbLabel(c, "workbench.sectionLocal"), func() {
				a.runGitHuttBrMutation(branch.Name, func(ctx context.Context, k *backend.Kernel, rp string) error {
					return k.CheckoutRef(ctx, rp, branch.Name)
				})
			})
		}
	}
	// Tracked repositories.
	if a.coreSnapshot != nil {
		for _, repo := range a.coreSnapshot.Repositories {
			r := repo
			addItem("repo:"+r.Path, "server", r.Name, r.Path, func() {
				a.wb.activePage = wbPageGraph
				a.selectCoreRepository(r.KernelRepositoryReference)
			})
		}
	}

	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].score > candidates[j].score })
	if len(candidates) > 30 {
		candidates = candidates[:30]
	}

	ui.DialogBase(c.Key("wb-palette-dialog"), &a.wb.paletteOpen, func(back, panel ui.Element) {
		back.Background(ui.RGBA(0, 0, 0, 0.3))
		workspaceDialogChrome(c, panel).Width(560).MaxWidthPercent(92).MaxHeightPercent(80).
			Padding(12).Gap(8).Label(wbLabel(c, "workbench.commandPalette"))
		if ui.TextInput(c.Key("wb-palette-input"), &a.wb.paletteQuery).FillWidth().Height(36).
			Padding(4, 12).Placeholder(wbLabel(c, "workbench.commandPlaceholder")).
			Label(wbLabel(c, "workbench.commandPalette")).AutoFocus().Submitted() {
			if len(candidates) > 0 {
				a.wb.paletteOpen = false
				candidates[0].action()
			}
		}
		ui.Scroll(c.Key("wb-palette-scroll")).FillWidth().MaxHeight(360).Children(func() {
			ui.Column(c).FillWidth().Gap(4).Children(func() {
				if len(candidates) == 0 {
					ui.Text(c, wbLabel(c, "workbench.emptyResults")).TextColor(t.TextMuted).Padding(12, 8)
					return
				}
				for index, item := range candidates {
					it := item
					row := ui.ButtonBase(c.Key("pal:"+it.id)).FillWidth().Height(controlHeight).
						Padding(0, 12).Gap(8).AlignItems(ui.Center).Justify(ui.Start).Label(it.title)
					quietSurface(c, row)
					if index == 0 {
						row.Background(workspaceColorsFor(c).selected)
					}
					row.Children(func() {
						ui.Icon(c, icons[it.icon]).FontSize(14).TextColor(t.TextMuted).Shrink(0)
						ui.Text(c, it.title).SingleLine().FontWeight(500).MinWidth(0).MaxWidth(360).Shrink(1).Tooltip(it.title)
						if it.subtitle != "" {
							ui.Text(c, it.subtitle).SingleLine().Grow(1).MinWidth(0).
								FontSize(t.Rem(12.0 / textBody)).TextColor(t.TextMuted)
						}
					}).OnClick(func() {
						a.wb.paletteOpen = false
						it.action()
					})
				}
			})
		})
	})
}

func (a *app) renderRepoSwitcherDialog(c *ui.Context, tx locales.Messages) {
	if !a.wb.repoSwitcherOpen {
		return
	}
	t := c.Theme()
	var matches []backend.KernelRepository
	if a.coreSnapshot != nil {
		for _, repo := range a.coreSnapshot.Repositories {
			if fuzzyMatchScore(a.wb.repoSwitcherQuery, repo.Name+" "+repo.Path) >= 0 {
				matches = append(matches, repo)
			}
		}
	}
	ui.DialogBase(c.Key("wb-repo-switcher"), &a.wb.repoSwitcherOpen, func(back, panel ui.Element) {
		back.Background(ui.RGBA(0, 0, 0, 0.3))
		workspaceDialogChrome(c, panel).Width(520).MaxWidthPercent(90).Padding(12).Gap(8).
			Label(wbLabel(c, "workbench.repoSwitcher"))
		if ui.TextInput(c.Key("wb-rs-input"), &a.wb.repoSwitcherQuery).FillWidth().Height(36).
			Padding(4, 12).Placeholder(wbLabel(c, "workbench.repoSwitcher")).
			Label(wbLabel(c, "workbench.repoSwitcher")).AutoFocus().Submitted() {
			if len(matches) > 0 {
				a.wb.repoSwitcherOpen = false
				a.wb.activePage = wbPageGraph
				a.selectCoreRepository(matches[0].KernelRepositoryReference)
			}
		}
		ui.Scroll(c.Key("wb-rs-scroll")).FillWidth().MaxHeight(320).Children(func() {
			ui.Column(c).FillWidth().Gap(4).Children(func() {
				if len(matches) == 0 {
					ui.Text(c, wbLabel(c, "workbench.emptyResults")).TextColor(t.TextMuted).Padding(12, 8)
				}
				for index, repo := range matches {
					r := repo
					row := ui.ButtonBase(c.Key("rs:"+r.Path)).FillWidth().Height(44).Padding(0, 12).Gap(8).
						AlignItems(ui.Center).Justify(ui.Start).Label(r.Name)
					quietSurface(c, row)
					if index == 0 {
						row.Background(workspaceColorsFor(c).selected)
					}
					row.Children(func() {
						ui.Column(c).Grow(1).MinWidth(0).Children(func() {
							ui.Text(c, r.Name).FontWeight(600).SingleLine()
							ui.Text(c, r.Path).FontSize(t.Rem(12.0 / textBody)).TextColor(t.TextMuted).SingleLine()
						})
					}).OnClick(func() {
						a.wb.repoSwitcherOpen = false
						a.wb.activePage = wbPageGraph
						a.selectCoreRepository(r.KernelRepositoryReference)
					})
				}
			})
		})
	})
}

func (a *app) renderQuickGitDialogs(c *ui.Context, tx locales.Messages) {
	if a.wb.quickBranchOpen {
		ui.DialogBase(c.Key("wb-quick-branch"), &a.wb.quickBranchOpen, func(back, panel ui.Element) {
			back.Background(ui.RGBA(0, 0, 0, 0.3))
			workspaceDialogChrome(c, panel).Width(440).MaxWidthPercent(90).Padding(20).Gap(12).
				Label(wbLabel(c, "workbench.toolbarBranch"))
			ui.Text(c, wbLabel(c, "workbench.toolbarBranch")).FontSize(c.Theme().Rem(textHeading / textBody)).FontWeight(600)
			submit := func() {
				name := strings.TrimSpace(a.wb.quickBranchName)
				if name == "" {
					return
				}
				start := a.wb.quickBranchStart
				a.wb.quickBranchOpen = false
				a.runGitHuttBrMutation(name, func(ctx context.Context, k *backend.Kernel, rp string) error {
					return k.CreateBranchAt(ctx, rp, name, start, true)
				})
			}
			if ui.TextInput(c.Key("qb-name"), &a.wb.quickBranchName).FillWidth().Height(actionHeight).Padding(4, 12).
				Placeholder(wbLabel(c, "workbench.newBranchName")).Label(wbLabel(c, "workbench.newBranchName")).AutoFocus().Submitted() {
				submit()
			}
			ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
				quietButton(c.Key("qb-cancel"), tx.Cancel(), "").OnClick(func() { a.wb.quickBranchOpen = false })
				ui.PrimaryButton(c.Key("qb-ok"), wbLabel(c, "workbench.toolbarBranch")).Height(actionHeight).Padding(0, 16).
					Disabled(strings.TrimSpace(a.wb.quickBranchName) == "").OnClick(submit)
			})
		})
	}

	if a.wb.quickTagOpen {
		ui.DialogBase(c.Key("wb-quick-tag"), &a.wb.quickTagOpen, func(back, panel ui.Element) {
			back.Background(ui.RGBA(0, 0, 0, 0.3))
			workspaceDialogChrome(c, panel).Width(440).MaxWidthPercent(90).Padding(20).Gap(12).
				Label(wbLabel(c, "workbench.createTag"))
			ui.Text(c, wbLabel(c, "workbench.createTag")).FontSize(c.Theme().Rem(textHeading / textBody)).FontWeight(600)
			submit := func() {
				name := strings.TrimSpace(a.wb.quickTagName)
				if name == "" {
					return
				}
				target := a.wb.quickTagTarget
				msg := strings.TrimSpace(a.wb.quickTagMsg)
				a.wb.quickTagOpen = false
				a.runGitHuttBrMutation(name, func(ctx context.Context, k *backend.Kernel, rp string) error {
					return k.CreateTag(ctx, rp, name, target, msg, msg != "")
				})
			}
			if ui.TextInput(c.Key("qt-name"), &a.wb.quickTagName).FillWidth().Height(actionHeight).Padding(4, 12).
				Placeholder(wbLabel(c, "workbench.newTagName")).Label(wbLabel(c, "workbench.newTagName")).AutoFocus().Submitted() {
				submit()
			}
			ui.TextInput(c.Key("qt-msg"), &a.wb.quickTagMsg).FillWidth().Height(actionHeight).Padding(4, 12).
				Placeholder(tx.DescriptionPlaceholder()).Label(tx.CommitDescription())
			ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
				quietButton(c.Key("qt-cancel"), tx.Cancel(), "").OnClick(func() { a.wb.quickTagOpen = false })
				ui.PrimaryButton(c.Key("qt-ok"), wbLabel(c, "workbench.createTag")).Height(actionHeight).Padding(0, 16).
					Disabled(strings.TrimSpace(a.wb.quickTagName) == "").OnClick(submit)
			})
		})
	}

	if a.wb.quickStashOpen {
		ui.DialogBase(c.Key("wb-quick-stash"), &a.wb.quickStashOpen, func(back, panel ui.Element) {
			back.Background(ui.RGBA(0, 0, 0, 0.3))
			workspaceDialogChrome(c, panel).Width(440).MaxWidthPercent(90).Padding(20).Gap(12).
				Label(wbLabel(c, "workbench.toolbarStash"))
			ui.Text(c, wbLabel(c, "workbench.toolbarStash")).FontSize(c.Theme().Rem(textHeading / textBody)).FontWeight(600)
			submit := func() {
				msg := strings.TrimSpace(a.wb.quickStashMsg)
				a.wb.quickStashOpen = false
				a.runGitHuttBrMutation(wbLabel(c, "workbench.toolbarStash"), func(ctx context.Context, k *backend.Kernel, rp string) error {
					return k.StashAction(ctx, rp, "push", "", msg)
				})
			}
			if ui.TextInput(c.Key("qs-msg"), &a.wb.quickStashMsg).FillWidth().Height(actionHeight).Padding(4, 12).
				Placeholder(wbLabel(c, "workbench.stashMessage")).Label(wbLabel(c, "workbench.stashMessage")).AutoFocus().Submitted() {
				submit()
			}
			ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
				quietButton(c.Key("qs-cancel"), tx.Cancel(), "").OnClick(func() { a.wb.quickStashOpen = false })
				ui.PrimaryButton(c.Key("qs-ok"), wbLabel(c, "workbench.toolbarStash")).Height(actionHeight).Padding(0, 16).
					OnClick(submit)
			})
		})
	}
}
