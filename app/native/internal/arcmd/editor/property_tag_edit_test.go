package editor

import (
	"strings"
	"testing"
)

func TestPropertyTagEditDoesNotChangeBodyAndIsUndoable(t *testing.T) {
	e := New("---\ntags: [work, other]\ncustom: keep\n---\n\nBody #work\n")
	if !e.ChangePropertyTag("work", "new") {
		t.Fatal("no change")
	}
	if !strings.Contains(e.Doc.Frontmatter, "new") || !strings.Contains(e.Doc.PlainText(), "#work") {
		t.Fatal("wrong scope")
	}
	e.Undo()
	if !strings.Contains(e.Doc.Frontmatter, "work") {
		t.Fatal("undo failed")
	}
	if !e.ChangePropertyTag("work", "") || strings.Contains(e.Doc.Frontmatter, "work") {
		t.Fatal("tag removal failed")
	}
}
