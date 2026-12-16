package utils

import (
	"image"
	"image/color"
	"math"
	"math/rand"
	"testing"

	"github.com/stretchr/testify/assert"
	"go.uber.org/goleak"
)

func TestScaleMatchesReference(t *testing.T) {
	defer goleak.VerifyNone(t)

	for _, tc := range []struct {
		w, h int
		f    float64
	}{{100, 70, 0.5}, {37, 53, 0.9}, {640, 480, 0.33}, {3, 1, 0.2}, {1000, 900, 0.999}, {5, 5, 0.01}, {64, 64, 1}} {
		src := randRGBA(tc.w, tc.h, 1)
		out, err := Scale(src, tc.f)
		if err != nil {
			t.Fatal(err)
		}
		d := out
		dw, dh := d.Rect.Dx(), d.Rect.Dy()
		for y := 0; y < dh; y++ {
			for x := 0; x < dw; x++ {
				sx := (2*x + 1) * tc.w / (2 * dw)
				sy := (2*y + 1) * tc.h / (2 * dh)
				if pixAt(d, x, y) != pixAt(src, sx, sy) {
					t.Fatalf("%v: mismatch at %d,%d", tc, x, y)
				}
			}
		}
	}
}

func TestRotateRightAngles(t *testing.T) {
	defer goleak.VerifyNone(t)

	src := randRGBA(301, 157, 2)
	w, h := 301, 157
	ref := map[int]func(x, y int) (int, int){
		0:   func(x, y int) (int, int) { return x, y },
		90:  func(x, y int) (int, int) { return w - 1 - y, x },
		180: func(x, y int) (int, int) { return w - 1 - x, h - 1 - y },
		270: func(x, y int) (int, int) { return y, h - 1 - x },
	}
	for _, ang := range []int{0, 90, 180, 270, -90, 450, -270, 360} {
		out, err := Rotate(src, ang)
		if err != nil {
			t.Fatal(err)
		}
		d := out
		f := ref[((-ang%360)+360)%360]
		for y := 0; y < d.Rect.Dy(); y++ {
			for x := 0; x < d.Rect.Dx(); x++ {
				sx, sy := f(x, y)
				if pixAt(d, x, y) != pixAt(src, sx, sy) {
					t.Fatalf("angle %d mismatch at %d,%d", ang, x, y)
				}
			}
		}
	}
}

func TestRotateArbitraryNear90MatchesFastPath(t *testing.T) {
	defer goleak.VerifyNone(t)

	src := randRGBA(64, 40, 3)
	fast, _ := Rotate(src, -90)
	b, _ := source(src)
	slow, _ := rotateArbitrary(&b, 3.141592653589793/2)
	f, s := fast, slow
	if f.Rect != s.Rect {
		t.Fatalf("rect %v vs %v", f.Rect, s.Rect)
	}
	diff := 0
	for i := 0; i < len(f.Pix); i += 4 {
		if [4]uint8(f.Pix[i:i+4]) != [4]uint8(s.Pix[i:i+4]) {
			diff++
		}
	}
	if diff > 0 {
		t.Fatalf("%d pixels differ", diff)
	}
}

func TestRotateArbitraryCentrePixel(t *testing.T) {
	defer goleak.VerifyNone(t)

	src := image.NewRGBA(image.Rect(0, 0, 101, 101))
	src.SetRGBA(50, 50, color.RGBA{255, 0, 0, 255})
	for _, a := range []int{1, 17, 45, 133, -30, 271} {
		out, _ := Rotate(src, a)
		d := out
		c := d.Rect.Max.Div(2)
		if d.RGBAAt(c.X, c.Y) != (color.RGBA{255, 0, 0, 255}) {
			t.Fatalf("angle %d: centre pixel not preserved", a)
		}
	}
}

