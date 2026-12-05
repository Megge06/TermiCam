package ascii

import (
	"math"
	"strconv"
)

// rgbf is a color in linear-light RGB, each channel in [0, 1].
type rgbf struct{ r, g, b float32 }

func (c rgbf) luminance() float32 {
	// Rec. 709 / sRGB primaries, applied to linear values
	return 0.2126*c.r + 0.7152*c.g + 0.0722*c.b
}

const linearLUTSize = 4096

var (
	// srgbToLinear decodes an 8-bit sRGB channel to linear light
	srgbToLinear [256]float32
	// linearToSRGB8 encodes linear light (quantized to linearLUTSize steps) to an 8-bit sRGB channel
	linearToSRGB8 [linearLUTSize + 1]uint8
	// linearToPerceptual encodes linear light to a perceptually uniform 0-1 scale (the sRGB transfer curve)
	linearToPerceptual [linearLUTSize + 1]float32
)

func init() {
	for i := range srgbToLinear {
		srgbToLinear[i] = float32(decodeSRGB(float64(i) / 255))
	}
	for i := range linearToSRGB8 {
		e := encodeSRGB(float64(i) / linearLUTSize)
		linearToSRGB8[i] = uint8(math.Round(e * 255))
		linearToPerceptual[i] = float32(e)
	}
}

