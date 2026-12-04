package main

import (
	"errors"
	"path/filepath"

	"github.com/OUBIGFA/Gitowl/app/native/internal/backend"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

type notebookConflict struct {
	open, busy, saving bool
	confirmClose       bool
	pendingQuit        bool
	generation         uint64
	repository         backend.KernelRepositoryReference
	file               *backend.KernelConflictFile
	sides              [3]editor.State
	result             editor.State
	encoding           notebookEncoding
	err                error
	path               string
}

func (a *app) openConflict(path string) {
	ref, ok := a.coreReference()
	if !ok {
		return
	}
	state := &a.notebook.conflict
	state.open, state.busy = true, true
	state.generation++
	generation := state.generation
	state.repository = ref
	state.path = path
	state.file = nil
	state.err = nil
	core, ctx := a.core, a.ctx
	go func() {
		result, err := core.ReadConflict(ctx, ref, path)
		a.update(func() {
			if a.closed || state.generation != generation || !state.open {
				return
			}
			state.busy = false
			state.err = err
			if err != nil || result.ConflictFile == nil {
				return
			}
			file := result.ConflictFile
			for i, side := range [][]byte{file.Base.Content, file.Ours.Content, file.Theirs.Content} {
				text, _, err := decodeNotebookText(side)
				if err != nil {
					state.err = err
					return
				}
				state.sides[i] = editor.State{Buffer: editor.NewBuffer(text), ReadOnly: true, SoftWrap: true}
				state.sides[i].Buffer.SetLanguage(editor.LanguageFor(path))
			}
			text, encoding, err := decodeNotebookText(file.Working)
			if err != nil {
				state.err = err
				return
			}
			state.file = file
			state.encoding = encoding
			state.result = editor.State{Buffer: editor.NewBuffer(text)}
			state.result.Buffer.SetLanguage(editor.LanguageFor(path))
		})
	}()
}

func (a *app) saveConflict() {
	s := &a.notebook.conflict
	if s.file == nil || s.saving {
		return
	}
	if ref, ok := a.coreReference(); !ok || ref != s.repository {
		s.err = errors.New("repository changed; reopen the conflict")
		return
	}
	file := *s.file
	var output notebookDocument
	output.code = s.result
	output.encoding = s.encoding
	data := output.bytes()
	s.saving = true
	s.err = nil
	core, ctx, ref := a.core, a.ctx, s.repository
	a.runCoreTask(func() (backend.KernelResult, error) { return core.SaveConflict(ctx, ref, file, data) }, func(_ backend.KernelResult, err error) {
		s.saving = false
		s.err = err
		if err == nil {
			s.open = false
			s.file = nil
		}
	})
}

func (a *app) conflictDialog(c *ui.Context) {
	s := &a.notebook.conflict
	if !s.open {
		return
	}
	ui.Modal(c.Key("conflict-editor"), &s.open, func() {
		ui.Row(c).FillWidth().Gap(12).Children(func() {
			ui.Text(c, bookLabel(c, "ResolveConflict")).FontWeight(600)
			ui.Text(c, filepath.ToSlash(s.path)).SingleLine().TruncateMiddle().Grow(1).MinWidth(0)
			quietButton(c, bookLabel(c, "Close"), "").Disabled(s.saving).OnClick(func() {
				if s.file != nil && s.result.Buffer.Modified() {
					s.confirmClose = true
				} else {
					s.open = false
					s.generation++
				}
			})
		})
		if s.err != nil {
			showError(c, s.err.Error())
		}
		if s.busy {
			ui.Text(c, bookLabel(c, "LoadingHistory")).Busy(true)
			return
		}
		if s.file == nil {
			return
		}
		ui.Row(c).FillWidth().Height(180).Gap(12).Children(func() {
			keys := []string{"Base", "Ours", "Theirs"}
			if s.file.Operation == "rebase" {
				keys = []string{"Base", "RebaseOurs", "RebaseTheirs"}
			}
			for i, key := range keys {
				ui.Column(c.Key(i)).Grow(1).Basis(0).MinWidth(0).FillHeight().Gap(8).Children(func() {
					ui.Text(c, bookLabel(c, key)).FontWeight(500)
					editor.View(c.Key("side"), &s.sides[i]).FillWidth().Grow(1).MinHeight(0)
				})
			}
		})
		ui.Row(c).FillWidth().Gap(8).Children(func() {
			ui.Text(c, bookLabel(c, "MergeResult")).Grow(1).FontWeight(500)
			for i, key := range []string{"UseOurs", "UseTheirs"} {
				index := i + 1
				available := s.file.Ours.Exists
				if i == 1 {
					available = s.file.Theirs.Exists
				}
				quietButton(c, bookLabel(c, key), "").Disabled(s.saving || !available).OnClick(func() { s.result.Buffer.Set(s.sides[index].Buffer.String()) })
			}
		})
		editor.View(c.Key("merge-result"), &s.result).FillWidth().Height(220).Disabled(s.saving)
		ui.PrimaryButton(c, bookLabel(c, "SaveResolved")).AlignSelf(ui.End).Disabled(s.saving).OnClick(a.saveConflict)
	}).Width(1040).MaxWidthPercent(96).MaxHeightPercent(94).Padding(20).Gap(12)
	if !s.open && s.file != nil && (s.saving || s.result.Buffer.Modified()) {
		s.open = true
		s.confirmClose = !s.saving
	}
	if s.confirmClose {
		ui.Modal(c.Key("discard-conflict-result"), &s.confirmClose, func() {
			ui.Text(c, bookLabel(c, "Unsaved")).FontWeight(600)
			ui.Row(c).Gap(8).Children(func() {
				quietButton(c, bookLabel(c, "Cancel"), "").OnClick(func() { s.confirmClose = false; s.pendingQuit = false })
				quietButton(c, bookLabel(c, "Discard"), "").OnClick(func() {
					s.confirmClose = false
					s.file = nil
					s.open = false
					s.generation++
					quit := s.pendingQuit
					s.pendingQuit = false
					if quit && a.requestQuit != nil {
						a.requestQuit()
					}
				})
			})
		})
	}
}
