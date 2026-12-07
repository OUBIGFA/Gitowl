package main

import (
	"context"
	"fmt"
	"path"
	"strings"

	"github.com/OUBIGFA/Gitowl/app/native/internal/backend"
	"github.com/OUBIGFA/Gitowl/app/native/internal/gitcli"
	"github.com/OUBIGFA/Gitowl/app/native/locales"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

func (a *app) githuttbrInspectorView(c *ui.Context, tx locales.Messages, colors workspaceColors, inspWidth float32) {
	t := c.Theme()
	ui.Column(c.Key("wb-inspector")).Fill().MinWidth(0).Background(t.Background).
		BorderWidth(0, 0, 0, 1).BorderColor(colors.hairline).Children(func() {
		// Inspector header bar (36 DIP aligned with center page tabs).
		title := wbLabel(c, "workbench.wipTitle")
		switch a.wb.selectedKind {
		case "commit":
			title = wbLabel(c, "workbench.commitDetails")
		case "stash":
			title = wbLabel(c, "workbench.stashDetails")
		}
		ui.Row(c.Key("wb-inspector-header")).FillWidth().Height(controlHeight).Shrink(0).Padding(0, 12).Gap(8).
			AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(colors.hairline).Children(func() {
			ui.Text(c, title).FontWeight(600).SingleLine().Grow(1).MinWidth(0)
			if a.wb.selectedKind != "wip" {
				quietButton(c.Key("wb-back-wip"), wbLabel(c, "workbench.wipTitle"), "").Height(compactHeight).Padding(0, 8).
					OnClick(func() { a.wb.selectedKind = "wip" })
			}
			iconButton(c.Key("wb-close-inspector"), tx.Close(), "x").Size(compactHeight, compactHeight).Padding(8).
				OnClick(func() { a.wb.inspectorOpen = false })
		})

		switch a.wb.selectedKind {
		case "commit":
			a.renderCommitDetailsInspector(c, tx, colors)
		case "stash":
			a.renderStashDetailsInspector(c, tx, colors)
		default:
			a.renderWipComposerInspector(c, tx, colors, inspWidth)
		}
	})
}

func (a *app) renderWipComposerInspector(c *ui.Context, tx locales.Messages, colors workspaceColors, inspWidth float32) {
	t := c.Theme()
	_, winH := c.Size()
	compactH := winH < 680
	tightH := winH < 640
	narrowW := inspWidth < 340
	snap := a.wb.graphSnap
	var staged, unstaged, conflicted []gitcli.SplitFileStatus
	if snap != nil {
		staged = snap.Working.Staged
		unstaged = snap.Working.Unstaged
		conflicted = snap.Working.Conflicted
	}

	// Upper scrollable file staging sections.
	fileMinH := float32(136)
	if tightH {
		fileMinH = 84
	} else if compactH {
		fileMinH = 104
	}
	ui.Scroll(c.Key("wb-wip-files")).Grow(1).MinHeight(fileMinH).FillWidth().Children(func() {
		pad := float32(12)
		gap := float32(12)
		if compactH {
			pad = 8
			gap = 4
		}
		ui.Column(c).FillWidth().Padding(pad, 12, pad, 12).Gap(gap).Children(func() {
			if len(conflicted) > 0 {
				ui.Column(c.Key("wb-conflicted-sec")).FillWidth().Gap(4).Padding(8, 8).Radius(radiusControl).
					Background(t.Danger.Alpha(0.1)).BorderWidth(1).BorderColor(t.Danger.Alpha(0.35)).Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
						ui.Text(c, wbLabel(c, "workbench.conflictedFiles")).FontWeight(600).TextColor(t.Danger).Grow(1)
						countText(c, len(conflicted), t.Danger)
					})
					for _, cf := range conflicted {
						filePath := cf.Path
						row := ui.Row(c.Key("cf:" + filePath)).FillWidth().Height(compactHeight).Padding(0, 8).Gap(8).
							AlignItems(ui.Center).Radius(radiusControl).Cursor(ui.CursorPointer)
						if row.Hovered() {
							row.Background(t.SurfaceHover)
						}
						row.OnClick(func() { a.openConflict(filePath) })
						row.Children(func() {
							ui.Text(c, path.Base(filePath)).SingleLine().Grow(1).MinWidth(0).TextColor(t.Danger)
							ui.Text(c, "U").Font(workspaceCodeFont()).FontWeight(600).TextColor(t.Danger).Shrink(0)
						})
					}
				})
			}

			// Staged Changes section.
			ui.Column(c.Key("wb-staged-sec")).FillWidth().Gap(4).Children(func() {
				ui.Row(c).FillWidth().Height(compactHeight).AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Text(c, wbLabel(c, "workbench.stagedChanges")).FontSize(t.Rem(textSecondary/textBody)).FontWeight(600).TextColor(t.Text)
					countText(c, len(staged), t.Accent)
					ui.Spacer(c)
					if len(staged) > 0 {
						quietButton(c.Key("wb-unstage-all"), wbLabel(c, "workbench.unstageAll"), "").Height(compactHeight).Padding(0, 8).
							OnClick(func() {
								a.runGitHuttBrMutation(wbLabel(c, "workbench.unstageAll"), func(ctx context.Context, k *backend.Kernel, rp string) error {
									return k.UnstageAll(ctx, rp)
								})
							})
					}
				})
				for _, sf := range staged {
					file := sf
					a.renderStageFileRow(c, tx, file, true)
				}
			})

			// Unstaged Changes section.
			ui.Column(c.Key("wb-unstaged-sec")).FillWidth().Gap(4).Padding(8, 0, 0, 0).
				BorderWidth(1, 0, 0, 0).BorderColor(colors.hairline).Children(func() {
				ui.Row(c).FillWidth().Height(compactHeight).AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Text(c, wbLabel(c, "workbench.unstagedChanges")).FontSize(t.Rem(textSecondary/textBody)).FontWeight(600).TextColor(t.Text)
					countText(c, len(unstaged), t.TextMuted)
					ui.Spacer(c)
					if len(unstaged) > 0 {
						quietButton(c.Key("wb-stage-all"), wbLabel(c, "workbench.stageAll"), "").Height(compactHeight).Padding(0, 8).
							OnClick(func() {
								a.runGitHuttBrMutation(wbLabel(c, "workbench.stageAll"), func(ctx context.Context, k *backend.Kernel, rp string) error {
									return k.StageAll(ctx, rp)
								})
							})
					}
				})
				for _, uf := range unstaged {
					file := uf
					a.renderStageFileRow(c, tx, file, false)
				}
			})

			if len(staged) == 0 && len(unstaged) == 0 && len(conflicted) == 0 {
				ui.Text(c, tx.NoChanges()).TextColor(t.TextMuted).Padding(16, 0)
			}
		})
	})

	// Lower Commit Composer area (separated by crisp 1 DIP hairline, zero nested card box).
	compPad := float32(12)
	compGap := float32(8)
	if compactH {
		compPad = 8
		compGap = 4
	}
	ui.Column(c.Key("wb-composer")).FillWidth().Shrink(0).Padding(compPad, 12, compPad, 12).Gap(compGap).
		BorderWidth(1, 0, 0, 0).BorderColor(colors.hairline).Children(func() {
		// Single-row Gitmoji + Conventional commit type pills (hidden only when tightH + expanded description).
		if !(tightH && a.descriptionOpen) {
			ui.Row(c.Key("wb-cc-bar")).FillWidth().Height(24).Gap(4).AlignItems(ui.Center).Clip().Children(func() {
				gmAnchor := ui.ButtonBase(c.Key("wb-gitmoji-btn")).Height(24).Padding(0, 8).Radius(radiusPill).Label("Gitmoji")
				quietSurface(c, gmAnchor).Children(func() {
					ui.Text(c, "✨").FontSize(t.Rem(12.0 / textBody))
				}).OnClick(func() { a.wb.gitmojiOpen = !a.wb.gitmojiOpen })
				ui.Popover(c.Key("wb-gitmoji-pop"), gmAnchor, &a.wb.gitmojiOpen, func() {
					ui.Column(c).Width(240).Padding(8).Gap(4).Children(func() {
						for _, gm := range commonGitmojis {
							choice := gm
							row := ui.ButtonBase(c.Key("gm:" + choice.Code)).FillWidth().Height(compactHeight).Padding(0, 8).Gap(8).Justify(ui.Start)
							quietSurface(c, row).Children(func() {
								ui.Text(c, choice.Emoji).NoWrap()
								ui.Text(c, choice.Label).FontSize(t.Rem(textSecondary/textBody)).TextColor(t.Text)
								ui.Spacer(c)
								ui.Text(c, choice.Code).FontSize(t.Rem(12.0/textBody)).TextColor(t.TextMuted)
							}).OnClick(func() {
								a.commitSummary = applyGitmojiPrefix(a.commitSummary, choice.Emoji)
								a.wb.gitmojiOpen = false
								a.generationDraftEdited()
							})
						}
					})
				})
				shownTypes := conventionalTypes
				if narrowW && len(shownTypes) > 4 {
					shownTypes = shownTypes[:4]
				} else if inspWidth < 390 && len(shownTypes) > 5 {
					shownTypes = shownTypes[:5]
				}
				for _, cc := range shownTypes {
					ccType := cc
					btn := ui.ButtonBase(c.Key("cc:" + ccType)).Height(24).Padding(0, 8).Radius(radiusPill).Label(ccType)
					quietSurface(c, btn).Children(func() {
						ui.Text(c, ccType).FontSize(t.Rem(12.0/textBody)).TextColor(t.TextMuted).NoWrap()
					}).OnClick(func() {
						a.commitSummary = applyConventionalType(a.commitSummary, ccType)
						a.generationDraftEdited()
					})
				}
			})
		}

		// Subject input + 50/72 live character counter.
		subjLen := commitSubjectLength(a.commitSummary)
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			input := ui.TextInput(c.Key("wb-commit-summary"), &a.commitSummary).Placeholder(tx.CommitSummaryPlaceholder()).
				Label(tx.CommitSummary()).Height(actionHeight).Padding(8, 12).Grow(1).MinWidth(0).OnChange(a.generationDraftEdited)
			a.focusCoreCommitMessage(input)
			cntColor := t.TextMuted
			if subjLen > commitSubjectMax {
				cntColor = t.Danger
			} else if subjLen > commitSubjectIdeal {
				cntColor = t.Warning
			}
			ui.Text(c, fmt.Sprintf("%d/%d", subjLen, commitSubjectMax)).
				FontSize(t.Rem(12.0/textBody)).FontFeatures("tnum").TextColor(cntColor).Shrink(0)
		})

		// Live non-blocking commit linter hints.
		for idx, hint := range lintCommitMessage(a.commitSummary, a.commitDescription) {
			col := t.Warning
			if hint.Level == "error" {
				col = t.Danger
			}
			ui.Text(c.Key(fmt.Sprintf("lint:%d", idx)), wbLabel(c, hint.LabelKey)).FontSize(t.Rem(12.0/textBody)).TextColor(col)
		}

		// Optional description disclosure + amend toggle. A narrow inspector
		// wraps the toggle to its own line instead of clipping its label.
		descRow := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8)
		if narrowW {
			descRow.Wrap()
		}
		descRow.Children(func() {
			chev := "chevron-right"
			if a.descriptionOpen {
				chev = "chevron-down"
			}
			quietButton(c.Key("wb-desc-toggle"), tx.CommitDescription(), chev).Height(compactHeight).Padding(0, 8).
				OnClick(func() { a.descriptionOpen = !a.descriptionOpen })
			ui.Spacer(c)
			ui.Checkbox(c.Key("wb-amend"), &a.wb.composerAmend, wbLabel(c, "workbench.amendCommit"))
		})
		if a.descriptionOpen {
			descH := float32(76)
			if tightH {
				descH = 44
			} else if compactH {
				descH = 48
			}
			ui.TextArea(c.Key("wb-commit-desc"), &a.commitDescription).FillWidth().Height(descH).
				Placeholder(tx.DescriptionPlaceholder()).Label(tx.CommitDescription()).OnChange(a.generationDraftEdited)
		}

		// AI Generation + Single Brand-Purple Primary Commit button.
		a.nativeCommitStatus(c)
		a.generationErrors(c, tx)
		if a.saveActionErr != nil {
			ui.Text(c, tx.SaveActionPreferenceFailed()).Role(ui.RoleAlert).TextColor(t.Danger).Tooltip(a.saveActionErr.Error())
		}
		vm := a.nativeCommitView()
		saveAndPush := a.core != nil && (vm == nil || vm.Mode != "copilot") && a.windowPreferences.PushAfterCommit
		canCommit := strings.TrimSpace(a.commitSummary) != "" && (len(staged) > 0 || a.wb.composerAmend || len(a.included) > 0) && !a.savingVersion
		canCommit = canCommit && !a.opening && (a.coreSnapshot == nil || a.coreSnapshot.Selected == nil || !a.coreSnapshot.Selected.Refreshing)
		saveDisabled := !canCommit
		if saveAndPush && a.coreSnapshot != nil && a.coreSnapshot.Selected != nil {
			saveDisabled = saveDisabled || a.coreRemotePending || a.coreSnapshot.Selected.RemoteInProgress
		}
		commitLabel := tx.SaveVersion()
		if saveAndPush {
			commitLabel = tx.SaveVersionAndPush()
		}
		if a.core != nil && (vm == nil || vm.Mode != "copilot") {
			genRow := ui.Row(c.Key("wb-commit-gen-row")).FillWidth().Gap(4).AlignItems(ui.Center)
			if !tightH {
				genRow.Wrap()
			}
			genRow.Children(func() {
				a.coreGenerationMenu(c, tx)
				ui.Spacer(c)
				quietButton(c.Key("wb-ai-gen"), tx.GenerateMessageShort(), "bot").Height(compactHeight).Padding(0, 8).
					Label(tx.GenerateMessage()).Tooltip(tx.GenerateMessage()).
					Disabled(!a.generationActionEnabled()).OnClick(a.generateCoreMessage)
			})
		}
		ui.Row(c.Key("wb-commit-actions")).FillWidth().Gap(8).AlignItems(ui.Center).Justify(ui.End).Wrap().Children(func() {
			submitCommit := func() {
				msg := strings.TrimSpace(a.commitSummary)
				if desc := strings.TrimSpace(a.commitDescription); desc != "" {
					msg += "\n\n" + desc
				}
				amend := a.wb.composerAmend
				if !saveAndPush && (len(staged) > 0 || amend) {
					a.runGitHuttBrMutation(wbLabel(c, "workbench.commitStaged"), func(ctx context.Context, k *backend.Kernel, rp string) error {
						_, err := k.CommitStaged(ctx, rp, msg, amend)
						return err
					})
					a.commitSummary = ""
					a.commitDescription = ""
					a.wb.composerAmend = false
					a.generationDraftEdited()
				} else {
					a.saveVersion()
				}
			}
			var save ui.Element
			if a.core != nil && (vm == nil || vm.Mode != "copilot") {
				parts := ui.PrimarySplitButton(c.Key("save-version"), commitLabel)
				parts.Group.Height(actionHeight).Disabled(!canCommit)
				parts.Arrow.Label(tx.SaveOptions()).Tooltip(tx.SaveOptions()).PopoverMenuButton(func(m *ui.Menu) {
					if m.Item(tx.SaveVersion()).Radio(!a.windowPreferences.PushAfterCommit).Chosen() {
						a.selectSaveAction(false)
					}
					if m.Item(tx.SaveVersionAndPush()).Radio(a.windowPreferences.PushAfterCommit).Chosen() {
						a.selectSaveAction(true)
					}
				}, ui.PopoverMenuButtonOptions{At: ui.AnchorBottomEnd, Self: ui.AnchorTopEnd, Panel: func(panel ui.Element) {
					panel.MinWidth(0)
				}})
				save = parts.Button
			} else {
				save = ui.PrimaryButton(c.Key("save-version"), commitLabel)
			}
			save.Height(actionHeight).Padding(8, 16).FontWeight(600).Label(commitLabel).
				Disabled(saveDisabled).OnClick(submitCommit)
		})
	})
}

