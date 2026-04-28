package pdf

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	pdfcpu "github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"

	"github.com/Post-Math/Ncode-SDK-for-Linux/ncode"
	"github.com/Post-Math/Ncode-SDK-for-Linux/pattern/kernels"
	"github.com/Post-Math/Ncode-SDK-for-Linux/pattern/stub"
)

// buildSamplePDF generates a one-page PDF with the given mediaBox
// dimensions in PDF points. Uses pdfcpu end-to-end so no external
// binaries are required and no fixture file needs to live in the repo.
func buildSamplePDF(t *testing.T, w, h float64) string {
	t.Helper()
	tmp := t.TempDir()
	pngPath := filepath.Join(tmp, "blank.png")
	m := image.NewRGBA(image.Rect(0, 0, 1, 1))
	m.Set(0, 0, color.RGBA{255, 255, 255, 255})
	f, err := os.Create(pngPath)
	if err != nil {
		t.Fatalf("create png: %v", err)
	}
	if err := png.Encode(f, m); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	f.Close()

	conf := model.NewDefaultConfiguration()
	imp := pdfcpu.DefaultImportConfig()
	dim := types.Dim{Width: w, Height: h}
	imp.PageDim = &dim
	imp.PageSize = "custom"
	// Pos=Center + Scale=1.0 (relative) honours PageDim for the mediaBox;
	// Pos=Full would replace it with the 1×1 PNG's pixel dimensions.
	imp.Pos = types.Center
	imp.Scale = 1.0
	imp.ScaleAbs = false

	out := filepath.Join(tmp, "in.pdf")
	if err := api.ImportImagesFile([]string{pngPath}, out, imp, conf); err != nil {
		t.Fatalf("build sample pdf: %v", err)
	}
	return out
}

func quietLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func sampleTicket() ncode.Ticket {
	return ncode.Ticket{
		ID:      "test",
		Type:    ncode.NcodeTypeN3C6,
		Section: 3,
		// Generous allotment so the test doesn't bump into PageStart limits.
		OwnerStart: 100, OwnerSize: 1,
		BookStart: 0, BookSize: 1,
		PageStart: 0, PageSize: 64,
	}
}

// TestPublishStubProducesValidTwoLayerPDF runs the full Publish pipeline
// with the stub Generator. It verifies:
//
//   - the call returns the expected page count and writes a file,
//   - the output has exactly the requested number of pages,
//   - each page carries the /NcMask ImageMask XObject the SDK injects,
//   - the mask is declared as 1-bpp and ImageMask=true.
//
// This is the offline smoke test new contributors can run without any
// NeoLAB credentials. Stub output is NOT pen-readable by design.
func TestPublishStubProducesValidTwoLayerPDF(t *testing.T) {
	const dpi = 600 // pattern.Request.Validate accepts only 600 or 1200
	in := buildSamplePDF(t, 595, 842)
	out := filepath.Join(t.TempDir(), "ncoded.pdf")

	pages, err := Publish(context.Background(), PublishRequest{
		Input:     in,
		Output:    out,
		Generator: stub.Generator{Logger: quietLogger()},
		Ticket:    sampleTicket(),
		DPI:       dpi,
		DotMode:   ncode.DotModeDot,
	}, nil)
	if err != nil {
		t.Fatalf("Publish: %v", err)
	}
	if pages != 1 {
		t.Errorf("page count = %d, want 1", pages)
	}

	if fi, err := os.Stat(out); err != nil {
		t.Fatalf("stat output: %v", err)
	} else if fi.Size() == 0 {
		t.Error("output file is empty")
	}

	ctx, err := api.ReadContextFile(out)
	if err != nil {
		t.Fatalf("re-open output: %v", err)
	}
	if ctx.XRefTable.PageCount != 1 {
		t.Fatalf("output page count = %d, want 1", ctx.XRefTable.PageCount)
	}

	pd, _, _, err := ctx.XRefTable.PageDict(1, false)
	if err != nil {
		t.Fatalf("PageDict(1): %v", err)
	}
	resRaw, ok := pd.Find("Resources")
	if !ok {
		t.Fatal("page 1 missing /Resources")
	}
	resDict, err := ctx.XRefTable.DereferenceDict(resRaw)
	if err != nil {
		t.Fatalf("deref resources: %v", err)
	}
	xoRaw, ok := resDict.Find("XObject")
	if !ok {
		t.Fatal("page 1 missing /Resources/XObject")
	}
	xoDict, err := ctx.XRefTable.DereferenceDict(xoRaw)
	if err != nil {
		t.Fatalf("deref xobject: %v", err)
	}
	maskRaw, ok := xoDict.Find("NcMask")
	if !ok {
		t.Fatalf("page 1 missing /NcMask XObject; XObject keys = %v", xoDictKeys(xoDict))
	}

	maskRef, ok := maskRaw.(types.IndirectRef)
	if !ok {
		t.Fatalf("/NcMask is %T, want IndirectRef", maskRaw)
	}
	maskSD, err := ctx.XRefTable.DereferenceXObjectDict(maskRef)
	if err != nil {
		t.Fatalf("deref mask xobject: %v", err)
	}
	if got := maskSD.Dict.BooleanEntry("ImageMask"); got == nil || !*got {
		t.Error("/NcMask ImageMask entry missing or false")
	}
	if got := maskSD.Dict.IntEntry("BitsPerComponent"); got == nil || *got != 1 {
		t.Errorf("/NcMask BitsPerComponent = %v, want 1", got)
	}
}

