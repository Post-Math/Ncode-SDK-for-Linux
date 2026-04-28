package pattern

import (
	"testing"

	"github.com/Post-Math/Ncode-SDK-for-Linux/ncode"
)

func TestNewBlankBitmap(t *testing.T) {
	bm := NewBlankBitmap(17, 3, 600)
	if bm.Width != 17 || bm.Height != 3 || bm.DPI != 600 {
		t.Fatalf("dims/dpi: got w=%d h=%d dpi=%d", bm.Width, bm.Height, bm.DPI)
	}
	stride := (17 + 7) / 8
	if got, want := len(bm.Data), stride*3; got != want {
		t.Errorf("len(Data) = %d, want %d", got, want)
	}
	for i, b := range bm.Data {
		if b != 0xFF {
			t.Errorf("byte %d = 0x%02x, want 0xFF (background)", i, b)
		}
	}
	for x := 0; x < bm.Width; x++ {
		for y := 0; y < bm.Height; y++ {
			if bm.PixelAt(x, y) != 1 {
				t.Errorf("PixelAt(%d,%d) = 0, want 1", x, y)
			}
		}
	}
}

func TestSetPixelRoundTrip(t *testing.T) {
	bm := NewBlankBitmap(10, 10, 600)
	bm.SetPixel(0, 0, 0)
	bm.SetPixel(7, 0, 0)
	bm.SetPixel(8, 0, 0) // straddles byte boundary
	bm.SetPixel(9, 9, 0)

	if bm.PixelAt(0, 0) != 0 {
		t.Error("(0,0) not 0")
	}
	if bm.PixelAt(7, 0) != 0 {
		t.Error("(7,0) not 0")
	}
	if bm.PixelAt(8, 0) != 0 {
		t.Error("(8,0) not 0")
	}
	if bm.PixelAt(9, 9) != 0 {
		t.Error("(9,9) not 0")
	}
	// Adjacent pixels remain background.
	if bm.PixelAt(1, 0) != 1 || bm.PixelAt(6, 0) != 1 || bm.PixelAt(9, 0) != 1 {
		t.Error("adjacent pixels were incorrectly toggled")
	}
}

func TestPixelAtOutOfBounds(t *testing.T) {
	bm := NewBlankBitmap(4, 4, 600)
	bm.SetPixel(0, 0, 0)
	cases := [][2]int{{-1, 0}, {0, -1}, {4, 0}, {0, 4}, {100, 100}}
	for _, c := range cases {
		if got := bm.PixelAt(c[0], c[1]); got != 1 {
			t.Errorf("PixelAt%v = %d, want 1 (background)", c, got)
		}
	}
}

func TestSetPixelOutOfBoundsIsNoop(t *testing.T) {
	bm := NewBlankBitmap(4, 4, 600)
	// Must not panic, must not corrupt in-bounds data.
	for _, c := range [][2]int{{-1, 0}, {0, -1}, {4, 0}, {0, 4}, {100, 100}, {-100, -100}} {
		bm.SetPixel(c[0], c[1], 0)
	}
	for y := range 4 {
		for x := range 4 {
			if bm.PixelAt(x, y) != 1 {
				t.Errorf("in-bounds pixel (%d,%d) was clobbered by an OOB SetPixel", x, y)
			}
		}
	}
}

func TestRequestValidate(t *testing.T) {
	good := Request{
		Page: ncode.Page{
			Type:       ncode.NcodeTypeN3C6,
			ID:         ncode.PageID{Section: 3, Owner: 100},
			WidthInch:  8.27,
			HeightInch: 11.69,
		},
		DPI:     600,
		DotMode: ncode.DotModeLine,
	}
	if err := good.Validate(); err != nil {
		t.Fatalf("good request rejected: %v", err)
	}

	bad := good
	bad.DPI = 300
	if err := bad.Validate(); err == nil {
		t.Error("DPI=300 should be rejected")
	}

	bad = good
	bad.Page.Type = ncode.NcodeTypeS1C6 // doesn't support line mode
	if err := bad.Validate(); err == nil {
		t.Error("S1C6 + line mode should be rejected")
	}

	bad = good
	bad.Page.WidthInch = 0
	if err := bad.Validate(); err == nil {
		t.Error("WidthInch=0 should be rejected")
	}

	bad = good
	bad.Page.Type = ncode.NcodeTypeNone
	if err := bad.Validate(); err == nil {
		t.Error("NcodeTypeNone should be rejected — generator needs a concrete encoding")
	}
}
