package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/OUBIGFA/Gitowl/app/native/internal/backend"
	"github.com/OUBIGFA/Gitowl/app/native/locales"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func TestWorkbenchEditorNativeActionsAndDiffNavigation(t *testing.T) {
	a := designEvidenceApp(t, time.Now(), "changes")
	a.openNote("budget.csv")
	settleDesignNotebook(a, nil)
	d := a.notes().current
	tt := designEvidenceTester(a, 1180, 760, "en", false)
	a.executeWorkbenchAction("find-in-file")
	tt.Frame()
	tt.Type("transport")
	tt.Frame()
	if !strings.Contains(d.code.SelectedText(), "transport") {
		t.Fatalf("Find did not search current editor: %q", d.code.SelectedText())
	}
	tt.Key(0, ui.KeyEscape)
	d.code.GoTo(editor.Pos{Line: 1})
	d.toggleBookmark()
	d.code.GoTo(editor.Pos{Line: 0})
	d.nextBookmark()
	if d.code.CursorPos().Line != 1 {
		t.Fatal("bookmark did not navigate")
	}
	d.code.Buffer.Edit(editor.Edit{Start: 0, End: 0, Text: "new row\n"})
	d.code.GoTo(editor.Pos{})
	d.nextBookmark()
	if d.code.CursorPos().Line != 2 {
		t.Fatal("bookmark did not follow inserted lines")
	}
	d.code.Buffer.Undo()
	d.code.GoTo(editor.Pos{})
	d.nextBookmark()
	if d.code.CursorPos().Line != 1 {
		t.Fatal("bookmark did not follow undo")
	}
	d.gitBase = editor.NewBuffer("item,amount\ntransport,120\n")
	d.code.DiffBase = d.gitBase
	d.code.Buffer.Set("item,amount\ntransport,240\n")
	tt.Frame()
	d.code.GoTo(editor.Pos{Line: 1})
	d.run(editor.RevertHunk)
	tt.Frame()
	if d.code.Buffer.String() != d.gitBase.String() {
		t.Fatal("native revert did not restore hunk")
	}
	d.code.Buffer.Undo()
	if !strings.Contains(d.code.Buffer.String(), "240") {
		t.Fatal("hunk revert was not undoable")
	}
	p, err := preparePreview(backend.Diff{Kind: "text", Text: ptr(designEvidencePatch)}, "test.md")
	if err != nil {
		t.Fatal(err)
	}
	if !p.navigateHunk(1) {
		t.Fatal("next hunk did not navigate")
	}
	if i, _ := p.patches[0].state.CurrentHunk(); i < 0 {
		t.Fatal("hunk caret not moved")
	}
	_ = tt
}

func TestNotebookReloadKeepsEditsMadeWhileReading(t *testing.T) {
	a := designEvidenceApp(t, time.Now(), "changes")
	a.openNote("budget.csv")
	settleDesignNotebook(a, nil)
	d := a.notes().current
	if err := os.WriteFile(filepath.Join(a.repo.Path, d.name), []byte("external\n"), 0600); err != nil {
		t.Fatal(err)
	}
	a.reloadNote(d)
	d.code.Buffer.Set("new typing\n")
	settleDesignNotebook(a, nil)
	if a.notes().current != d || d.text() != "new typing\n" || a.notebook.err == nil {
		t.Fatal("reload overwrote typing")
	}
}

