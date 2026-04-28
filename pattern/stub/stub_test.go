package stub

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"math"
	"testing"

	"github.com/Post-Math/Ncode-SDK-for-Linux/ncode"
	"github.com/Post-Math/Ncode-SDK-for-Linux/pattern"
)

func quietLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func sampleRequest() pattern.Request {
	return pattern.Request{
		Page: ncode.Page{
			Type:       ncode.NcodeTypeN3C6,
			ID:         ncode.PageID{Section: 3, Owner: 100, Book: 1, Page: 1},
			WidthInch:  8.27,
			HeightInch: 11.69,
		},
		DPI:     600,
		DotMode: ncode.DotModeDot,
	}
}

func TestGenerateDeterministic(t *testing.T) {
	g := Generator{Logger: quietLogger()}
	a, err := g.Generate(context.Background(), sampleRequest())
	if err != nil {
		t.Fatalf("first Generate: %v", err)
	}
	b, err := g.Generate(context.Background(), sampleRequest())
	if err != nil {
		t.Fatalf("second Generate: %v", err)
	}
	if !bytes.Equal(a.Data, b.Data) {
		t.Error("stub generator must be deterministic for the same Request")
	}
}

func TestGenerateDifferentPagesDiverge(t *testing.T) {
	g := Generator{Logger: quietLogger()}
	r1 := sampleRequest()
	r2 := sampleRequest()
	r2.Page.ID.Page = 2

	a, err := g.Generate(context.Background(), r1)
	if err != nil {
		t.Fatalf("Generate r1: %v", err)
	}
	b, err := g.Generate(context.Background(), r2)
	if err != nil {
		t.Fatalf("Generate r2: %v", err)
	}
	if bytes.Equal(a.Data, b.Data) {
		t.Error("different page IDs should produce different bitmaps")
	}
}

func TestGenerateProducesDots(t *testing.T) {
	g := Generator{Logger: quietLogger()}
	bm, err := g.Generate(context.Background(), sampleRequest())
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	dots := 0
	for _, b := range bm.Data {
		if b != 0xFF {
			dots++
		}
	}
	if dots == 0 {
		t.Error("stub bitmap has no dots — generator is broken or page is empty")
	}
}

func TestGenerateDimensionsMatchRequest(t *testing.T) {
	g := Generator{Logger: quietLogger()}
	bm, err := g.Generate(context.Background(), sampleRequest())
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	const w, h = 8.27, 11.69
	wantW := int(math.Round(w * 600))
	wantH := int(math.Round(h * 600))
	if bm.Width != wantW || bm.Height != wantH || bm.DPI != 600 {
		t.Errorf("dims: got %dx%d@%d, want %dx%d@600", bm.Width, bm.Height, bm.DPI, wantW, wantH)
	}
}

func TestGenerateRejectsInvalidRequest(t *testing.T) {
	g := Generator{Logger: quietLogger()}
	r := sampleRequest()
	r.DPI = 300
	if _, err := g.Generate(context.Background(), r); err == nil {
		t.Error("DPI=300 must be rejected")
	}
}
