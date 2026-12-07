package editor

import (
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/OUBIGFA/Gitowl/app/native/internal/arcmd/document"
	"github.com/OUBIGFA/Gitowl/app/native/internal/arcmd/i18n"
	"github.com/egoist/mygo/ui"
)

// The minimap is a quiet, frameless overview of the document at the editor's
// right margin. It is built from the block geometry the layout already keeps,
// so it costs nothing to shape; a capped block profile keeps painting fast on
// long documents.
const (
	minimapWidth     = 72
	minimapPadX      = 12
	minimapPadY      = 16
	minimapStripPadY = 4
	minimapMinThumb  = 28
	minimapMaxItems  = 240
)

// minimapKind orders block classes by visual priority when very dense
// documents collapse multiple short blocks into one slot.
type minimapKind uint8

const (
	minimapKindNone minimapKind = iota
	minimapKindRule
	minimapKindText
	minimapKindList
	minimapKindQuote
	minimapKindCard
	minimapKindHeading3
	minimapKindHeading2
	minimapKindHeading1
)

type minimapItem struct {
	kind   minimapKind
	y0, y1 float32 // normalized [0, 1] vertical span of totalH
	width  float32 // natural width fraction [0.32, 0.96]
	seed   uint32
}

type minimapProfile struct {
	items []minimapItem
}

// minimapKey identifies the geometry a profile was built from. Document
// revision alone is not enough: materializing offscreen rows can change
// heights without a revision, and width changes re-wrap the text.
type minimapKey struct {
	doc        *document.Document
	revision   uint64
	width      float32
	height     float32
	contentEnd float32
	totalH     float32
	handles    int
	lazy       bool
}

type minimapState struct {
	room     float32
	dragging bool
	grabFrac float32
	key      minimapKey
	profile  minimapProfile
	valid    bool
	builds   uint64 // test/diagnostic counter
}

func minimapTextBlockEmpty(b *document.Block) bool {
	if len(b.Children) > 0 {
		return false
	}
	for _, r := range b.Runs {
		if strings.TrimSpace(r.Text) != "" {
			return false
		}
	}
	return true
}

func minimapBlockRunes(b *document.Block) int {
	if b == nil {
		return 0
	}
	n := 0
	for _, r := range b.Runs {
		n += utf8.RuneCountInString(strings.TrimSpace(r.Text))
	}
	return n
}

func minimapBlockKind(b *document.Block) minimapKind {
	if b == nil {
		return minimapKindText
	}
	switch b.Kind {
	case "heading":
		if minimapTextBlockEmpty(b) {
			return minimapKindNone
		}
		if b.Level <= 1 {
			return minimapKindHeading1
		}
		if b.Level == 2 {
			return minimapKindHeading2
		}
		return minimapKindHeading3
	case "paragraph", "toggle":
		if minimapTextBlockEmpty(b) {
			return minimapKindNone
		}
		return minimapKindText
	case "bullet", "numbered", "task":
		if minimapTextBlockEmpty(b) {
			return minimapKindNone
		}
		return minimapKindList
	case "quote":
		if minimapTextBlockEmpty(b) {
			return minimapKindNone
		}
		return minimapKindQuote
	case "callout":
		return minimapKindQuote
	case "rule":
		return minimapKindRule
	default:
		return minimapKindCard
	}
}

func minimapBlockWidth(b *document.Block, kind minimapKind) float32 {
	runes := minimapBlockRunes(b)
	if runes == 0 {
		if kind == minimapKindHeading1 {
			return 0.72
		}
		return 0.68
	}
	if kind == minimapKindHeading1 || kind == minimapKindHeading2 || kind == minimapKindHeading3 {
		return min(float32(0.92), max(float32(0.32), 0.28+float32(runes)*0.028))
	}
	rem := runes % 48
	if rem == 0 {
		rem = 48
	}
	return min(float32(0.96), max(float32(0.32), 0.34+0.60*float32(rem)/48))
}

// minimapReserve returns the room the strip takes, 0 when it is off or the
// page left beside it is too narrow. It runs after the outline's reserve.
func (e *Editor) minimapReserve(o Options) float32 {
	want := o.Minimap && !e.printing && len(e.noteAncestors) == 0 && o.Width >= 700
	margin := (o.Width - pageColumn(o.Width, o.Column)) / 2
	for i := range e.visibleRows(0) {
		r := e.indexedRow(i).rect
		margin = min(margin, o.Width-r.X-r.W)
	}
	for i := range e.visibleDecorations(0) {
		r := e.indexedDecoration(i).rect
		margin = min(margin, o.Width-r.X-r.W)
	}
	extra := float32(0)
	if !e.outlineState.left && e.outlineState.mode == outlineFloating {
		extra = railWidth
	}
	want = want && margin >= minimapWidth+extra+40
	if !e.outlineState.left && (e.OutlineOpen() || e.outlineState.panelHovered) {
		want = false
	}
	if !want {
		e.minimap.dragging = false
		e.minimap.room = 0
		return 0
	}
	e.minimap.room = minimapWidth
	return minimapWidth
}