func TestWorkbenchNewControlsFitLanguagesThemesAndSmallWindow(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	core, err := backend.NewNativeKernel(t.Context(), git, filepath.Join(t.TempDir(), "profile"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	menu, err := core.State(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, locale := range []string{"en", "zh-Hans", "zh-Hant"} {
		for _, dark := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/%v", locale, dark), func(t *testing.T) {
				a := designEvidenceApp(t, time.Now(), "changes")
				a.coreSnapshot.Menu = menu.Snapshot.Menu
				a.openNote("budget.csv")
				settleDesignNotebook(a, nil)
				tt := designEvidenceTester(a, 900, 620, locale, dark)
				label := func(k string) string { return locales.Catalog.Format(locale, "editor"+k, nil) }
				visibleControl(t, tt, label("Find"), 900, 620)
				visibleControl(t, tt, label("Options"), 900, 620)
				saveDesignEvidence(t, tt, fmt.Sprintf("code-editor-%s-%v.png", locale, dark))
				a.notebook.actionsOpen = true
				tt.Frame()
				for _, text := range tt.Texts() {
					if strings.Contains(text, "dialogLabel_") {
						t.Fatal("untranslated production action", text)
					}
				}
				visibleControl(t, tt, label("SearchActions"), 900, 620)
				saveDesignEvidence(t, tt, fmt.Sprintf("actions-%s-%v.png", locale, dark))
				a.notebook.actionsOpen = false
				s := &a.notebook.conflict
				s.open = true
				s.path = "src/main.go"
				s.file = &backend.KernelConflictFile{Path: s.path, Operation: "rebase"}
				s.result = editor.State{Buffer: editor.NewBuffer("result\n")}
				for i := range s.sides {
					s.sides[i] = editor.State{Buffer: editor.NewBuffer("package main\n"), ReadOnly: true}
				}
				tt.Frame()
				visibleControl(t, tt, label("SaveResolved"), 900, 620)
				visibleControl(t, tt, label("Close"), 900, 620)
				saveDesignEvidence(t, tt, fmt.Sprintf("conflict-%s-%v.png", locale, dark))
			})
		}
	}
}

func TestPinnedDiffRetainsSourceAndIndependentNativeState(t *testing.T) {
	a := designEvidenceApp(t, time.Now(), "review")
	original := a.preview
	a.pinCurrentDiff()
	d := a.notes().current
	if d == nil || d.diff == nil || d.diff == original || d.diff.patches[0].state == original.patches[0].state || !d.readOnly {
		t.Fatal("pinned diff shares mutable preview state")
	}
	text := d.diff.patches[0].state.New.String()
	a.preview = nil
	tt := designEvidenceTester(a, 1180, 760, "zh-Hans", false)
	if d.diff.patches[0].state.New.String() != text || d.dirty() {
		t.Fatal("selection replaced pinned diff")
	}
	if !tt.HasText(d.name) {
		t.Fatal("pinned source path is missing")
	}
	saveDesignEvidence(t, tt, "pinned-diff.png")
}

func TestWorkbenchActionSearchEnterTargetsCurrentEditor(t *testing.T) {
	a := designEvidenceApp(t, time.Now(), "changes")
	a.openNote("budget.csv")
	settleDesignNotebook(a, nil)
	a.coreSnapshot.Menu = backend.KernelMenuDTO{Items: []backend.KernelMenuItem{{ID: "find-in-file", Type: "normal", LabelKey: "menu.find-in-file", Visible: true, Enabled: true}}}
	tt := designEvidenceTester(a, 900, 620, "en", false)
	a.notebook.actionsOpen = true
	tt.Frame()
	tt.Type("find")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.notebook.actionsOpen {
		t.Fatal("Enter did not execute the filtered action")
	}
	tt.Type("transport")
	tt.Frame()
	if a.notes().current.code.SelectedText() != "transport" {
		t.Fatal("action did not focus native find field")
	}
}

func TestConflictResultMustBeReviewedBeforeQuit(t *testing.T) {
	a := designEvidenceApp(t, time.Now(), "changes")
	s := &a.notebook.conflict
	s.file = &backend.KernelConflictFile{Path: "file.txt"}
	s.open = true
	s.result = editor.State{Buffer: editor.NewBuffer("initial\n")}
	s.result.Buffer.Set("edited result\n")
	var event mygo.Preventable
	a.deferQuit(&event)
	if !event.DefaultPrevented() || !s.confirmClose || !s.pendingQuit {
		t.Fatal("quit abandoned the unsaved conflict result")
	}
	tt := designEvidenceTester(a, 1180, 760, "en", false)
	if err := tt.Click(locales.Catalog.Format("en", "editorCancel", nil)); err != nil {
		t.Fatal(err)
	}
	if s.confirmClose || s.pendingQuit || s.result.Buffer.String() != "edited result\n" {
		t.Fatal("cancel lost conflict result")
	}
}

