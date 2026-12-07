package editor

import (
	"strings"

	"github.com/OUBIGFA/Gitowl/app/native/internal/arcmd/document"
	"github.com/OUBIGFA/Gitowl/app/native/internal/arcmd/pdf"
	"github.com/OUBIGFA/Gitowl/app/native/internal/arcmd/solar"
	"github.com/egoist/mygo/ui"
)

// Compat layer for Gitowl's pure-Markdown subset of FreeFolio's editor:
// whiteboard, embedded database, mindmap and video modules are intentionally
// omitted so Gitowl remains lightweight and Git-focused.

const (
	mapCellX         float32 = 6
	mapCellY         float32 = 3
	mapCellMinRow    float32 = 21
	mapCellFont      float32 = 12
	dbDefaultInlineH float32 = 280
)

var (
	iconChevronLeft = solar.Must("alt-arrow-left")
	iconFit         = solar.Must("maximize")
)

type videoState struct{}

func (e *Editor) videoControls(_ *ui.Context) {}

func floatShadow(dark bool) ui.Color {
	if dark {
		return ui.RGBA(0, 0, 0, 0.40)
	}
	return ui.RGBA(0, 0, 0, 0.10)
}

// SemanticDocumentText exposes plain searchable text for a document.
func SemanticDocumentText(doc *document.Document) string {
	var out []string
	for _, leaf := range doc.Leaves() {
		b := leaf.Block
		if isNoteSectionEmbed(b) {
			out = append(out, "![["+b.URL+"]]", b.Text())
			continue
		}
		out = append(out, b.Text())
	}
	return strings.Join(out, "\n")
}

func isWhiteboardBlock(_ *document.Block) bool { return false }
func isWhiteboardURL(_ string) bool            { return false }
func isWhiteboardEmbed(_ *document.Block) bool { return false }
func isDatabaseBlock(_ *document.Block) bool   { return false }

func isDatabaseOpenComment(_ string) bool                              { return false }
func isDatabaseCloseComment(_ string) bool                             { return false }
func isDatabaseEmbedText(_ string) bool                                { return false }
func parseDatabaseOpenComment(_ string) (databaseEmbedSpec, bool)      { return databaseEmbedSpec{}, false }
func FormatDatabaseEmbed(_ databaseEmbedSpec, _ string) string         { return "" }

type databaseEmbedSpec struct {
	Target string
	ViewID string
	Height float32
}

func ParseDatabaseEmbed(_ string) (databaseEmbedSpec, string, bool)     { return databaseEmbedSpec{}, "", false }
func exportDatabaseHTML(_ databaseEmbedSpec, _ string) string           { return "" }
func ExportDatabaseEmbedToVectorPage(_ *pdf.VectorPage, _ string, _ [][]string, _ Page, _ *ui.Theme, _, _, _, _, _ float64) {
}

func (e *Editor) layoutDatabaseBlock(_ *row, _ Options, _ float32) float32 {
	return 0
}
func (e *Editor) paintDatabaseRow(_ *ui.Painter, _ ui.Rect, _ row, _ *ui.Theme) bool { return false }
func (e *Editor) InsertWhiteboard()                                                  {}
func (e *Editor) InsertDatabaseEmbed(_, _ string, _ float32, _ string)               {}

func isAtomicVisualBlock(b *document.Block) bool {
	return isNoteSectionEmbed(b)
}

func (e *Editor) isAtomicOrHiddenImage(b *document.Block) bool {
	return isAtomicVisualBlock(b) || (b != nil && b.Kind == "image" && !e.captionVisible(b))
}

func (e *Editor) deleteAtomicBlock(id string, backward bool) {
	if e.ReadOnly || id == "" {
		return
	}
	if e.imageCaptionID == id {
		e.imageCaptionID = ""
	}
	e.clearBlocks()
	e.Engine.RemoveBlock(id, backward)
	e.sync()
	e.ready = false
	e.reveal = true
	e.vertical = false
}

func (e *Editor) copySingleBlock(b *document.Block, write func(string)) {
	if b == nil {
		return
	}
	doc := document.New()
	doc.Blocks = []*document.Block{b.Clone()}
	e.writeFragment(doc, "", write)
}
