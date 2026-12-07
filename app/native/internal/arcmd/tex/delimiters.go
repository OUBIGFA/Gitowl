package tex

import "strings"

// delimiter keeps ordinary glyphs for short fences and builds larger ones
// as filled outlines, so a long curve isn't stitched out of stroke joins.
func (l *layouter) delimiter(d string, ext, size float32, left bool) Box {
	if ext <= size*0.62 {
		return l.text(d, size, false, false)
	}
	h := 2 * ext
	w := min(size*0.54, size*0.28+ext*0.10)
	switch d {
	case "∣":
		w = size * 0.26
	case "∥":
		w = size * 0.36
	}
	stem := size * 0.068
	if l.bold {
		stem *= 1.2
	}
	gap := size * 0.10
	xOffset := float32(0)
	if !left {
		xOffset = gap
	}
	mirror := strings.Contains(")]⌋⌉}⟩", d)
	point := func(x, y float32) [2]float32 {
		if mirror {
			x = w - x
		}
		return [2]float32{x + xOffset, y}
	}
	var path []PathStep
	add := func(verb PathVerb, x, y float32) {
		path = append(path, PathStep{Verb: verb, P: point(x, y)})
	}
	curve := func(x1, y1, x2, y2, x, y float32) {
		path = append(path, PathStep{Verb: PathCurve, C1: point(x1, y1), C2: point(x2, y2), P: point(x, y)})
	}
	closePath := func() { path = append(path, PathStep{Verb: PathClose}) }
	rect := func(x1, x2 float32) {
		add(PathMove, x1, 0)
		add(PathLine, x2, 0)
		add(PathLine, x2, h)
		add(PathLine, x1, h)
		closePath()
	}
	switch d {
	case "(", ")":
		// Keep the shoulders curved and the middle nearly vertical, with the
		// thickest ink at the stem and short, tapered tips like a math glyph.
		shoulder := min(ext, size*1.85)
		outer, inner, tip := w*0.11, w*0.11+min(stem*1.2, w*0.27), w*0.93
		taper := size * 0.045
		add(PathMove, tip, 0)
		curve(w*0.44, shoulder*0.10, outer, shoulder*0.52, outer, shoulder)
		if shoulder < ext {
			add(PathLine, outer, h-shoulder)
		}
		curve(outer, h-shoulder*0.52, w*0.44, h-shoulder*0.10, tip, h)
		add(PathLine, tip, h-taper)
		curve(w*0.55, h-shoulder*0.18, inner, h-shoulder*0.55, inner, h-shoulder)
		if shoulder < ext {
			add(PathLine, inner, shoulder)
		}
		curve(inner, shoulder*0.55, w*0.55, shoulder*0.18, tip, taper)
		closePath()
	case "{", "}":
		// The tips and center cusp keep their size while the straight stems stretch.
		turn := min(ext*0.47, size*0.43)
		outer, inner := w*0.33, w*0.33+min(stem, w*0.23)
		tip, cusp := w*0.91, w*0.07
		trim := stem * 0.57
		add(PathMove, tip, 0)
		curve(w*0.48, 0, outer, turn*0.42, outer, turn)
		add(PathLine, outer, ext-turn)
		curve(outer, ext-turn*0.41, w*0.23, ext-trim/2, cusp, ext-trim/2)
		add(PathLine, cusp, ext+trim/2)
		curve(w*0.23, ext+trim/2, outer, ext+turn*0.41, outer, ext+turn)
		add(PathLine, outer, h-turn)
		curve(outer, h-turn*0.42, w*0.48, h, tip, h)
		add(PathLine, tip, h-trim)
		curve(w*0.62, h-trim, inner, h-turn*0.52, inner, h-turn)
		add(PathLine, inner, ext+turn)
		curve(inner, ext+turn*0.33, w*0.42, ext+trim, cusp+stem, ext)
		curve(w*0.42, ext-trim, inner, ext-turn*0.33, inner, ext-turn)
		add(PathLine, inner, turn)
		curve(inner, turn*0.52, w*0.62, trim, tip, trim)
		closePath()
	case "[", "]", "⌊", "⌋", "⌈", "⌉":
		outer, inner, tip := w*0.14, w*0.14+stem, w*0.92
		top, bottom := float32(0), h
		if d != "⌊" && d != "⌋" {
			top = stem * 0.72
		}
		if d != "⌈" && d != "⌉" {
			bottom = h - stem*0.72
		}
		add(PathMove, outer, 0)
		add(PathLine, outer, h)
		if bottom < h {
			add(PathLine, tip, h)
			add(PathLine, tip, bottom)
		}
		add(PathLine, inner, bottom)
		add(PathLine, inner, top)
		if top > 0 {
			add(PathLine, tip, top)
			add(PathLine, tip, 0)
		}
		closePath()
	case "⟨", "⟩":
		tip, middle := w*0.94, w*0.10
		add(PathMove, tip-stem, 0)
		add(PathLine, middle, ext)
		add(PathLine, tip-stem, h)
		add(PathLine, tip, h)
		add(PathLine, middle+stem, ext)
		add(PathLine, tip, 0)
		closePath()
	case "∣":
		rect((w-stem)/2, (w+stem)/2)
	case "∥":
		first, second := (w-stem)/2-size*0.08, (w-stem)/2+size*0.08
		rect(first, first+stem)
		rect(second, second+stem)
	default:
		return l.text(d, size, false, false)
	}
	axis := size * axisHeight
	return Box{W: w + gap, Ascent: ext + axis, Descent: ext - axis, Ops: []Op{{
		Kind: "outline", Y: -axis - ext, W: w + gap, H: h, Outline: path,
	}}}
}
