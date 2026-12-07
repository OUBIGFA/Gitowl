package editor

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// An optional local fixture stays outside the repository and is never modified.
func BenchmarkMinimapOpening(b *testing.B) {
	text := strings.Repeat("## Topic\n\nA paragraph with a [reference](https://example.com) and some 中文文字\n\n", 100)
	if path := os.Getenv("FREEFOLIO_PERF_NOTE"); path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			b.Fatal(err)
		}
		text = string(data)
	}
	for _, enabled := range []bool{false, true} {
		name := "off"
		if enabled {
			name = "on"
		}
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				e := New(text)
				b.ReportMetric(float64(e.Engine.LeafCount()), "leaves")
				tt := ui.NewTester(func(c *ui.Context) { View(c, e, Options{Width: 1400, Column: 700, Theme: c.Theme(), Minimap: enabled}) }, 1400, 800)
				for range 5 {
					tt.Frame()
					tt.Advance(16 * time.Millisecond)
				}
			}
		})
	}
}
