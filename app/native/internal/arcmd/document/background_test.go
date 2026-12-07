package document

import "testing"

func TestChangingKindClearsIncompatibleStartAndBackground(t *testing.T) {
	d := New()
	b := NewBlock("numbered", "Item")
	b.Start = 7
	b.Background = "blue"
	d.Blocks = []*Block{b}
	e := NewEngine(d)
	e.SetBlocksKind([]string{b.ID}, "code", 0)
	if err := e.Doc.Validate(); err != nil {
		t.Fatal(err)
	}
	if e.Doc.Blocks[0].Start != 0 || e.Doc.Blocks[0].Background != "" {
		t.Fatal(e.Doc.Blocks[0])
	}
	e.Undo()
	if e.Doc.Blocks[0].Start != 7 || e.Doc.Blocks[0].Background != "blue" {
		t.Fatal("undo lost style")
	}
}
