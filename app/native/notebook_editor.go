package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/OUBIGFA/Gitowl/app/native/internal/backend"
	"github.com/OUBIGFA/Gitowl/app/native/locales"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

type notebookFileHistory struct {
	open, busy bool
	generation uint64
	root, path string
	result     *backend.KernelFileInspection
	err        error
	list       nativeListState
}

func (d *notebookDocument) run(command editor.Command) {
	if d.rich != nil {
		if command == editor.Find || command == editor.FindReplace {
			d.rich.OpenFind(command == editor.FindReplace)
		}
		return
	}
	d.code.Run(command)
	// Find and GoTo own their input focus. Refocusing the code element here
	// steals the first typed query from the native search/line field.
	d.focus = command != editor.Find && command != editor.FindReplace && command != editor.GoToLine
}

func (a *app) notebookEditorActions(c *ui.Context, d *notebookDocument) {
	locale := c.Locale()
	label := func(key string) string { return locales.Catalog.Format(locale, "editor"+key, nil) }
	notebookIcon(c, "note-find", label("Find"), "search", func() { d.run(editor.Find) })
	notebookIcon(c, "note-actions", label("Options"), "ellipsis", nil).PopoverMenuButton(func(m *ui.Menu) {
		if m.Item(label("Find")).Chosen() {
			d.run(editor.Find)
		}
		if m.Item(label("Replace")).Disabled(d.readOnly).Chosen() {
			d.run(editor.FindReplace)
		}
		if m.Item(label("GoToLine")).Disabled(d.rich != nil).Chosen() {
			d.run(editor.GoToLine)
		}
		if m.Item(locales.In(locale).WrapLines()).Checked(d.code.SoftWrap).Disabled(d.rich != nil).Chosen() {
			d.code.SoftWrap = !d.code.SoftWrap
		}
		m.Separator()
		if m.Item(label("ToggleBookmark")).Disabled(d.rich != nil).Chosen() {
			d.toggleBookmark()
		}
		if m.Item(label("NextBookmark")).Disabled(d.rich != nil || len(d.bookmarks) == 0).Chosen() {
			d.nextBookmark()
		}
		if m.Item(label("RevertChange")).Disabled(d.rich != nil || d.gitBase == nil || d.readOnly).Chosen() {
			d.run(editor.RevertHunk)
		}
		m.Separator()
		if m.Item(label("History")).Chosen() {
			a.inspectNote(d, "history", "")
		}
		if m.Item(label("Blame")).Chosen() {
			a.inspectNote(d, "blame", d.sourceRevision)
		}
		if m.Item(label("Reload")).Disabled(d.readOnly || d.saving).Chosen() {
			if d.dirty() {
				a.notebook.reload = d
			} else {
				a.reloadNote(d)
			}
		}
	})
}

func (d *notebookDocument) toggleBookmark() {
	line := d.code.CursorPos().Line
	if i := slices.IndexFunc(d.bookmarks, func(mark *editor.State) bool { return mark.CursorPos().Line == line }); i >= 0 {
		d.bookmarks = slices.Delete(d.bookmarks, i, i+1)
	} else {
		// A second native state on the same buffer keeps this caret anchored
		// through edits/undo using MyGo's own edit log, without a copied mapper.
		mark := &editor.State{Buffer: d.code.Buffer}
		mark.GoTo(editor.Pos{Line: line})
		d.bookmarks = append(d.bookmarks, mark)
	}
}
func (d *notebookDocument) nextBookmark() {
	if len(d.bookmarks) == 0 {
		return
	}
	line := d.code.CursorPos().Line
	slices.SortFunc(d.bookmarks, func(a, b *editor.State) int { return a.CursorPos().Line - b.CursorPos().Line })
	next := d.bookmarks[0].CursorPos().Line
	for _, mark := range d.bookmarks {
		if candidate := mark.CursorPos().Line; candidate > line {
			next = candidate
			break
		}
	}
	d.code.GoTo(editor.Pos{Line: next})
	d.focus = true
}

