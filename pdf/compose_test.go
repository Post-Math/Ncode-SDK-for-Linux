package pdf

import (
	"image"
	"image/color"
	"testing"

	"github.com/Post-Math/Ncode-SDK-for-Linux/pattern"
)

// TestCompositeCMYKDotPixel asserts that wherever the Ncode bitmap
// reports a dot (pixel value 0), the output CMYK is pure K (0, 0, 0, 255)
// regardless of the source colour. This is the rule the pen depends on.
func TestCompositeCMYKDotPixel(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 1, 1))
	src.Set(0, 0, color.RGBA{200, 100, 50, 255}) // arbitrary colour

	bm := pattern.NewBlankBitmap(1, 1, 600)
	bm.SetPixel(0, 0, 0) // dot

	out := CompositeCMYK(src, bm)
	r := out.Bounds()
	off := out.PixOffset(r.Min.X, r.Min.Y)
	got := [4]uint8{out.Pix[off], out.Pix[off+1], out.Pix[off+2], out.Pix[off+3]}
	want := [4]uint8{0, 0, 0, 255}
	if got != want {
		t.Errorf("dot pixel CMYK = %v, want %v", got, want)
	}
}

// TestCompositeCMYKBackgroundPixel asserts the K-removal rule:
// off-dot pixels become (255-R, 255-G, 255-B, 0) — the source colour
// inverted into CMY with K forced to zero.
func TestCompositeCMYKBackgroundPixel(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 1, 1))
	src.Set(0, 0, color.RGBA{200, 100, 50, 255})

	bm := pattern.NewBlankBitmap(1, 1, 600)
	// Leave background (1).

	out := CompositeCMYK(src, bm)
	r := out.Bounds()
	off := out.PixOffset(r.Min.X, r.Min.Y)
	got := [4]uint8{out.Pix[off], out.Pix[off+1], out.Pix[off+2], out.Pix[off+3]}
	want := [4]uint8{55, 155, 205, 0} // 255-R, 255-G, 255-B, K=0
	if got != want {
		t.Errorf("background pixel CMYK = %v, want %v", got, want)
	}
}

// TestCompositeCMYKArtworkAlwaysKZero asserts that the artwork-only
// composite never sets K — that's the whole point of the two-layer
// pipeline (the K layer comes from the ImageMask). Every pixel must
// satisfy (C, M, Y, 0).
func TestCompositeCMYKArtworkAlwaysKZero(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			src.Set(x, y, color.RGBA{
				R: uint8(x * 60), G: uint8(y * 60), B: 80, A: 255,
			})
		}
	}
	out := CompositeCMYKArtwork(src)
	for y := range 4 {
		for x := range 4 {
			off := out.PixOffset(x, y)
			if out.Pix[off+3] != 0 {
				t.Errorf("(%d,%d): K = %d, want 0 (artwork must never set K)",
					x, y, out.Pix[off+3])
			}
		}
	}
}

// TestCompositeCMYKMatchesArtworkOnBackground asserts that
// CompositeCMYK and CompositeCMYKArtwork agree on every non-dot pixel.
// The two functions differ only in how they handle dot pixels.
func TestCompositeCMYKMatchesArtworkOnBackground(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := range 8 {
		for x := range 8 {
			src.Set(x, y, color.RGBA{R: uint8(x * 30), G: uint8(y * 30), B: 100, A: 255})
		}
	}
	bm := pattern.NewBlankBitmap(8, 8, 600) // all background

	withDots := CompositeCMYK(src, bm)
	artOnly := CompositeCMYKArtwork(src)
	for i := range withDots.Pix {
		if withDots.Pix[i] != artOnly.Pix[i] {
			t.Fatalf("byte %d differs: with-dots=%d art=%d (no dots present, must agree)",
				i, withDots.Pix[i], artOnly.Pix[i])
		}
	}
}
