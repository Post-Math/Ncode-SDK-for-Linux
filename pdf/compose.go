// Package pdf turns a source PDF into an Ncoded PDF the Neo smartpen
// can read.
//
// The pixel-composition rule used here is taken verbatim from NeoLAB's
// MuPDF reference sample (cpp/sampleApp(mupdf)/main.cpp:148-176 of
// https://github.com/NeoSmartpen/Ncode-SDK2.0); deviating from it risks
// producing PDFs the pen cannot decode.
package pdf

import (
	"fmt"
	"image"
	"os"

	hhtiff "github.com/hhrutter/tiff"

	"github.com/Post-Math/Ncode-SDK-for-Linux/pattern"
)

// CompositeCMYK applies the K-removal + Ncode-overlay rule to a single
// page. The output is an image.CMYK whose bounds match src.
//
// Rule:
//   - if Ncode pixel == 0 (dot):   CMYK = (0, 0, 0, 255)   (pure K)
//   - else (background):           CMYK = (255-R, 255-G, 255-B, 0)
//
// Forcing K to zero everywhere except on dot pixels is what makes the
// pen ignore the artwork and only see the Ncode dots.
func CompositeCMYK(src image.Image, nb pattern.Bitmap) *image.CMYK {
	b := src.Bounds()
	dst := image.NewCMYK(b)

	if rgba, ok := src.(*image.RGBA); ok {
		for y := 0; y < b.Dy(); y++ {
			rowSrc := rgba.PixOffset(b.Min.X, b.Min.Y+y)
			rowDst := dst.PixOffset(b.Min.X, b.Min.Y+y)
			for x := 0; x < b.Dx(); x++ {
				if nb.PixelAt(x, y) == 0 {
					dst.Pix[rowDst+0] = 0
					dst.Pix[rowDst+1] = 0
					dst.Pix[rowDst+2] = 0
					dst.Pix[rowDst+3] = 255
				} else {
					dst.Pix[rowDst+0] = 255 - rgba.Pix[rowSrc+0]
					dst.Pix[rowDst+1] = 255 - rgba.Pix[rowSrc+1]
					dst.Pix[rowDst+2] = 255 - rgba.Pix[rowSrc+2]
					dst.Pix[rowDst+3] = 0
				}
				rowSrc += 4
				rowDst += 4
			}
		}
		return dst
	}

	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			off := dst.PixOffset(b.Min.X+x, b.Min.Y+y)
			if nb.PixelAt(x, y) == 0 {
				dst.Pix[off+0], dst.Pix[off+1], dst.Pix[off+2], dst.Pix[off+3] = 0, 0, 0, 255
				continue
			}
			r, g, bb, _ := src.At(b.Min.X+x, b.Min.Y+y).RGBA()
			dst.Pix[off+0] = 255 - uint8(r>>8)
			dst.Pix[off+1] = 255 - uint8(g>>8)
			dst.Pix[off+2] = 255 - uint8(bb>>8)
			dst.Pix[off+3] = 0
		}
	}
	return dst
}

// CompositeCMYKArtwork is CompositeCMYK without the "dot → pure K"
// branch: artwork is everywhere (255-R, 255-G, 255-B, 0). The dot
// layer is added later as a separate ImageMask painted in pure K ink.
//
// This is the artwork half of the two-layer pipeline that NeoLAB's
// own Ncoded sample PDFs use: K ink only ever comes from the mask, so
// printer colour management cannot dilute the pen-readable pixels.
func CompositeCMYKArtwork(src image.Image) *image.CMYK {
	b := src.Bounds()
	dst := image.NewCMYK(b)
	if rgba, ok := src.(*image.RGBA); ok {
		for y := 0; y < b.Dy(); y++ {
			rowSrc := rgba.PixOffset(b.Min.X, b.Min.Y+y)
			rowDst := dst.PixOffset(b.Min.X, b.Min.Y+y)
			for x := 0; x < b.Dx(); x++ {
				dst.Pix[rowDst+0] = 255 - rgba.Pix[rowSrc+0]
				dst.Pix[rowDst+1] = 255 - rgba.Pix[rowSrc+1]
				dst.Pix[rowDst+2] = 255 - rgba.Pix[rowSrc+2]
				dst.Pix[rowDst+3] = 0
				rowSrc += 4
				rowDst += 4
			}
		}
		return dst
	}
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			off := dst.PixOffset(b.Min.X+x, b.Min.Y+y)
			r, g, bb, _ := src.At(b.Min.X+x, b.Min.Y+y).RGBA()
			dst.Pix[off+0] = 255 - uint8(r>>8)
			dst.Pix[off+1] = 255 - uint8(g>>8)
			dst.Pix[off+2] = 255 - uint8(bb>>8)
			dst.Pix[off+3] = 0
		}
	}
	return dst
}

// saveCMYKTIFF writes img losslessly as a CMYK TIFF with LZW + the
// predictor tag. pdfcpu's ImportImagesFile accepts this format directly,
// and hhrutter/tiff is already a transitive dep so nothing new is
// introduced.
//
// Lossless matters for Ncode 1-pixel dots: any DCT-based codec at
// 600 DPI can smear a single black pixel into adjacent cells, and the
// pen's dot detector is threshold-based on the K channel.
func saveCMYKTIFF(path string, img *image.CMYK) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := hhtiff.Encode(f, img, &hhtiff.Options{
		Compression: hhtiff.LZW,
		Predictor:   true,
	}); err != nil {
		return fmt.Errorf("encode tiff: %w", err)
	}
	return nil
}
