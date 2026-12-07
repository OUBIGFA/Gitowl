package editor

import (
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestPropertyCheckboxAlignsWithValues(t *testing.T) {
	_, tt := newTester("---\ndue: 2026-12-01\ndone: false\n---\n\nBody")
	for range 3 {
		tt.Frame()
	}
	date, ok := tt.Find("2026-12-01")
	if !ok {
		t.Fatal("missing date value")
	}
	check, ok := tt.Find("done")
	if !ok || math.Abs(float64(check.X-date.X)) > 0.5 {
		t.Fatalf("checkbox is not aligned to value text: date=%+v checkbox=%+v", date, check)
	}
}

func TestPropertyTypesAndValidation(t *testing.T) {
	e, tt := newTester("---\ncount: 12\ndue: 2026-12-01\nat: 2026-12-01T14:30:00\nquoted: \"false\"\nitems: [\"a,b\", two]\n---\n\nBody")
	tt.Frame()
	if !tt.HasText("数字") || !tt.HasText("日期") || !tt.HasText("日期时间") {
		t.Fatal("missing typed property controls")
	}
	if err := tt.Click("count"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("wrong")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !strings.Contains(e.Doc.Frontmatter, "count: 12") || e.propsEdit.err == "" {
		t.Fatal("invalid number overwrote stored value")
	}
	for _, p := range e.properties() {
		if p.key == "items" && (len(p.values) != 2 || p.values[0] != "a,b") {
			t.Fatalf("quoted list item was split: %+v", p)
		}
	}
}

func TestPropertyDatePickerCommitsAndUndoes(t *testing.T) {
	e, tt := newTester("---\ndue: 2026-12-01\n---\n\nBody")
	tt.Frame()
	if err := tt.Click("due"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if panel, ok := tt.Find("属性编辑"); !ok || panel.W > 300 {
		t.Fatalf("calendar follows the wide field: %+v", panel)
	}
	if err := tt.Click("December 24, 2026"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !strings.Contains(e.Doc.Frontmatter, "2026-12-24") {
		t.Fatal(e.Doc.Frontmatter)
	}
	e.Undo()
	if !strings.Contains(e.Doc.Frontmatter, "2026-12-01") {
		t.Fatal("date change did not undo")
	}
}

func TestPropertyConversionPreservesValuesAndQuotedText(t *testing.T) {
	e, tt := newTester("---\nitems: [one, two]\nquoted: \"false\"\n# keep\ncommented: value # explanation\n---\n\nBody")
	tt.Frame()
	if e.propertyType(e.properties()[1]) != "text" {
		t.Fatal("quoted boolean became a checkbox")
	}
	if !e.properties()[2].fixed {
		t.Fatal("inline comment would be overwritten")
	}
	e.propsState().types["items"] = "number"
	tt.Frame()
	if !tt.HasText("one") || !tt.HasText("two") {
		t.Fatal("space type change hid list values")
	}
	before := e.Doc.Frontmatter
	e.SetReadOnly(true)
	e.commitPropertyValue(1, e.properties()[1], "new")
	if e.Doc.Frontmatter != before {
		t.Fatal("read-only property changed")
	}
}

func TestPropertyListEditsCommaAsOneItem(t *testing.T) {
	e, tt := newTester("---\naliases: [one, two]\n---\n\nBody")
	tt.Frame()
	if err := tt.Click("one"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("one, revised")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	p := e.properties()[0]
	if len(p.values) != 2 || p.values[0] != "one, revised" {
		t.Fatalf("list item changed shape: %+v", p)
	}
}
