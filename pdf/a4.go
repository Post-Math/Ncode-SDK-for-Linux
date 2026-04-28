package pdf

import (
	"image"
	"image/color"
	"math"

	xdraw "golang.org/x/image/draw"
)

// A4 page dimensions, in inches, rounded to two decimals to match what
// the NeoLAB SDK accepts.
const (
	A4WidthInch  = 8.27
	A4HeightInch = 11.69
)

// Orientation selects which A4 dimension applies. Both the dot-pattern
// generator and the final PDF must agree on the same axis.
type Orientation int

const (
	OrientPortrait Orientation = iota
	OrientLandscape
)

// detectOrientation picks the A4 orientation whose long axis matches
// the source page's long axis, minimising letterbox area. The square /
// ambiguous case falls to landscape (the more common office default).
func detectOrientation(srcWidthPt, srcHeightPt float64) Orientation {
	if srcHeightPt > srcWidthPt {
		return OrientPortrait
	}
	return OrientLandscape
}

// a4Inches returns the (width, height) inches of an A4 page in the
// requested orientation.
func a4Inches(o Orientation) (w, h float64) {
	if o == OrientLandscape {
		return A4HeightInch, A4WidthInch
	}
	return A4WidthInch, A4HeightInch
}

// a4Points returns the (width, height) in PDF points for the requested
// orientation. 72 points per inch; A4 is (595, 842) — the exact value
// pdfcpu's PaperSize["A4"] uses.
func a4Points(o Orientation) (w, h float64) {
	if o == OrientLandscape {
		return 842, 595
	}
	return 595, 842
}

// fitIntoA4 centres src on an A4 canvas sized for the given DPI and the
// requested orientation, preserving aspect ratio and filling the
// remaining area with white. The returned image is always exactly
// A4-at-DPI pixels so the caller can assume identical dimensions to the
// Ncode bitmap it will composite with.
//
// CatmullRom is preferred over BiLinear because it preserves edges of
// small text noticeably better at the scale ratios we see in practice
// (1.0–2.0×).
func fitIntoA4(src *image.RGBA, o Orientation, dpi int) *image.RGBA {
	a4W, a4H := a4Inches(o)
	canvasW := int(math.Round(a4W * float64(dpi)))
	canvasH := int(math.Round(a4H * float64(dpi)))
	canvas := image.NewRGBA(image.Rect(0, 0, canvasW, canvasH))

	white := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	xdraw.Draw(canvas, canvas.Bounds(), &image.Uniform{C: white},
		image.Point{}, xdraw.Src)

	srcB := src.Bounds()
	srcW, srcH := srcB.Dx(), srcB.Dy()
	if srcW == 0 || srcH == 0 {
		return canvas
	}

	scaleW := float64(canvasW) / float64(srcW)
	scaleH := float64(canvasH) / float64(srcH)
	scale := scaleW
	if scaleH < scale {
		scale = scaleH
	}
	drawW := int(math.Round(float64(srcW) * scale))
	drawH := int(math.Round(float64(srcH) * scale))
	offX := (canvasW - drawW) / 2
	offY := (canvasH - drawH) / 2

	xdraw.CatmullRom.Scale(canvas,
		image.Rect(offX, offY, offX+drawW, offY+drawH),
		src, srcB, xdraw.Over, nil)
	return canvas
}
