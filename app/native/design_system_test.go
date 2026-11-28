package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Secondary actions must remain in keyboard order even while their ink is
// hidden. This exercises the real primitive, not a duplicate preview control.
func TestContextActionRevealsForPointerAndKeyboard(t *testing.T) {
	focused := false
	clicks := 0
	tt := ui.NewTester(func(c *ui.Context) {
		setWorkspaceTheme(c)
		ui.Column(c).Fill().Padding(24).Children(func() {
			row := ui.Row(c).Width(280).Height(48).AlignItems(ui.Center)
			row.Children(func() {
				ui.Text(c, "Files").Grow(1)
				action := iconButton(c, "Refresh files", "refresh-cw").OnClick(func() { clicks++ })
				revealContextAction(row, action)
				focused = action.Focused()
			})
		})
	}, 400, 180)
	tt.Move(390, 170)
	tt.Advance(time.Second)
	info, ok := tt.AccessByRole(ui.RoleButton, "Refresh files")
	if !ok {
		t.Fatal("context action disappeared from accessibility")
	}
	r := info.Bounds
	ink := func() int {
		img := tt.Image()
		background := img.RGBAAt(int(r.X+2), int(r.Y+2))
		n := 0
		for y := int(r.Y + 8); y < int(r.Y+r.H-8); y++ {
			for x := int(r.X + 8); x < int(r.X+r.W-8); x++ {
				if dangerContrast(img.RGBAAt(x, y), background) > 3 {
					n++
				}
			}
		}
		return n
	}
	if ink() != 0 {
		t.Fatal("secondary action paints before interaction")
	}
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	tt.Advance(time.Second)
	if ink() == 0 {
		t.Fatal("pointer did not reveal secondary action")
	}
	tt.Move(390, 170)
	tt.Advance(time.Second)
	tt.Key(0, ui.KeyTab)
	tt.Advance(time.Second)
	if !focused || ink() == 0 {
		t.Fatal("Tab did not focus and reveal secondary action")
	}
	tt.Key(0, ui.KeyEnter)
	if clicks != 1 {
		t.Fatalf("keyboard activation count = %d", clicks)
	}
}

// Every shared reading surface needs a legible secondary label. Checking the
// semantic combinations also protects new screens that use the same theme.
func TestDesignSystemReadingAndActionContrast(t *testing.T) {
	for _, dark := range []bool{false, true} {
		var theme ui.Theme
		var colors workspaceColors
		tt := ui.NewTester(func(c *ui.Context) { colors = setWorkspaceTheme(c); theme = *c.Theme() }, 100, 100)
		tt.SetDark(dark)
		for name, surface := range map[string]ui.Color{"canvas": theme.Background, "input": theme.Surface, "navigation": colors.rail, "hover": theme.SurfaceHover, "selection": theme.SurfacePressed} {
			for role, text := range map[string]ui.Color{"body": theme.Text, "secondary": theme.TextMuted} {
				if ratio := contrastRatio(text, surface); ratio < 4.5 {
					t.Errorf("dark=%v %s/%s %.2f:1", dark, name, role, ratio)
				}
			}
		}
		for name, surface := range map[string]ui.Color{"normal": theme.Accent, "hover": theme.AccentHover, "pressed": theme.AccentPressed} {
			if ratio := contrastRatio(theme.AccentText, surface); ratio < 4.5 {
				t.Errorf("dark=%v primary/%s %.2f:1", dark, name, ratio)
			}
		}
	}
}
