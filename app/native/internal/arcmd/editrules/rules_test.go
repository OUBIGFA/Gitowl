package editrules

import "testing"

func TestRulesRespectLiteralAndWordContexts(t *testing.T) {
	for _, c := range []PairContext{
		{Typed: "\"", Before: "word"}, {Typed: "'", After: "word"},
		{Typed: "(", Before: "https://example.com"}, {Typed: "$", After: "5"},
		{Typed: "\"", HTML: true}, {Typed: "\"", Math: true}, {Typed: "(", Literal: true},
	} {
		if _, _, ok := Pair(c); ok {
			t.Fatalf("paired literal context: %+v", c)
		}
	}
	if a, z, ok := Pair(PairContext{Typed: "(", Selected: true}); !ok || a != "(" || z != ")" {
		t.Fatal("no wrapping pair")
	}
	if Spaced("中文", "hello") != " hello" || Spaced("test", "中文") != " 中文" || Spaced("é", "中文") != "中文" {
		t.Fatal("spacing boundary changed")
	}
	for _, c := range []struct {
		raw, kind, want string
		level           int
		checked         bool
	}{
		{"## ", "paragraph", "heading", 2, false}, {"[x] ", "bullet", "task", 0, true},
		{"12. ", "paragraph", "numbered", 0, false}, {"text ", "paragraph", "", 0, false},
	} {
		k, l, check := MarkdownPrefix(c.kind, c.raw)
		if k != c.want || l != c.level || check != c.checked {
			t.Fatalf("prefix %+v: %s/%d/%v", c, k, l, check)
		}
	}
}
