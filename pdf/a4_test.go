package pdf

import (
	"image"
	"image/color"
	"testing"
)

func TestDetectOrientation(t *testing.T) {
	cases := []struct {
		w, h float64
		want Orientation
	}{
		{595, 842, OrientPortrait},
		{842, 595, OrientLandscape},
		{500, 500, OrientLandscape}, // square ties to landscape
	}
	for _, c := range cases {
		if got := detectOrientation(c.w, c.h); got != c.want {
			t.Errorf("detectOrientation(%g,%g) = %v, want %v", c.w, c.h, got, c.want)
		}
	}
}

func TestA4InchesAndPoints(t *testing.T) {
	pw, ph := a4Inches(OrientPortrait)
	if pw != A4WidthInch || ph != A4HeightInch {
		t.Errorf("portrait inches = (%g,%g), want (%g,%g)", pw, ph, A4WidthInch, A4HeightInch)
	}
	lw, lh := a4Inches(OrientLandscape)
	if lw != A4HeightInch || lh != A4WidthInch {
		t.Errorf("landscape inches = (%g,%g), want (%g,%g)", lw, lh, A4HeightInch, A4WidthInch)
	}
	if w, h := a4Points(OrientPortrait); w != 595 || h != 842 {
		t.Errorf("portrait points = (%g,%g), want (595,842)", w, h)
	}
	if w, h := a4Points(OrientLandscape); w != 842 || h != 595 {
		t.Errorf("landscape points = (%g,%g), want (842,595)", w, h)
	}
}

func TestFitIntoA4DimensionsAlwaysExact(t *testing.T) {
	dpi := 600
	wantW := int(A4WidthInch*float64(dpi) + 0.5)
	wantH := int(A4HeightInch*float64(dpi) + 0.5)

	// Source smaller than canvas — must scale up and fill canvas.
	src := image.NewRGBA(image.Rect(0, 0, 1000, 1500))
	out := fitIntoA4(src, OrientPortrait, dpi)
	if out.Bounds().Dx() != wantW || out.Bounds().Dy() != wantH {
		t.Errorf("up-scaled dims = %dx%d, want %dx%d",
			out.Bounds().Dx(), out.Bounds().Dy(), wantW, wantH)
	}

	// Source larger than canvas — must scale down.
	big := image.NewRGBA(image.Rect(0, 0, 12000, 16000))
	out = fitIntoA4(big, OrientPortrait, dpi)
	if out.Bounds().Dx() != wantW || out.Bounds().Dy() != wantH {
		t.Errorf("down-scaled dims = %dx%d, want %dx%d",
			out.Bounds().Dx(), out.Bounds().Dy(), wantW, wantH)
	}
}

func TestFitIntoA4LetterboxIsWhite(t *testing.T) {
	// 1×1 source — virtually all of the canvas is letterbox.
	src := image.NewRGBA(image.Rect(0, 0, 1, 1))
	src.Set(0, 0, color.RGBA{255, 0, 0, 255})
	out := fitIntoA4(src, OrientPortrait, 72)
	corner := out.RGBAAt(0, 0)
	if corner != (color.RGBA{255, 255, 255, 255}) {
		t.Errorf("top-left letterbox = %v, want opaque white", corner)
	}
}

func TestFitIntoA4EmptySourceReturnsBlankCanvas(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 0, 0))
	out := fitIntoA4(src, OrientLandscape, 72)
	a4W, a4H := a4Inches(OrientLandscape)
	wantW := int(a4W*72 + 0.5)
	wantH := int(a4H*72 + 0.5)
	if out.Bounds().Dx() != wantW || out.Bounds().Dy() != wantH {
		t.Errorf("empty-src dims = %dx%d, want %dx%d",
			out.Bounds().Dx(), out.Bounds().Dy(), wantW, wantH)
	}
}