func (a *app) notebookCodeView(c *ui.Context, d *notebookDocument) {
	if !d.readOnly && a.coreSnapshot != nil && a.coreSnapshot.Core == "gitowl/native" && a.coreSnapshot.Selected != nil {
		head := ""
		if sha := a.coreSnapshot.Selected.HeadSHA; sha != nil {
			head = *sha
		}
		if !d.baseLoading && (!d.baseLoaded || d.baseRevision != head) {
			a.loadNoteBase(d, head)
		}
	}
	d.code.ReadOnly = d.readOnly
	d.code.Font = ui.Font{Family: workspaceCodeFont(), Size: c.Theme().FontSize}
	d.code.KeepScrollbars = true
	if a.coreSnapshot != nil && a.coreSnapshot.Appearance != nil {
		d.code.TabSize = a.coreSnapshot.Appearance.TabSize
	}
	d.code.GutterMarks = nil
	for _, mark := range d.bookmarks {
		d.code.GutterMarks = append(d.code.GutterMarks, editor.GutterMark{Line: mark.CursorPos().Line, Color: c.Theme().Accent})
	}
	element := editor.View(c.Key(d.key()), &d.code).Grow(1).FillWidth().MinHeight(0)
	if d.focus {
		element.Focus()
		d.focus = false
	}
	// F3 belongs to MyGo's FindNext/FindPrevious bindings. Bookmarks use F2
	// so searching never changes the document's navigation markers.
	if element.Shortcut(ui.Cmd, ui.KeyF2) {
		d.toggleBookmark()
	}
	if element.Shortcut(0, ui.KeyF2) {
		d.nextBookmark()
	}
	position := d.code.CursorPos()
	ui.Row(c.Key("editor-status")).FillWidth().Height(24).Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Text(c, fmt.Sprintf("%d:%d", position.Line+1, position.Col+1)).FontSize(c.Theme().Rem(textSecondary / textBody)).TextColor(c.Theme().TextMuted)
		if language := d.code.Buffer.Language(); language != nil {
			ui.Text(c, language.Name).TextColor(c.Theme().TextMuted)
		}
		ui.Spacer(c)
		if d.readOnly {
			ui.Text(c, bookLabel(c, "ReadOnly")+" · "+d.sourceRevision[:min(7, len(d.sourceRevision))]).TextColor(c.Theme().TextMuted)
		}
	})
}

func (a *app) loadNoteBase(d *notebookDocument, revision string) {
	ref, ok := a.coreReference()
	if !ok || ref.Path != d.root {
		return
	}
	d.baseLoading = true
	d.code.DiffBase = nil
	d.gitBase = nil
	core, ctx := a.core, a.ctx
	go func() {
		result, err := core.InspectFile(ctx, ref, filepath.ToSlash(d.name), revision, "base")
		a.update(func() {
			d.baseLoading = false
			if a.closed {
				return
			}
			if project := a.notebook.projects[d.root]; project == nil || !slices.Contains(project.docs, d) {
				return
			}
			d.baseLoaded = true
			d.baseRevision = revision
			if err != nil {
				a.notebook.err = err
				return
			}
			inspection := result.FileInspection
			if inspection == nil {
				return
			}
			text, _, err := decodeNotebookText(inspection.Content)
			if err != nil {
				a.notebook.err = err
				return
			}
			d.baseLoaded = true
			d.baseRevision = inspection.Revision
			d.gitBase = editor.NewBuffer(text)
			d.code.DiffBase = d.gitBase
		})
	}()
}

func (a *app) reloadNote(d *notebookDocument) {
	if d.saving || d.readOnly {
		return
	}
	p := a.notebook.projects[d.root]
	if p == nil {
		return
	}
	p.openGeneration++
	generation := p.openGeneration
	p.opening = true
	revision := d.revision()
	go func() {
		loaded, err := openNotebookDocument(d.root, d.name)
		a.update(func() {
			if a.closed || p.openGeneration != generation {
				return
			}
			p.opening = false
			if err != nil {
				a.notebook.err = err
				return
			}
			if d.revision() != revision {
				a.notebook.err = errors.New("new edits were made while reloading; your buffer was kept")
				return
			}
			if i := slices.Index(p.docs, d); i >= 0 {
				if d.cancelImages != nil {
					d.cancelImages()
				}
				p.docs[i] = loaded
				if p.current == d {
					p.current = loaded
				}
			}
		})
	}()
}

