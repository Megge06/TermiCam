package ascii

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
	"unicode/utf8"
)

func solid(w, h int, r, g, b byte) []byte {
	pix := make([]byte, w*h*3)
	for i := 0; i < w*h; i++ {
		pix[i*3], pix[i*3+1], pix[i*3+2] = r, g, b
	}
	return pix
}

// horizontalGradient goes from black on the left to white on the right
func horizontalGradient(w, h int) []byte {
	pix := make([]byte, w*h*3)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			v := byte(x * 255 / (w - 1)) // #nosec G115 -- Safe. Always 0-255
			i := (y*w + x) * 3
			pix[i], pix[i+1], pix[i+2] = v, v, v
		}
	}
	return pix
}

func stripSGR(s string) string {
	var b strings.Builder
	in := false
	for _, r := range s {
		switch {
		case r == 0x1b:
			in = true
		case in:
			if r == 'm' {
				in = false
			}
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func TestGridHeightMatchesLegacyFormula(t *testing.T) {
	for _, tc := range []struct {
		w, h, cols int
		ratio      float64
	}{{640, 480, 100, 0.45}, {640, 360, 37, 0.5}, {1280, 720, 1, 0.45}} {
		want := int(float64(tc.cols*tc.h/tc.w) * tc.ratio)
		if want <= 0 {
			want = 1
		}
		if got := GridHeight(tc.w, tc.h, tc.cols, tc.ratio); got != want {
			t.Errorf("GridHeight(%d,%d,%d,%v) = %d, want %d", tc.w, tc.h, tc.cols, tc.ratio, got, want)
		}
	}
}

func TestRenderDimensionsAllModes(t *testing.T) {
	const w, h, cols = 160, 120, 40
	pix := horizontalGradient(w, h)
	rows := GridHeight(w, h, cols, DefaultRatio)

	for mode := RenderMode(0); mode < NumRenderModes; mode++ {
		for style := ColorStyle(0); style < NumColorStyles; style++ {
			for _, depth := range []ColorDepth{DepthTrueColor, Depth256, Depth16, DepthNone} {
				r := NewRenderer()
				out, err := r.Render(pix, w, h, Options{TargetWidth: cols, Ratio: DefaultRatio, Palette: PaletteDetailed, Mode: mode, Color: style, Depth: depth, Dither: true})
				if err != nil {
					t.Fatalf("%v/%v: %v", mode, style, err)
				}
				lines := strings.Split(stripSGR(out), "\n")
				if len(lines) != rows {
					t.Fatalf("%v/%v/%v: got %d lines, want %d", mode, style, depth, len(lines), rows)
				}
				for i, line := range lines {
					if n := utf8.RuneCountInString(line); n != cols {
						t.Fatalf("%v/%v/%v: line %d has %d runes, want %d", mode, style, depth, i, n, cols)
					}
				}
				hasEscape := strings.ContainsRune(out, 0x1b)
				wantEscape := depth != DepthNone && (style != ColorOff)
				if hasEscape != wantEscape {
					t.Errorf("%v/%v/%v: escape codes present = %v, want %v", mode, style, depth, hasEscape, wantEscape)
				}
			}
		}
	}
}

func TestRenderRejectsBadInput(t *testing.T) {
	r := NewRenderer()
	if _, err := r.Render(nil, 0, 10, Options{TargetWidth: 10}); err == nil {
		t.Error("expected error for zero width")
	}
	if _, err := r.Render(make([]byte, 10), 10, 10, Options{TargetWidth: 10}); err == nil {
		t.Error("expected error for short frame")
	}
}

func TestSampleAveragesInLinearLight(t *testing.T) {
	// A 2x1 black/white image averaged into one sample must be 50% linear light, not sRGB 128
	pix := []byte{0, 0, 0, 255, 255, 255}
	r := NewRenderer()
	r.resize(1, 1, 1, 1)
	r.sample(pix, 2, 1, 1, 1, false)
	got := toSRGB8(r.sub[0].r)
	if got < 186 || got > 189 {
		t.Errorf("black/white average encodes to %d, want ~188", got)
	}
}

func TestRampIsSortedByCoverage(t *testing.T) {
	gs := buildGlyphSet(PaletteSimple)
	if gs.ramp[0].r != ' ' || gs.ramp[0].level != 0 {
		t.Errorf("darkest glyph = %q (level %v), want space at 0", gs.ramp[0].r, gs.ramp[0].level)
	}
	if last := gs.ramp[len(gs.ramp)-1]; last.level != 1 {
		t.Errorf("densest glyph %q has level %v, want 1", last.r, last.level)
	}
	for i := 1; i < len(gs.ramp); i++ {
		if gs.ramp[i].level < gs.ramp[i-1].level {
			t.Fatalf("ramp not sorted at %d", i)
		}
	}
}

func TestUnmeasurablePaletteKeepsGivenOrder(t *testing.T) {
	// Go Mono has no CJK glyphs, so the palette order is used as is
	palette := " 一二三"
	gs := buildGlyphSet(palette)
	for i, r := range []rune(palette) {
		if gs.ramp[i].r != r {
			t.Fatalf("ramp[%d] = %q, want %q", i, gs.ramp[i].r, r)
		}
	}
}

func TestClassicGradientIsMonotonic(t *testing.T) {
	const w, h, cols = 400, 40, 50
	r := NewRenderer()
	out, err := r.Render(horizontalGradient(w, h), w, h, Options{TargetWidth: cols, Ratio: DefaultRatio, Palette: PaletteDetailed, Mode: ModeClassic})
	if err != nil {
		t.Fatal(err)
	}
	gs := buildGlyphSet(PaletteDetailed)
	level := make(map[rune]float32)
	for _, g := range gs.ramp {
		level[g.r] = g.level
	}
	row := []rune(strings.Split(out, "\n")[0])
	if row[0] != ' ' {
		t.Errorf("black end = %q, want space", row[0])
	}
	for x := 1; x < len(row); x++ {
		if level[row[x]] < level[row[x-1]] {
			t.Fatalf("brightness decreases at column %d: %q -> %q", x, row[x-1], row[x])
		}
	}
}

func TestMirrorFlipsOutput(t *testing.T) {
	// Width is a multiple of every sub-grid width so sample spans are symmetric
	const w, h, cols = 240, 100, 30
	pix := horizontalGradient(w, h)
	flipped := make([]byte, len(pix))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			copy(flipped[(y*w+x)*3:(y*w+x)*3+3], pix[(y*w+(w-1-x))*3:])
		}
	}
	for mode := RenderMode(0); mode < NumRenderModes; mode++ {
		o := Options{TargetWidth: cols, Ratio: DefaultRatio, Palette: PaletteDetailed, Mode: mode}
		a, _ := NewRenderer().Render(pix, w, h, o)
		o.Mirror = true
		b, _ := NewRenderer().Render(flipped, w, h, o)
		if a != b {
			t.Errorf("%v: mirrored render of flipped image differs from original", mode)
		}
	}
}

func TestEdgesDrawVerticalLine(t *testing.T) {
	// Left half dark, right half bright: a vertical edge down the middle
	const w, h, cols = 200, 200, 40
	pix := solid(w, h, 20, 20, 20)
	for y := 0; y < h; y++ {
		for x := w / 2; x < w; x++ {
			i := (y*w + x) * 3
			pix[i], pix[i+1], pix[i+2] = 230, 230, 230
		}
	}
	out, err := NewRenderer().Render(pix, w, h, Options{TargetWidth: cols, Ratio: DefaultRatio, Palette: PaletteSimple, Mode: ModeEdges})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(out, "|") < GridHeight(w, h, cols, DefaultRatio)/2 {
		t.Errorf("expected a vertical line of '|', got:\n%s", out)
	}
}

func TestHalfBlockColorUsesForegroundAndBackground(t *testing.T) {
	// Top half red, bottom half blue: every cell is red over blue
	const w, h = 40, 40
	pix := make([]byte, w*h*3)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := (y*w + x) * 3
			if y%2 == 0 {
				pix[i] = 255
			} else {
				pix[i+2] = 255
			}
		}
	}
	out, err := NewRenderer().Render(pix, w, h, Options{TargetWidth: 40, Ratio: 0.5, Mode: ModeHalfBlock, Color: ColorForeground})
	if err != nil {
		t.Fatal(err)
	}
	var fr, fg, fb, br, bgc, bb int
	if _, err := fmt.Sscanf(out, "\x1b[38;2;%d;%d;%d;48;2;%d;%d;%dm", &fr, &fg, &fb, &br, &bgc, &bb); err != nil {
		t.Fatalf("unexpected color prefix in %q: %v", out[:min(len(out), 40)], err)
	}
	if fr < 200 || fg > 60 || fb > 60 || bb < 200 || br > 60 || bgc > 60 {
		t.Errorf("fg = %d,%d,%d bg = %d,%d,%d, want red over blue", fr, fg, fb, br, bgc, bb)
	}
	if strings.Trim(stripSGR(strings.Split(out, "\n")[0]), "▀") != "" {
		t.Error("expected only ▀ characters")
	}
}