// minimapTotalHeight is the vertical span represented by the minimap track.
// Sharing the scroll container's full height keeps block positions aligned
// with the viewport thumb in short documents, footers, and typewriter mode.
func (e *Editor) minimapTotalHeight() float32 {
	return max(float32(1), max(e.contentEnd, e.outlineState.scrollMax+e.viewport))
}

// minimapProfile builds or reuses the normalized block profile from block
// geometry. It reads through indexedHandle so lazy Y offsets apply.
func (e *Editor) minimapProfile() *minimapProfile {
	s := &e.minimap
	totalH := e.minimapTotalHeight()
	key := minimapKey{
		doc:        e.Doc,
		revision:   e.Revision(),
		width:      e.width,
		height:     e.height,
		contentEnd: e.contentEnd,
		totalH:     totalH,
		handles:    len(e.handles),
		lazy:       e.hasLazyY,
	}
	if s.valid && s.key == key {
		return &s.profile
	}
	s.key, s.valid = key, true
	s.builds++
	s.profile = minimapProfile{}
	if len(e.handles) == 0 || e.contentEnd <= 0 {
		return &s.profile
	}
	docH := totalH
	items := make([]minimapItem, 0, min(len(e.handles), minimapMaxItems))
	minSlot := float32(1) / float32(minimapMaxItems)
	for i := range e.handles {
		h := e.indexedHandle(i)
		if h.index < 0 || h.index >= len(e.Doc.Blocks) {
			continue
		}
		blk := e.Doc.Blocks[h.index]
		kind := minimapBlockKind(blk)
		if kind == minimapKindNone {
			continue
		}
		top := h.top
		bottom := e.contentEnd
		if i+1 < len(e.handles) {
			bottom = e.indexedHandle(i + 1).top
		}
		if bottom <= top {
			bottom = top + 1
		}
		y0 := min(max(top/docH, 0), 1)
		y1 := min(max(bottom/docH, y0), 1)
		width := minimapBlockWidth(blk, kind)
		seed := uint32(i)*2654435761 + uint32(h.index)*37
		if len(items) > 0 {
			prev := &items[len(items)-1]
			if len(items) >= minimapMaxItems || y0-prev.y0 < minSlot {
				if y1 > prev.y1 {
					prev.y1 = y1
				}
				if kind >= prev.kind {
					prev.kind = kind
					prev.width = width
					prev.seed = seed
				}
				continue
			}
		}
		items = append(items, minimapItem{
			kind:  kind,
			y0:    y0,
			y1:    y1,
			width: width,
			seed:  seed,
		})
	}
	s.profile.items = items
	return &s.profile
}

// minimapTop is where the track starts. A collapsed right outline keeps its
// expand button at the top of the same edge, so the track starts below it.
func (e *Editor) minimapTop() float32 {
	top := float32(minimapPadY)
	s := &e.outlineState
	if !s.left && s.mode == outlineBeside && !s.open {
		top = max(top, s.buttonTop+36)
	}
	return top
}

// minimapGeometry returns the track and viewport thumb in the strip's local
// coordinates.
func (e *Editor) minimapGeometry() (track, thumb ui.Rect) {
	top := e.minimapTop()
	bottom := float32(minimapPadY)
	if e.scrollEndsShown() {
		bottom = max(bottom, float32(16+scrollEndsH+16))
	}
	track = ui.Rect{
		X: minimapPadX,
		Y: minimapStripPadY,
		W: e.minimap.room - 2*minimapPadX,
		H: e.viewport - top - bottom,
	}
	if track.W <= 0 || track.H <= 0 {
		return ui.Rect{}, ui.Rect{}
	}
	maxScroll := e.outlineState.scrollMax
	contentH := max(e.viewport, e.minimapTotalHeight())
	thumbH := track.H
	if maxScroll > 0 && contentH > e.viewport {
		thumbH = min(track.H, max(float32(minimapMinThumb), track.H*e.viewport/contentH))
	}
	y := track.Y
	if maxScroll > 0 {
		y += (track.H - thumbH) * min(max(e.Scroll.Y/maxScroll, 0), 1)
	}
	return track, ui.Rect{X: track.X, Y: y, W: track.W, H: thumbH}
}

