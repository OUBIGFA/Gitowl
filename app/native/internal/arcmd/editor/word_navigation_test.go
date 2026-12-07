package editor

import (
	"github.com/OUBIGFA/Gitowl/app/native/internal/arcmd/document"
	"testing"
)

func TestUnicodeWordNavigationAndDeletion(t *testing.T) {
	e, tt := newTester("我喜欢自然语言处理，Hello world! 👨‍👩‍👧‍👦")
	focus(e, tt)
	e.selectWord(2)
	r := e.Selection().Range
	if got := e.slice(r.Start, r.End); got != "喜欢" {
		t.Fatalf("double click selected %q, want 喜欢", got)
	}
	e.SetSelection(1, 1)
	if got := e.wordBoundary(1, 1); got != 3 {
		t.Fatalf("next word = %d, want 3", got)
	}
	e.SetSelection(3, 3)
	e.delete(-1, true, false)
	if got := e.Text(); got != "我自然语言处理，Hello world! 👨‍👩‍👧‍👦" {
		t.Fatal(got)
	}
	e.Undo()
	if got := e.Text(); got != "我喜欢自然语言处理，Hello world! 👨‍👩‍👧‍👦" {
		t.Fatal(got)
	}
	e.SetSelection(0, 0)
	tt.Compose("中文", 2)
	e.ReplaceText(nil, "中文")
	e.selectWord(1)
	r = e.Selection().Range
	if got := e.slice(r.Start, r.End); got != "中文" {
		t.Fatalf("committed input selected %q", got)
	}
}

func TestReplayRecordsOnlyCommittedInput(t *testing.T) {
	e, tt := newTester("baseline")
	focus(e, tt)
	e.SetSelection(0, 8)
	e.Engine.StartRecording()
	tt.Compose("zhong", 5)
	tt.Compose("中文", 2)
	e.ReplaceText(nil, "中文")
	e.ReplaceText(nil, "(")
	log := e.Engine.StopRecording()
	got, err := document.Replay(log)
	if err != nil || !document.SameDocument(e.Doc, got.Doc) || e.Caret != got.Caret {
		t.Fatal("IME/pair replay differs", err)
	}
	if len(log.Changes) != 3 {
		t.Fatalf("preedit polluted committed log: %d changes", len(log.Changes))
	}
}

func TestWordNavigationCrossesBlocksWithoutSplittingGraphemes(t *testing.T) {
	e := New("中文\n\n\n\nHello 👨‍👩‍👧‍👦!")
	for i := 0; i < e.Engine.LeafCount(); i++ {
		leaf := e.Engine.LeafAtIndex(i)
		for at := leaf.Start; at <= leaf.End; at++ {
			for _, dir := range []int{-1, 1} {
				p := e.wordBoundary(at, dir)
				if p < 0 || p > e.Len() {
					t.Fatalf("word move left document: %d", p)
				}
				if p > 0 && p < e.Len() && e.slice(p-1, p+1) == "\r\n" {
					t.Fatal("word move split CRLF")
				}
			}
		}
	}
	e.selectWord(e.Len() - 3)
	r := e.Selection().Range
	if got := e.slice(r.Start, r.End); got != "👨‍👩‍👧‍👦" {
		t.Fatalf("split emoji: %q", got)
	}
}
