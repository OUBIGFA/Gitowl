package document

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestStructuralEditRejectsInvalidStateAndRollsBackPanic(t *testing.T) {
	e := NewEngine(New())
	e.Replace(0, 0, "safe")
	before := e.Capture()
	version, revision := e.Version(), e.Revision()
	for _, broken := range []func(){
		func() { e.Doc.Blocks[0].Kind = "unknown" },
		func() { e.Doc.Blocks[0].Runs = []Run{{Text: "partial"}}; panic("test failure") },
	} {
		func() { defer func() { _ = recover() }(); e.Edit(broken) }()
		if !SameDocument(before.Doc, e.Doc) || e.Version() != version || e.Revision() != revision {
			t.Fatal("failed edit published state")
		}
	}
	e.Replace(4, 4, "!")
	if e.Doc.PlainText() != "safe!" {
		t.Fatal("engine did not recover")
	}
}

func BenchmarkSnapshotRetention(b *testing.B) {
	d := New()
	d.Blocks = nil
	for i := 0; i < 2000; i++ {
		d.Blocks = append(d.Blocks, NewBlock("paragraph", fmt.Sprint(i)+strings.Repeat("正文 text ", 10)))
	}
	b.Run("clone", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			_ = d.Clone()
		}
	})
	b.Run("shared", func(b *testing.B) {
		e := NewEngine(d)
		e.Freeze()
		b.ReportAllocs()
		for b.Loop() {
			_ = e.Freeze()
		}
	})
}

func TestTransactionPreviewAndCommittedReplay(t *testing.T) {
	e := NewEngine(New())
	e.StartRecording()
	e.Replace(0, 0, "hello")
	e.Enter(false)
	e.Replace(e.Caret, e.Caret, "世界")
	e.SetKind("heading", 2)
	preview, err := e.Preview(func(work *Engine) error { work.Replace(0, 5, "preview"); return nil })
	if err != nil || preview.Doc.PlainText() == e.Doc.PlainText() {
		t.Fatal("missing isolated preview", err)
	}
	if err := e.TryEdit(func() error { e.Doc.Goal = 5; return errors.New("reject") }); err == nil || e.Doc.Goal != 0 {
		t.Fatal("failed transaction was kept")
	}
	e.Undo()
	e.Redo()
	log := e.StopRecording()
	replayed, err := Replay(log)
	if err != nil || !SameDocument(e.Doc, replayed.Doc) || e.Caret != replayed.Caret {
		t.Fatal("replay differs", err)
	}
	if len(log.Changes) != 6 {
		t.Fatalf("recorded %d committed edits", len(log.Changes))
	}
	log.Changes[0].Before.Caret++
	if _, err := Replay(log); err == nil {
		t.Fatal("accepted a mismatched replay baseline")
	}
}

func TestFrozenSnapshotOwnsMutableInputs(t *testing.T) {
	d := New()
	d.Blocks = []*Block{NewBlock("paragraph", "first"), NewBlock("paragraph", "second")}
	e := NewEngine(d)
	a := e.Freeze()
	e.Replace(0, 5, "changed")
	b := e.Freeze()
	if a.doc.Blocks[1] != b.doc.Blocks[1] {
		t.Fatal("unchanged block was not shared")
	}
	if a.doc.Blocks[0] == b.doc.Blocks[0] || a.Clone().PlainText() != "first\nsecond" {
		t.Fatal("snapshot mutated")
	}
	copy := b.Clone()
	copy.Blocks[1].Runs[0].Text = "mutable"
	if e.Doc.Blocks[1].Text() != "second" || b.Clone().Blocks[1].Text() != "second" {
		t.Fatal("snapshot leaked ownership")
	}
}

func TestHistoryBudgetBoundsUndoAndRedo(t *testing.T) {
	e := NewEngine(New())
	e.SetHistoryBudget(1024)
	for i := 0; i < 30; i++ {
		e.Replace(e.Caret, e.Caret, "abcdefghij")
	}
	if e.HistoryBytes() > 1024 {
		t.Fatal("history exceeded budget")
	}
	current := e.Doc.PlainText()
	if e.CanUndo() {
		e.Undo()
		e.Redo()
		if e.Doc.PlainText() != current {
			t.Fatal("budget damaged remaining history")
		}
	}
	if e.HistoryBytes() > 1024 {
		t.Fatal("redo exceeded budget")
	}
}