func TestColorRunsShareEscapeCodes(t *testing.T) {
	out, err := NewRenderer().Render(solid(100, 100, 200, 30, 30), 100, 100, Options{TargetWidth: 20, Ratio: 0.5, Palette: "#", Mode: ModeClassic, Color: ColorForeground})
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(out, "\n") {
		if n := strings.Count(line, "\x1b["); n != 2 {
			t.Fatalf("expected one color code and one reset per line, got %d in %q", n, line)
		}
	}
}

func TestNoiseDoesNotFlicker(t *testing.T) {
	const w, h, cols = 320, 240, 80
	base := horizontalGradient(w, h)
	rng := rand.New(rand.NewPCG(1, 2)) // #nosec G404 -- Deterministic test noise
	for _, mode := range []RenderMode{ModeShape, ModeClassic, ModeEdges} {
		r := NewRenderer()
		o := Options{TargetWidth: cols, Ratio: DefaultRatio, Palette: PaletteDetailed, Mode: mode}
		var prev string
		changes := 0
		const frames = 15
		frame := make([]byte, len(base))
		for f := 0; f < frames; f++ {
			for i, v := range base {
				frame[i] = byte(min(max(int(v)+rng.IntN(13)-6, 0), 255))
			}
			out, err := r.Render(frame, w, h, o)
			if err != nil {
				t.Fatal(err)
			}
			if f > 2 { // let smoothing settle
				a, b := []rune(prev), []rune(out)
				for i := range a {
					if a[i] != b[i] {
						changes++
					}
				}
			}
			prev = out
		}
		cells := cols * GridHeight(w, h, cols, DefaultRatio)
		if rate := float64(changes) / float64(frames-4) / float64(cells); rate > 0.01 {
			t.Errorf("%v: %.2f%% of cells change per frame under sensor noise", mode, rate*100)
		}
	}
}

