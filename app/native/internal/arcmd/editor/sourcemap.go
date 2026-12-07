package editor

import (
	"github.com/OUBIGFA/Gitowl/app/native/internal/arcmd/document"
	"unicode/utf8"
)

// sourcePositions uses parser byte spans in the original input. It never
// searches canonical Markdown, whose whitespace and line endings can differ.
func sourcePositions(doc *document.Document, source string) []int {
	if doc == nil {
		return nil
	}
	parsed := parseMarkdownSource(source)
	body, _, _, _, _, _, _ := splitFrontmatter(source)
	base := len(source) - len(body)
	positions := make([]int, len(doc.Blocks))
	last := base
	chunk := 0
	previousByte, runes := 0, 0
	for i := range positions {
		for chunk+1 < len(parsed.chunks) && parsed.chunks[chunk+1].from <= i {
			chunk++
		}
		if chunk < len(parsed.chunks) && parsed.chunks[chunk].from <= i && i < parsed.chunks[chunk].to {
			last = base + parsed.chunks[chunk].start
		}
		next := min(len(source), max(previousByte, last))
		runes += utf8.RuneCountInString(source[previousByte:next])
		previousByte = next
		positions[i] = runes
	}
	return positions
}

// MarkdownBlockSourceOffset locates a top-level rich block in its source.
func MarkdownBlockSourceOffset(doc *document.Document, source, blockID string) int {
	positions := sourcePositions(doc, source)
	if doc == nil {
		return 0
	}
	for i, b := range doc.Blocks {
		if b.ID == blockID {
			return positions[i]
		}
	}
	return 0
}

// MarkdownBlockAtRuneOffset locates the top-level block for a source caret.
func MarkdownBlockAtRuneOffset(doc *document.Document, source string, offset int) (string, bool) {
	positions := sourcePositions(doc, source)
	if len(positions) == 0 {
		return "", true
	}
	chosen := 0
	for i, pos := range positions {
		if pos > offset {
			break
		}
		chosen = i
	}
	return doc.Blocks[chosen].ID, offset < positions[0]
}
