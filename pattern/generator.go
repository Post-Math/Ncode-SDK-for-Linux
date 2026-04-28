// Package pattern defines the dot-pattern generator interface used by
// the PDF pipeline to obtain an Ncode bitmap for a given page.
//
// The concrete algorithm that produces patterns compatible with the Neo
// smartpen is proprietary. This SDK ships one production-grade Generator
// in pattern/neolab that delegates to NeoLAB's own .NET assembly via a
// small C# wrapper (see tools/ncode-cli). Library consumers may also
// implement Generator themselves to plug in alternative back-ends or
// stub generators for tests.
package pattern

import (
	"context"
	"errors"

	"github.com/Post-Math/Ncode-SDK-for-Linux/ncode"
)

// Bitmap is the 1-bpp dot/line raster returned by a Generator. Pixel 0
// means "dot/ink" (a position the Neo smartpen is meant to see), pixel 1
// means "background". This matches the convention used by NeoLAB's
// reference MuPDF sample.
type Bitmap struct {
	Width, Height int    // in pixels
	DPI           int    // 600 or 1200
	Data          []byte // row-major, packed MSB-first: 8 pixels per byte
}

// PixelAt returns the 1-bit value at (x, y). 0 = dot, 1 = background.
// Out of bounds returns 1.
func (b Bitmap) PixelAt(x, y int) uint8 {
	if x < 0 || y < 0 || x >= b.Width || y >= b.Height {
		return 1
	}
	stride := (b.Width + 7) / 8
	bit := b.Data[y*stride+x/8] >> uint(7-(x%8)) & 1
	return bit
}

// SetPixel writes the 1-bit value (0 or 1) at (x, y). Out-of-bounds
// writes are silently dropped (mirrors PixelAt's out-of-bounds
// convention so a caller iterating with computed offsets cannot
// crash on edge pixels).
func (b Bitmap) SetPixel(x, y int, value uint8) {
	if x < 0 || y < 0 || x >= b.Width || y >= b.Height {
		return
	}
	stride := (b.Width + 7) / 8
	idx := y*stride + x/8
	mask := byte(1 << uint(7-(x%8)))
	if value == 0 {
		b.Data[idx] &^= mask
	} else {
		b.Data[idx] |= mask
	}
}

// NewBlankBitmap allocates a bitmap where every pixel is background (1).
func NewBlankBitmap(width, height, dpi int) Bitmap {
	stride := (width + 7) / 8
	data := make([]byte, stride*height)
	for i := range data {
		data[i] = 0xFF
	}
	return Bitmap{Width: width, Height: height, DPI: dpi, Data: data}
}

// Request describes what a Generator should produce.
type Request struct {
	Page     ncode.Page
	DPI      int
	DotMode  ncode.DotMode
	Bold     bool    // maps to the SDK's isBold flag on GetImage
	DotScale float64 // used by postscript output; 1.0 = default
}

// Validate returns a descriptive error if the request is internally
// inconsistent (e.g., line mode requested for a type that cannot render
// lines, unsupported DPI).
func (r Request) Validate() error {
	if r.Page.Type == ncode.NcodeTypeNone {
		return errors.New("Page.Type is NcodeTypeNone; the generator needs a concrete encoding")
	}
	switch r.DPI {
	case 600, 1200:
	default:
		return errors.New("unsupported DPI (SDK allows 600 or 1200)")
	}
	if r.DotMode == ncode.DotModeLine && !r.Page.Type.SupportsLineMode() {
		return errors.New("line mode requires NcodeType N3C6 or G3C6")
	}
	if r.Page.WidthInch <= 0 || r.Page.HeightInch <= 0 {
		return errors.New("page dimensions must be positive (inches)")
	}
	return nil
}

// Generator produces a 1-bpp dot raster for the given page.
type Generator interface {
	// Name is a short identifier used in logs and UI.
	Name() string

	// Generate renders a single page's Ncode bitmap. Implementations
	// MUST honour ctx cancellation — for subprocess-backed generators
	// this means propagating ctx into exec.CommandContext so a
	// caller's ctx.Done() can interrupt an in-flight CLI call.
	Generate(ctx context.Context, req Request) (Bitmap, error)
}

// ErrNotImplemented may be returned by Generator implementations that
// require external configuration not yet provided.
var ErrNotImplemented = errors.New("pattern generator not implemented")
