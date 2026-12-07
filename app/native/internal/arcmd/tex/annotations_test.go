package tex

import (
	"math"
	"strings"
	"testing"
)

func TestStackedLabels(t *testing.T) {
	for _, tc := range []struct {
		src, plain, glyph string
		under             bool
	}{
		{`a\overset{!}{=}b`, `a=b`, "=", false},
		{`a\underset{i}{\to}b`, `a\to b`, "→", true},
		{`a\overset{!}{+}b`, `a+b`, "+", false},
		{`a\overset{!}{x}b`, `axb`, "x", false},
		{`a\stackrel{!}{+}b`, `a=b`, "+", false},
	} {
		t.Run(tc.src, func(t *testing.T) {
			b, plain := layout(t, tc.src), layout(t, tc.plain)
			if len(b.Ops) != 4 {
				t.Fatalf("expected three glyphs and one label: %+v", b.Ops)
			}
			base, label := b.Ops[1], b.Ops[2]
			if base.Text != tc.glyph || base.Y != 0 || base.X != plain.Ops[1].X || b.Ops[3].X != plain.Ops[2].X || b.W != plain.W {
				t.Fatalf("label shifts baseline or changes spacing: %+v; want spacing of %+v", b.Ops, plain.Ops)
			}
			if label.Error || label.Size >= base.Size {
				t.Fatalf("expected a script-sized label: %+v", label)
			}
			if tc.under && label.Y-label.Size*0.8 <= base.Size*0.2 || !tc.under && label.Y+label.Size*0.2 >= -base.Size*0.8 {
				t.Fatalf("label does not clear the base: %+v, %+v", base, label)
			}
		})
	}
	b := layout(t, `\overset{n}{\underset{i}{=}}`)
	if got := strings.Join(texts(b), ""); got != "=in" || b.Ops[1].Y <= 0 || b.Ops[2].Y >= 0 {
		t.Fatalf("nested labels: %+v", b.Ops)
	}
}

