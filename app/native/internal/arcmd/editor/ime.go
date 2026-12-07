package editor

import (
	"runtime"

	"github.com/egoist/mygo/ui"
)

// imeClient is the writing surface's text-input client. It forwards every
// query and edit to the editor, which owns text, selection and composition,
// and differs in one place: where it tells the input method the caret is.
//
// MyGo places the Windows input method's composition and candidate windows
// at the caret of the client's selection, and does so again whenever that
// rectangle changes. While a composition grows, the caret moves after each
// key, so the candidate window was moved and redrawn on every keystroke,
// first at the old caret (WM_IME_COMPOSITION arrives before the frame) and
// then at the new one. TSF-aware Windows editors report the composition's
// own range instead, which starts where the composition starts: the
// candidate window stays put while the composition is typed. Reporting the
// composition's start for the caret while composing does the same through
// MyGo's IMM32 path, and keeps the placement unchanged from key to key.
//
// Only the input method sees this answer; the editor still draws, reveals
// and measures the real caret with Editor.BoundsForRange.
type imeClient struct{ e *Editor }

// anchorCompositionStart is whether the input method's caret stays at the
// composition's start while composing. It is Windows' behavior; other
// platforms ask for ranges themselves (macOS) or follow the caret.
var anchorCompositionStart = runtime.GOOS == "windows"

func (c *imeClient) TextForRange(r ui.TextInputRange) (string, ui.TextInputRange) {
	return c.e.TextForRange(r)
}
func (c *imeClient) Selection() ui.TextInputSelection       { return c.e.Selection() }
func (c *imeClient) MarkedRange() (ui.TextInputRange, bool) { return c.e.MarkedRange() }
func (c *imeClient) ReplaceText(r *ui.TextInputRange, text string) {
	c.e.ReplaceText(r, text)
}
func (c *imeClient) SetMarkedText(r *ui.TextInputRange, text string, selected ui.TextInputRange) {
	c.e.SetMarkedText(r, text, selected)
}
func (c *imeClient) UnmarkText()                          { c.e.UnmarkText() }
func (c *imeClient) IndexForPoint(p ui.Point) (int, bool) { return c.e.IndexForPoint(p) }
func (c *imeClient) BoundsForRange(r ui.TextInputRange) (ui.Rect, ui.TextInputRange, bool) {
	return c.e.BoundsForRange(c.anchor(r))
}

// anchor is the range the input method is answered for: a collapsed range
// inside the composition stands for the composition's start.
func (c *imeClient) anchor(r ui.TextInputRange) ui.TextInputRange {
	if !anchorCompositionStart || r.Start != r.End {
		return r
	}
	if m, ok := c.e.MarkedRange(); ok && r.Start >= m.Start && r.Start <= m.End {
		return ui.TextInputRange{Start: m.Start, End: m.Start}
	}
	return r
}
