package utils

import (
	"encoding/binary"
	"fmt"
	"image"
	"image/draw"
	"math"
	"runtime"
	"slices"
	"sync"
	"unsafe"
)

const (
	maxPixels         = 1 << 28
	parallelThreshold = 1 << 5
)

// Byte masks for 8-byte (2-pixel) words read little-endian from Pix.
const (
	hi8   = 0x8080808080808080 // top bit of every byte
	lo8   = 0x0101010101010101 // bottom bit of every byte
	alpha = 0xff000000ff000000 // the A byte of both pixels (byte 3 and 7)
)

// ToRGBA returns img as *image.RGBA. If the underlying type of img is *image.RGBA, it
// is returned as is (not copied). Other implementations are converted as a copy.
func ToRGBA(img image.Image) *image.RGBA {
	if m, ok := img.(*image.RGBA); ok {
		return m
	}

	r := img.Bounds()
	m := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(m, m.Rect, img, r.Min, draw.Src)
	return m
}

// ToNRGBA returns img as *image.NRGBA. If the underlying type of img is *image.NRGBA, it
// is returned as is (not copied). Other implementations are converted as a copy.
func ToNRGBA(img image.Image) *image.NRGBA {
	if m, ok := img.(*image.NRGBA); ok {
		return m
	}

	r := img.Bounds()
	m := image.NewNRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(m, m.Rect, img, r.Min, draw.Src)
	return m
}

// CopyRGBA return a copy of the specified image.
func CopyRGBA(img *image.RGBA) *image.RGBA {
	dst := *img
	dst.Pix = slices.Clone(img.Pix)
	return &dst
}

// CopyNRGBA return a copy of the specified image.
func CopyNRGBA(img *image.NRGBA) *image.NRGBA {
	dst := *img
	dst.Pix = slices.Clone(img.Pix)
	return &dst
}

// Scale downscales img by factor in (0, 1] using pixel-center aligned
// nearest-neighbour sampling.
// TODO: Implement more precise sampling types (Cubic/Lanczos)
func Scale(img *image.RGBA, factor float64) (*image.RGBA, error) {
	if !(factor > 0 && factor <= 1) {
		return nil, fmt.Errorf("utils: invalid scaling factor provided")
	}

	src, err := source(img)
	if err != nil {
		return nil, err
	}

	sw, sh := src.w, src.h
	dw := max(int(math.Round(float64(sw)*factor)), min(sw, 1))
	dh := max(int(math.Round(float64(sh)*factor)), min(sh, 1))
	out, dst, err := newDst(dw, dh)
	if err != nil || dw == 0 || dh == 0 {
		return out, err
	}

	if dw == sw && dh == sh {
		parallel(dh, dw*dh, func(lo, hi int) {
			for y := lo; y < hi; y++ {
				copy(dst.row(y), src.row(y))
			}
		})

		return out, nil
	}

	// NOTE: Src column/Dst column lookup
	xmap := make([]int32, dw)
	for x := range xmap {
		xmap[x] = int32((int64(2*x+1) * int64(sw)) / int64(2*dw))
	}

	parallel(dh, dw*dh, func(lo, hi int) {
		for y := lo; y < hi; y++ {
			sy := int((int64(2*y+1) * int64(sh)) / int64(2*dh))
			drow, srow := dst.row(y), src.row(sy)
			for x, sx := range xmap {
				drow[x] = srow[sx]
			}
		}
	})

	return out, nil
}

