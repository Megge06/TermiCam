package ascii

import (
	"fmt"
	"math"
	"unicode/utf8"
)

// Palette presets
const (
	PaletteSimple   = " .:-=+*#%@"
	PaletteDetailed = " .'`^\",:;Il!i><~+_-?][}{1)(|\\/tfjrxnuvczXYUJCLQ0OZmwqpdbkhao*#MW&8%B@$"
)

// DefaultRatio is the character aspect ratio used when none is given
const DefaultRatio = 0.45

// RenderMode decides how characters are chosen for each cell
type RenderMode int

const (
	// ModeShape picks the palette character whose shape best matches the cell
	ModeShape RenderMode = iota
	// ModeEdges uses the brightness ramp and draws | / - \ along strong edges
	ModeEdges
	// ModeClassic maps each cell's brightness to the palette ramp
	ModeClassic
	// ModeHalfBlock draws two vertical pixels per cell with ▀ and separate fg/bg colors
	ModeHalfBlock
	NumRenderModes
)

var renderModeNames = [NumRenderModes]string{"shape", "edges", "classic", "halfblock"}

func (m RenderMode) String() string {
	if m < 0 || m >= NumRenderModes {
		return "unknown"
	}
	return renderModeNames[m]
}

// ParseRenderMode is the inverse of RenderMode.String
func ParseRenderMode(s string) (RenderMode, bool) {
	for i, name := range renderModeNames {
		if name == s {
			return RenderMode(i), true
		}
	}
	return ModeShape, false
}

// ColorStyle decides how cell colors are drawn
type ColorStyle int

const (
	// ColorOff draws plain characters
	ColorOff ColorStyle = iota
	// ColorForeground colors each character with its cell's color
	ColorForeground
	// ColorVivid colors each character with its cell's hue at a raised lightness,
	// so the character carries brightness and the color carries hue
	ColorVivid
	// ColorBackground fills each cell with a darkened version of its color behind a lighter character
	ColorBackground
	NumColorStyles
)

var colorStyleNames = [NumColorStyles]string{"off", "foreground", "vivid", "background"}

func (c ColorStyle) String() string {
	if c < 0 || c >= NumColorStyles {
		return "unknown"
	}
	return colorStyleNames[c]
}

// ParseColorStyle is the inverse of ColorStyle.String
func ParseColorStyle(s string) (ColorStyle, bool) {
	for i, name := range colorStyleNames {
		if name == s {
			return ColorStyle(i), true
		}
	}
	return ColorOff, false
}

// Options configures a single Render call
type Options struct {
	// TargetWidth is the output width in characters
	TargetWidth int
	// Ratio is a character's width divided by its height
	Ratio   float64
	Mirror  bool
	Palette string
	Mode    RenderMode
	Color   ColorStyle
	Depth   ColorDepth
	// Dither diffuses each cell's brightness error to its neighbours
	Dither bool
}

// GridHeight is the output height in characters for a given image and output width
func GridHeight(imgWidth, imgHeight, targetWidth int, ratio float64) int {
	if imgWidth <= 0 {
		return 1
	}
	if ratio <= 0 {
		ratio = DefaultRatio
	}
	h := int(float64(targetWidth*imgHeight/imgWidth) * ratio)
	if h <= 0 {
		h = 1
	}
	return h
}

// Tuning constants
const (
	// Per-sample smoothing between frames: small (noise) changes are blended,
	// large (motion) changes come through immediately
	smoothMinAlpha  = 0.35
	smoothSnapDelta = 0.12

	// Auto-contrast stretches between these percentiles of the frame's lightness
	contrastLowPct  = 0.01
	contrastHighPct = 0.99
	// contrastMinSpan caps the stretch so flat, noisy scenes aren't blown up
	contrastMinSpan = 0.3
	// contrastFollow is how fast the stretch follows the scene (per frame)
	contrastFollow = 0.15

	// A cell keeps its previous character unless the new one is better by this margin
	rampHysteresis       = 0.03
	shapeHysteresisRatio = 1.15
	shapeHysteresisAbs   = 0.004

	// shapeExponent sharpens sampled shape vectors so edges pick edge-like glyphs
	shapeExponent = 1.6
	// shapeLevelWeight is how much matching the cell's overall lightness counts against matching its shape
	shapeLevelWeight = 12

	// Edge strength (lightness change per cell width) and coherence needed for an edge character
	edgeThreshold      = 0.25
	edgeCoherence      = 0.55
	edgeKeepMultiplier = 0.75

	halfBlockHysteresis = 0.06

	// vividSaturationBoost compensates for lightened colors looking paler
	vividSaturationBoost = 2.2
)

