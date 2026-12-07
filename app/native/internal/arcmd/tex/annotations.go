package tex

import "strings"

// annotate keeps the base on its baseline and clears the actual ink on both boxes.
func (l *layouter) annotate(base, label Box, size float32, under bool) Box {
	if len(label.Ops) == 0 {
		return base
	}
	top, bottom := l.verticalInk(base)
	labelTop, labelBottom := l.verticalInk(label)
	gap := size * 0.14
	y := top - gap - labelBottom
	if under {
		y = bottom + gap - labelTop
	}
	w := max(base.W, label.W)
	var out Box
	out.place(base, (w-base.W)/2, 0)
	out.place(label, (w-label.W)/2, y)
	return out
}

func (b *Box) addMarkPath(points [][2]float32, stroke float32) {
	b.Ops = append(b.Ops, Op{Kind: "path", Points: points, Width: stroke})
	for _, pt := range points {
		b.Ascent = max(b.Ascent, -pt[1]+stroke/2)
		b.Descent = max(b.Descent, pt[1]+stroke/2)
	}
}

func (l *layouter) horizontalBrace(n *node, size float32) Box {
	base := l.list(n.args[0], size, true)
	top, bottom := l.verticalInk(base)
	stroke, gap := max(1, size*0.05), inkClearance(size)
	w := max(base.W, size*0.65)
	y, dir := top-gap-stroke/2, float32(-1)
	if strings.HasPrefix(n.text, "under") {
		y, dir = bottom+gap+stroke/2, 1
	}
	left, right := stroke/2, w-stroke/2
	out := Box{W: w}
	out.place(base, (w-base.W)/2, 0)
	if strings.HasSuffix(n.text, "bracket") {
		yOuter := y + dir*size*0.14
		out.addMarkPath([][2]float32{{left, y}, {left, yOuter}, {right, yOuter}, {right, y}}, stroke)
	} else {
		out.addMarkPath(bracePoints(left, right, y, dir, size), stroke)
	}
	return out
}

// bracePoints keeps the curl and the cusp compact as the horizontal span grows.
func bracePoints(left, right, y, dir, size float32) [][2]float32 {
	mid := (left + right) / 2
	bend := min((right-left)/4, size*0.56)
	shoulder := y + dir*size*0.13
	points := make([][2]float32, 1, 27)
	points[0] = [2]float32{left, y}
	curve := func(cx, cy, x, y float32) {
		start := points[len(points)-1]
		for i := 1; i <= 6; i++ {
			t := float32(i) / 6
			s := 1 - t
			points = append(points, [2]float32{s*s*start[0] + 2*s*t*cx + t*t*x, s*s*start[1] + 2*s*t*cy + t*t*y})
		}
	}
	curve(left+bend*0.22, shoulder, left+bend, shoulder)
	points = append(points, [2]float32{mid - bend, shoulder})
	curve(mid-bend*0.22, shoulder, mid, y+dir*size*0.26)
	for i := len(points) - 2; i >= 0; i-- {
		pt := points[i]
		points = append(points, [2]float32{left + right - pt[0], pt[1]})
	}
	return points
}

func (l *layouter) accentArrow(base Box, name string, size, top, bottom float32) Box {
	leftHead := strings.Contains(name, "left")
	rightHead := name == "arrow" || strings.Contains(name, "right")
	stroke, gap := max(1, size*0.05), inkClearance(size)
	head := size * 0.14
	wing := head * 0.7
	w := max(base.W, size*0.5, stroke+2*head)
	left, right := stroke/2, w-stroke/2
	y := top - gap - wing - stroke/2
	if strings.HasPrefix(name, "under") {
		y = bottom + gap + wing + stroke/2
	}
	out := Box{W: w}
	out.place(base, (w-base.W)/2, 0)
	out.addMarkPath([][2]float32{{left, y}, {right, y}}, stroke)
	if leftHead {
		out.addMarkPath([][2]float32{{left + head, y - wing}, {left, y}, {left + head, y + wing}}, stroke)
	}
	if rightHead {
		out.addMarkPath([][2]float32{{right - head, y - wing}, {right, y}, {right - head, y + wing}}, stroke)
	}
	return out
}

func (l *layouter) substack(n *node, size float32) Box {
	rows := make([]Box, len(n.args))
	w := float32(0)
	for i, line := range n.args {
		row := l.list(line, size, false)
		top, bottom := l.verticalInk(row)
		row.Ascent, row.Descent = -top, bottom
		rows[i] = row
		w = max(w, row.W)
	}
	var out Box
	y := float32(0)
	for i, row := range rows {
		if i > 0 {
			skip := max(size*0.86, rows[i-1].Descent+row.Ascent+size*0.14)
			y += max(0, skip+n.rowGaps[i-1]*size)
		}
		out.place(row, (w-row.W)/2, y)
	}
	var centered Box
	centered.place(out, 0, (out.Ascent-out.Descent)/2-size*axisHeight)
	return centered
}