// Rotate rotates img clockwise by angle degrees (negative angle for clockwise).
// Multiples of 90 are exact, lossless pixel permutations. Other angles use
// nearest-neighbour sampling into an expanded canvas that holds the whole rotated
// image - uncovered pixels are transparent. Use Trim to removed excess.
func Rotate(img *image.RGBA, angle int) (*image.RGBA, error) {
	src, err := source(img)
	if err != nil {
		return nil, err
	}
	a := ((-angle % 360) + 360) % 360
	w, h := src.w, src.h

	switch a {
	case 0:
		out, dst, err := newDst(w, h)
		if err != nil {
			return nil, err
		}
		parallel(h, w*h, func(lo, hi int) {
			for y := lo; y < hi; y++ {
				copy(dst.row(y), src.row(y))
			}
		})
		return out, nil

	case 180:
		out, dst, err := newDst(w, h)
		if err != nil {
			return nil, err
		}
		parallel(h, w*h, func(lo, hi int) {
			for y := lo; y < hi; y++ {
				d, s := dst.row(y), src.row(h-1-y)
				for x, j := 0, w-1; x < w; x, j = x+1, j-1 {
					d[x] = s[j]
				}
			}
		})
		return out, nil

	case 90, 270:
		out, dst, err := newDst(h, w)
		if err != nil {
			return nil, err
		}
		rotate90(&dst, &src, a == 90)
		return out, nil
	}
	return rotateArbitrary(&src, float64(a)*math.Pi/180)
}

func rotate90(dst, src *buf, ccw bool) {
	// NOTE: ccw (90):  dst(x, y) = src(sw-1-y, x)
	//       cw (270):  dst(x, y) = src(y, sh-1-x)

	// NOTE: 64x64 uint32 tile = 16 KiB, fits L1 with room
	const T = 64
	dw, dh := dst.w, dst.h
	sw, sh := src.w, src.h
	sp, ss, sb := src.pix, src.stride, src.base

	tilesY := (dh + T - 1) / T
	parallel(tilesY, dw*dh, func(lo, hi int) {
		for ty := lo; ty < hi; ty++ {
			y0, y1 := ty*T, min(ty*T+T, dh)
			for x0 := 0; x0 < dw; x0 += T {
				x1 := min(x0+T, dw)
				for y := y0; y < y1; y++ {
					d := dst.row(y)[x0:x1]
					if ccw {
						// NOTE: column (sw-1-y) of src, walking down rows x0..x1
						i := sb + x0*ss + (sw - 1 - y)
						for x := range d {
							d[x] = sp[i]
							i += ss
						}
					} else {
						// NOTE: column y of src, walking up rows from sh-1-x0
						i := sb + (sh-1-x0)*ss + y
						for x := range d {
							d[x] = sp[i]
							i -= ss
						}
					}
				}
			}
		}
	})
}

func rotateArbitrary(src *buf, theta float64) (*image.RGBA, error) {
	sin, cos := math.Sincos(theta)
	w, h := float64(src.w), float64(src.h)
	const eps = 1e-9
	fw := math.Ceil(math.Abs(w*cos) + math.Abs(h*sin) - eps)
	fh := math.Ceil(math.Abs(w*sin) + math.Abs(h*cos) - eps)

	// NOTE: Keep parity with the source so pixel centres align (no half-pixel shift of the image center).
	if int(fw-w)&1 != 0 {
		fw++
	}
	if int(fh-h)&1 != 0 {
		fh++
	}

	if fw*fh > float64(maxPixels) {
		return nil, fmt.Errorf("utils: target rotation image size exceeded")
	}

	out, dst, err := newDst(int(fw), int(fh))
	if err != nil || dst.w == 0 || dst.h == 0 {
		return out, err
	}

	// NOTE: Inverse mapping (y axis points down, rotation is visually CCW):
	//			sx = dx*cos - dy*sin + scx
	// 			sy = dx*sin + dy*cos + scy
	// with dx, dy measured from the destination center at pixel centers.
	// Evaluated incrementally in 32.32 fixed point.
	const one = 1 << 32
	fix := func(f float64) int64 { return int64(math.Round(f * one)) }
	dcx, dcy := fw/2, fh/2
	scx, scy := w/2, h/2
	stepX, stepY := fix(cos), fix(sin)

	sp, ss, sb := src.pix, src.stride, src.base
	sw, sh := uint64(src.w), uint64(src.h)

	parallel(dst.h, dst.w*dst.h, func(lo, hi int) {
		for y := lo; y < hi; y++ {
			dy := float64(y) + 0.5 - dcy
			dx := 0.5 - dcx
			fx := fix(dx*cos - dy*sin + scx)
			fy := fix(dx*sin + dy*cos + scy)
			d := dst.row(y)
			for x := range d {
				// NOTE: Arithmetic shift floors; negatives become huge as uint64
				// and fail the bounds check, so one compare per axis.
				ix, iy := uint64(fx>>32), uint64(fy>>32)
				if ix < sw && iy < sh {
					d[x] = sp[sb+int(iy)*ss+int(ix)]
				}
				fx += stepX
				fy += stepY
			}
		}
	})
	return out, nil
}

