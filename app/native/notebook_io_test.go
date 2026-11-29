package main

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/OUBIGFA/Gitowl/app/native/internal/backend"
	"github.com/egoist/mygo/ui"
)

var designNotebookUpdates sync.Map

// Static layout fixtures use the same async file paths as the real window.
// Explicitly drain their UI dispatcher; advancing animation time cannot finish I/O.
func prepareDesignNotebookUpdates(t *testing.T, a *app) {
	updates := make(chan func(), 128)
	designNotebookUpdates.Store(a, updates)
	a.update = func(fn func()) {
		select {
		case updates <- fn:
		case <-a.ctx.Done():
		}
	}
	t.Cleanup(func() { a.close(); designNotebookUpdates.Delete(a) })
}

func settleDesignNotebook(a *app, tt *ui.Tester) {
	value, ok := designNotebookUpdates.Load(a)
	if !ok {
		return
	}
	updates := value.(chan func())
	deadline := time.NewTimer(10 * time.Second)
	defer deadline.Stop()
	for {
		pending := a.notebook.saving > 0
		for _, p := range a.notebook.projects {
			pending = pending || p.treeLoading || p.opening
		}
		if !pending {
			break
		}
		select {
		case fn := <-updates:
			fn()
			if tt != nil {
				tt.Frame()
			}
		case <-deadline.C:
			panic("notebook I/O did not settle in the layout fixture")
		}
	}
}

func TestNotebookOpeningRunsOutsideUIAndKeepsLatestChoice(t *testing.T) {
	a := newApp(nil, nil)
	defer a.close()
	root := t.TempDir()
	a.repo = &backend.Repository{Path: root}
	updates := make(chan func(), 8)
	a.update = func(fn func()) { updates <- fn }
	for _, name := range []string{"first.txt", "second.txt"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
	}
	a.openNote("first.txt")
	if a.notes().current != nil {
		t.Fatal("open read and constructed the document on the UI caller")
	}
	var first func()
	select {
	case first = <-updates:
	case <-time.After(5 * time.Second):
		t.Fatal("open did not schedule UI completion")
	}
	a.openNote("second.txt")
	select {
	case update := <-updates:
		update()
	case <-time.After(5 * time.Second):
		t.Fatal("second open did not complete")
	}
	first()
	if d := a.notes().current; d == nil || d.name != "second.txt" {
		t.Fatal("late open replaced the most recent choice")
	}
}

func TestNotebookSaveKeepsEditsMadeWhileWriteCompletes(t *testing.T) {
	a := newApp(nil, nil)
	defer a.close()
	root := t.TempDir()
	a.repo = &backend.Repository{Path: root}
	path := filepath.Join(root, "file.txt")
	if err := os.WriteFile(path, []byte("base"), 0600); err != nil {
		t.Fatal(err)
	}
	d, err := openNotebookDocument(root, "file.txt")
	if err != nil {
		t.Fatal(err)
	}
	d.code.Buffer.Set("saved")
	updates := make(chan func(), 8)
	a.update = func(fn func()) { updates <- fn }
	a.saveNote(d)
	if string(d.original) != "base" {
		t.Fatal("save ran disk I/O on the UI caller")
	}
	d.code.Buffer.Set("newer unsaved text")
	select {
	case fn := <-updates:
		fn()
	case <-time.After(5 * time.Second):
		t.Fatal("save completion missing")
	}
	if !d.dirty() || d.text() != "newer unsaved text" || string(d.original) != "saved" {
		t.Fatal("save completion lost edits made during the write")
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "saved" {
		t.Fatalf("saved bytes %q: %v", data, err)
	}
}

func TestNotebookTreeReloadKeepsLatestSortAndVisibleRowsOnFailure(t *testing.T) {
	a := newApp(nil, nil)
	defer a.close()
	root := t.TempDir()
	a.repo = &backend.Repository{Path: root}
	updates := make(chan func(), 8)
	a.update = func(fn func()) { updates <- fn }
	for _, name := range []string{"a.txt", "z.txt"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
	}
	p := a.notes()
	a.reloadNotebookTree(p, root, false, false)
	if len(p.rows) != 0 {
		t.Fatal("directory was read by UI caller")
	}
	next := func() func() {
		select {
		case fn := <-updates:
			return fn
		case <-time.After(5 * time.Second):
			t.Fatal("tree completion missing")
			return nil
		}
	}
	first := next()
	a.reloadNotebookTree(p, root, false, true)
	next()()
	first()
	if len(p.rows) != 2 || p.rows[0].name != "z.txt" {
		t.Fatal("old tree load replaced latest ordering")
	}
	a.reloadNotebookTree(p, filepath.Join(root, "missing"), true, false)
	next()()
	if len(p.rows) != 2 || p.rows[0].name != "z.txt" || p.sortByTime || !p.descending {
		t.Fatal("failed tree load discarded visible rows or sort selection")
	}
}

func TestNotebookAsyncSavePreservesExternalChangesAndQuitGuard(t *testing.T) {
	a := newApp(nil, nil)
	defer a.close()
	root := t.TempDir()
	a.repo = &backend.Repository{Path: root}
	path := filepath.Join(root, "file.txt")
	if err := os.WriteFile(path, []byte("base"), 0600); err != nil {
		t.Fatal(err)
	}
	d, err := openNotebookDocument(root, "file.txt")
	if err != nil {
		t.Fatal(err)
	}
	d.code.Buffer.Set("local")
	if err := os.WriteFile(path, []byte("external"), 0600); err != nil {
		t.Fatal(err)
	}
	updates := make(chan func(), 8)
	a.update = func(fn func()) { updates <- fn }
	saved := true
	a.saveNoteThen(d, func(ok bool) { saved = ok })
	if !a.quitBlocked() {
		t.Fatal("quit did not wait for admitted disk write")
	}
	select {
	case fn := <-updates:
		fn()
	case <-time.After(5 * time.Second):
		t.Fatal("save completion missing")
	}
	if saved || !d.dirty() || a.notebook.err == nil || a.quitBlocked() {
		t.Fatal("failed save lost its error, dirty buffer, or pending count")
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "external" {
		t.Fatalf("external contents overwritten: %q %v", data, err)
	}
}