func (a *app) coreChangeFileID(filePath string) string {
	if a.coreSnapshot == nil || a.coreSnapshot.Selected == nil {
		return ""
	}
	for _, f := range a.coreSnapshot.Selected.Files {
		if f.Path == filePath {
			return f.ID
		}
	}
	return ""
}

func (a *app) renderStageFileRow(c *ui.Context, tx locales.Messages, file gitcli.SplitFileStatus, staged bool) {
	t := c.Theme()
	dir := path.Dir(file.Path)
	if dir == "." {
		dir = ""
	}
	row := ui.Row(c.Key(fmt.Sprintf("sf:%t:%s", staged, file.Path))).FillWidth().Height(controlHeight).Padding(0, 8).Gap(8).
		AlignItems(ui.Center).Radius(radiusControl).Cursor(ui.CursorPointer).Label(tx.OpenFile(file.Path))
	if row.Hovered() {
		row.Background(t.SurfaceHover)
	}
	if fileID := a.coreChangeFileID(file.Path); fileID != "" {
		a.fileContextMenu(c, row, fileID)
	}
	row.OnClick(func() { a.loadWorkingFileDiff(file.Path, staged) })
	row.Children(func() {
		badgeCol := t.TextMuted
		switch file.Status {
		case "A", "?":
			badgeCol = t.Success
		case "D":
			badgeCol = t.Danger
		case "M", "R":
			badgeCol = t.Warning
		}
		ui.Text(c, file.Status).Width(16).Shrink(0).Font(workspaceCodeFont()).FontWeight(600).
			FontSize(t.Rem(12.0/textBody)).TextColor(badgeCol)
		ui.Column(c).Grow(1).MinWidth(0).Children(func() {
			ui.Text(c, path.Base(file.Path)).SingleLine().FontSize(t.Rem(textSecondary / textBody))
			if dir != "" {
				ui.Text(c, dir).SingleLine().FontSize(t.Rem(12.0/textBody)).TextColor(t.TextMuted)
			}
		})
		actionLabel := wbLabel(c, "workbench.stageFile")
		actionIcon := "plus"
		if staged {
			actionLabel = wbLabel(c, "workbench.unstageFile")
			actionIcon = "x"
		}
		actBtn := iconButton(c.Key(fmt.Sprintf("sfa:%t:%s", staged, file.Path)), actionLabel, actionIcon).Size(compactHeight, compactHeight).Padding(8).
			Tooltip(actionLabel).OnClick(func() {
			target := []string{file.Path}
			if staged {
				a.runGitHuttBrMutation(actionLabel, func(ctx context.Context, k *backend.Kernel, rp string) error {
					return k.UnstageFiles(ctx, rp, target)
				})
			} else {
				a.runGitHuttBrMutation(actionLabel, func(ctx context.Context, k *backend.Kernel, rp string) error {
					return k.StageFiles(ctx, rp, target)
				})
			}
		})
		revealContextAction(row, actBtn)
	})
}