// Trim cuts a centred original.Dx() x original.Dy() region out of  withWorkspace, dropping
// the transparent margin that Rotate adds for non-right angles.
func Trim(withWorkspace *image.RGBA, original image.Rectangle) (*image.RGBA, error) {
	if withWorkspace == nil {
		return nil, fmt.Errorf("utils: the provided workspace image is nil")
	}

	ow, oh := original.Dx(), original.Dy()
	wr := withWorkspace.Rect
	if ow > wr.Dx() || oh > wr.Dy() {
		return nil, fmt.Errorf("utils: the provided workspace image is out of bounds")
	}

	out := image.NewRGBA(image.Rect(0, 0, ow, oh))
	if ow == 0 || oh == 0 {
		return out, nil
	}

	x0 := wr.Min.X + (wr.Dx()-ow)/2
	y0 := wr.Min.Y + (wr.Dy()-oh)/2
	rowBytes := 4 * ow

	parallel(oh, ow*oh, func(lo, hi int) {
		for y := lo; y < hi; y++ {
			s := withWorkspace.PixOffset(x0, y0+y)
			d := y * out.Stride
			copy(out.Pix[d:d+rowBytes], withWorkspace.Pix[s:s+rowBytes])
		}
	})
	return out, nil
}

// BlendImagesRGBA combines a and b channel by channel into a new image. The
// output alpha is always 0xff (as in the original NRGBA version).
//
// Channels are compared as stored, i.e. premultiplied. For opaque pixels
// (all JPEGs, most PNGs) this is identical to blending straight colors. For
// translucent pixels it equals blending the colors as seen over black.
func BlendImagesRGBA(a, b *image.RGBA, mode BlendingMode) (*image.RGBA, error) {
	if a == nil || b == nil {
		return nil, fmt.Errorf("utils: can not blend nil images")
	}

	w, h := a.Rect.Dx(), a.Rect.Dy()
	if w != b.Rect.Dx() || h != b.Rect.Dy() {
		return nil, fmt.Errorf("utils: the size of images to blend is not matching")
	}

	switch mode {
	case LightenOnly, DarkenOnly:
		break
	default:
		return nil, fmt.Errorf("utils: specified blending mode is not supported")
	}

	out := image.NewRGBA(image.Rect(0, 0, w, h))
	if w == 0 || h == 0 {
		return out, nil
	}

	// NOTE: Treat the whole image as one long row: fewer loop restarts, no per-row tails.
	rows, rowBytes := h, 4*w
	if a.Stride == rowBytes && b.Stride == rowBytes {
		rows, rowBytes = 1, 4*w*h
	}

	aBase := a.PixOffset(a.Rect.Min.X, a.Rect.Min.Y)
	bBase := b.PixOffset(b.Rect.Min.X, b.Rect.Min.Y)

	blendRow := blendRowMax
	if mode == DarkenOnly {
		blendRow = blendRowMin
	}

	if rows == 1 {
		const chunk = 8 * 4096
		n := (rowBytes + chunk - 1) / chunk
		parallel(n, w*h, func(lo, hi int) {
			s, e := lo*chunk, min(hi*chunk, rowBytes)
			blendRow(out.Pix[s:e], a.Pix[aBase+s:aBase+e], b.Pix[bBase+s:bBase+e])
		})

		return out, nil
	}

	parallel(rows, w*h, func(lo, hi int) {
		for y := lo; y < hi; y++ {
			ao, bo, do := aBase+y*a.Stride, bBase+y*b.Stride, y*out.Stride
			blendRow(out.Pix[do:do+rowBytes], a.Pix[ao:ao+rowBytes], b.Pix[bo:bo+rowBytes])
		}
	})

	return out, nil
}

