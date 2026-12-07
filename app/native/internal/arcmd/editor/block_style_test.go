package editor

import (
	"strings"
	"testing"

	"github.com/OUBIGFA/Gitowl/app/native/internal/arcmd/document"
)

func TestOrderedStartAndBlockBackgroundRoundTrip(t *testing.T) {
	doc := ImportMarkdown("5. first\n6. second\n")
	if doc.Blocks[0].Start != 5 {
		t.Fatal("ordered start lost")
	}
	doc.Blocks[0].Runs = []document.Run{{Text: "edited"}}
	if out := ExportMarkdown(doc); !strings.Contains(out, "5. edited") || !strings.Contains(out, "6. second") {
		t.Fatal(out)
	}
	e := FromDocument(ImportMarkdown("## Heading\n\nbody\n"))
	e.Engine.SetBlockBackground(e.Doc.Blocks[1].ID, "blue")
	md := ExportMarkdown(e.Doc)
	got := ImportMarkdown(md)
	if got.Blocks[1].Background != "blue" {
		t.Fatalf("background lost: %s", md)
	}
	if err := got.Validate(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(ExportHTML(got), "background-color") {
		t.Fatal("HTML lost background")
	}
}