// TestPublishStubAppliesDilation verifies that the dilation kernel
// option flows through to processPage. We can't easily inspect the
// printed dot count after PDF assembly, so we cross-check by running
// Publish twice — once with no dilation, once with a 4-pixel dilation
// — and asserting the mask stream sizes differ. (Stub generator emits
// a deterministic dot field, so the difference must come from dilation.)
func TestPublishStubAppliesDilation(t *testing.T) {
	const dpi = 600
	in := buildSamplePDF(t, 595, 842)

	run := func(t *testing.T, name string, kernel kernels.Kernel) int64 {
		t.Helper()
		out := filepath.Join(t.TempDir(), name+".pdf")
		_, err := Publish(context.Background(), PublishRequest{
			Input:          in,
			Output:         out,
			Generator:      stub.Generator{Logger: quietLogger()},
			Ticket:         sampleTicket(),
			DPI:            dpi,
			DotMode:        ncode.DotModeDot,
			DilationKernel: kernel,
		}, nil)
		if err != nil {
			t.Fatalf("Publish[%s]: %v", name, err)
		}
		fi, err := os.Stat(out)
		if err != nil {
			t.Fatalf("stat[%s]: %v", name, err)
		}
		return fi.Size()
	}

	plain := run(t, "plain", nil)
	dilated := run(t, "dilated", kernels.Tri4Up)
	if dilated <= plain {
		t.Errorf("dilated PDF (%d bytes) should be larger than plain (%d bytes)",
			dilated, plain)
	}
}

// xoDictKeys returns the names in an XObject dict, for diagnostics.
func xoDictKeys(d types.Dict) []string {
	var out []string
	for k := range d {
		out = append(out, k)
	}
	return out
}

// TestPublishRejectsNilGenerator pins the precondition early-fail.
func TestPublishRejectsNilGenerator(t *testing.T) {
	in := buildSamplePDF(t, 595, 842)
	_, err := Publish(context.Background(), PublishRequest{
		Input:  in,
		Output: filepath.Join(t.TempDir(), "out.pdf"),
		Ticket: sampleTicket(),
		DPI:    150,
	}, nil)
	if err == nil {
		t.Fatal("expected error when Generator is nil")
	}
}

// TestPublishProgressCallback asserts the callback fires once per page
// with the expected (PageIndex, PageCount, PageID).
func TestPublishProgressCallback(t *testing.T) {
	in := buildSamplePDF(t, 595, 842)
	out := filepath.Join(t.TempDir(), "out.pdf")
	tk := sampleTicket()

	var got []ProgressEvent
	if _, err := Publish(context.Background(), PublishRequest{
		Input:     in,
		Output:    out,
		Generator: stub.Generator{Logger: quietLogger()},
		Ticket:    tk,
		DPI:       600,
		DotMode:   ncode.DotModeDot,
	}, func(e ProgressEvent) {
		got = append(got, e)
	}); err != nil {
		t.Fatalf("Publish: %v", err)
	}

	if len(got) != 1 {
		t.Fatalf("got %d progress events, want 1", len(got))
	}
	want := ProgressEvent{
		PageIndex: 0,
		PageCount: 1,
		PageID: ncode.PageID{
			Section: tk.Section,
			Owner:   tk.OwnerStart,
			Book:    tk.BookStart,
			Page:    tk.PageStart,
		},
	}
	if got[0].PageIndex != want.PageIndex || got[0].PageCount != want.PageCount ||
		got[0].PageID != want.PageID || got[0].Err != nil {
		t.Errorf("progress event = %+v, want %+v", got[0], want)
	}
}

// Compile-time sanity: the package must export Publish with the
// expected signature.
var _ = func() error {
	_, err := Publish(context.Background(), PublishRequest{}, nil)
	return err
}

// Use fmt to keep the import in case we add formatted assertions later.
var _ = fmt.Sprintf
