package editor

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// Ported from ArcMD 14e92c1: a picture that failed to load is picked by a
// click and offers replace, reveal and delete from its context menu.
func TestBrokenImageClickAndContextMenu(t *testing.T) {
	var chose, revealed string
	e, tt := imageTester("Before\n\n![description](photo.png)\n\nAfter", 600, ImageResource{Problem: ImageMissing, Local: true},
		func(id, src string) { chose = src }, func(src string) { revealed = src })
	label := ""
	for _, a := range tt.AccessAll() {
		if strings.HasPrefix(a.Name, "无法显示图片：") {
			label = a.Name
		}
	}
	if label == "" {
		t.Fatal("missing broken picture placeholder")
	}
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := e.Engine.LeafAt(e.Caret).Block; got.Kind != "image" {
		t.Fatalf("placeholder click left the caret on %q", got.Kind)
	}
	if err := tt.RightClick(label); err != nil {
		t.Fatal(err)
	}
	menu := strings.Join(tt.Menu(), "|")
	for _, want := range []string{"重新选择图片", "在文件夹中显示", "删除"} {
		if !strings.Contains(menu, want) {
			t.Fatalf("placeholder menu %q lacks %q", menu, want)
		}
	}
	if err := tt.ChooseMenuItem("重新选择图片"); err != nil {
		t.Fatal(err)
	}
	if chose != "photo.png" {
		t.Fatalf("replace got %q", chose)
	}
	tt.Frame()
	if err := tt.RightClick(label); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("在文件夹中显示"); err != nil {
		t.Fatal(err)
	}
	if revealed != "photo.png" {
		t.Fatalf("reveal got %q", revealed)
	}
	tt.Frame()
	if err := tt.RightClick(label); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("删除"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(e.Doc.Blocks) != 2 || e.Doc.Blocks[0].Text() != "Before" || e.Doc.Blocks[1].Text() != "After" {
		t.Fatalf("placeholder delete left %d blocks", len(e.Doc.Blocks))
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Frame()
	if len(e.Doc.Blocks) != 3 || e.Doc.Blocks[1].URL != "photo.png" {
		t.Fatal("placeholder delete could not be undone")
	}
}