func decodeSRGB(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func encodeSRGB(l float64) float64 {
	if l <= 0.0031308 {
		return l * 12.92
	}
	return 1.055*math.Pow(l, 1/2.4) - 0.055
}

func lutIndex(l float32) int {
	if l <= 0 {
		return 0
	}
	if l >= 1 {
		return linearLUTSize
	}
	return int(l*linearLUTSize + 0.5)
}

// perceptual maps linear light to a perceptually even 0-1 lightness
func perceptual(l float32) float32 { return linearToPerceptual[lutIndex(l)] }

func toSRGB8(l float32) uint8 { return linearToSRGB8[lutIndex(l)] }

func clamp01(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// OKLab (Björn Ottosson), used to adjust lightness and chroma without shifting hue
type oklab struct{ l, a, b float32 }

func toOklab(c rgbf) oklab {
	l := 0.4122214708*c.r + 0.5363325363*c.g + 0.0514459929*c.b
	m := 0.2119034982*c.r + 0.6806995451*c.g + 0.1073969566*c.b
	s := 0.0883024619*c.r + 0.2817188376*c.g + 0.6299787005*c.b

	l_ := float32(math.Cbrt(float64(l)))
	m_ := float32(math.Cbrt(float64(m)))
	s_ := float32(math.Cbrt(float64(s)))

	return oklab{
		l: 0.2104542553*l_ + 0.7936177850*m_ - 0.0040720468*s_,
		a: 1.9779984951*l_ - 2.4285922050*m_ + 0.4505937099*s_,
		b: 0.0259040371*l_ + 0.7827717662*m_ - 0.8086757660*s_,
	}
}

func fromOklab(c oklab) rgbf {
	l_ := c.l + 0.3963377774*c.a + 0.2158037573*c.b
	m_ := c.l - 0.1055613458*c.a - 0.0638541728*c.b
	s_ := c.l - 0.0894841775*c.a - 1.2914855480*c.b

	l := l_ * l_ * l_
	m := m_ * m_ * m_
	s := s_ * s_ * s_

	return rgbf{
		r: 4.0767416621*l - 3.3077115913*m + 0.2309699292*s,
		g: -1.2684380046*l + 2.6097574011*m - 0.3413193965*s,
		b: -0.0041960863*l - 0.7034186147*m + 1.7076147010*s,
	}
}

func inGamut(c rgbf) bool {
	const eps = 1e-4
	return c.r >= -eps && c.r <= 1+eps && c.g >= -eps && c.g <= 1+eps && c.b >= -eps && c.b <= 1+eps
}

// saturationBoost is the chroma multiplier applied to every colored output.
// Webcam color looks washed out once it is broken up by glyph gaps.
const saturationBoost = 1.3

// restyle sets an OKLab lightness and scales chroma, reducing chroma as needed to stay in gamut
func restyle(lab oklab, lightness, chroma float32) rgbf {
	lab.l = clamp01(lightness)

	out := fromOklab(oklab{lab.l, lab.a * chroma, lab.b * chroma})
	if inGamut(out) {
		return rgbf{clamp01(out.r), clamp01(out.g), clamp01(out.b)}
	}

	// Binary search the largest chroma scale that fits
	lo, hi := float32(0), chroma
	for range 8 {
		mid := (lo + hi) / 2
		if inGamut(fromOklab(oklab{lab.l, lab.a * mid, lab.b * mid})) {
			lo = mid
		} else {
			hi = mid
		}
	}
	out = fromOklab(oklab{lab.l, lab.a * lo, lab.b * lo})
	return rgbf{clamp01(out.r), clamp01(out.g), clamp01(out.b)}
}

// ColorDepth is the number of colors the terminal can show
type ColorDepth int

const (
	DepthTrueColor ColorDepth = iota
	Depth256
	Depth16
	// DepthNone means the terminal cannot show color at all
	DepthNone
)

// termColor is a color ready for output: 0 means unset,
// tagTrue|rgb is a 24-bit color, tagIndex|n is a palette index
type termColor uint32

const (
	tagTrue  termColor = 1 << 24
	tagIndex termColor = 2 << 24
)

// quantize converts a linear color to the closest color the terminal can show
func quantize(c rgbf, depth ColorDepth) termColor {
	r, g, b := toSRGB8(c.r), toSRGB8(c.g), toSRGB8(c.b)
	switch depth {
	case Depth256:
		return tagIndex | termColor(nearest256(r, g, b)) // #nosec G115 -- Safe. Palette index is 0-255
	case Depth16:
		return tagIndex | termColor(nearest16(r, g, b)) // #nosec G115 -- Safe. Palette index is 0-15
	default:
		// Drop the 2 lowest bits so neighbouring cells share colors and need fewer escape codes
		q := func(v uint8) termColor {
			if v > 253 {
				v = 253
			}
			return termColor((v + 2) &^ 3)
		}
		return tagTrue | q(r)<<16 | q(g)<<8 | q(b)
	}
}

func oklabDist(a, b oklab) float32 {
	dl, da, db := a.l-b.l, a.a-b.a, a.b-b.b
	return dl*dl + da*da + db*db
}

func labOf8(r, g, b uint8) oklab {
	return toOklab(rgbf{srgbToLinear[r], srgbToLinear[g], srgbToLinear[b]})
}

var cubeLevels = [6]uint8{0, 95, 135, 175, 215, 255}

func nearestCubeLevel(v uint8) int {
	best, bestD := 0, 256
	for i, l := range cubeLevels {
		d := int(v) - int(l)
		if d < 0 {
			d = -d
		}
		if d < bestD {
			best, bestD = i, d
		}
	}
	return best
}

// nearest256 picks the closest xterm-256 color from the 6x6x6 cube and the gray ramp,
// compared in OKLab. The 16 system colors are skipped because terminals redefine them.
func nearest256(r, g, b uint8) int {
	target := labOf8(r, g, b)

	ri, gi, bi := nearestCubeLevel(r), nearestCubeLevel(g), nearestCubeLevel(b)
	cubeIdx := 16 + 36*ri + 6*gi + bi
	cubeD := oklabDist(target, labOf8(cubeLevels[ri], cubeLevels[gi], cubeLevels[bi]))

	// Gray ramp 232-255 has values 8, 18, ..., 238
	avg := (int(r) + int(g) + int(b)) / 3
	grayI := (avg - 3) / 10
	if grayI < 0 {
		grayI = 0
	}
	if grayI > 23 {
		grayI = 23
	}
	gv := uint8(8 + 10*grayI)
	grayD := oklabDist(target, labOf8(gv, gv, gv))

	if grayD < cubeD {
		return 232 + grayI
	}
	return cubeIdx
}

// xterm's default values for the 16 basic colors
var ansi16 = [16][3]uint8{
	{0, 0, 0}, {205, 0, 0}, {0, 205, 0}, {205, 205, 0},
	{0, 0, 238}, {205, 0, 205}, {0, 205, 205}, {229, 229, 229},
	{127, 127, 127}, {255, 0, 0}, {0, 255, 0}, {255, 255, 0},
	{92, 92, 255}, {255, 0, 255}, {0, 255, 255}, {255, 255, 255},
}

var (
	ansi16Lab   [16]oklab
	ansi16Cache [1 << 15]int8 // 5 bits per channel, -1 = not computed yet
)

func init() {
	for i, c := range ansi16 {
		ansi16Lab[i] = labOf8(c[0], c[1], c[2])
	}
	for i := range ansi16Cache {
		ansi16Cache[i] = -1
	}
}

func nearest16(r, g, b uint8) int {
	key := int(r>>3)<<10 | int(g>>3)<<5 | int(b>>3)
	if v := ansi16Cache[key]; v >= 0 {
		return int(v)
	}
	target := labOf8(r&^7|4, g&^7|4, b&^7|4)
	best, bestD := 0, float32(math.MaxFloat32)
	for i, c := range ansi16Lab {
		if d := oklabDist(target, c); d < bestD {
			best, bestD = i, d
		}
	}
	ansi16Cache[key] = int8(best)
	return best
}

// appendColorParams appends the SGR parameters selecting c as foreground (or background)
func appendColorParams(buf []byte, c termColor, background bool) []byte {
	switch c &^ 0xffffff {
	case tagTrue:
		if background {
			buf = append(buf, "48;2;"...)
		} else {
			buf = append(buf, "38;2;"...)
		}
		buf = strconv.AppendUint(buf, uint64(c>>16&0xff), 10)
		buf = append(buf, ';')
		buf = strconv.AppendUint(buf, uint64(c>>8&0xff), 10)
		buf = append(buf, ';')
		buf = strconv.AppendUint(buf, uint64(c&0xff), 10)
	case tagIndex:
		n := int(c & 0xff)
		if n < 16 {
			// Basic colors have short codes that work in 16-color terminals
			base := 30
			if n >= 8 {
				base, n = 90, n-8
			}
			if background {
				base += 10
			}
			buf = strconv.AppendInt(buf, int64(base+n), 10)
		} else {
			if background {
				buf = append(buf, "48;5;"...)
			} else {
				buf = append(buf, "38;5;"...)
			}
			buf = strconv.AppendInt(buf, int64(n), 10)
		}
	}
	return buf
}
