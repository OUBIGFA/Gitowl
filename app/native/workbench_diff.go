package main

import (
	"crypto/sha256"
	"fmt"
	"slices"

	"github.com/OUBIGFA/Gitowl/app/native/internal/backend"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// Navigate the actual MyGo hunks, preserving each side's selection/scroll and
// Git's original line identity. No second diff algorithm is used for buttons.
func (p *preview) navigateHunk(delta int) bool {
	if p == nil || len(p.patches) == 0 {
		return false
	}
	i := min(p.activePatch, len(p.patches)-1)
	state := p.patches[i].state
	hunk, _ := state.CurrentHunk()
	next := hunk + delta
	if next >= len(state.Hunks()) && i+1 < len(p.patches) {
		i++
		next = 0
	}
	if next < 0 && i > 0 {
		i--
		next = len(p.patches[i].state.Hunks()) - 1
	}
	state = p.patches[i].state
	if next < 0 || next >= len(state.Hunks()) {
		return false
	}
	p.activePatch = i
	state.GoToHunk(next)
	state.Focus()
	return true
}

func (a *app) diffFileStep(delta int) bool {
	if w := a.nativeWorkspace(); w != nil && w.Stash != nil && w.Stash.Selected {
		s := w.Stash
		if s.FileID == nil {
			return false
		}
		index := slices.IndexFunc(s.Files, func(f backend.KernelFile) bool { return f.ID == *s.FileID }) + delta
		if index < 0 || index >= len(s.Files) {
			return false
		}
		a.workspaceAction(backend.KernelWorkspaceAction{Type: "stash.file", SHA: s.SHA, FileID: s.Files[index].ID})
		return true
	}
	index, count := a.changeIndex, 0
	if a.status != nil {
		count = len(a.status.Files)
	}
	if a.tab == historyTab {
		index = a.commitFileIndex
		count = 0
		if a.changeset != nil {
			count = len(a.changeset.Files)
		}
	}
	index += delta
	if index < 0 || index >= count {
		return false
	}
	a.reviewFile(index)
	return true
}

func (a *app) diffNavigation(c *ui.Context) {
	ui.Row(c.Key("diff-navigation")).FillWidth().MinHeight(36).Shrink(0).AlignItems(ui.Center).Gap(4).Wrap().Padding(6, 0, 0, 0).Margin(8, 0, 0, 0).BorderWidth(1, 0, 0, 0).BorderColor(workspaceHairline(c)).Children(func() {
		notebookIcon(c, "previous-file", bookLabel(c, "PreviousFile"), "arrow-left", func() { a.diffFileStep(-1) }).Disabled(a.loadingDiff)
		notebookIcon(c, "next-file", bookLabel(c, "NextFile"), "chevron-right", func() { a.diffFileStep(1) }).Disabled(a.loadingDiff)
		p := a.preview
		if p == nil || len(p.patches) == 0 {
			return
		}
		ui.Spacer(c)
		notebookIcon(c, "previous-change", bookLabel(c, "PreviousChange"), "arrow-up", func() {
			if p.navigateHunk(-1) {
				a.patchList.list().ScrollIntoView(p.activePatch)
			}
		}).Disabled(a.loadingDiff)
		notebookIcon(c, "next-change", bookLabel(c, "NextChange"), "arrow-down", func() {
			if p.navigateHunk(1) {
				a.patchList.list().ScrollIntoView(p.activePatch)
			}
		}).Disabled(a.loadingDiff)
		state := p.patches[min(p.activePatch, len(p.patches)-1)].state
		i, _ := state.CurrentHunk()
		ui.Text(c, fmt.Sprintf("%d / %d", max(0, i+1), len(state.Hunks()))).TextColor(c.Theme().TextMuted).FontSize(c.Theme().Rem(textSecondary / textBody))
		ui.Spacer(c)
		notebookIcon(c, "pin-diff", bookLabel(c, "PinDiff"), "plus", a.pinCurrentDiff)
		notebookIcon(c, "find-diff", bookLabel(c, "Find"), "search", func() { state.Run(editor.Find) })
	})
}

// A pinned diff keeps its own immutable preview and native scroll state.
// Changing the selected file/history no longer replaces that reading context.
func (a *app) pinCurrentDiff() {
	file, revision, ok := a.currentFile()
	if !ok || a.preview == nil || len(a.preview.patches) == 0 {
		return
	}
	identity := a.corePreviewIdentity
	for _, patch := range a.preview.patches {
		identity += patch.state.Old.String() + "\x00" + patch.state.New.String()
	}
	key := fmt.Sprintf("%x", sha256.Sum256([]byte(identity)))
	p := a.notes()
	for _, doc := range p.docs {
		if doc.diffIdentity == key {
			p.current = doc
			a.backFromReview()
			return
		}
	}
	snapshot := &preview{kind: a.preview.kind}
	for _, patch := range a.preview.patches {
		state := &editor.DiffState{}
		state.SetPatch(patch.file)
		state.Layout = patch.state.Layout
		state.Wrap = patch.state.Wrap
		state.KeepScrollbars = true
		snapshot.patches = append(snapshot.patches, patchPreview{file: patch.file, state: state})
	}
	d := &notebookDocument{root: a.repo.Path, name: file.Path, sourceRevision: revision, readOnly: true, diff: snapshot, diffIdentity: key}
	p.docs = append(p.docs, d)
	p.current = d
	a.backFromReview()
}

func (a *app) pinnedDiffView(c *ui.Context, d *notebookDocument) {
	p := d.diff
	ui.Row(c.Key("pinned-tools")).FillWidth().Gap(4).Wrap().AlignItems(ui.Center).Children(func() {
		ui.Text(c, d.name).SingleLine().TruncateMiddle().Grow(1).MinWidth(0).TextColor(c.Theme().TextMuted)
		notebookIcon(c, "previous", bookLabel(c, "PreviousChange"), "arrow-up", func() { p.navigateHunk(-1) })
		notebookIcon(c, "next", bookLabel(c, "NextChange"), "arrow-down", func() { p.navigateHunk(1) })
		notebookIcon(c, "find", bookLabel(c, "Find"), "search", func() { p.patches[p.activePatch].state.Run(editor.Find) })
	})
	for i, patch := range p.patches {
		patch.state.LineSelection = false
		patch.state.OnGutterButton = nil
		patch.state.ContextMenu = nil
		patch.state.RenderSeparator = workspaceDiffSeparator
		patch.state.RenderAnnotation = nil
		patch.state.Annotations = nil
		patch.state.Font = ui.Font{Family: workspaceCodeFont(), Size: c.Theme().FontSize}
		patch.state.Theme = workspaceDiffTheme(c.Theme())
		editor.DiffView(c.Key(i), patch.state).Grow(1).FillWidth().MinHeight(0)
	}
}
