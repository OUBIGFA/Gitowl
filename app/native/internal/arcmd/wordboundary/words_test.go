package wordboundary

import (
	"reflect"
	"testing"
)

func TestUnicodeSegments(t *testing.T) {
	for _, tc := range []struct {
		text string
		want []string
	}{
		{"我喜欢自然语言处理", []string{"我", "喜欢", "自然", "语言", "处理"}},
		{"hello, world!", []string{"hello", ",", " ", "world", "!"}},
		{"café 👨‍👩‍👧‍👦 🇨🇳", []string{"café", " ", "👨‍👩‍👧‍👦", " ", "🇨🇳"}},
		{"中文English123", []string{"中文", "English123"}},
		{"漢\ufe00字", []string{"漢\ufe00", "字"}},
	} {
		var got []string
		end := 0
		for _, s := range Spans(tc.text) {
			if s.Start != end || s.End <= s.Start {
				t.Fatalf("noncontiguous spans: %+v", s)
			}
			got = append(got, tc.text[s.Start:s.End])
			end = s.End
		}
		if end != len(tc.text) || !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("%q: %q, want %q", tc.text, got, tc.want)
		}
	}
}

func TestMovementAndEmptyInput(t *testing.T) {
	for _, tc := range []struct {
		text          string
		at, dir, want int
	}{
		{"", 0, -1, 0}, {"", 0, 1, 0}, {"hello world", 0, 1, 6},
		{"hello world", 6, -1, 0}, {"hello,world", 5, 1, 6},
		{"👨‍👩‍👧‍👦x", 0, 1, len("👨‍👩‍👧‍👦")},
	} {
		if got := Move(tc.text, tc.at, tc.dir); got != tc.want {
			t.Fatalf("%+v: %d", tc, got)
		}
	}
}

func BenchmarkChineseWordBoundaries(b *testing.B) {
	text := "我喜欢自然语言处理，这是中文与日本語混合的编辑测试"
	Spans(text)
	b.ReportAllocs()
	for b.Loop() {
		Spans(text)
	}
}