func TestSubImageAndOtherTypes(t *testing.T) {
	defer goleak.VerifyNone(t)

	big := randRGBA(200, 200, 4)
	sub := big.SubImage(image.Rect(13, 27, 113, 77)).(*image.RGBA)
	out, err := Rotate(sub, 180)
	if err != nil {
		t.Fatal(err)
	}
	d := out
	if d.Rect != image.Rect(0, 0, 100, 50) || pixAt(d, 0, 0) != pixAt(big, 112, 76) {
		t.Fatal("subimage handling wrong")
	}
	g := image.NewGray(image.Rect(0, 0, 10, 10))
	g.Pix[0] = 200
	c := ToRGBA(g)
	if c.RGBAAt(0, 0) != (color.RGBA{200, 200, 200, 255}) {
		t.Fatal("ToRGBA failed")
	}
	if ToRGBA(big) != big {
		t.Fatal("ToRGBA should not copy an RGBA")
	}
}

func TestErrors(t *testing.T) {
	defer goleak.VerifyNone(t)

	m := randRGBA(10, 10, 5)
	for _, f := range []float64{0, -1, 1.0001, 2, math.NaN(), math.Inf(1)} {
		if _, err := Scale(m, f); err == nil {
			t.Fatalf("expected error for %v", f)
		}
	}
	var nilRGBA *image.RGBA
	if _, err := Rotate(nilRGBA, 90); err == nil {
		t.Fatal("expected nil error")
	}
}

func TestLtMaskExhaustive(t *testing.T) {
	defer goleak.VerifyNone(t)

	r := rand.New(rand.NewSource(1))
	for x := 0; x < 256; x++ {
		for y := 0; y < 256; y++ {
			lane := uint(r.Intn(8)) * 8
			noiseX, noiseY := r.Uint64(), r.Uint64()
			clear := ^(uint64(0xff) << lane)
			X := noiseX&clear | uint64(x)<<lane
			Y := noiseY&clear | uint64(y)<<lane
			got := (ltMask(X, Y) >> lane) & 0xff
			want := uint64(0)
			if x < y {
				want = 0xff
			}
			if got != want {
				t.Fatalf("ltMask byte %d<%d lane %d: got %#x", x, y, lane/8, got)
			}
		}
	}
}

func TestBlendMatchesScalar(t *testing.T) {
	defer goleak.VerifyNone(t)

	for _, mode := range []BlendingMode{LightenOnly, DarkenOnly} {
		for _, sz := range [][2]int{{1, 1}, {3, 5}, {101, 33}, {640, 480}, {257, 300}} {
			a, b := randRGBA(sz[0], sz[1], 1), randRGBA(sz[0], sz[1], 2)
			checkBlend(t, a, b, mode)
			A, B := randRGBA(sz[0]+7, sz[1]+3, 3), randRGBA(sz[0]+2, sz[1]+9, 4)
			sa := A.SubImage(image.Rect(5, 1, 5+sz[0], 1+sz[1])).(*image.RGBA)
			sb := B.SubImage(image.Rect(1, 6, 1+sz[0], 6+sz[1])).(*image.RGBA)
			checkBlend(t, sa, sb, mode)
			checkBlend(t, a, sb, mode)
		}
	}
}

func TestBlendErrors(t *testing.T) {
	defer goleak.VerifyNone(t)

	a, b := randRGBA(10, 10, 1), randRGBA(10, 11, 2)
	if _, err := BlendImagesRGBA(a, b, LightenOnly); err == nil {
		t.Fatal("expected size error")
	}
	if _, err := BlendImagesRGBA(a, nil, LightenOnly); err == nil {
		t.Fatal("expected nil error")
	}
	if _, err := BlendImagesRGBA(a, a, BlendingMode(42)); err == nil {
		t.Fatal("expected mode error")
	}
}

func TestCopyRGBA(t *testing.T) {
	img := randRGBA(640, 480, 0)

	imgCopy := CopyRGBA(img)
	assert.Equal(t, img, imgCopy)
	assert.NotSame(t, img, imgCopy)
}

func TestCopyNRGBA(t *testing.T) {
	img := ToNRGBA(randRGBA(640, 480, 0))

	imgCopy := CopyNRGBA(img)
	assert.Equal(t, img, imgCopy)
	assert.NotSame(t, img, imgCopy)
}

