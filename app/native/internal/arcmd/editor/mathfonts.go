package editor

import (
	"embed"
	"encoding/binary"
	"fmt"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/OUBIGFA/Gitowl/app/native/internal/arcmd/pdf"
	"github.com/OUBIGFA/Gitowl/app/native/internal/arcmd/tex"
	"github.com/egoist/mygo/ui"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// Textus uses these KaTeX faces. Embedding them keeps native formulas
// consistent on machines without mathematical fonts installed.
//
//go:embed fonts/KaTeX_Main-Regular.ttf fonts/KaTeX_Math-Italic.ttf
//go:embed fonts/KaTeX_Main-Bold.ttf fonts/KaTeX_Math-BoldItalic.ttf
//go:embed fonts/KaTeX_AMS-Regular.ttf
//go:embed fonts/KaTeX_Size1-Regular.ttf
var mathFonts embed.FS

const mathAMSFamily = "KaTeX_AMS"

var mathPrimaryFaces = [...]string{"KaTeX_Main-Regular", "KaTeX_Math-Italic", "KaTeX_Main-Bold", "KaTeX_Math-BoldItalic"}
var mathFallbackFaces = [...]string{mathAMSFamily + "-Regular", "KaTeX_Size1-Regular"}

// MathFontData returns the raw TTF bytes of the embedded KaTeX faces
// (Main Regular, Main Bold, Math Italic, and Math BoldItalic) for vector PDF
// embedding.
func MathFontData() (regular, bold, mathItalic, mathBoldItalic []byte) {
	regular, _ = mathFonts.ReadFile("fonts/KaTeX_Main-Regular.ttf")
	bold, _ = mathFonts.ReadFile("fonts/KaTeX_Main-Bold.ttf")
	mathItalic, _ = mathFonts.ReadFile("fonts/KaTeX_Math-Italic.ttf")
	mathBoldItalic, _ = mathFonts.ReadFile("fonts/KaTeX_Math-BoldItalic.ttf")
	return regular, bold, mathItalic, mathBoldItalic
}

const (
	mathInkEm         = 1000
	mathInkOtherLimit = 4096
)

type mathInkState uint8

const (
	mathInkUnchecked mathInkState = iota
	mathInkPresent
	mathInkMissing
)

type mathInkBounds struct {
	top, bottom fixed.Int26_6
	state       mathInkState
}

// mathInkSet caches unscaled bounds for each style's embedded font cascade.
// Both the fast ASCII array and the bounded non-ASCII map keep misses.
type mathInkSet struct {
	mu    sync.Mutex
	faces []*sfnt.Font
	ascii [utf8.RuneSelf]mathInkBounds
	other map[rune]mathInkBounds
	buf   sfnt.Buffer
}

var mathInkSets = sync.OnceValue(func() *[5]mathInkSet {
	parse := func(data []byte) *sfnt.Font {
		face, _ := sfnt.Parse(data)
		return face
	}
	r, b, i, bi := MathFontData()
	reg, bold := parse(r), parse(b)
	sets := &[5]mathInkSet{
		{faces: []*sfnt.Font{reg}}, {faces: []*sfnt.Font{bold}},
		{faces: []*sfnt.Font{parse(i), reg}}, {faces: []*sfnt.Font{parse(bi), bold}},
	}
	for i := range sets {
		sets[i].other = make(map[rune]mathInkBounds)
	}
	for i, name := range mathFallbackFaces {
		data, _ := mathFonts.ReadFile("fonts/" + name + ".ttf")
		face := parse(data)
		for j := range sets[:4] {
			sets[j].faces = append(sets[j].faces, face)
		}
		if i == 0 {
			sets[4].faces = []*sfnt.Font{face, reg}
		}
	}
	return sets
})

// loadGlyph is called on cache misses with the set locked. Marks need the
// system shaper's positioning even when an embedded font contains them.
func (s *mathInkSet) loadGlyph(r rune) mathInkBounds {
	ink := mathInkBounds{state: mathInkMissing}
	if !unicode.IsMark(r) {
		for _, face := range s.faces {
			if face == nil {
				continue
			}
			glyph, err := face.GlyphIndex(&s.buf, r)
			if err != nil || glyph == 0 {
				continue
			}
			if segments, err := face.LoadGlyph(&s.buf, glyph, fixed.I(mathInkEm), nil); err == nil {
				ink.state = mathInkPresent
				if box := segments.Bounds(); !box.Empty() {
					ink.top, ink.bottom = box.Min.Y, box.Max.Y
				}
			}
			break
		}
	}
	if r < utf8.RuneSelf {
		s.ascii[r] = ink
	} else {
		if len(s.other) >= mathInkOtherLimit {
			clear(s.other)
		}
		s.other[r] = ink
	}
	return ink
}

func mathGlyphInk(face tex.Face, text string, size float32, italic, bold bool) (top, bottom float32, ok bool) {
	if text == "" || loadMathFonts() != nil {
		return 0, 0, false
	}
	index := 0
	if bold {
		index++
	}
	if italic {
		index += 2
	}
	if face == tex.FaceAMS {
		index = 4
	}
	set := &mathInkSets()[index]
	set.mu.Lock()
	defer set.mu.Unlock()
	var run mathInkBounds
	for _, r := range text {
		var ink mathInkBounds
		if r < utf8.RuneSelf {
			ink = set.ascii[r]
		} else {
			ink = set.other[r]
		}
		if ink.state != mathInkPresent {
			if ink.state == mathInkUnchecked {
				ink = set.loadGlyph(r)
			}
			if ink.state != mathInkPresent {
				return 0, 0, false
			}
		}
		if ink.top == ink.bottom {
			continue
		}
		if run.top == run.bottom {
			run = ink
		} else {
			run.top = min(run.top, ink.top)
			run.bottom = max(run.bottom, ink.bottom)
		}
	}
	scale := size / (64 * mathInkEm)
	return float32(run.top) * scale, float32(run.bottom) * scale, true
}

// RegisterMathPDFFonts registers the native formula faces in fallback order.
func RegisterMathPDFFonts(w *pdf.Writer) {
	reg, bold, it, boldIt := MathFontData()
	w.RegisterFontData(pdf.FontMath, false, false, reg)
	w.RegisterFontData(pdf.FontMath, true, false, bold)
	w.RegisterFontData(pdf.FontMathItalic, false, true, it)
	w.RegisterFontData(pdf.FontMathItalic, true, true, boldIt)
	for _, name := range mathFallbackFaces {
		data, _ := mathFonts.ReadFile("fonts/" + name + ".ttf")
		w.RegisterFontData(pdf.FontMath, false, false, data)
		if name == mathAMSFamily+"-Regular" {
			w.RegisterFontData(pdf.FontMathAMS, false, false, data)
		}
	}
}

// mathFontCollection packages the original faces without changing their names
// or outlines. TTC directories use offsets from the start of the collection.
func mathFontCollection() ([]byte, error) {
	files := append(mathPrimaryFaces[:], mathFallbackFaces[:]...)
	const header = 12
	start := header + 4*len(files)
	size := start
	fonts := make([][]byte, len(files))
	for i, name := range files {
		data, err := mathFonts.ReadFile("fonts/" + name + ".ttf")
		if err != nil {
			return nil, err
		}
		fonts[i] = data
		size += (len(data) + 3) &^ 3
	}
	be := binary.BigEndian
	collection := make([]byte, size)
	copy(collection, "ttcf\x00\x01\x00\x00")
	be.PutUint32(collection[8:], uint32(len(fonts)))
	for i, data := range fonts {
		if len(data) < header || string(data[:4]) != "\x00\x01\x00\x00" {
			return nil, fmt.Errorf("invalid TrueType header for %s", files[i])
		}
		end := header + 16*int(be.Uint16(data[4:]))
		if end > len(data) {
			return nil, fmt.Errorf("invalid TrueType directory for %s", files[i])
		}
		be.PutUint32(collection[header+4*i:], uint32(start))
		copy(collection[start:], data)
		for j := header; j < end; j += 16 {
			off := be.Uint32(data[j+8:])
			length := be.Uint32(data[j+12:])
			if uint64(off)+uint64(length) > uint64(len(data)) {
				return nil, fmt.Errorf("invalid TrueType table for %s", files[i])
			}
			be.PutUint32(collection[start+j+8:], uint32(start)+off)
		}
		start += (len(data) + 3) &^ 3
	}
	return collection, nil
}

// Register the collection on first use, not at startup. One registration
// lets the text backend build its font collection only once.
var loadMathFonts = sync.OnceValue(func() error {
	data, err := mathFontCollection()
	if err != nil {
		return err
	}
	return ui.RegisterFont(data, "")
})
