// Package wordboundary supplies one Unicode word model for selection, movement
// and deletion. Its Chinese/Japanese dictionary is data from ICU, not editor code.
package wordboundary

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/binary"
	"io"
	"sort"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/clipperhouse/uax29/v2/graphemes"
	"github.com/clipperhouse/uax29/v2/words"
)

//go:embed dictionary.bin.gz
var compressed []byte

type lexicon struct {
	data               string
	count, limit, text int
}

var dictionary = sync.OnceValue(func() lexicon {
	z, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		panic(err)
	}
	b, err := io.ReadAll(z)
	if err != nil {
		panic(err)
	}
	if err := z.Close(); err != nil {
		panic(err)
	}
	if len(b) < 11 || string(b[:5]) != "FFWD1" {
		panic("wordboundary: invalid dictionary")
	}
	n := int(binary.LittleEndian.Uint32(b[5:9]))
	d := lexicon{string(b), n, int(binary.LittleEndian.Uint16(b[9:11])), 11 + 4*(n+1) + 2*n}
	if d.text > len(b) || int(d.offset(n)) != len(b)-d.text {
		panic("wordboundary: invalid dictionary offsets")
	}
	return d
})

func (d lexicon) offset(i int) uint32 {
	p := 11 + 4*i
	return uint32(d.data[p]) | uint32(d.data[p+1])<<8 | uint32(d.data[p+2])<<16 | uint32(d.data[p+3])<<24
}
func (d lexicon) word(i int) string {
	return d.data[d.text+int(d.offset(i)) : d.text+int(d.offset(i+1))]
}
func (d lexicon) cost(i int) int {
	p := 11 + 4*(d.count+1) + 2*i
	return int(d.data[p]) | int(d.data[p+1])<<8
}

// Span uses UTF-8 offsets. Native text services convert only the selected span.
type Span struct{ Start, End int }

func dictionaryRune(r rune) bool {
	return unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r) || r == 'ー'
}

// Spans retains punctuation and spaces as separate Unicode segments, while
// contiguous Chinese/Japanese text is divided by minimum dictionary cost.
func Spans(text string) []Span {
	var result []Span
	for at := 0; at < len(text); {
		r, size := utf8.DecodeRuneInString(text[at:])
		if dictionaryRune(r) {
			end := at + size
			for end < len(text) {
				r, size = utf8.DecodeRuneInString(text[end:])
				if !dictionaryRune(r) && !unicode.IsMark(r) {
					break
				}
				end += size
			}
			for _, s := range splitDictionary(text[at:end]) {
				result = append(result, Span{s.Start + at, s.End + at})
			}
			at = end
			continue
		}
		end := at + size
		for end < len(text) {
			r, size = utf8.DecodeRuneInString(text[end:])
			if dictionaryRune(r) {
				break
			}
			end += size
		}
		for it := words.FromString(text[at:end]); it.Next(); {
			result = append(result, Span{at + it.Start(), at + it.End()})
		}
		at = end
	}
	return result
}

func splitDictionary(text string) []Span {
	d := dictionary()
	positions := make([]int, 0, utf8.RuneCountInString(text)+1)
	for it := graphemes.FromString(text); it.Next(); {
		positions = append(positions, it.Start())
	}
	positions = append(positions, len(text))
	n := len(positions) - 1
	cost, next := make([]int, n+1), make([]int, n)
	for i := n - 1; i >= 0; i-- {
		// An unknown code point remains selectable; no text is discarded.
		cost[i], next[i] = 255+cost[i+1], i+1
		for j := i + 1; j <= min(n, i+d.limit); j++ {
			prefix := text[positions[i]:positions[j]]
			k := sort.Search(d.count, func(k int) bool { return d.word(k) >= prefix })
			if k == d.count || !strings.HasPrefix(d.word(k), prefix) {
				break
			}
			if d.word(k) == prefix {
				v := d.cost(k) + cost[j]
				if v < cost[i] || v == cost[i] && j > next[i] {
					cost[i], next[i] = v, j
				}
			}
		}
	}
	var out []Span
	for i := 0; i < n; i = next[i] {
		out = append(out, Span{positions[i], positions[next[i]]})
	}
	return out
}

// At selects the segment under the pointer; an end-of-line click selects the
// final segment. Empty lines have an empty selection.
func At(text string, offset int) Span {
	ss := Spans(text)
	for _, s := range ss {
		if offset < s.End {
			return s
		}
	}
	if len(ss) > 0 {
		return ss[len(ss)-1]
	}
	return Span{}
}

// Move follows native word movement: backwards skip leading whitespace then
// one segment; forwards finish the segment and skip trailing whitespace.
func Move(text string, offset, direction int) int {
	offset = max(0, min(offset, len(text)))
	ss := Spans(text)
	if direction < 0 {
		for i := len(ss) - 1; i >= 0; i-- {
			s := ss[i]
			if s.Start >= offset {
				continue
			}
			if strings.TrimSpace(text[s.Start:min(s.End, offset)]) == "" {
				offset = s.Start
				continue
			}
			return s.Start
		}
		return 0
	}
	for i, s := range ss {
		if s.End <= offset {
			continue
		}
		end := s.End
		for i++; i < len(ss) && strings.TrimSpace(text[ss[i].Start:ss[i].End]) == ""; i++ {
			end = ss[i].End
		}
		return end
	}
	return len(text)
}