func randRGBA(w, h int, seed int64) *image.RGBA {
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	rand.New(rand.NewSource(seed)).Read(m.Pix)
	return m
}

func pixAt(img image.Image, x, y int) [4]uint8 {
	m := img.(*image.RGBA)
	i := m.PixOffset(x, y)
	return [4]uint8(m.Pix[i : i+4])
}

func checkBlend(t *testing.T, a, b *image.RGBA, mode BlendingMode) {
	t.Helper()
	out, err := BlendImagesRGBA(a, b, mode)
	if err != nil {
		t.Fatal(err)
	}
	w, h := a.Rect.Dx(), a.Rect.Dy()
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			want := blendRGBA(a.RGBAAt(a.Rect.Min.X+x, a.Rect.Min.Y+y), b.RGBAAt(b.Rect.Min.X+x, b.Rect.Min.Y+y), mode)
			if got := out.RGBAAt(x, y); got != want {
				t.Fatalf("mode %d %dx%d at %d,%d: got %v want %v", mode, w, h, x, y, got, want)
			}
		}
	}
}

func blendRGBA(a, b color.RGBA, mode BlendingMode) color.RGBA {
	switch mode {
	case LightenOnly:
		return color.RGBA{max(a.R, b.R), max(a.G, b.G), max(a.B, b.B), 0xff}
	case DarkenOnly:
		return color.RGBA{min(a.R, b.R), min(a.G, b.G), min(a.B, b.B), 0xff}
	default:
		panic("utils: undefined blending mode provided")
	}
}

func BenchmarkScaleDown0_5(b *testing.B) {
	bench(b, func(m *image.RGBA) (*image.RGBA, error) { return Scale(m, 0.5) })
}

func BenchmarkScale0_1(b *testing.B) {
	bench(b, func(m *image.RGBA) (*image.RGBA, error) { return Scale(m, 0.1) })
}

func BenchmarkScale0_73(b *testing.B) {
	bench(b, func(m *image.RGBA) (*image.RGBA, error) { return Scale(m, 0.73) })
}

func BenchmarkRotate90(b *testing.B) {
	bench(b, func(m *image.RGBA) (*image.RGBA, error) { return Rotate(m, 90) })
}

func BenchmarkRotate180(b *testing.B) {
	bench(b, func(m *image.RGBA) (*image.RGBA, error) { return Rotate(m, 180) })
}

func BenchmarkRotate270(b *testing.B) {
	bench(b, func(m *image.RGBA) (*image.RGBA, error) { return Rotate(m, 270) })
}

func BenchmarkRotate33(b *testing.B) {
	bench(b, func(m *image.RGBA) (*image.RGBA, error) { return Rotate(m, 33) })
}

func BenchmarkBlendLighten(b *testing.B) {
	x, y := randRGBA(3840, 2160, 1), randRGBA(3840, 2160, 2)
	b.SetBytes(int64(len(x.Pix)))
	for i := 0; i < b.N; i++ {
		sink, _ = BlendImagesRGBA(x, y, LightenOnly)
	}
}

func BenchmarkBlendNaiveSingleThread(b *testing.B) {
	x, y := randRGBA(3840, 2160, 1), randRGBA(3840, 2160, 2)
	b.SetBytes(int64(len(x.Pix)))
	for i := 0; i < b.N; i++ {
		sink = blendNaive(x, y)
	}
}

var sink *image.RGBA

func bench(b *testing.B, fn func(*image.RGBA) (*image.RGBA, error)) {
	src := randRGBA(3840, 2160, 9)
	b.SetBytes(int64(len(src.Pix)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sink, _ = fn(src)
	}
}

func blendNaive(a, b *image.RGBA) *image.RGBA {
	out := image.NewRGBA(a.Rect)
	for i := 0; i < len(out.Pix); i += 4 {
		out.Pix[i] = max(a.Pix[i], b.Pix[i])
		out.Pix[i+1] = max(a.Pix[i+1], b.Pix[i+1])
		out.Pix[i+2] = max(a.Pix[i+2], b.Pix[i+2])
		out.Pix[i+3] = 0xff
	}
	return out
}