// minimapScrollFor maps a pointer position on the track to a scroll offset.
// top is the thumb's top within the track; grab is where the press landed
// inside it, so a drag keeps that point under the pointer.
func minimapScrollFor(y, trackY, trackH, thumbH, grab, maxScroll float32) float32 {
	if maxScroll <= 0 || trackH <= thumbH {
		return 0
	}
	top := min(max(y-grab, trackY), trackY+trackH-thumbH)
	return maxScroll * (top - trackY) / (trackH - thumbH)
}

// scrollFromMinimap hands the scroll to the strip, canceling any glide or
// outline jump so they do not fight the pointer.
func (e *Editor) scrollFromMinimap(c *ui.Context, y float32, track ui.Rect, thumbH float32) {
	maxScroll := e.outlineState.scrollMax
	grab := e.minimap.grabFrac * thumbH
	target := min(max(minimapScrollFor(y, track.Y, track.H, thumbH, grab, maxScroll), 0), maxScroll)
	// Taking the pointer cancels an outline jump or a glide even when the
	// target happens to be where the page already is.
	e.scrollGlide.active = false
	e.outlineState.jump.id = ""
	if target == e.Scroll.Y {
		return
	}
	e.reveal = false
	e.Scroll.Y = target
	c.After(0)
}

// minimapView draws the strip and handles its presses. rightInset is the
// room a right-side outline takes, so the strip sits inside it.
func (e *Editor) minimapView(c *ui.Context, pane ui.Element, theme *ui.Theme, rightInset float32) {
	if e.minimap.room <= 0 || e.viewport <= 0 {
		return
	}
	if theme == nil {
		theme = c.Theme()
	}
	// The frame that opens a floating right outline sees the previous
	// frame's reserve; step aside at once rather than under its panel.
	if !e.outlineState.left && e.outlineState.mode == outlineFloating && e.outlineState.floating {
		return
	}
	track, thumb := e.minimapGeometry()
	if track.W <= 0 || track.H <= 0 {
		return
	}
	top := e.minimapTop()
	stripTop := max(float32(0), top-minimapStripPadY)
	stripH := track.H + 2*minimapStripPadY
	strip := ui.Box(c.Key("minimap")).Absolute().Top(stripTop).Width(e.minimap.room).Height(stripH).
		KeepFocus().FocusRing(false).Cursor(ui.CursorPointer).Role(ui.RoleScroll).
		Label(i18n.T("文档小地图导航")).Tooltip(i18n.T("文档小地图"))
	if rightInset <= 0 {
		barWidth := (ui.ScrollbarStyle{}).Resolve(theme).TrackWidth
		rightInset = barWidth
		if !e.outlineState.left && e.outlineState.mode == outlineFloating && !e.outlineState.floating {
			rightInset = max(float32(6), barWidth) + railWidth
		}
	}
	strip.Right(rightInset)
	strip.HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind != ui.InputScroll || ev.Mods&(ui.Shift|ui.Cmd|ui.Ctrl) != 0 {
			return false
		}
		if math.Abs(float64(ev.DY)) < .01 || abs32(ev.DX) > abs32(ev.DY) {
			return false
		}
		maxScroll := e.outlineState.scrollMax
		next := min(max(0, e.Scroll.Y+ev.DY), maxScroll)
		if next == e.Scroll.Y {
			return false
		}
		e.scrollGlide.active = false
		e.outlineState.jump.id = ""
		e.reveal = false
		e.Scroll.Y = next
		c.After(0)
		return true
	})
	if _, _, held := strip.Dragged(); held {
		_, y, _ := strip.PointerPosition()
		if !e.minimap.dragging {
			e.minimap.dragging = true
			if y >= thumb.Y && y <= thumb.Y+thumb.H && thumb.H > 0 {
				e.minimap.grabFrac = (y - thumb.Y) / thumb.H
			} else {
				e.minimap.grabFrac = 0.5
			}
		}
		e.scrollFromMinimap(c, y, track, thumb.H)
	} else {
		e.minimap.dragging = false
	}
	hovered := strip.Hovered()
	dragging := e.minimap.dragging
	hoverTarget := float32(0)
	if hovered || dragging {
		hoverTarget = 1
	}
	hover := strip.Animate("minimap-hover", hoverTarget, 160*time.Millisecond)
	_, ptrY, ptrOK := strip.PointerPosition()
	profile := e.minimapProfile()
	strip.Draw(func(p *ui.Painter, r ui.Rect) {
		e.paintMinimap(p, r, theme, hover, dragging, ptrY, ptrOK, profile)
	})
}