const edgeChars = "|/-\\"

// sel values below zero mark cells without a ramp index
const (
	selNone = -1
	selEdge = -2 // selEdge - k is edge character k
)

type stateKey struct {
	cols, rows int
	mode       RenderMode
	mirror     bool
	palette    string
}

// Renderer converts RGB24 frames to text. It keeps state between frames
// (temporal smoothing, auto-contrast, character hysteresis), so use one per stream.
type Renderer struct {
	palette string
	glyphs  *glyphSet

	key     stateKey
	hasPrev bool
	prevSub []rgbf
	prevSel []int32

	contrastInit bool
	lo, hi       float32 // smoothed percentiles
	cLo, cScale  float32 // stretch for the current frame

	xs, xe, ys, ye []int
	sums           []float32
	sub            []rgbf
	subL           []float32
	cellRGB        []rgbf
	cellL          []float32
	sel            []int32
	chars          []rune
	fg, bg         []termColor
	errCur         []float32
	errNext        []float32
	tensor         [][3]float32
	out            []byte
}

// NewRenderer creates a renderer with empty state
func NewRenderer() *Renderer {
	return &Renderer{}
}

// Render converts an RGB24 frame to text
func (r *Renderer) Render(pix []byte, imgWidth, imgHeight int, o Options) (string, error) {
	if imgWidth <= 0 || imgHeight <= 0 || o.TargetWidth <= 0 {
		return "", fmt.Errorf("invalid dimensions: imgWidth=%d, imgHeight=%d, targetWidth=%d", imgWidth, imgHeight, o.TargetWidth)
	}
	if len(pix) < imgWidth*imgHeight*3 {
		return "", fmt.Errorf("frame too small: got %d bytes, want %d", len(pix), imgWidth*imgHeight*3)
	}
	if o.Palette == "" {
		o.Palette = PaletteSimple
	}
	if o.Mode < 0 || o.Mode >= NumRenderModes {
		o.Mode = ModeShape
	}
	if o.Depth == DepthNone {
		o.Color = ColorOff
	}

	cols := o.TargetWidth
	rows := GridHeight(imgWidth, imgHeight, cols, o.Ratio)
	sx, sy := subGrid(o.Mode)

	if r.glyphs == nil || r.palette != o.Palette {
		r.glyphs = buildGlyphSet(o.Palette)
		r.palette = o.Palette
	}

	key := stateKey{cols: cols, rows: rows, mode: o.Mode, mirror: o.Mirror, palette: o.Palette}
	if key != r.key || !r.hasPrev {
		r.key = key
		r.hasPrev = false
		r.resize(cols, rows, sx, sy)
	}

	r.sample(pix, imgWidth, imgHeight, cols*sx, rows*sy, o.Mirror)
	r.smooth()
	r.lightness(cols, rows, sx, sy)

	clear(r.fg)
	clear(r.bg)

	switch o.Mode {
	case ModeHalfBlock:
		r.selectHalfBlock(cols, rows, o)
	case ModeShape:
		r.selectShape(cols, rows, o.Dither)
		r.colorize(o)
	case ModeEdges:
		r.selectClassic(cols, rows, o.Dither)
		r.overlayEdges(cols, rows, imgWidth, imgHeight)
		r.colorize(o)
	default:
		r.selectClassic(cols, rows, o.Dither)
		r.colorize(o)
	}

	copy(r.prevSel, r.sel)
	r.hasPrev = true

	return r.emit(cols, rows), nil
}