func TestNotebookFindNextDoesNotToggleBookmarks(t *testing.T) {
	a := designEvidenceApp(t, time.Now(), "changes")
	a.openNote("budget.csv")
	settleDesignNotebook(a, nil)
	d := a.notes().current
	d.code.Buffer.Set("transport,120\ntransport,240\n")
	tt := designEvidenceTester(a, 1180, 760, "en", false)
	a.executeWorkbenchAction("find-in-file")
	tt.Frame()
	tt.Type("transport")
	tt.Key(0, ui.KeyEscape)
	before := d.code.CursorPos()
	tt.Key(0, ui.KeyF3)
	tt.Frame()
	if d.code.CursorPos().Line == before.Line || d.code.SelectedText() != "transport" || len(d.bookmarks) != 0 {
		t.Fatalf("F3 must find the next match without changing bookmarks: before=%v after=%v bookmarks=%d", before, d.code.CursorPos(), len(d.bookmarks))
	}
	tt.Key(ui.Shift, ui.KeyF3)
	tt.Frame()
	if d.code.CursorPos().Line != before.Line || len(d.bookmarks) != 0 {
		t.Fatal("Shift+F3 did not return to the previous match")
	}
	tt.Key(ui.Cmd, ui.KeyF2)
	tt.Frame()
	if len(d.bookmarks) != 1 {
		t.Fatal("Ctrl+F2 did not toggle the current bookmark")
	}
	d.code.GoTo(editor.Pos{Line: 1})
	tt.Key(0, ui.KeyF2)
	tt.Frame()
	if d.code.CursorPos().Line != before.Line {
		t.Fatal("F2 did not navigate to the bookmark")
	}
}

func TestNotebookVersionHistoryStaysAtItsSourceRevision(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(root, "global"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	run := func(args ...string) string {
		t.Helper()
		cmd := exec.Command(git, args...)
		cmd.Dir = root
		data, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s %v", args, data, err)
		}
		return strings.TrimSpace(string(data))
	}
	run("init", "-b", "main")
	run("config", "user.name", "Fixture")
	run("config", "user.email", "fixture@example.invalid")
	for _, content := range []string{"first\n", "second\n"} {
		if err := os.WriteFile(filepath.Join(root, "file.txt"), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		run("add", "file.txt")
		run("commit", "-m", strings.TrimSpace(content))
	}
	first := run("rev-parse", "HEAD^")
	core, err := backend.NewNativeKernel(t.Context(), git, filepath.Join(t.TempDir(), "profile"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	added, err := core.AddRepositories(t.Context(), []string{root})
	if err != nil {
		t.Fatal(err)
	}
	selected, err := core.SelectRepository(t.Context(), added.AddedRepositories[0])
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(nil, nil)
	defer a.close()
	a.core, a.ready, a.coreSnapshot = core, true, &selected.Snapshot
	a.repo = &backend.Repository{Path: root}
	updates := make(chan func(), 4)
	a.update = func(fn func()) { updates <- fn }
	d := &notebookDocument{root: root, name: "file.txt", readOnly: true, sourceRevision: first}
	a.inspectNote(d, "history", "")
	select {
	case update := <-updates:
		update()
	case <-time.After(10 * time.Second):
		t.Fatal("file inspection did not finish")
	}
	h := &a.notebook.fileHistory
	if h.err != nil || h.result == nil || h.result.Revision != first || len(h.result.History) != 1 {
		t.Fatalf("version history followed the current branch instead of its source: %+v error=%v", h.result, h.err)
	}
}
