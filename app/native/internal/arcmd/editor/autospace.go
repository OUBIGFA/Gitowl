package editor

import (
	"github.com/OUBIGFA/Gitowl/app/native/internal/arcmd/document"
	"github.com/OUBIGFA/Gitowl/app/native/internal/arcmd/editrules"
)

// spaced puts a space before text typed at a collapsed caret where it
// meets the text before across Chinese and Latin: a letter or digit after
// a Han character, or a Han character after a letter or digit, as the
// common style for mixed Chinese and English. Code, formulas and source
// keep what is typed.
func (e *Editor) spaced(text string, at int) string {
	if text == "" {
		return text
	}
	leaf := e.Engine.LeafAt(at)
	if k := leaf.Block.Kind; k == "code" || k == "raw" || k == "math" || e.Engine.CurrentStyle().Code || e.Engine.CurrentStyle().Kbd {
		return text
	}
	block := leaf.Block.Text()
	before := block[:document.ByteOffset(block, at-leaf.Start)]
	return editrules.Spaced(before, text)
}
