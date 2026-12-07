package editor

import (
	"fmt"
	"runtime/debug"
	"strings"
	"testing"

	"github.com/OUBIGFA/Gitowl/app/native/internal/arcmd/document"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// Regression scenarios from the 2026-12-03 upstream audit.
func TestAdoptedRegressionCRLFEdit(t *testing.T) {
	src := "# Title\r\n\r\n- first\r\n- second\r\n\r\n```go\r\nx := 1\r\n```\r\n"
	doc := ImportMarkdown(src)
	edited := false
	for _, b := range doc.Blocks {
		if b.Kind == "bullet" && b.Text() == "second" {
			b.Runs = []document.Run{{Text: "second edited"}}
			edited = true
		}
	}
	if !edited {
		t.Fatal("list item missing")
	}
	got := ExportMarkdown(doc)
	want := strings.Replace(src, "- second\r\n", "- second edited\r\n", 1)
	if got != want {
		t.Fatalf("line ending or untouched content changed: got=%q want=%q", got, want)
	}
}

func TestAdoptedRegressionBlankBeforeBR(t *testing.T) {
	src := "Setext Heading\n==============\n\nKeep _italic_\n\n<br>\n\nTail\n"
	doc := ImportMarkdown(src)
	if len(doc.Blocks) != 4 {
		t.Fatalf("unexpected block count: %d", len(doc.Blocks))
	}
	doc.Blocks = []*document.Block{doc.Blocks[0], doc.Blocks[1], document.NewBlock("paragraph", ""), doc.Blocks[2], doc.Blocks[3]}
	want := "Setext Heading\n==============\n\nKeep _italic_\n\n\n<br>\n\nTail\n"
	if got := ExportMarkdown(doc); got != want {
		t.Fatalf("blank/BR order changed: got=%q want=%q", got, want)
	}
}

func TestAdoptedRegressionFirstHeadingH2(t *testing.T) {
	e := New("## Heading two\n\nBody\n")
	e.layout(Options{Width: 900, Theme: ui.LightTheme()})
	if len(e.rows) == 0 {
		t.Fatal("no rows")
	}
	if e.rows[0].size != 22 {
		t.Fatalf("H2 uses font size %v, expected 22", e.rows[0].size)
	}
}

func TestAdoptedRegressionRichPasteRemoteImage(t *testing.T) {
	e, tt := newTester("")
	focus(e, tt)
	u := "https://cdn.example.com/2335/f4cfba3e-48e8-496b-98c2-a036b424d923"
	h := `<ol start="3"><li>Item</li></ol><p>Body</p><p><img alt="image.png" src="` + u + `"></p>`
	tt.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.HTML, []byte(h)), transfer.Bytes(transfer.Text, []byte("3. Item\nBody\n")))))
	tt.Key(ui.Cmd, ui.KeyV)
	if err := e.Doc.Validate(); err != nil {
		t.Fatal(err)
	}
	if len(e.Doc.Blocks) != 3 {
		t.Fatalf("got %d blocks", len(e.Doc.Blocks))
	}
	b := e.Doc.Blocks[2]
	if b.Kind != "image" || b.URL != u {
		t.Fatalf("image became kind=%q url=%q text=%q", b.Kind, b.URL, b.Text())
	}
}

func TestAdoptedRegressionCalloutTablesColdOpen(t *testing.T) {
	defer func() {
		if v := recover(); v != nil {
			t.Fatal(fmt.Sprintf("cold-open panic: %v\n%s", v, debug.Stack()))
		}
	}()
	src := "# Large report\n\n> [!NOTE]\n> Fields\n>\n> | Field | Type | Note |\n> | --- | --- | --- |\n> | id | string | key |\n\n"
	src += strings.Repeat("| ColA | ColB | ColC |\n| --- | --- | --- |\n| 1 | 2 | 3 |\n| 4 | 5 | 6 |\n\n", 76)
	_, tt := newTester(src)
	tt.Frame()
}