func subGrid(m RenderMode) (int, int) {
	switch m {
	case ModeShape, ModeEdges:
		return shapeCols, shapeRows
	case ModeHalfBlock:
		return 1, 2
	default:
		return 1, 1
	}
}

func (r *Renderer) resize(cols, rows, sx, sy int) {
	cells := cols * rows
	subs := cells * sx * sy
	r.sub = make([]rgbf, subs)
	r.prevSub = make([]rgbf, subs)
	r.subL = make([]float32, subs)
	r.cellRGB = make([]rgbf, cells)
	r.cellL = make([]float32, cells)
	r.sel = make([]int32, cells)
	r.prevSel = make([]int32, cells)
	r.chars = make([]rune, cells)
	r.fg = make([]termColor, cells)
	r.bg = make([]termColor, cells)
	r.tensor = make([][3]float32, cells)
	r.sums = make([]float32, cols*sx*3)
	// Dither rows are padded by one on each side
	r.errCur = make([]float32, cols+2)
	r.errNext = make([]float32, cols+2)
}

// spans splits n pixels into parts intervals of at least one pixel
func spans(start, end []int, n, parts int) ([]int, []int) {
	start, end = start[:0], end[:0]
	for k := range parts {
		s := k * n / parts
		e := (k + 1) * n / parts
		if e <= s {
			e = s + 1
		}
		if e > n {
			e, s = n, n-1
		}
		start = append(start, s)
		end = append(end, e)
	}
	return start, end
}

// sample box-filters the frame into a gw x gh grid, averaging in linear light
func (r *Renderer) sample(pix []byte, imgW, imgH, gw, gh int, mirror bool) {
	r.xs, r.xe = spans(r.xs, r.xe, imgW, gw)
	r.ys, r.ye = spans(r.ys, r.ye, imgH, gh)
	sums := r.sums

	for j := range gh {
		clear(sums)
		y0, y1 := r.ys[j], r.ye[j]
		for y := y0; y < y1; y++ {
			row := pix[y*imgW*3 : (y+1)*imgW*3]
			for i := range gw {
				var sr, sg, sb float32
				for x := r.xs[i]; x < r.xe[i]; x++ {
					p := row[x*3 : x*3+3 : x*3+3]
					sr += srgbToLinear[p[0]]
					sg += srgbToLinear[p[1]]
					sb += srgbToLinear[p[2]]
				}
				sums[i*3] += sr
				sums[i*3+1] += sg
				sums[i*3+2] += sb
			}
		}
		for i := range gw {
			n := float32((r.xe[i] - r.xs[i]) * (y1 - y0))
			dst := i
			if mirror {
				dst = gw - 1 - i
			}
			r.sub[j*gw+dst] = rgbf{sums[i*3] / n, sums[i*3+1] / n, sums[i*3+2] / n}
		}
	}
}

// smooth blends each sample with the previous frame to suppress sensor noise
func (r *Renderer) smooth() {
	if !r.hasPrev {
		copy(r.prevSub, r.sub)
		return
	}
	for i, c := range r.sub {
		p := r.prevSub[i]
		d := perceptual(c.luminance()) - perceptual(p.luminance())
		if d < 0 {
			d = -d
		}
		a := min(max(d/smoothSnapDelta, smoothMinAlpha), 1)
		c = rgbf{p.r + a*(c.r-p.r), p.g + a*(c.g-p.g), p.b + a*(c.b-p.b)}
		r.sub[i] = c
		r.prevSub[i] = c
	}
}

