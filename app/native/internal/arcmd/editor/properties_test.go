package editor

import (
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Opening a note must place its body below the actual property controls on
// the first visible frame, without a slide when their height becomes available.
func TestPropertiesOpenKeepsBodyPosition(t *testing.T) {
	for _, tc := range []struct {
		name, frontmatter string
		previous          string
		width             int
		readOnly          bool
		folded            bool
		dark              bool
	}{
		{name: "text", frontmatter: "title: Notes\nauthor: Writer", width: 900},
		{name: "wrapped-tags", frontmatter: "tags: [Reading, Design, Research, Writing, History, Science, Mathematics]", width: 480},
		{name: "read-only", frontmatter: "title: Notes\ntags: [Reading, Design]", width: 900, readOnly: true},
		{name: "folded", frontmatter: "title: Notes", width: 900, folded: true},
		{name: "switch-to-taller", previous: "title: Previous", frontmatter: "title: Notes\nauthor: Writer\ntags: [Reading, Design, Research]", width: 480, dark: true},
		{name: "switch-to-shorter", previous: "title: Previous\nauthor: Writer\ntags: [Reading, Design, Research]", frontmatter: "title: Notes", width: 480},
		{name: "no-properties", width: 900},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := "Body text"
			if tc.frontmatter != "" {
				source = "---\n" + tc.frontmatter + "\n---\n\n" + source
			}
			var e *Editor
			tt := ui.NewTester(func(c *ui.Context) {
				if e == nil {
					return
				}
				w, _ := c.Size()
				View(c, e, Options{Width: w, Theme: c.Theme()})
			}, tc.width, 650)
			tt.SetDark(tc.dark)
			if tc.previous != "" {
				e = New("---\n" + tc.previous + "\n---\n\nPrevious body")
				tt.Frame()
				tt.Advance(time.Second)
				tt.Frame()
			}
			e = New(source)
			e.ReadOnly, e.propsFolded, e.RequestFocus = tc.readOnly, tc.folded, true
			// Measure the first visible frame; opening may finish layout before
			// exposing the document, but must never show its estimated position.
			visible := false
			for frame := 0; frame < 4; frame++ {
				tt.Frame()
				if _, visible = tt.Find("文档"); visible {
					break
				}
				tt.Advance(16 * time.Millisecond)
			}
			if !visible {
				t.Fatal("document did not become visible after opening")
			}
			_, dy := e.visualOffset(e.rows[0])
			firstY := e.rows[0].rect.Y + dy
			for frame := 1; frame <= 12; frame++ {
				tt.Advance(16 * time.Millisecond)
				tt.Frame()
				_, dy = e.visualOffset(e.rows[0])
				if y := e.rows[0].rect.Y + dy; math.Abs(float64(y-firstY)) > 0.1 {
					t.Fatalf("body moved after opening: frame=%d firstY=%v currentY=%v properties=%+v", frame, firstY, y, e.header.propsRect)
				}
			}
			if e.RequestFocus || !e.focused {
				t.Fatal("opening did not give the document its requested focus")
			}
			if tc.frontmatter != "" && !tc.folded {
				if r := e.header.propsRect; r.H <= 0 || firstY < r.Y+r.H {
					t.Fatalf("visible body overlaps properties: bodyY=%v properties=%+v", firstY, r)
				}
			}
		})
	}
}

