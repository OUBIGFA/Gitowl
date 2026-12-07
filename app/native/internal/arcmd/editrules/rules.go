// Package editrules holds deterministic input decisions. Rules receive values;
// they do not mutate the document, query the UI, or read a clock.
package editrules

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

var bracketPairs = map[string][2]string{
	"(":  {"(", ")"},
	"[":  {"[", "]"},
	"{":  {"{", "}"},
	"\"": {"“", "”"},
	"'":  {"‘", "’"},
	"$":  {"$", "$"},
	"「":  {"「", "」"},
	"『":  {"『", "』"},
	"（":  {"（", "）"},
	"【":  {"【", "】"},
	"《":  {"《", "》"},
	"“":  {"“", "”"},
	"‘":  {"‘", "’"},
}

func CloserMatches(close, typed string) bool {
	if close == typed {
		return true
	}
	return (close == "”" && typed == "\"") || (close == "’" && typed == "'")
}

// PairContext describes committed input only. The host owns preedit, selection,
// existing pair positions and applying the result as one undoable operation.
type PairContext struct {
	Typed, Before, After          string
	Selected, Literal, Math, HTML bool
}

func Pair(c PairContext) (string, string, bool) {
	p, ok := bracketPairs[c.Typed]
	if !ok || utf8.RuneCountInString(c.Typed) != 1 || c.Literal {
		return "", "", false
	}
	quote := c.Typed == "\"" || c.Typed == "'"
	if c.Math && (quote || c.Typed == "$") || c.HTML && quote {
		return "", "", false
	}
	if c.Before != "" {
		prev, _ := utf8.DecodeLastRuneInString(c.Before)
		if prev == '\\' || quote && (unicode.IsLetter(prev) || unicode.IsDigit(prev)) || c.Typed == "$" && prev == '$' || strings.Contains(c.Before, "://") {
			return "", "", false
		}
	}
	if !c.Selected && c.After != "" {
		next, _ := utf8.DecodeRuneInString(c.After)
		if quote && (unicode.IsLetter(next) || unicode.IsDigit(next)) || c.Typed == "$" && (unicode.IsDigit(next) || next == '$') {
			return "", "", false
		}
	}
	return p[0], p[1], true
}

// Spaced applies the established optional Han/ASCII spacing convention.
func Spaced(before, text string) string {
	if before == "" || text == "" {
		return text
	}
	a, _ := utf8.DecodeLastRuneInString(before)
	b, _ := utf8.DecodeRuneInString(text)
	han := func(r rune) bool { return unicode.Is(unicode.Han, r) }
	latin := func(r rune) bool { return r < 128 && (unicode.IsLetter(r) || unicode.IsDigit(r)) }
	if han(a) && latin(b) || latin(a) && han(b) {
		return " " + text
	}
	return text
}
func isOrderedListPrefix(s string) bool {
	if len(s) < 3 || len(s) > 5 || !strings.HasSuffix(s, ". ") {
		return false
	}
	for i := 0; i < len(s)-2; i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// MarkdownPrefix resolves a recognized prefix without changing text or marks.
func MarkdownPrefix(blockKind, prefix string) (string, int, bool) {
	kind, level, checked := "", 0, false
	if blockKind == "bullet" {
		switch prefix {
		case "[] ", "[ ] ":
			kind = "task"
		case "[x] ", "[X] ":
			kind, checked = "task", true
		}
	} else {
		switch prefix {
		case "# ", "## ", "### ", "#### ", "##### ", "###### ":
			kind, level = "heading", len(prefix)-1
		case "- ", "* ", "+ ":
			kind = "bullet"
		case "> ":
			kind = "quote"
		case "[] ", "[ ] ":
			kind = "task"
		case "[x] ", "[X] ":
			kind, checked = "task", true
		case "``` ":
			kind = "code"
		case "$$ ":
			kind = "math"
		default:
			if isOrderedListPrefix(prefix) {
				kind = "numbered"
			}
		}
	}
	return kind, level, checked
}