func TestHorizontalBracesAndBrackets(t *testing.T) {
	for _, cmd := range []string{"overbrace", "underbrace", "overbracket", "underbracket"} {
		t.Run(cmd, func(t *testing.T) {
			under := strings.HasPrefix(cmd, "under")
			script := "^"
			if under {
				script = "_"
			}
			src := `\` + cmd + `{x+y}`
			narrow := layout(t, `\`+cmd+`{x}`)
			plain := layout(t, src)
			labeled := layout(t, src+script+`{\text{a longer label}}`)
			path := plain.Ops[3]
			if path.Kind != "path" || len(path.Points) < 4 || plain.W <= narrow.W || len(labeled.Ops) != 5 || labeled.W <= plain.W {
				t.Fatalf("expected a stretchable mark and a wider label: %+v, %+v", plain, labeled)
			}
			shifted, label := labeled.Ops[3], labeled.Ops[4]
			l, r := shifted.Points[0][0], shifted.Points[len(shifted.Points)-1][0]
			span := path.Points[len(path.Points)-1][0] - path.Points[0][0]
			labelW, _, _ := fixed.Text(label.Face, label.Text, label.Size, false, false)
			if math.Abs(float64(r-l-span)) > 0.001 || math.Abs(float64((l+r)/2-label.X-labelW/2)) > 0.001 || labeled.Ops[0].Y != 0 {
				t.Fatalf("long label should be centered without stretching the mark or shifting the baseline: %+v", labeled)
			}
			for _, p := range shifted.Points {
				if under && (p[1]-path.Width/2 <= 4 || p[1]+path.Width/2 >= label.Y-label.Size*0.8) ||
					!under && (p[1]+path.Width/2 >= -16 || p[1]-path.Width/2 <= label.Y+label.Size*0.2) {
					t.Fatalf("mark overlaps the body or label: %+v, %+v", shifted, label)
				}
			}
		})
	}
	b := layout(t, `\underbrace{x+y}^{m}_n`)
	note, sup := b.Ops[len(b.Ops)-2], b.Ops[len(b.Ops)-1]
	if note.Text != "n" || note.Y <= 0 || sup.Text != "m" || sup.Y >= 0 || sup.X <= note.X {
		t.Fatalf("the matching script belongs on the brace and the opposite stays at its side: %+v", b.Ops)
	}
}

func TestStretchableArrowAccents(t *testing.T) {
	for _, tc := range []struct {
		name               string
		under, left, right bool
	}{
		{"overrightarrow", false, false, true},
		{"overleftarrow", false, true, false},
		{"overleftrightarrow", false, true, true},
		{"underrightarrow", true, false, true},
		{"underleftarrow", true, true, false},
		{"underleftrightarrow", true, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := layout(t, `\`+tc.name+`{ABC}`)
			shaft := b.Ops[3]
			if got := strings.Join(texts(b), ""); got != "ABC" || shaft.Kind != "path" || len(shaft.Points) != 2 {
				t.Fatalf("missing arrow or its base: %+v", b.Ops)
			}
			left, right := shaft.Points[0], shaft.Points[1]
			hasLeft, hasRight := false, false
			for _, head := range b.Ops[4:] {
				if head.Kind != "path" || len(head.Points) != 3 {
					t.Fatalf("invalid arrow head: %+v", head)
				}
				hasLeft = hasLeft || head.Points[1] == left && head.Points[0][0] > left[0]
				hasRight = hasRight || head.Points[1] == right && head.Points[0][0] < right[0]
				for _, p := range head.Points {
					if tc.under && p[1]-head.Width/2 <= 4 || !tc.under && p[1]+head.Width/2 >= -16 {
						t.Fatalf("arrow is on the wrong side or touches its base: %+v", head)
					}
				}
			}
			if hasLeft != tc.left || hasRight != tc.right {
				t.Fatalf("arrow direction does not match %s: %+v", tc.name, b.Ops[3:])
			}
		})
	}
}

func TestParenthesizedModulo(t *testing.T) {
	const src = `a\equiv b\pmod{n+1}`
	for _, display := range []bool{false, true} {
		b, err := layoutMode(src, 20, fixed, display)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(texts(b), ""); got != "a≡b(modn+1)" {
			t.Fatalf("unexpected congruence: %q", got)
		}
		prev, open, mod, n := b.Ops[2], b.Ops[3], b.Ops[4], b.Ops[5]
		lead := 20.0 * (8.0 / 18)
		if display {
			lead = 20
		}
		if got := float64(open.X - prev.X - 10 - 20*.04); math.Abs(got-lead) > .001 {
			t.Errorf("display=%v: leading space = %v, want %v", display, got, lead)
		}
		if mod.Italic || mod.Y != 0 || !n.Italic || n.Y != 0 || math.Abs(float64(n.X-mod.X-30)-20.0/3) > .001 {
			t.Errorf("expected an upright mod with spacing before the argument: %+v", b.Ops)
		}
	}
	if got := strings.Join(texts(layout(t, `x\pmod n`)), ""); got != "x(modn)" {
		t.Errorf("unbraced argument: %q", got)
	}
	for _, cmd := range []string{`\pmod`, `\pod`} {
		if _, err := Layout(`a`+cmd, 20, fixed); err == nil {
			t.Errorf("%s: missing argument should be an error", cmd)
		}
	}
}

func TestRelatedModuloCommands(t *testing.T) {
	for _, tc := range []struct {
		src, want   string
		left, right float32
	}{
		{`x\mod{n}`, "xmodn", 12, 6},
		{`x\mod n`, "xmodn", 12, 6},
		{`x\pod{n}`, "x(n)", 8, 0},
		{`x\bmod n`, "xmodn", 5, 5},
	} {
		t.Run(tc.src, func(t *testing.T) {
			for _, display := range []bool{false, true} {
				b, err := layoutMode(tc.src, 20, fixed, display)
				if err != nil {
					t.Fatal(err)
				}
				if got := strings.Join(texts(b), ""); got != tc.want {
					t.Fatalf("got %q, want %q", got, tc.want)
				}
				x, mark, n := b.Ops[0], b.Ops[1], b.Ops[2]
				markW, _, _ := fixed.Text(mark.Face, mark.Text, mark.Size, false, false)
				left := tc.left
				if display && tc.left != 5 {
					left = 18
				}
				if mark.Italic || mark.Error || math.Abs(float64(mark.X-x.X-10.8-left*20/18)) > .001 ||
					math.Abs(float64(n.X-mark.X-markW-tc.right*20/18)) > .001 {
					t.Errorf("display=%v: incorrect modulo spacing or style: %+v", display, b.Ops)
				}
			}
		})
	}
}

func TestModDoesNotConsumeFollowingAtoms(t *testing.T) {
	const size = 20
	for _, display := range []bool{false, true} {
		parse := func(src string) Box {
			t.Helper()
			b, err := layoutMode(src, size, fixed, display)
			if err != nil {
				t.Fatalf("display=%v, %s: %v", display, src, err)
			}
			return b
		}
		for _, tc := range [][2]string{{`\mod`, "mod"}, {`(\mod)`, "(mod)"}, {`{\mod}`, "mod"}, {`a\equiv b\mod`, "a≡bmod"}, {`a\mod{6}`, "amod6"}, {`a\mod 6`, "amod6"}} {
			if got := strings.Join(texts(parse(tc[0])), ""); got != tc[1] {
				t.Errorf("display=%v, %s: got %q, want %q", display, tc[0], got, tc[1])
			}
		}

		want := parse(`p^2`)
		for _, src := range []string{`a\equiv b\mod p^2`, `a\equiv b\mod{p^2}`} {
			b := parse(src)
			if got := strings.Join(texts(b), ""); got != "a≡bmodp2" {
				t.Fatalf("display=%v, %s: got %q", display, src, got)
			}
			p, sup := b.Ops[4], b.Ops[5]
			if !p.Italic || sup.Y != want.Ops[1].Y || math.Abs(float64((sup.X-p.X)-want.Ops[1].X)) > .001 {
				t.Errorf("display=%v, %s: p^2 must keep its own baseline and italic correction: %+v", display, src, b.Ops)
			}
		}

		b := parse(`a\equiv b\mod -1`)
		if got := strings.Join(texts(b), ""); got != "a≡bmod−1" {
			t.Fatalf("display=%v: signed operand = %q", display, got)
		}
		mod, minus, digit := b.Ops[3], b.Ops[4], b.Ops[5]
		modW, _, _ := fixed.Text(mod.Face, mod.Text, mod.Size, false, false)
		wantMinus := parse(`-1`)
		if math.Abs(float64(minus.X-mod.X-modW)-size/3.0) > .001 || math.Abs(float64(digit.X-minus.X-wantMinus.Ops[1].X)) > .001 {
			t.Errorf("display=%v: the minus must use unary spacing: %+v", display, b.Ops)
		}
	}
}

func TestSubstackProduct(t *testing.T) {
	const src = `r(x)=\prod_{\substack{p\le A\\ p\text{ 为素数}\\p\mid x}}p,`
	for _, display := range []bool{false, true} {
		b, err := layoutMode(src, 20, fixed, display)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(texts(b), ""); got != "r(x)=∏p≤Ap 为素数p∣xp," {
			t.Fatalf("display=%v: product text %q", display, got)
		}
		for _, op := range b.Ops {
			if op.Error {
				t.Fatalf("unexpected error token %+v", op)
			}
		}
		prod := b.Ops[5]
		prodWidth, _, _ := fixed.Text(prod.Face, prod.Text, prod.Size, false, false)
		prevBottom := float32(0)
		for i, row := range [][]Op{b.Ops[6:9], b.Ops[9:11], b.Ops[11:14]} {
			first, last := row[0], row[len(row)-1]
			lastWidth, _, _ := fixed.Text(last.Face, last.Text, last.Size, last.Italic, last.Bold)
			if last.Italic {
				lastWidth += last.Size * .04
			}
			if first.Size >= 20 || i > 0 && first.Y-first.Size*.8 <= prevBottom {
				t.Fatalf("display=%v: substack rows touch or are not script-sized: %+v", display, row)
			}
			if display {
				if mid := (first.X + last.X + lastWidth) / 2; math.Abs(float64(mid-prod.X-prodWidth/2)) > .001 || first.Y-first.Size*.8 <= prod.Y+prod.Size*.2 {
					t.Fatalf("expected centered rows below the product: %+v, %+v", prod, row)
				}
			} else if first.X < prod.X+prodWidth {
				t.Fatalf("expected inline substack beside the product: %+v, %+v", prod, row)
			}
			prevBottom = last.Y + last.Size*.2
		}
	}
}

func TestInlineSubstackStaysOnItsSideOfMathAxis(t *testing.T) {
	const size = 20
	const upper = `^{\substack{a\\b\\c\\d\\e}}`
	const lower = `_{\substack{f\\g\\h\\i\\j}}`
	for _, tc := range []struct{ scripts, rows string }{{upper, "abcde"}, {lower, "fghij"}, {upper + lower, "abcdefghij"}} {
		b, err := LayoutInline(`\sum`+tc.scripts, size, fixed)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(texts(b), ""); got != "∑"+tc.rows {
			t.Fatalf("%s: missing substack rows: %q", tc.scripts, got)
		}
		for _, op := range b.Ops[1:] {
			_, asc, desc := fixed.Text(op.Face, op.Text, op.Size, op.Italic, op.Bold)
			isUpper := strings.Contains("abcde", op.Text)
			if isUpper && op.Y+desc > -size*axisHeight+.001 || !isUpper && op.Y-asc < -size*axisHeight-.001 {
				t.Errorf("%s: row %q crosses the math axis: ink [%.2f, %.2f]", tc.scripts, op.Text, op.Y-asc, op.Y+desc)
			}
		}
	}
}

func TestSubstackNestedAndIncomplete(t *testing.T) {
	b := layout(t, `\sum_{\substack{\frac{1}{m}\\[.3em]n>0\\}}^k`)
	if got := strings.Join(texts(b), ""); got != "∑k1mn>0" || kinds(b, "rule") != 1 || b.Ops[5].Y <= b.Ops[3].Y {
		t.Fatalf("nested math or trailing break not handled: %+v", b.Ops)
	}
	for _, src := range []string{`\substack`, `\substack{a\\b`, `\substack{a&b}`, `\overset{x}`, `\overbrace{a+b`, strings.Repeat(`\substack{`, 65) + strings.Repeat(`}`, 65)} {
		if _, err := Layout(src, 20, fixed); err == nil {
			t.Errorf("expected an error for %q", src)
		}
	}
}