func (a *app) renderCommitDetailsInspector(c *ui.Context, tx locales.Messages, colors workspaceColors) {
	t := c.Theme()
	var commit *gitcli.GraphCommit
	if a.wb.graphSnap != nil {
		for i := range a.wb.graphSnap.Graph.Commits {
			if a.wb.graphSnap.Graph.Commits[i].Hash == a.wb.selectedSHA {
				commit = &a.wb.graphSnap.Graph.Commits[i]
				break
			}
		}
	}
	if commit == nil {
		emptyStateIcon(c, "history", wbLabel(c, "workbench.commitDetails"))
		return
	}
	cm := *commit
	ui.Scroll(c.Key("wb-commit-detail-scroll")).Grow(1).MinHeight(0).FillWidth().Children(func() {
		ui.Column(c).FillWidth().Padding(16, 16, 16, 16).Gap(12).Children(func() {
			ui.Text(c, emojifyCommitSubject(cm.Subject)).FontSize(t.Rem(16.0/textBody)).FontWeight(600)
			if len(cm.Refs) > 0 && a.wb.graphSnap != nil {
				ui.Row(c).FillWidth().Gap(4).Wrap().Children(func() {
					for _, g := range buildGraphRefGroups(cm.Refs, a.wb.graphSnap.Graph.Remotes) {
						renderRefPill(c, g.Label, g.Kind, g.HasRemote)
					}
				})
			}
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, cm.Author).FontSize(t.Rem(textSecondary/textBody)).FontWeight(500)
				ui.Spacer(c)
				ui.Text(c, cm.ShortHash).Font(workspaceCodeFont()).FontSize(t.Rem(13.0/textBody)).TextColor(t.TextMuted)
				iconButton(c.Key("wb-copy-sha"), wbLabel(c, "workbench.copySHA"), "copy").Size(compactHeight, compactHeight).Padding(8).
					OnClick(func() {
						_ = mygo.Clipboard.Write(transfer.New(transfer.NewItem(transfer.Bytes(transfer.Text, []byte(cm.Hash)))))
						a.wb.statusNotice = wbLabel(c, "workbench.copySHA") + ": " + cm.ShortHash
					})
			})
			if body := strings.TrimSpace(cm.Body); body != "" {
				ui.Text(c, body).FontSize(t.Rem(textSecondary/textBody)).TextColor(t.TextMuted)
			}
			if len(cm.Parents) > 0 {
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
					ui.Text(c, wbLabel(c, "workbench.parents")).FontSize(t.Rem(12.0/textBody)).FontWeight(600).TextColor(t.TextMuted)
					for _, parent := range cm.Parents {
						pHash := parent
						short := pHash
						if len(short) > 7 {
							short = short[:7]
						}
						quietButton(c.Key("par:" + pHash), short, "").Height(24).Padding(0, 8).
							OnClick(func() {
								a.wb.selectedKind = "commit"
								a.wb.selectedSHA = pHash
								a.syncSelectedCommitToCore(pHash)
							})
					}
				})
			}

			// Direct commit operations bar.
			ui.Row(c.Key("wb-commit-ops")).FillWidth().Gap(4).Wrap().Padding(8, 0).
				BorderWidth(1, 0, 1, 0).BorderColor(colors.hairline).Children(func() {
				quietButton(c.Key("op-branch"), wbLabel(c, "workbench.createBranchHere"), "git-branch").Height(32).Padding(0, 8).
					OnClick(func() {
						a.wb.quickBranchStart = cm.Hash
						a.wb.quickBranchName = ""
						a.wb.quickBranchOpen = true
					})
				quietButton(c.Key("op-tag"), wbLabel(c, "workbench.createTag"), "tag").Height(32).Padding(0, 8).
					OnClick(func() {
						a.wb.quickTagTarget = cm.Hash
						a.wb.quickTagName = ""
						a.wb.quickTagMsg = ""
						a.wb.quickTagOpen = true
					})
				quietButton(c.Key("op-cp"), wbLabel(c, "workbench.cherryPick"), "").Height(32).Padding(0, 8).
					OnClick(func() {
						a.runGitHuttBrMutation(wbLabel(c, "workbench.cherryPick"), func(ctx context.Context, k *backend.Kernel, rp string) error {
							return k.CherryPickCommit(ctx, rp, cm.Hash)
						})
					})
				quietButton(c.Key("op-rev"), wbLabel(c, "workbench.revertCommit"), "").Height(32).Padding(0, 8).
					OnClick(func() {
						a.runGitHuttBrMutation(wbLabel(c, "workbench.revertCommit"), func(ctx context.Context, k *backend.Kernel, rp string) error {
							return k.RevertCommit(ctx, rp, cm.Hash)
						})
					})
				quietButton(c.Key("op-reset"), wbLabel(c, "workbench.resetSoft"), "").Height(32).Padding(0, 8).
					OnClick(func() {
						a.runGitHuttBrMutation(wbLabel(c, "workbench.resetSoft"), func(ctx context.Context, k *backend.Kernel, rp string) error {
							return k.ResetSoft(ctx, rp, cm.Hash)
						})
					})
			})

			// Changed files in selected commit (from Core snapshot history files).
			if a.coreSnapshot != nil && a.coreSnapshot.Selected != nil && len(a.coreSnapshot.Selected.HistoryFiles) > 0 {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Text(c, wbLabel(c, "workbench.changedFiles")).FontSize(t.Rem(textSecondary/textBody)).FontWeight(600)
					countText(c, len(a.coreSnapshot.Selected.HistoryFiles), t.TextMuted)
				})
				for idx, hf := range a.coreSnapshot.Selected.HistoryFiles {
					file := hf
					fileIdx := idx
					row := ui.Row(c.Key("hf:" + file.ID)).FillWidth().Height(compactHeight).Padding(0, 8).Gap(8).
						AlignItems(ui.Center).Radius(radiusControl).Cursor(ui.CursorPointer)
					if row.Hovered() {
						row.Background(t.SurfaceHover)
					}
					row.OnClick(func() {
						a.selectCoreHistoryFileByID(file.ID, fileIdx)
						a.openWorkbenchPage(wbPageEditor)
					})
					row.Children(func() {
						ui.Text(c, path.Base(file.Path)).SingleLine().Grow(1).MinWidth(0).FontSize(t.Rem(textSecondary / textBody))
						ui.Text(c, fileStatus(tx, file.Status)).FontSize(t.Rem(12.0/textBody)).TextColor(t.TextMuted).Shrink(0)
					})
				}
			}
		})
	})
}

