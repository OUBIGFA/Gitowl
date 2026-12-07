package tex

import (
	"math"
	"testing"
)

func TestMatrixDelimiterOutlines(t *testing.T) {
	for _, tc := range []struct {
		env    string
		curves bool
		loops  int
	}{
		{"pmatrix", true, 1}, {"Bmatrix", true, 1}, {"bmatrix", false, 1},
		{"vmatrix", false, 1}, {"Vmatrix", false, 2},
	} {
		t.Run(tc.env, func(t *testing.T) {
			const size = 20
			b := layout(t, `\begin{`+tc.env+`} x&y \\ a&b \\ c&d \\ e&f \\ g&h \end{`+tc.env+`}`)
			if kinds(b, "outline") != 2 || kinds(b, "path") != 0 {
				t.Fatalf("expected two filled fences instead of strokes: %+v", b.Ops)
			}
			left, right := b.Ops[0], b.Ops[len(b.Ops)-1]
			l := layouter{m: fixed}
			top, bottom := l.verticalInk(Box{Ops: b.Ops[1 : len(b.Ops)-1]})
			for _, fence := range []Op{left, right} {
				if fence.Y >= top || fence.Y+fence.H <= bottom || math.Abs(float64(fence.Y+fence.H/2+size*axisHeight)) > .001 {
					t.Fatalf("fence must clear the outer rows and center on the math axis: y=%v h=%v body=[%v,%v]", fence.Y, fence.H, top, bottom)
				}
				moves, closes, curves := 0, 0, 0
				for _, step := range fence.Outline {
					switch step.Verb {
					case PathMove:
						moves++
					case PathClose:
						closes++
					case PathCurve:
						curves++
					}
				}
				if moves != tc.loops || closes != tc.loops || (curves > 0) != tc.curves {
					t.Fatalf("incorrect contour: moves=%d closes=%d curves=%d", moves, closes, curves)
				}
			}
			if len(left.Outline) != len(right.Outline) {
				t.Fatal("left and right contours have different lengths")
			}
			for i, p := range left.Outline {
				q := right.Outline[i]
				xErr := p.P[0] + q.P[0] - left.W
				if tc.env == "vmatrix" || tc.env == "Vmatrix" {
					xErr = q.P[0] - p.P[0] - size*0.10
				}
				if p.Verb != q.Verb || p.Verb != PathClose && (p.P[1] != q.P[1] || math.Abs(float64(xErr)) > .001) {
					t.Fatalf("left and right contours do not match: %v, %v", p, q)
				}
			}
		})
	}
}

func TestStretchedDoubleBarsKeepFixedWidth(t *testing.T) {
	const size = 20
	for _, src := range []string{
		`\left\|\frac{x}{y}\right\|`,
		`\begin{Vmatrix} x&y \\ a&b \\ c&d \\ e&f \\ g&h \end{Vmatrix}`,
	} {
		b := layout(t, src)
		for _, fence := range []Op{b.Ops[0], b.Ops[len(b.Ops)-1]} {
			if want := float32(size * (0.36 + 0.10)); fence.Kind != "outline" || math.Abs(float64(fence.W-want)) > .001 {
				t.Fatalf("%s: fence kind=%s width=%g, want outline of width %g", src, fence.Kind, fence.W, want)
			}
		}
	}
}

func TestAdjacentMatricesHaveThinSpace(t *testing.T) {
	const matrix = `\begin{pmatrix}a&b\\c&d\end{pmatrix}`
	one := layout(t, matrix)
	two := layout(t, matrix+matrix)
	if gap := float64(two.W - 2*one.W); math.Abs(gap-20.0*3/18) > .001 {
		t.Fatalf("adjacent matrices should have thin math space, got %v DIP", gap)
	}
}

func TestDelimitersKeepShortGlyphsAndRespectOrientation(t *testing.T) {
	short := layout(t, `\left(x\right)`)
	if kinds(short, "outline") != 0 || short.Ops[0].Text != "(" || short.Ops[2].Text != ")" {
		t.Fatalf("short parentheses must still use font glyphs: %+v", short.Ops)
	}
	b := layout(t, `\left)\frac{a}{b}\right(`)
	left, right := b.Ops[0], b.Ops[len(b.Ops)-1]
	if left.Kind != "outline" || right.Kind != "outline" || left.Outline[0].P[0] >= left.W/2 || right.Outline[0].P[0] <= right.W/2 {
		t.Fatalf("manual delimiters must follow the requested glyph's orientation: %+v, %+v", left, right)
	}
}