// lightness computes per-sample and per-cell lightness with auto-contrast applied, and per-cell colors
func (r *Renderer) lightness(cols, rows, sx, sy int) {
	for i, c := range r.sub {
		r.subL[i] = perceptual(c.luminance())
	}

	gw := cols * sx
	inv := 1 / float32(sx*sy)
	for y := range rows {
		for x := range cols {
			var c rgbf
			for ry := range sy {
				base := (y*sy+ry)*gw + x*sx
				for rx := range sx {
					s := r.sub[base+rx]
					c.r += s.r
					c.g += s.g
					c.b += s.b
				}
			}
			c = rgbf{c.r * inv, c.g * inv, c.b * inv}
			r.cellRGB[y*cols+x] = c
			r.cellL[y*cols+x] = perceptual(c.luminance())
		}
	}

	r.updateContrast(r.subL)
	for i, v := range r.subL {
		r.subL[i] = r.stretch(v)
	}
	for i, v := range r.cellL {
		r.cellL[i] = r.stretch(v)
	}
}

func (r *Renderer) updateContrast(values []float32) {
	var hist [256]int
	for _, v := range values {
		hist[int(clamp01(v)*255+0.5)]++
	}
	n := len(values)
	lowTarget := int(float64(n) * contrastLowPct)
	highTarget := int(float64(n) * contrastHighPct)

	lo, hi := 0, 255
	cum := 0
	foundLo := false
	for b, c := range hist {
		cum += c
		if !foundLo && cum > lowTarget {
			lo, foundLo = b, true
		}
		if cum > highTarget {
			hi = b
			break
		}
	}

	flo, fhi := float32(lo)/255, float32(hi)/255
	if !r.contrastInit {
		r.lo, r.hi = flo, fhi
		r.contrastInit = true
	} else {
		r.lo += contrastFollow * (flo - r.lo)
		r.hi += contrastFollow * (fhi - r.hi)
	}

	lo32, hi32 := r.lo, r.hi
	if hi32-lo32 < contrastMinSpan {
		mid := (lo32 + hi32) / 2
		lo32, hi32 = mid-contrastMinSpan/2, mid+contrastMinSpan/2
		if lo32 < 0 {
			hi32 -= lo32
			lo32 = 0
		}
		if hi32 > 1 {
			lo32 -= hi32 - 1
			hi32 = 1
		}
	}
	r.cLo = lo32
	r.cScale = 1 / (hi32 - lo32)
}

func (r *Renderer) stretch(v float32) float32 {
	return clamp01((v - r.cLo) * r.cScale)
}

// diffuse spreads a quantization error to unvisited neighbours (Floyd–Steinberg).
// The error rows are padded by one, so cell x lives at index x+1.
func diffuse(cur, next []float32, x int, e float32) {
	cur[x+2] += e * 7 / 16
	next[x] += e * 3 / 16
	next[x+1] += e * 5 / 16
	next[x+2] += e * 1 / 16
}

func (r *Renderer) nextDitherRow() {
	r.errCur, r.errNext = r.errNext, r.errCur
	clear(r.errNext)
}