func (a *app) renderStashDetailsInspector(c *ui.Context, tx locales.Messages, colors workspaceColors) {
	t := c.Theme()
	var stash *gitcli.GraphStash
	if a.wb.graphSnap != nil {
		for i := range a.wb.graphSnap.Graph.Stashes {
			if a.wb.graphSnap.Graph.Stashes[i].Ref == a.wb.selectedStash {
				stash = &a.wb.graphSnap.Graph.Stashes[i]
				break
			}
		}
	}
	if stash == nil {
		emptyStateIcon(c, "history", wbLabel(c, "workbench.stashDetails"))
		return
	}
	st := *stash
	ui.Column(c.Key("wb-stash-details")).Fill().Padding(16).Gap(12).Children(func() {
		renderRefPill(c, st.Ref, "stash", false)
		ui.Text(c, st.Message).FontSize(t.Rem(16.0/textBody)).FontWeight(600)
		ui.Row(c).FillWidth().Gap(8).Wrap().Padding(8, 0).BorderWidth(1, 0, 1, 0).BorderColor(colors.hairline).Children(func() {
			quietButton(c.Key("st-apply"), wbLabel(c, "workbench.applyStash"), "").Height(36).Padding(0, 12).OnClick(func() {
				a.runGitHuttBrMutation(wbLabel(c, "workbench.applyStash"), func(ctx context.Context, k *backend.Kernel, rp string) error {
					return k.StashAction(ctx, rp, "apply", st.Ref, "")
				})
			})
			quietButton(c.Key("st-pop"), wbLabel(c, "workbench.popStash"), "").Height(36).Padding(0, 12).OnClick(func() {
				a.runGitHuttBrMutation(wbLabel(c, "workbench.popStash"), func(ctx context.Context, k *backend.Kernel, rp string) error {
					return k.StashAction(ctx, rp, "pop", st.Ref, "")
				})
				a.wb.selectedKind = "wip"
			})
			quietButton(c.Key("st-drop"), wbLabel(c, "workbench.dropStash"), "").Height(36).Padding(0, 12).TextColor(t.Danger).OnClick(func() {
				a.runGitHuttBrMutation(wbLabel(c, "workbench.dropStash"), func(ctx context.Context, k *backend.Kernel, rp string) error {
					return k.StashAction(ctx, rp, "drop", st.Ref, "")
				})
				a.wb.selectedKind = "wip"
			})
		})
	})
}
func (a *app) selectCoreHistoryFileByID(id string, index int) {
	if a.core == nil || a.coreSnapshot == nil || a.coreSnapshot.Selected == nil {
		return
	}
	a.commitFileIndex = index
	repo := a.coreSnapshot.Selected.Repository.KernelRepositoryReference
	core, ctx := a.core, a.ctx
	a.queueCore(nativeOperation{
		call: func() (backend.KernelResult, error) {
			return core.SelectHistoryFile(ctx, repo, id)
		},
	})
}
