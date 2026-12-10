package utils

import (
	"image/color"
	"math"
)

// Representation of a blending mode algorithm
type BlendingMode int

const (
	LightenOnly BlendingMode = iota
	DarkenOnly
)

// Convert the color.NRGBA color to the Y grayscale component represented as a integer in range from 0 to 255.
// Note that the alpha channel is not taken under account and the result is non-alpha-premultiplied.
func NrgbaToGrayscaleComponent(c color.NRGBA) int {
	y := int((float64(c.R) * 0.299) + (float64(c.G) * 0.587) + (float64(c.B) * 0.114))

	return max(0, min(255, y))
}

// Convert the color.RGBA struct tu individual RGB components represented as floating point numbers in range from 0.0 to 1.0
func RgbaToNormalizedComponents(c color.RGBA) (float64, float64, float64) {
	rNorm := float64(c.R) / 255.0
	gNorm := float64(c.G) / 255.0
	bNorm := float64(c.B) / 255.0

	return rNorm, gNorm, bNorm
}

// Convert a color.RGBA color to HSL+Alpha components where Hue is expressed in degress (0-360) and the saturation, lightnes and alpha\
// in percentage (0.0-1.0)
func RgbaToHsla(c color.RGBA) (int, float64, float64, float64) {
	rNorm, gNorm, bNorm := RgbaToNormalizedComponents(c)
	aNorm := float64(c.A) / 255.0

	rgbMin := min(rNorm, gNorm, bNorm)
	rgbMax := max(rNorm, gNorm, bNorm)
	delta := rgbMax - rgbMin

	lightness := (rgbMax + rgbMin) / 2.0
	saturation := 0.0
	hue := 0

	if delta != 0.0 {
		if lightness <= 0.5 {
			saturation = delta / (rgbMax + rgbMin)
		} else {
			saturation = delta / (2.0 - rgbMax - rgbMin)
		}

		hueNorm := 0.0
		if rgbMax == rNorm {
			hueNorm = ((gNorm - bNorm) / 6.0) / delta
		} else if rgbMax == gNorm {
			hueNorm = (1.0 / 3.0) + ((bNorm-rNorm)/6.0)/delta
		} else {
			hueNorm = (2.0 / 3.0) + ((rNorm-gNorm)/6.0)/delta
		}

		if hueNorm < 0.0 {
			hueNorm += 1.0
		}

		if hueNorm > 1.0 {
			hueNorm -= 1.0
		}

		hue = int(math.Round(hueNorm * 360))
	}

	return hue, saturation, lightness, aNorm
}

// Perform blending of two color.NRGBA colors according to a given blending mode
// TODO: Currently the alpha channel of the output color has a fixed 0xff value
func BlendNrgba(a, b color.NRGBA, mode BlendingMode) color.NRGBA {
	switch mode {
	case LightenOnly:
		{
			r := max(a.R, b.R)
			g := max(a.G, b.G)
			b := max(a.B, b.B)

			return color.NRGBA{r, g, b, 0xff}
		}
	case DarkenOnly:
		{
			r := min(a.R, b.R)
			g := min(a.G, b.G)
			b := min(a.B, b.B)

			return color.NRGBA{r, g, b, 0xff}
		}
	default:
		panic("color-utils: undefined blending mode provided")
	}
}

// Performa a linear interpolation between two color.RGBA colors and return the interpolated color for the given t point
func InterpolateRgba(a, b color.RGBA, t float64) color.RGBA {
	if !(t >= 0.0 || t <= 1.0) {
		panic("math-utils: the interpolated function argument must be between 0.0 and 1.0")
	}

	return color.RGBA{
		R: uint8((1.0-t)*float64(a.R) + t*float64(b.R)),
		G: uint8((1.0-t)*float64(a.G) + t*float64(b.G)),
		B: uint8((1.0-t)*float64(a.B) + t*float64(b.B)),
		A: uint8((1.0-t)*float64(a.A) + t*float64(b.A)),
	}
}
