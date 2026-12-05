package ascii

import (
	"image"
	"sort"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// Each glyph's shape is described by its ink coverage in a shapeCols x shapeRows grid of cell regions
const (
	shapeCols = 2
	shapeRows = 3
	shapeDims = shapeCols * shapeRows
)

type glyph struct {
	r rune
	// level is the glyph's overall brightness on a perceptual 0-1 scale,
	// normalized so the palette's emptiest glyph is 0 and its densest is 1
	level float32
	// shape is the per-region brightness on a perceptual 0-1 scale
	shape [shapeDims]float32
}

type glyphSet struct {
	// ramp holds the palette's glyphs sorted by level
	ramp []glyph
}

// fontFace is the reference monospace font glyphs are measured with. Terminal fonts differ,
// but the relative density and shape of ASCII glyphs is similar across monospace fonts.
type fontFace struct {
	font   *sfnt.Font
	face   font.Face
	cellW  int
	cellH  int
	ascent int
}

var (
	refFaceOnce sync.Once
	refFace     *fontFace
)

func loadRefFace() *fontFace {
	refFaceOnce.Do(func() {
		f, err := opentype.Parse(gomono.TTF)
		if err != nil {
			return
		}
		face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: 48, DPI: 72, Hinting: font.HintingNone})
		if err != nil {
			return
		}
		adv, ok := face.GlyphAdvance('M')
		if !ok {
			return
		}
		m := face.Metrics()
		refFace = &fontFace{
			font:   f,
			face:   face,
			cellW:  adv.Ceil(),
			cellH:  (m.Ascent + m.Descent).Ceil(),
			ascent: m.Ascent.Ceil(),
		}
	})
	return refFace
}

func (ff *fontFace) has(r rune) bool {
	var buf sfnt.Buffer
	idx, err := ff.font.GlyphIndex(&buf, r)
	return err == nil && idx != 0
}

// coverage renders r and returns its ink coverage (0-1) in total and per shape region
func (ff *fontFace) coverage(r rune) (total float32, regions [shapeDims]float32) {
	img := image.NewAlpha(image.Rect(0, 0, ff.cellW, ff.cellH))
	d := font.Drawer{Dst: img, Src: image.Opaque, Face: ff.face, Dot: fixed.P(0, ff.ascent)}
	d.DrawString(string(r))

	var sums, counts [shapeDims]float32
	var sum float32
	for y := 0; y < ff.cellH; y++ {
		ry := y * shapeRows / ff.cellH
		for x := 0; x < ff.cellW; x++ {
			rx := x * shapeCols / ff.cellW
			a := float32(img.AlphaAt(x, y).A) / 255
			sums[ry*shapeCols+rx] += a
			counts[ry*shapeCols+rx]++
			sum += a
		}
	}
	for i := range regions {
		if counts[i] > 0 {
			regions[i] = sums[i] / counts[i]
		}
	}
	return sum / float32(ff.cellW*ff.cellH), regions
}

func uniqueRunes(palette string) []rune {
	seen := make(map[rune]bool)
	var out []rune
	for _, r := range palette {
		if r == '\n' || r == '\r' || r == '\t' || seen[r] {
			continue
		}
		seen[r] = true
		out = append(out, r)
	}
	return out
}

// buildGlyphSet measures the palette's glyphs. When a glyph can't be measured,
// the palette's own order is used as the brightness ramp instead.
func buildGlyphSet(palette string) *glyphSet {
	runes := uniqueRunes(palette)
	if len(runes) == 0 {
		runes = []rune(PaletteSimple)
	}

	glyphs := make([]glyph, len(runes))
	n := len(runes)

	ff := loadRefFace()
	measurable := ff != nil
	if measurable {
		for _, r := range runes {
			if r != ' ' && !ff.has(r) {
				measurable = false
				break
			}
		}
	}

	if !measurable || n == 1 {
		for i, r := range runes {
			level := float32(0.5)
			if n > 1 {
				level = float32(i) / float32(n-1)
			}
			glyphs[i] = glyph{r: r, level: level}
			for d := range glyphs[i].shape {
				glyphs[i].shape[d] = level
			}
		}
		return &glyphSet{ramp: glyphs}
	}

	totals := make([]float32, n)
	regions := make([][shapeDims]float32, n)
	for i, r := range runes {
		totals[i], regions[i] = ff.coverage(r)
	}

	minT, maxT := totals[0], totals[0]
	for i := range runes {
		minT = min(minT, totals[i])
		maxT = max(maxT, totals[i])
	}

	for i, r := range runes {
		g := glyph{r: r}
		if maxT > minT {
			// Coverage is linear light: the cell emits that fraction of the densest glyph's light
			g.level = perceptual((totals[i] - minT) / (maxT - minT))
		}
		for d := range g.shape {
			// Same normalization as the level, so a shape's average brightness matches the ramp
			if maxT > minT {
				g.shape[d] = perceptual((regions[i][d] - minT) / (maxT - minT))
			}
		}
		glyphs[i] = g
	}

	sort.SliceStable(glyphs, func(a, b int) bool { return glyphs[a].level < glyphs[b].level })
	return &glyphSet{ramp: glyphs}
}

// nearestLevel returns the ramp index whose level is closest to v
func (gs *glyphSet) nearestLevel(v float32) int {
	ramp := gs.ramp
	i := sort.Search(len(ramp), func(i int) bool { return ramp[i].level >= v })
	if i == 0 {
		return 0
	}
	if i == len(ramp) {
		return len(ramp) - 1
	}
	if v-ramp[i-1].level <= ramp[i].level-v {
		return i - 1
	}
	return i
}

// nearestShape returns the ramp index whose shape best matches s while keeping the cell's
// overall lightness l, and the match's distance. Without the lightness term, flat areas
// prefer evenly inked glyphs even when they are much brighter than the cell.
func (gs *glyphSet) nearestShape(s *[shapeDims]float32, l float32) (int, float32) {
	best, bestD := 0, float32(1e30)
	for i := range gs.ramp {
		g := &gs.ramp[i]
		dl := l - g.level
		d := shapeLevelWeight * dl * dl
		for k := range shapeDims {
			if d >= bestD {
				break
			}
			diff := s[k] - g.shape[k]
			d += diff * diff
		}
		if d < bestD {
			best, bestD = i, d
		}
	}
	return best, bestD
}

func (gs *glyphSet) shapeDist(i int, s *[shapeDims]float32, l float32) float32 {
	g := &gs.ramp[i]
	dl := l - g.level
	d := shapeLevelWeight * dl * dl
	for k := range shapeDims {
		diff := s[k] - g.shape[k]
		d += diff * diff
	}
	return d
}
