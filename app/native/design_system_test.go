package main

import (
	"testing"
	"time"

	"github.com/OUBIGFA/Gitowl/app/native/locales"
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
		if contrastRatio(theme.Border, theme.Background) < 1.4 {
			t.Errorf("dark=%v border too faint against background: %.2f", dark, contrastRatio(theme.Border, theme.Background))
		}
		if contrastRatio(colors.hairline, theme.Background) < 1.2 {
			t.Errorf("dark=%v hairline too faint against background: %.2f", dark, contrastRatio(colors.hairline, theme.Background))
		}
	}
}

func TestWorkspaceSegmentedSupportsKeyboardAndSelection(t *testing.T) {
	selected := 0
	changes := 0
	tt := ui.NewTester(func(c *ui.Context) {
		setWorkspaceTheme(c)
		ui.Column(c).Fill().Padding(24).Children(func() {
			workspaceSegmented(c.Key("sort"), &selected, "Name", "Modified").Label("Sort").OnChange(func() { changes++ })
		})
	}, 360, 120)
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleRadioGroup, "Sort"); !ok {
		t.Fatal("segmented control missing radio group role")
	}
	if err := tt.Click("Modified"); err != nil {
		t.Fatal(err)
	}
	if selected != 1 || changes != 1 {
		t.Fatalf("click selection failed: selected=%d changes=%d", selected, changes)
	}
	tt.Key(0, ui.KeyLeft)
	if selected != 0 || changes != 2 {
		t.Fatalf("keyboard left arrow failed: selected=%d changes=%d", selected, changes)
	}
}

func TestWorkspaceTitleBarResponsiveRemotePlacement(t *testing.T) {
	now := time.Now()
	for _, tc := range []struct {
		width, height int
	}{
		{1180, 760},
		{900, 620},
	} {
		a := designEvidenceApp(t, now, "changes")
		tt := designEvidenceTester(a, tc.width, tc.height, "zh-Hans", false)
		tx := locales.In("zh-Hans")
		// Tier 1 (48 DIP repo tab bar) clears the 138 DIP native caption area.
		switcher := visibleControl(t, tt, nativeDialogLabel("zh-Hans", "workbench.repoSwitcher"), tc.width, tc.height)
		if switcher.Y < 0 || switcher.Y+switcher.H > 48 || switcher.X+switcher.W > float32(tc.width)-138 {
			t.Fatalf("%dx%d top repo bar intruded into window caption area: switcher=%+v", tc.width, tc.height, switcher)
		}
		// Tier 2 (44 DIP Git action toolbar) keeps remote and inspector controls within [48, 92].
		// The basic workbench shows the professional view toggle there, and the
		// expanded one adds the inspector toggle in the same band.
		pro := visibleControl(t, tt, nativeDialogLabel("zh-Hans", "workbench.proView"), tc.width, tc.height)
		if pro.Y < 48 || pro.Y+pro.H > 92 {
			t.Fatalf("%dx%d professional view toggle left [48,92] band: %+v", tc.width, tc.height, pro)
		}
		a.setProWorkbench(true)
		tt.Frame()
		pull := visibleControl(t, tt, tx.PullUpdates(), tc.width, tc.height)
		push := visibleControl(t, tt, tx.PushChanges(), tc.width, tc.height)
		insp := visibleControl(t, tt, nativeDialogLabel("zh-Hans", "workbench.toolbarInspector"), tc.width, tc.height)
		if pull.Y < 48 || pull.Y+pull.H > 92 || push.Y < 48 || push.Y+push.H > 92 || insp.Y < 48 || insp.Y+insp.H > 92 {
			t.Fatalf("%dx%d action toolbar controls left [48,92] band: pull=%+v push=%+v insp=%+v", tc.width, tc.height, pull, push, insp)
		}
	}
}