func TestNearestPaletteColors(t *testing.T) {
	if got := nearest256(255, 0, 0); got != 196 {
		t.Errorf("nearest256(red) = %d, want 196", got)
	}
	if got := nearest256(128, 128, 128); got != 244 {
		t.Errorf("nearest256(gray 128) = %d, want 244", got)
	}
	if got := nearest16(250, 10, 10); got != 9 {
		t.Errorf("nearest16(red) = %d, want 9", got)
	}
	if got := nearest16(0, 0, 0); got != 0 {
		t.Errorf("nearest16(black) = %d, want 0", got)
	}
}

func TestRestyleStaysInGamut(t *testing.T) {
	for _, c := range []rgbf{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}, {0.2, 0.5, 0.9}, {1, 1, 1}, {0, 0, 0}} {
		lab := toOklab(c)
		for _, l := range []float32{0, 0.3, 0.7, 1} {
			out := restyle(lab, l, vividSaturationBoost)
			if out.r < 0 || out.r > 1 || out.g < 0 || out.g > 1 || out.b < 0 || out.b > 1 {
				t.Errorf("restyle(%v, %v) = %v out of gamut", c, l, out)
			}
		}
	}
}

func BenchmarkRender(b *testing.B) {
	const w, h, cols = 640, 480, 160
	pix := horizontalGradient(w, h)
	for mode := RenderMode(0); mode < NumRenderModes; mode++ {
		b.Run(mode.String(), func(b *testing.B) {
			r := NewRenderer()
			o := Options{TargetWidth: cols, Ratio: DefaultRatio, Palette: PaletteDetailed, Mode: mode, Color: ColorForeground}
			for b.Loop() {
				if _, err := r.Render(pix, w, h, o); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestOklabRoundTrip(t *testing.T) {
	for _, c := range []rgbf{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}, {0.2, 0.5, 0.9}, {1, 1, 1}} {
		got := fromOklab(toOklab(c))
		if abs32(got.r-c.r) > 1e-4 || abs32(got.g-c.g) > 1e-4 || abs32(got.b-c.b) > 1e-4 {
			t.Errorf("round trip of %v = %v", c, got)
		}
	}
}