func (a *app) inspectNote(d *notebookDocument, mode, revision string) {
	ref, ok := a.coreReference()
	if !ok || ref.Path != d.root {
		return
	}
	// Queries from an immutable version tab inherit that tab's source. An
	// explicit history selection still overrides it with its own revision.
	if revision == "" {
		revision = d.sourceRevision
	}
	h := &a.notebook.fileHistory
	h.generation++
	generation := h.generation
	h.open, h.busy = true, true
	h.root, h.path = d.root, d.name
	h.result, h.err = nil, nil
	core, ctx := a.core, a.ctx
	go func() {
		result, err := core.InspectFile(ctx, ref, filepath.ToSlash(d.name), revision, mode)
		a.update(func() {
			if a.closed || h.generation != generation || !h.open {
				return
			}
			if a.repo == nil || a.repo.Path != d.root {
				h.open = false
				h.busy = false
				return
			}
			h.busy = false
			h.err = err
			h.result = result.FileInspection
			if err != nil || result.FileInspection == nil {
				return
			}
			if mode == "history" {
				return
			}
			file := result.FileInspection
			if !file.Exists {
				h.err = errors.New("this file does not exist in the selected revision")
				return
			}
			text, _, err := decodeNotebookText(file.Content)
			if err != nil {
				h.err = err
				return
			}
			if mode == "blame" {
				var lines strings.Builder
				for _, line := range file.Blame {
					fmt.Fprintf(&lines, "%s  %s  %d\t%s\n", line.Commit[:7], line.Author, line.Line, line.Text)
				}
				text = lines.String()
			}
			p := a.notebook.projects[d.root]
			if p == nil {
				return
			}
			doc := &notebookDocument{root: d.root, name: file.Path, sourceRevision: file.Revision, readOnly: true, blameView: mode == "blame", original: []byte(text)}
			doc.setCode(text)
			if mode == "blame" {
				doc.code.Buffer.SetLanguage(nil)
			}
			for _, existing := range p.docs {
				if existing.key() == doc.key() {
					doc = existing
					break
				}
			}
			if !slices.Contains(p.docs, doc) {
				p.docs = append(p.docs, doc)
			}
			p.current = doc
			h.open = false
			a.notebook.editorHidden = false
			a.backFromReview()
		})
	}()
}

func (a *app) notebookFileDialogs(c *ui.Context) {
	n := &a.notebook
	if d := n.reload; d != nil {
		open := true
		ui.Modal(c.Key("reload-note"), &open, func() {
			ui.Text(c, bookLabel(c, "ReloadUnsaved")).FontWeight(600)
			ui.Text(c, d.name).SingleLine()
			ui.Row(c).Gap(8).Children(func() {
				quietButton(c, bookLabel(c, "Cancel"), "").OnClick(func() { n.reload = nil })
				quietButton(c, bookLabel(c, "Reload"), "").OnClick(func() { n.reload = nil; a.reloadNote(d) })
			})
		})
		if !open {
			n.reload = nil
		}
	}
	h := &n.fileHistory
	if !h.open {
		return
	}
	ui.Modal(c.Key("file-history"), &h.open, func() {
		ui.Text(c, bookLabel(c, "History")).FontWeight(600)
		ui.Text(c, h.path).SingleLine().TruncateMiddle()
		switch {
		case h.busy:
			ui.Text(c, bookLabel(c, "LoadingHistory")).Busy(true)
		case h.err != nil:
			showError(c, h.err.Error())
		case h.result == nil || len(h.result.History) == 0:
			ui.Text(c, bookLabel(c, "NoHistory"))
		default:
			ui.List(c.Key("file-versions"), h.list.list(), len(h.result.History), func(i int) {
				commit := h.result.History[i]
				quietButton(c.Key(commit.SHA), commit.ShortSHA+" · "+commit.Summary, "").FillWidth().OnClick(func() { a.inspectNote(&notebookDocument{root: h.root, name: h.path}, "version", commit.SHA) })
			}).FillWidth().Height(280)
		}
		quietButton(c, bookLabel(c, "Close"), "").OnClick(func() { h.open = false; h.generation++ })
	}).Width(560).MaxWidthPercent(94).Padding(20).Gap(12)
}
