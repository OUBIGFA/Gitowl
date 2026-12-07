package editor

import (
	"strings"
	"testing"
)

func TestPlainCopyIncludesTablesAndNestedBlocks(t *testing.T) {
	doc := ImportMarkdown("| A | B |\n|---|---|\n|one|two|\n\n> nested text\n\nparagraph ![caption](photo.png)\n")
	text := plainFragmentText(doc)
	if !strings.Contains(text, "A\tB") || !strings.Contains(text, "one\ttwo") || !strings.Contains(text, "nested text") || !strings.Contains(text, "paragraph caption") || strings.Contains(text, "photo.png") {
		t.Fatal(text)
	}
}
