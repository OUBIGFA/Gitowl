package editor

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestSourceMapUsesOriginalCRLFAndRepeatedBlocks(t *testing.T) {
	md := "---\r\ntitle: 测试\r\n---\r\n\r\n# Same\r\n\r\ntext\r\n\r\n# Same\r\n\r\ntext\r\n"
	doc := ImportMarkdown(md)
	last := doc.Blocks[len(doc.Blocks)-1]
	want := utf8.RuneCountInString(md[:strings.LastIndex(md, "text")])
	if got := MarkdownBlockSourceOffset(doc, md, last.ID); got != want {
		t.Fatalf("offset %d want %d", got, want)
	}
	if id, before := MarkdownBlockAtRuneOffset(doc, md, want+2); id != last.ID || before {
		t.Fatalf("block %s before %t", id, before)
	}
	if _, before := MarkdownBlockAtRuneOffset(doc, md, 3); !before {
		t.Fatal("frontmatter not recognized")
	}
}
