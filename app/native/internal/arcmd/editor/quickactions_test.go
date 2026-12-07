package editor

import (
	"github.com/egoist/mygo/ui"
	"testing"
)

func TestQuickActionsRespectReadonlyAndUndo(t *testing.T) {
	e, tt := newTester("body")
	e.SetReadOnly(true)
	e.InsertTableBlock(3, 3)
	if len(e.Doc.Blocks) != 1 {
		t.Fatal("read-only insert")
	}
	e.SetReadOnly(false)
	e.InsertTableBlock(3, 3)
	tt.Frame()
	if len(e.Doc.Blocks) != 2 || e.Doc.Blocks[1].Kind != "table" {
		t.Fatal("table not inserted")
	}
	focus(e, tt)
	tt.Key(ui.Cmd, ui.KeyZ)
	if len(e.Doc.Blocks) != 1 {
		t.Fatal("insert did not undo as one action")
	}
	e.SetSelection(0, e.Len())
	e.SetBlockKind("heading", 2)
	tt.Frame()
	if e.Doc.Blocks[0].Level != 2 {
		t.Fatal("heading not changed")
	}
}

func TestExplicitPlainCopyDoesNotChangeDefaultCopy(t *testing.T) {
	e, tt := newTester("**bold** and [link](https://example.com)")
	focus(e, tt)
	e.SetSelection(0, e.Len())
	tt.Frame()
	e.CopyAsPlainText()
	if got := tt.Clipboard(); got != "bold and link" {
		t.Fatalf("plain clipboard %q", got)
	}
	tt.Key(ui.Cmd, ui.KeyC)
	if got := tt.Clipboard(); got == "bold and link" {
		t.Fatal("explicit action changed default copy")
	}
}

func TestHeadingBindingCanBeReassigned(t *testing.T) {
	e := New("body")
	bindings := map[string]Combo{"heading-2": {Mods: ui.Cmd | ui.Shift, Key: ui.Key2}}
	tt := ui.NewTester(func(c *ui.Context) { View(c, e, Options{Width: 900, Theme: c.Theme(), Bindings: bindings}) }, 900, 650)
	focus(e, tt)
	tt.Key(ui.Cmd|ui.Shift, ui.Key2)
	tt.Frame()
	if e.Doc.Blocks[0].Kind != "heading" || e.Doc.Blocks[0].Level != 2 {
		t.Fatal("custom heading key not applied")
	}
	tt.Key(ui.Cmd|ui.Alt, ui.Key2)
	tt.Frame()
	if e.Doc.Blocks[0].Kind != "heading" || e.Doc.Blocks[0].Level != 2 {
		t.Fatal("old key should be inactive")
	}
}