func (r *Renderer) prev(i int) int32 {
	if !r.hasPrev {
		return selNone
	}
	return r.prevSel[i]
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// selectClassic maps each cell's lightness to the nearest glyph on the brightness ramp
func (r *Renderer) selectClassic(cols, rows int, dither bool) {
	gs := r.glyphs
	clear(r.errCur)
	clear(r.errNext)

	for y := range rows {
		for x := range cols {
			i := y*cols + x
			v := r.cellL[i]
			if dither {
				v = clamp01(v + r.errCur[x+1])
			}

			idx := gs.nearestLevel(v)
			if p := r.prev(i); p >= 0 && int(p) < len(gs.ramp) && int(p) != idx {
				if abs32(v-gs.ramp[p].level) <= abs32(v-gs.ramp[idx].level)+rampHysteresis {
					idx = int(p)
				}
			}

			r.sel[i] = int32(idx) // #nosec G115 -- Safe. Index into a palette of at most a few hundred runes
			r.chars[i] = gs.ramp[idx].r
			if dither {
				diffuse(r.errCur, r.errNext, x, v-gs.ramp[idx].level)
			}
		}
		r.nextDitherRow()
	}
}

// selectShape picks the glyph whose per-region coverage best matches the cell's sub-samples
func (r *Renderer) selectShape(cols, rows int, dither bool) {
	gs := r.glyphs
	gw := cols * shapeCols
	clear(r.errCur)
	clear(r.errNext)

	var s [shapeDims]float32
	for y := range rows {
		for x := range cols {
			i := y*cols + x
			var e float32
			if dither {
				e = r.errCur[x+1]
			}

			var peak float32
			for ry := range shapeRows {
				base := (y*shapeRows+ry)*gw + x*shapeCols
				for rx := range shapeCols {
					v := clamp01(r.subL[base+rx] + e)
					s[ry*shapeCols+rx] = v
					peak = max(peak, v)
				}
			}
			l := clamp01(r.cellL[i] + e)

			// Global contrast enhancement: push darker regions down relative to the brightest one
			if peak > 0 {
				for k := range s {
					s[k] = peak * float32(math.Pow(float64(s[k]/peak), shapeExponent))
				}
			}

			idx, d := gs.nearestShape(&s, l)
			if p := r.prev(i); p >= 0 && int(p) < len(gs.ramp) && int(p) != idx {
				if gs.shapeDist(int(p), &s, l) <= d*shapeHysteresisRatio+shapeHysteresisAbs {
					idx = int(p)
				}
			}

			r.sel[i] = int32(idx) // #nosec G115 -- Safe. Index into a palette of at most a few hundred runes
			r.chars[i] = gs.ramp[idx].r
			if dither {
				diffuse(r.errCur, r.errNext, x, l-gs.ramp[idx].level)
			}
		}
		r.nextDitherRow()
	}
}

// overlayEdges replaces characters along strong, coherent edges with | / - \
func (r *Renderer) overlayEdges(cols, rows, imgW, imgH int) {
	gw, gh := cols*shapeCols, rows*shapeRows
	// Express gradients as lightness change per cell width, with the true pixel spacing on each axis
	cellW := float32(imgW) / float32(cols)
	kx := cellW * float32(gw) / float32(imgW) / 8
	ky := cellW * float32(gh) / float32(imgH) / 8

	at := func(x, y int) float32 {
		x = min(max(x, 0), gw-1)
		y = min(max(y, 0), gh-1)
		return r.subL[y*gw+x]
	}

	clear(r.tensor)
	for y := range gh {
		for x := range gw {
			gx := (at(x+1, y-1) + 2*at(x+1, y) + at(x+1, y+1) - at(x-1, y-1) - 2*at(x-1, y) - at(x-1, y+1)) * kx
			gy := (at(x-1, y+1) + 2*at(x, y+1) + at(x+1, y+1) - at(x-1, y-1) - 2*at(x, y-1) - at(x+1, y-1)) * ky
			t := &r.tensor[(y/shapeRows)*cols+x/shapeCols]
			t[0] += gx * gx
			t[1] += gy * gy
			t[2] += gx * gy
		}
	}

	for i, t := range r.tensor {
		jxx, jyy, jxy := t[0], t[1], t[2]
		energy := jxx + jyy
		if energy <= 0 {
			continue
		}
		strength := float32(math.Sqrt(float64(energy / shapeDims)))
		coherence := float32(math.Sqrt(float64((jxx-jyy)*(jxx-jyy)+4*jxy*jxy))) / energy

		threshold := float32(edgeThreshold)
		if p := r.prev(i); p <= selEdge {
			threshold *= edgeKeepMultiplier
		}
		if strength < threshold || coherence < edgeCoherence {
			continue
		}

		// Dominant gradient direction in degrees, y pointing down; the edge runs perpendicular to it
		theta := 0.5 * math.Atan2(float64(2*jxy), float64(jxx-jyy)) * 180 / math.Pi
		var k int
		switch {
		case theta >= -22.5 && theta < 22.5:
			k = 0 // horizontal gradient, vertical edge
		case theta >= 22.5 && theta < 67.5:
			k = 1 // gradient down-right, edge rises to the right
		case theta <= -22.5 && theta > -67.5:
			k = 3
		default:
			k = 2
		}
		r.sel[i] = int32(selEdge - k)
		r.chars[i] = rune(edgeChars[k])
	}
}

// colorize assigns per-cell colors for the text modes
func (r *Renderer) colorize(o Options) {
	if o.Color == ColorOff {
		return
	}
	for i, c := range r.cellRGB {
		if r.chars[i] == ' ' && o.Color != ColorBackground {
			continue
		}
		lab := toOklab(c)
		switch o.Color {
		case ColorForeground:
			r.fg[i] = quantize(restyle(lab, lab.l, saturationBoost), o.Depth)
		case ColorVivid:
			r.fg[i] = quantize(restyle(lab, 0.6+0.35*lab.l, vividSaturationBoost), o.Depth)
		case ColorBackground:
			r.bg[i] = quantize(restyle(lab, 0.5*lab.l, saturationBoost), o.Depth)
			r.fg[i] = quantize(restyle(lab, 0.45+0.55*lab.l, saturationBoost), o.Depth)
		}
	}
}

// selectHalfBlock draws the top sample as foreground and the bottom one as background of ▀.
// Without color, each half is thresholded and drawn with ' ', ▀, ▄ or █.
func (r *Renderer) selectHalfBlock(cols, rows int, o Options) {
	if o.Color != ColorOff {
		for y := range rows {
			for x := range cols {
				i := y*cols + x
				top := toOklab(r.sub[(2*y)*cols+x])
				bottom := toOklab(r.sub[(2*y+1)*cols+x])
				r.chars[i] = '▀'
				r.sel[i] = selNone
				r.fg[i] = quantize(restyle(top, top.l, saturationBoost), o.Depth)
				r.bg[i] = quantize(restyle(bottom, bottom.l, saturationBoost), o.Depth)
			}
		}
		return
	}

	// Bits per cell: 1 = top lit, 2 = bottom lit
	clear(r.sel)
	clear(r.errCur)
	clear(r.errNext)
	for hy := range rows * 2 {
		bit := int32(1)
		if hy%2 == 1 {
			bit = 2
		}
		for x := range cols {
			i := (hy/2)*cols + x
			v := r.subL[hy*cols+x]
			var on bool
			if o.Dither {
				v = clamp01(v + r.errCur[x+1])
				on = v > 0.5
				lit := float32(0)
				if on {
					lit = 1
				}
				diffuse(r.errCur, r.errNext, x, v-lit)
			} else {
				threshold := float32(0.5) + halfBlockHysteresis
				if p := r.prev(i); p >= 0 && p&bit != 0 {
					threshold = 0.5 - halfBlockHysteresis
				}
				on = v > threshold
			}
			if on {
				r.sel[i] |= bit
			}
		}
		r.nextDitherRow()
	}

	blocks := [4]rune{' ', '▀', '▄', '█'}
	for i, s := range r.sel {
		r.chars[i] = blocks[s&3]
	}
}

// emit writes the characters with SGR codes only where the color changes, resetting at each line end
func (r *Renderer) emit(cols, rows int) string {
	out := r.out[:0]
	for y := range rows {
		var curFg, curBg termColor
		for x := range cols {
			i := y*cols + x
			fg, bg := r.fg[i], r.bg[i]
			needFg := fg != 0 && fg != curFg
			needBg := bg != 0 && bg != curBg
			if needFg || needBg {
				out = append(out, "\x1b["...)
				if needFg {
					out = appendColorParams(out, fg, false)
					curFg = fg
				}
				if needBg {
					if needFg {
						out = append(out, ';')
					}
					out = appendColorParams(out, bg, true)
					curBg = bg
				}
				out = append(out, 'm')
			}
			out = utf8.AppendRune(out, r.chars[i])
		}
		if curFg != 0 || curBg != 0 {
			out = append(out, "\x1b[0m"...)
		}
		if y < rows-1 {
			out = append(out, '\n')
		}
	}
	r.out = out
	return string(out)
}
