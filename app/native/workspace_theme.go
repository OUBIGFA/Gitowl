package main

import (
	"runtime"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// Keep the established minimum-window contract. The redesign changes hierarchy
// and density without stealing the central review canvas from small windows.
const projectRailWidth float32 = 232

// Design authority: references/ui-design.md. Keep semantic colors and shared
// metrics here; new screens consume this scale instead of inventing a palette.
const (
	radiusSurface float32 = 16 // Dialogs and floating panels
	radiusControl float32 = 8  // Buttons, inputs, tabs and rows
	radiusInner   float32 = 8  // Status labels and hunk headers
	radiusPill    float32 = 8  // Release labels share the small-control radius
	controlHeight float32 = 36
	actionHeight  float32 = 40
	compactHeight float32 = 32
	textBody      float32 = 15
	textSecondary float32 = 14
	textHeading   float32 = 24
)

var (
	dangerOnDark  = ui.Hex("#efb0b0")
	dangerOnLight = ui.Hex("#a23434")
)

// Neutral surfaces keep the deep-purple brand on actions and focus. High-contrast
// mode keeps MyGo's system-derived colors; language and text-size preferences
// still apply in both appearances.
type workspaceColors struct {
	rail, selected, hairline ui.Color
}

func workspaceFont(locale string) string {
	if runtime.GOOS != "windows" {
		return "system-ui"
	}
	if strings.HasPrefix(locale, "zh") {
		return "Microsoft YaHei UI"
	}
	// Repository names and drafts may contain Chinese in an English interface.
	return "Segoe UI, Microsoft YaHei UI"
}

func setWorkspaceTheme(c *ui.Context) workspaceColors {
	t := *c.Theme()
	t.Font, t.FontSize = workspaceFont(c.Locale()), textBody*max(1, c.Preferences().TextScale)
	t.Radius, t.Spacing = radiusControl, 4
	colors := workspaceColors{rail: t.Surface, selected: t.SurfacePressed, hairline: t.Border}
	if !c.Preferences().HighContrast {
		if t.Dark {
			t.Background, t.Surface = ui.Hex("#19191b"), ui.Hex("#222226")
			t.SurfaceHover, t.SurfacePressed = ui.Hex("#2b2b30"), ui.Hex("#34343a")
			t.Border, t.Text, t.TextMuted = ui.Hex("#3e3e46"), ui.Hex("#ededef"), ui.Hex("#a6a6b0")
			t.Accent, t.AccentHover, t.AccentPressed, t.AccentText = ui.Hex("#c5b5dd"), ui.Hex("#d6c9e7"), ui.Hex("#b4a2d0"), ui.Hex("#251b32")
			t.Selection, t.Focus = ui.RGBA(197, 181, 221, 0.24), ui.Hex("#c5b5dd")
			t.Danger, t.Warning, t.Success = dangerOnDark, ui.Hex("#d8bd87"), ui.Hex("#a0c6aa")
			t.Scrollbar = ui.Hex("#8e8e96").Alpha(0.55)
			colors = workspaceColors{rail: ui.Hex("#131315"), selected: t.SurfacePressed, hairline: ui.Hex("#2c2c32")}
		} else {
			t.Background, t.Surface = ui.Hex("#ffffff"), ui.Hex("#fafafb")
			t.SurfaceHover, t.SurfacePressed = ui.Hex("#f0f0f3"), ui.Hex("#ececf0")
			t.Border, t.Text, t.TextMuted = ui.Hex("#ccccd2"), ui.Hex("#181818"), ui.Hex("#6a6a6a")
			t.Accent, t.AccentHover, t.AccentPressed, t.AccentText = ui.Hex("#4b3267"), ui.Hex("#5c417a"), ui.Hex("#39234f"), ui.Hex("#ffffff")
			t.Selection, t.Focus = ui.RGBA(75, 50, 103, 0.16), ui.Hex("#6b4b8c")
			t.Danger, t.Warning, t.Success = dangerOnLight, ui.Hex("#795b22"), ui.Hex("#32623f")
			t.Scrollbar = ui.Hex("#8e8e96").Alpha(0.55)
			colors = workspaceColors{rail: ui.Hex("#f7f7f8"), selected: t.SurfacePressed, hairline: ui.Hex("#e0e0e5")}
		}
	}
	c.SetTheme(&t)
	return colors
}

func workspaceColorsFor(c *ui.Context) workspaceColors {
	t := c.Theme()
	if c.Preferences().HighContrast {
		return workspaceColors{rail: t.Surface, selected: t.SurfacePressed, hairline: t.Border}
	}
	if t.Dark {
		return workspaceColors{rail: ui.Hex("#131315"), selected: ui.Hex("#34343a"), hairline: ui.Hex("#2c2c32")}
	}
	return workspaceColors{rail: ui.Hex("#f7f7f8"), selected: ui.Hex("#ececf0"), hairline: ui.Hex("#e0e0e5")}
}

func workspaceHairline(c *ui.Context) ui.Color {
	return workspaceColorsFor(c).hairline
}

func workspaceRail(c *ui.Context) ui.Color {
	return workspaceColorsFor(c).rail
}

// MyGo uses the ordinary surface while inactive. Match each native state:
// danger text on the ordinary surface, primary text on the purple surface.
func workspaceDestructiveText(c *ui.Context, primary bool) ui.Color {
	t := c.Theme()
	if !primary || !(c.WindowActive() || t.InactiveAccent == t.Accent) {
		return t.Danger
	}
	// A destructive primary action keeps the primary's readable text pair;
	// its verb and confirmation identify the risk without red-on-purple text.
	return t.AccentText
}

func workspaceCodeFont() string {
	if runtime.GOOS == "windows" {
		// Code stays monospaced; Chinese prose in real Markdown diffs must
		// not fall through DirectWrite to the old serif fallback.
		return "Consolas, Microsoft YaHei UI"
	}
	return "monospace"
}

func workspaceDiffTheme(t *ui.Theme) *editor.Theme {
	d := editor.DefaultTheme(t)
	d.LineNumber = t.TextMuted
	d.Added, d.Deleted, d.Modified = t.Success, t.Danger, d.Info
	return d
}

// workspaceGraphRailColor maps a DAG lane color index onto Gitowl's restrained
// neutral + deep-purple palette. Lane 0 always anchors on the brand deep purple;
// secondary branches use desaturated tones tuned separately for light and dark
// canvases so rails stay legible without neon glare.
func workspaceGraphRailColor(c *ui.Context, index int) ui.Color {
	t := c.Theme()
	if c.Preferences().HighContrast {
		if index%2 == 0 {
			return t.Accent
		}
		return t.Text
	}
	var palette []ui.Color
	if t.Dark {
		palette = []ui.Color{
			ui.Hex("#c5b5dd"), // Brand lavender-purple (trunk / lane 0)
			ui.Hex("#8cb4d8"), // Muted steel blue
			ui.Hex("#8ec6a9"), // Muted sage teal
			ui.Hex("#d8bd87"), // Muted ochre
			ui.Hex("#d89aa8"), // Muted rose
			ui.Hex("#9ba8df"), // Muted periwinkle
			ui.Hex("#9ec5c5"), // Muted slate cyan
			ui.Hex("#cca5d6"), // Muted plum
		}
	} else {
		palette = []ui.Color{
			ui.Hex("#4b3267"), // Brand deep purple (trunk / lane 0)
			ui.Hex("#2e5f8a"), // Muted steel blue
			ui.Hex("#2f6f55"), // Muted forest teal
			ui.Hex("#8a6423"), // Muted ochre
			ui.Hex("#934353"), // Muted rose
			ui.Hex("#465391"), // Muted slate indigo
			ui.Hex("#2f6d73"), // Muted deep cyan
			ui.Hex("#6d467a"), // Muted plum
		}
	}
	if index < 0 {
		index = -index
	}
	return palette[index%len(palette)]
}