// ltMask returns 0xff in every byte where x < y (unsigned), else 0x00.
// SWAR ("SIMD within a register"): compares 8 bytes at once with no branches.
func ltMask(x, y uint64) uint64 {
	// Per-byte x - y with borrows kept inside each byte: force each byte's
	// top bit on in x and off in y so no borrow crosses byte boundaries, then
	// fix the top bit back up.
	diff := ((x | hi8) - (y &^ hi8)) ^ ((x ^ ^y) & hi8)
	// Borrow out of bit 7 of each byte = full-subtractor borrow formula.
	borrow := (^x & y) | (^(x ^ y) & diff)
	// Spread each byte's top bit to the whole byte: 0x80 → 0x01 → 0xff.
	return ((borrow & hi8) >> 7) * 0xff
}

func blendRowMax(dst, a, b []byte) {
	n := len(dst) &^ 7
	a, b = a[:len(dst)], b[:len(dst)]

	for i := 0; i < n; i += 8 {
		x := binary.LittleEndian.Uint64(a[i:])
		y := binary.LittleEndian.Uint64(b[i:])
		m := ltMask(x, y)
		binary.LittleEndian.PutUint64(dst[i:], (x&^m)|(y&m)|alpha)
	}

	if n < len(dst) {
		dst[n+0] = max(a[n+0], b[n+0])
		dst[n+1] = max(a[n+1], b[n+1])
		dst[n+2] = max(a[n+2], b[n+2])
		dst[n+3] = 0xff
	}
}

func blendRowMin(dst, a, b []byte) {
	n := len(dst) &^ 7
	a, b = a[:len(dst)], b[:len(dst)]

	for i := 0; i < n; i += 8 {
		x := binary.LittleEndian.Uint64(a[i:])
		y := binary.LittleEndian.Uint64(b[i:])
		m := ltMask(x, y)
		binary.LittleEndian.PutUint64(dst[i:], (x&m)|(y&^m)|alpha)
	}

	if n < len(dst) {
		dst[n+0] = min(a[n+0], b[n+0])
		dst[n+1] = min(a[n+1], b[n+1])
		dst[n+2] = min(a[n+2], b[n+2])
		dst[n+3] = 0xff
	}
}

// buf is a view of a 4-byte-per-pixel buffer as uint32 words.
type buf struct {
	pix    []uint32
	base   int
	stride int
	w, h   int
}

func (b *buf) row(y int) []uint32 {
	i := b.base + y*b.stride
	return b.pix[i : i+b.w : i+b.w]
}

func words(p []uint8) []uint32 {
	if len(p) < 4 {
		return nil
	}

	return unsafe.Slice((*uint32)(unsafe.Pointer(&p[0])), len(p)/4)
}

func source(m *image.RGBA) (buf, error) {
	if m == nil {
		return buf{}, fmt.Errorf("utils: the provided image is nil")
	}

	off := m.PixOffset(m.Rect.Min.X, m.Rect.Min.Y)
	if m.Stride%4 != 0 || off%4 != 0 {
		return buf{}, fmt.Errorf("utils: the provided image stride is not multiple of 4")
	}

	return buf{pix: words(m.Pix), base: off / 4, stride: m.Stride / 4, w: m.Rect.Dx(), h: m.Rect.Dy()}, nil
}

func newDst(w, h int) (*image.RGBA, buf, error) {
	if w < 0 || h < 0 || (w > 0 && h > maxPixels/w) {
		return nil, buf{}, fmt.Errorf("utils: the destination image size exceeds the limits")
	}

	m := image.NewRGBA(image.Rect(0, 0, w, h))
	return m, buf{pix: words(m.Pix), stride: w, w: w, h: h}, nil
}

func parallel(n, work int, fn func(lo, hi int)) {
	p := runtime.GOMAXPROCS(0)
	if p > n {
		p = n
	}

	if p <= 1 || work < parallelThreshold {
		fn(0, n)
		return
	}

	var wg sync.WaitGroup
	step := (n + p - 1) / p
	for lo := 0; lo < n; lo += step {
		hi := min(lo+step, n)
		wg.Add(1)
		go func() {
			defer wg.Done()
			fn(lo, hi)
		}()
	}
	wg.Wait()
}
