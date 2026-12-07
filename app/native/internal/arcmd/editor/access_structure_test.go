package editor

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestDocumentAccessibilityStructure(t *testing.T) {
	e, tt := newTester("## Section\n\nBody text\n\n- Item\n\n| Name | Value |\n| --- | --- |\n| Alpha | Beta |\n\nFollowing text")
	focus(e, tt)
	for _, want := range []struct {
		role ui.Role
		name string
	}{
		{ui.RoleHeading, "Section"}, {ui.RoleText, "Body text"}, {ui.RoleListItem, "Item"}, {ui.RoleTable, ""}, {ui.RoleCell, "Alpha"},
	} {
		if _, ok := tt.AccessByRole(want.role, want.name); !ok {
			t.Fatalf("missing accessible %v %q", want.role, want.name)
		}
	}
	if h, _ := tt.AccessByRole(ui.RoleHeading, "Section"); h.Level != 2 {
		t.Fatal("heading level missing")
	}
	cellAt, followingAt := -1, -1
	for i, n := range tt.AccessAll() {
		if n.Role == ui.RoleCell && n.Name == "Alpha" {
			cellAt = i
		}
		if n.Role == ui.RoleText && n.Name == "Following text" {
			followingAt = i
		}
	}
	if cellAt < 0 || followingAt <= cellAt {
		t.Fatal("semantic reading order differs from document")
	}
	if tt.HasText("Body text") {
		t.Fatal("semantic-only name became visible text")
	}
	if field, ok := tt.AccessByRole(ui.RoleTextField, "文档"); !ok || !field.Focused {
		t.Fatal("structure stole editing focus")
	}
	e.SetSelection(0, 7)
	e.ReplaceText(nil, "Renamed")
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleHeading, "Renamed"); !ok {
		t.Fatal("stale heading name")
	}
}
