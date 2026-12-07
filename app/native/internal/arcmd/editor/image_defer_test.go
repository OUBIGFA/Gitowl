package editor

import (
	"fmt"
	"image"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestImageDecodeFollowsVisibleRegion(t *testing.T) {
	var src strings.Builder
	for i := 0; i < 45; i++ {
		fmt.Fprintf(&src, "![picture](assets/p%d.png)\n\n", i)
	}
	e := New(src.String())
	decoded := map[string]bool{}
	bmp := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 40, 30)))
	options := func(c *ui.Context) Options {
		return Options{Width: 900, Theme: c.Theme(), ProbeImage: func(string) ImageResource {
			return ImageResource{Width: 400, Height: 300, Loading: true, Deferred: true}
		}, LoadImage: func(url string) ImageResource {
			decoded[url] = true
			return ImageResource{Bitmap: bmp, Width: 400, Height: 300}
		}}
	}
	tt := ui.NewTester(func(c *ui.Context) { View(c, e, options(c)) }, 900, 650)
	tt.Frame()
	if len(decoded) == 0 || len(decoded) > 8 {
		t.Fatalf("initial decode count %d", len(decoded))
	}
	if decoded["assets/p44.png"] {
		t.Fatal("offscreen image decoded")
	}
	e.ScrollToBlock(e.Doc.Blocks[len(e.Doc.Blocks)-1].ID)
	tt.Frame()
	tt.Advance(1e9)
	tt.Frame()
	if !decoded["assets/p44.png"] {
		t.Fatal("revealed image was not decoded")
	}
}