func TestParseProperties(t *testing.T) {
	fm := "title:\n" +
		"date: 2026-05-24\n" +
		"# a comment\n" +
		"tag:\n  - Evergreen\n  - \"历史存档\"\n" +
		"aliases: [one, 'two']\n" +
		"description: 什么时候: 自由\n" +
		"note: |\n  first line\n  second line\n" +
		"show: true\n" +
		"meta:\n  a: 1\n" +
		"ref: &x anchor\n"
	got := parseProperties(fm)
	want := []property{
		{key: "title", start: 0, end: 1},
		{key: "date", values: []string{"2026-05-24"}, start: 1, end: 2},
		{key: "tag", values: []string{"Evergreen", "历史存档"}, list: true, start: 3, end: 6},
		{key: "aliases", values: []string{"one", "two"}, list: true, start: 6, end: 7},
		{key: "description", values: []string{"什么时候: 自由"}, start: 7, end: 8, fixed: true},
		{key: "note", values: []string{"first line second line"}, start: 8, end: 11, fixed: true},
		{key: "show", values: []string{"true"}, start: 11, end: 12},
		{key: "meta", values: []string{"a: 1"}, start: 12, end: 14, fixed: true},
		{key: "ref", values: []string{"&x anchor"}, start: 14, end: 15, fixed: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
	if parseProperties("") != nil {
		t.Fatal("no frontmatter, no properties")
	}
}

// Editing a property rewrites its lines only: comments and the other keys
// keep their text, and the history takes each edit back in one step.
func TestPropertyEditsKeepOtherLines(t *testing.T) {
	md := "---\n# kept comment\ntitle: Notes\ntags: [a, b]\nnote: |\n  keep me\nflag: false\n---\n\nBody"
	e, _ := newTester(md)
	e.properties()
	at := func(key string) int {
		for i, p := range e.properties() {
			if p.key == key {
				return i
			}
		}
		t.Fatalf("no property %q in %+v", key, e.properties())
		return -1
	}
	e.setProperty(at("title"), []string{"Notes: draft"}, false)
	e.setProperty(at("tags"), []string{"a", "b", "c"}, true)
	e.renameProperty(at("flag"), "done")
	e.setProperty(at("done"), []string{"true"}, false)
	want := "# kept comment\ntitle: \"Notes: draft\"\ntags:\n  - a\n  - b\n  - c\nnote: |\n  keep me\ndone: true"
	if e.Doc.Frontmatter != want {
		t.Fatalf("frontmatter %q\nwant %q", e.Doc.Frontmatter, want)
	}
	if !e.addProperty("status") || e.addProperty("status") || e.addProperty("icon") || e.addProperty("a: b") {
		t.Fatal("a new name, then the same, a reserved and a broken one")
	}
	e.deleteProperty(at("title"))
	if strings.Contains(e.Doc.Frontmatter, "title") || !strings.HasSuffix(e.Doc.Frontmatter, "done: true\nstatus:") {
		t.Fatalf("delete and add: %q", e.Doc.Frontmatter)
	}
	md2 := ExportMarkdown(e.Doc)
	if !strings.HasPrefix(md2, "---\n# kept comment\n") || !strings.Contains(md2, "note: |\n  keep me\n") {
		t.Fatalf("exported %q", md2)
	}
	for range 6 {
		e.Undo()
	}
	if e.Doc.Frontmatter != "# kept comment\ntitle: Notes\ntags: [a, b]\nnote: |\n  keep me\nflag: false" {
		t.Fatalf("undone to %q", e.Doc.Frontmatter)
	}
}

// The properties show above the first block, unfolded at first; their
// toggle folds them to one row and the blocks move up with them.
func TestPropertiesShowAndFold(t *testing.T) {
	e, tt := newTester("---\ntitle: Notes\ntag:\n  - a\n  - b\ncover: gradient:sea\n---\n\nBody text")
	tt.Frame()
	if len(e.properties()) != 2 || !tt.HasText("tag") {
		t.Fatalf("properties %+v not shown", e.properties())
	}
	open := e.rows[0].rect.Y
	if r := e.header.propsRect; r.H == 0 || open < r.Y+r.H {
		t.Fatalf("first block at %v overlaps the properties %+v", open, r)
	}
	if err := tt.Click("笔记属性"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if !e.propsFolded || tt.HasText("tag") {
		t.Fatal("the toggle folds the properties")
	}
	if folded := e.rows[0].rect.Y; folded >= open {
		t.Fatalf("first block at %v once folded, %v open", folded, open)
	}
	// Folding only shows less: the frontmatter is the document's as read.
	if md := ExportMarkdown(e.Doc); !strings.HasPrefix(md, "---\n") || !strings.Contains(md, "tag:\n  - a\n  - b") {
		t.Fatalf("frontmatter changed: %q", md)
	}
}

// The list's fields edit the properties: text commits on Enter, a check box
// on a click, a new property takes the name typed; a property only shown
// has no field, and a locked page shows them all without fields.
func TestPropertiesEditInPlace(t *testing.T) {
	e, tt := newTester("---\ntitle: Notes\ndone: false\nnote: |\n  keep\n---\n\nBody")
	tt.Frame()
	tt.Frame()
	field, ok := tt.Find("title")
	if !ok {
		t.Fatal("no field for the title")
	}
	tt.ClickAt(field.X+field.W-4, field.Y+field.H/2)
	tt.Frame()
	tt.Type(" v2")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !strings.Contains(e.Doc.Frontmatter, "title: Notes v2") {
		t.Fatalf("text not committed: %q", e.Doc.Frontmatter)
	}
	if err := tt.Click("done"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !strings.Contains(e.Doc.Frontmatter, "done: true") {
		t.Fatalf("check box not committed: %q", e.Doc.Frontmatter)
	}
	if _, ok := e.propsEdit.focused["value:note"]; ok || !tt.HasText("note") {
		t.Fatal("a block scalar has a field, or does not show")
	}
	if err := tt.Click("添加属性"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	tt.Type("status")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !strings.HasSuffix(e.Doc.Frontmatter, "\nstatus:") || e.propsEdit.adding {
		t.Fatalf("property not added: %q", e.Doc.Frontmatter)
	}
	tt.Frame()
	if err := tt.Click("删除属性"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if strings.Contains(e.Doc.Frontmatter, "title") {
		t.Fatalf("property not deleted: %q", e.Doc.Frontmatter)
	}
	e.SetReadOnly(true)
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Find("删除属性"); ok || !tt.HasText("done") {
		t.Fatal("a locked page edits its properties")
	}
}

// A list property edits as chips: Enter and a comma add what was typed,
// a chip's × takes the tag out, and the input empties after each.
func TestTagListAddsAndRemoves(t *testing.T) {
	e, tt := newTester("---\ntags:\n  - Design\n---\n\nBody")
	tt.Frame()
	tt.Frame()
	field, ok := tt.Find("tags")
	if !ok {
		t.Fatal("no input for the tags")
	}
	tt.ClickAt(field.X+field.W/2, field.Y+field.H/2)
	tt.Frame()
	tt.Type("AI")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Type("prompt,")
	tt.Frame()
	tt.Frame()
	if got := parseProperties(e.Doc.Frontmatter); len(got) != 1 || strings.Join(got[0].values, "|") != "Design|AI|prompt" {
		t.Fatalf("tags not added: %q", e.Doc.Frontmatter)
	}
	if e.propsEdit.drafts["tags:tags"] != "" {
		t.Fatalf("input kept %q", e.propsEdit.drafts["tags:tags"])
	}
	if err := tt.Click("移除标签 AI"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := parseProperties(e.Doc.Frontmatter); strings.Join(got[0].values, "|") != "Design|prompt" {
		t.Fatalf("tag not removed: %q", e.Doc.Frontmatter)
	}
}

func TestPropertyHoverKeepsGeometry(t *testing.T) {
	_, tt := newTester("---\ntitle: A stable title\nother: Notes\n---\n\nBody")
	for range 3 {
		tt.Frame()
	}
	before, ok := tt.Find("title")
	if !ok {
		t.Fatal("missing title field")
	}
	for range 6 {
		tt.Move(before.X+before.W/2, before.Y+before.H/2)
		tt.Frame()
		if got, _ := tt.Find("title"); got != before {
			t.Fatalf("hover moved title: %+v -> %+v", before, got)
		}
		tt.Move(0, 0)
		tt.Frame()
	}
}