func (e *Editor) paintMinimap(p *ui.Painter, r ui.Rect, t *ui.Theme, hover float32, dragging bool, ptrY float32, ptrOK bool, profile *minimapProfile) {
	track, thumb := e.minimapGeometry()
	if track.W <= 0 || track.H <= 0 {
		return
	}
	track.X += r.X
	track.Y += r.Y
	thumb.X += r.X
	thumb.Y += r.Y
	ptrY += r.Y

	ink := t.Text
	boost := 1 + 0.55*hover
	trackEnd := track.Y + track.H

	paintLines := func(xStart, y0, y1, maxW, lastW, alpha float32, seed uint32) {
		const (
			pitch = float32(4)
			lineH = float32(1.5)
		)
		y := y0
		lineIdx := 0
		for {
			isLast := y+pitch+lineH > y1
			w := lastW
			if !isLast {
				frac := 0.86 + 0.12*float32((seed+uint32(lineIdx)*17)%7)/6
				w = maxW * frac
			}
			p.Fill(ui.Rect{X: xStart, Y: y, W: max(float32(4), w), H: lineH}, ink.Alpha(alpha), 0.75)
			y += pitch
			lineIdx++
			if y+lineH > y1 {
				break
			}
		}
	}

	for i := range profile.items {
		item := &profile.items[i]
		y0 := track.Y + item.y0*track.H
		if y0 >= trackEnd {
			break
		}
		y1 := min(track.Y+item.y1*track.H, trackEnd)
		switch item.kind {
		case minimapKindHeading1:
			p.Fill(ui.Rect{X: track.X, Y: y0, W: max(float32(8), item.width*track.W), H: min(float32(3), trackEnd-y0)}, ink.Alpha(0.36*boost), 1.5)
		case minimapKindHeading2:
			p.Fill(ui.Rect{X: track.X, Y: y0, W: max(float32(6), item.width*track.W), H: min(float32(2.5), trackEnd-y0)}, ink.Alpha(0.28*boost), 1.25)
		case minimapKindHeading3:
			p.Fill(ui.Rect{X: track.X, Y: y0, W: max(float32(5), item.width*track.W), H: min(float32(2), trackEnd-y0)}, ink.Alpha(0.22*boost), 1)
		case minimapKindText:
			paintLines(track.X, y0, y1, track.W, item.width*track.W, 0.11*boost, item.seed)
		case minimapKindList:
			p.Fill(ui.Rect{X: track.X + 1, Y: y0, W: 2, H: min(float32(2), trackEnd-y0)}, ink.Alpha(0.22*boost), 1)
			innerW := max(float32(4), track.W-6)
			paintLines(track.X+6, y0, y1, innerW, item.width*innerW, 0.12*boost, item.seed)
		case minimapKindQuote:
			barH := min(max(float32(3), y1-y0-1), trackEnd-y0)
			p.Fill(ui.Rect{X: track.X + 1, Y: y0, W: 1.5, H: barH}, ink.Alpha(0.22*boost), 0.75)
			innerW := max(float32(4), track.W-6)
			paintLines(track.X+6, y0, y1, innerW, item.width*innerW, 0.10*boost, item.seed)
		case minimapKindCard:
			cardTop := y0 + 1
			if cardTop < trackEnd {
				cardH := min(max(float32(3), y1-y0-2), trackEnd-cardTop)
				p.Fill(ui.Rect{X: track.X, Y: cardTop, W: track.W, H: cardH}, ink.Alpha(0.065*boost), 2)
				if cardH >= 8 {
					p.Fill(ui.Rect{X: track.X + 2, Y: cardTop + 2, W: max(float32(4), track.W-4), H: 1.5}, ink.Alpha(0.11*boost), 0.75)
				}
			}
		case minimapKindRule:
			ruleY := y0 + max(float32(0), (y1-y0-1)/2)
			if ruleY < trackEnd {
				p.Fill(ui.Rect{X: track.X + 0.06*track.W, Y: ruleY, W: 0.88 * track.W, H: 1}, ink.Alpha(0.16*boost), 0.5)
			}
		}
	}

	if !dragging && hover > 0.05 && ptrOK && ptrY >= track.Y && ptrY <= trackEnd && (ptrY < thumb.Y || ptrY > thumb.Y+thumb.H) {
		p.Fill(ui.Rect{X: track.X, Y: ptrY, W: track.W, H: 1}, ink.Alpha(0.14*hover), 0.5)
	}

	lens := ui.Rect{X: track.X - 4, Y: thumb.Y, W: track.W + 8, H: thumb.H}
	alpha := 0.055 + 0.045*hover
	if dragging {
		alpha += 0.03
	}
	p.Fill(lens, ink.Alpha(alpha), 6)
	inset := min(float32(4), max(float32(0), lens.H/4))
	barH := max(float32(4), lens.H-2*inset)
	p.Fill(ui.Rect{X: lens.X, Y: lens.Y + inset, W: 2, H: barH}, t.Accent.Alpha(0.55+0.35*hover), 1)
}
