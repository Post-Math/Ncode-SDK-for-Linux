package pdf

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/gen2brain/go-fitz"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	pdfcpu "github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"

	"github.com/Post-Math/Ncode-SDK-for-Linux/ncode"
	"github.com/Post-Math/Ncode-SDK-for-Linux/pattern"
	"github.com/Post-Math/Ncode-SDK-for-Linux/pattern/kernels"
)

// PublishRequest is the end-to-end input to Publish.
type PublishRequest struct {
	Input     string            // source PDF path
	Output    string            // destination PDF path
	Generator pattern.Generator // Ncode bitmap generator
	Ticket    ncode.Ticket      // allocation to draw page IDs from
	DPI       int               // 600 or 1200
	DotMode   ncode.DotMode
	Bold      bool

	// OwnerStart / BookStart / PageStart pick where to start within
	// the ticket's allotment. For a one-PDF-per-owner workflow the
	// caller typically issues a fresh ticket per PDF and leaves the
	// offsets at zero.
	OwnerStart int
	BookStart  int
	PageStart  int

	// ClusterMerge collapses every zero-pixel cluster in the SDK
	// bitmap to its single top-left pixel before the raster mask is
	// built. With Bold=true the SDK emits 2×2 clusters; this flag
	// reduces them to 1×1 so a subsequent dilation kernel sees the
	// same shape a Bold=false issue would have produced.
	ClusterMerge bool

	// DilationKernel, when non-empty, expands every zero pixel of the
	// SDK bitmap by this kernel before the ImageMask is built.
	// Use kernels.Tri3Up / Tri3Down / Tri4Up / Tri4Down / Diamond4
	// or supply your own offsets. See pattern/kernels.
	DilationKernel kernels.Kernel

	// DilationKernelB, when non-empty, alternates with DilationKernel
	// in row-major discovery order. Used by the triangle-up/down
	// sweep to print ▲▽▲▽ patterns so any halftone interaction with
	// a single orientation averages across both shapes.
	DilationKernelB kernels.Kernel

	// DilationSquareN, when > 1, expands every zero pixel to an N×N
	// filled square. Ignored when DilationKernel is set.
	DilationSquareN int

	// DilationDiscR, when > 0, expands every zero pixel to a filled
	// disc of the given radius (pixels). Ignored when DilationKernel
	// is set.
	DilationDiscR float64
}

// ProgressEvent is emitted as each page completes.
type ProgressEvent struct {
	PageIndex int // 0-based
	PageCount int
	PageID    ncode.PageID
	Err       error // non-nil if this page failed
}

// Publish runs the full pipeline and returns the number of pages that
// were written to the output PDF. Returns 0 together with a non-nil
// error on any failure — the caller must not advance any cursor in
// that case. Progress callbacks run on the caller's goroutine; cb may
// be nil.
func Publish(ctx context.Context, req PublishRequest, cb func(ProgressEvent)) (int, error) {
	if req.DPI == 0 {
		req.DPI = 600
	}
	if req.DPI != 600 && req.DPI != 1200 {
		return 0, fmt.Errorf("DPI=%d not supported (SDK allows 600 or 1200)", req.DPI)
	}
	if req.Generator == nil {
		return 0, fmt.Errorf("Generator is required")
	}
	if req.OwnerStart < 0 || req.OwnerStart >= req.Ticket.OwnerSize {
		return 0, fmt.Errorf("OwnerStart=%d out of range [0, %d)", req.OwnerStart, req.Ticket.OwnerSize)
	}
	if req.BookStart < 0 || req.BookStart >= req.Ticket.BookSize {
		return 0, fmt.Errorf("BookStart=%d out of range [0, %d)", req.BookStart, req.Ticket.BookSize)
	}
	if req.PageStart < 0 {
		return 0, fmt.Errorf("PageStart=%d must be non-negative", req.PageStart)
	}
	doc, err := fitz.New(req.Input)
	if err != nil {
		return 0, fmt.Errorf("open source PDF: %w", err)
	}
	defer doc.Close()

	pageCount := doc.NumPage()
	if pageCount == 0 {
		return 0, fmt.Errorf("source PDF has no pages")
	}
	if req.PageStart+pageCount > req.Ticket.PageSize {
		return 0, fmt.Errorf("ticket page range too small: need %d pages from offset %d, size=%d",
			pageCount, req.PageStart, req.Ticket.PageSize)
	}

	tmpDir, err := os.MkdirTemp("", "ncode-pdf-*")
	if err != nil {
		return 0, fmt.Errorf("temp dir: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	artifacts := make([]*pageArtifact, 0, pageCount)
	for i := range pageCount {
		if err := ctx.Err(); err != nil {
			return 0, err
		}

		pageID, err := req.Ticket.Resolve(req.OwnerStart, req.BookStart, req.PageStart+i)
		if err != nil {
			return 0, fmt.Errorf("resolve page %d: %w", i, err)
		}

		art, err := processPage(ctx, doc, i, pageID, req, tmpDir)
		if cb != nil {
			cb(ProgressEvent{PageIndex: i, PageCount: pageCount, PageID: pageID, Err: err})
		}
		if err != nil {
			return 0, fmt.Errorf("page %d: %w", i, err)
		}
		artifacts = append(artifacts, art)
	}

	if err := assemblePDF(artifacts, req.Output); err != nil {
		return 0, fmt.Errorf("assemble PDF: %w", err)
	}
	return pageCount, nil
}

// processPage normalises one source page to A4 and emits a page
// artefact: a CMYK-only artwork TIFF (no dots baked in) on disk, plus
// the raw Ncode bitmap carried in memory for later conversion into a
// 1-bpp ImageMask.
func processPage(ctx context.Context, doc *fitz.Document, idx int, id ncode.PageID, req PublishRequest, outDir string) (*pageArtifact, error) {
	bounds, err := doc.Bound(idx)
	if err != nil {
		return nil, fmt.Errorf("bound: %w", err)
	}

	orient := detectOrientation(float64(bounds.Dx()), float64(bounds.Dy()))
	a4W, a4H := a4Inches(orient)

	srcRaster, err := doc.ImageDPI(idx, float64(req.DPI))
	if err != nil {
		return nil, fmt.Errorf("render: %w", err)
	}
	canvas := fitIntoA4(srcRaster, orient, req.DPI)

	bm, err := req.Generator.Generate(ctx, pattern.Request{
		Page: ncode.Page{
			Type:       req.Ticket.Type,
			ID:         id,
			WidthInch:  a4W,
			HeightInch: a4H,
		},
		DPI:     req.DPI,
		DotMode: req.DotMode,
		Bold:    req.Bold,
	})
	if err != nil {
		return nil, fmt.Errorf("generate ncode: %w", err)
	}

	if req.ClusterMerge {
		if !req.Bold {
			return nil, fmt.Errorf("ClusterMerge requires Bold=true (nobold bitmap is already 1px/dot)")
		}
		if req.DotMode != ncode.DotModeDot {
			return nil, fmt.Errorf("ClusterMerge requires DotMode=dot (line strokes are not separable clusters)")
		}
		bm = kernels.ReduceClusterTopLefts(bm)
	}

	hasDilation := req.DilationSquareN > 1 || req.DilationDiscR > 0 || len(req.DilationKernel) > 0
	if hasDilation && req.Bold && !req.ClusterMerge {
		return nil, fmt.Errorf("Dilation expects Bold=false input (1px/dot); SDK already dilates Bold=true to 2×2")
	}
	switch {
	case len(req.DilationKernel) > 0 && len(req.DilationKernelB) > 0:
		bm = kernels.ApplyAlternating(bm, req.DilationKernel, req.DilationKernelB)
	case len(req.DilationKernel) > 0:
		bm = kernels.ApplyKernel(bm, req.DilationKernel)
	case req.DilationSquareN > 1:
		bm = kernels.ApplySquare(bm, req.DilationSquareN)
	case req.DilationDiscR > 0:
		bm = kernels.ApplyDisc(bm, req.DilationDiscR)
	}

	artwork := CompositeCMYKArtwork(canvas)
	artworkTIFF := filepath.Join(outDir, fmt.Sprintf("artwork-%05d.tif", idx+1))
	if err := saveCMYKTIFF(artworkTIFF, artwork); err != nil {
		return nil, fmt.Errorf("save artwork tiff: %w", err)
	}
	return &pageArtifact{artworkTIFF: artworkTIFF, mask: bm, orient: orient}, nil
}

// assemblePDF builds a two-layer PDF matching NeoLAB's own Ncoded
// sample structure: a DeviceCMYK artwork image carries the source
// page content, and a 1-bpp ImageMask drawn in pure K ink on top
// carries the Ncode dots.
func assemblePDF(artifacts []*pageArtifact, outputPath string) error {
	if len(artifacts) == 0 {
		return fmt.Errorf("no pages to assemble")
	}
	tmpDir, err := os.MkdirTemp("", "ncode-assemble-*")
	if err != nil {
		return fmt.Errorf("assemble tmp dir: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	conf := model.NewDefaultConfiguration()
	singlePDFs := make([]string, 0, len(artifacts))
	for i, art := range artifacts {
		imp := pdfcpu.DefaultImportConfig()
		// Pin the MediaBox in both orientations so appendContentStream's
		// pageWpt/pageHpt cm matrix matches what pdfcpu actually writes —
		// otherwise the portrait branch can fall through to whatever
		// DefaultImportConfig defaults to in a future pdfcpu release.
		pw, ph := a4Points(art.orient)
		imp.PageDim = &types.Dim{Width: pw, Height: ph}
		if art.orient == OrientLandscape {
			imp.PageSize = "A4L"
		} else {
			imp.PageSize = "A4"
		}
		imp.Pos = types.Center
		imp.Scale = 1.0
		imp.ScaleAbs = false

		single := filepath.Join(tmpDir, fmt.Sprintf("p-%05d.pdf", i))
		if err := api.ImportImagesFile([]string{art.artworkTIFF}, single, imp, conf); err != nil {
			return fmt.Errorf("import artwork page %d: %w", i, err)
		}
		singlePDFs = append(singlePDFs, single)
	}

	if len(singlePDFs) == 1 {
		if err := moveFile(singlePDFs[0], outputPath); err != nil {
			return fmt.Errorf("move single page: %w", err)
		}
	} else if err := api.MergeCreateFile(singlePDFs, outputPath, false, conf); err != nil {
		return fmt.Errorf("merge: %w", err)
	}

	return injectNcodeMasks(outputPath, artifacts)
}

// injectNcodeMasks opens the artwork-only PDF, adds a 1-bpp ImageMask
// XObject + a pure-K draw instruction to each page, and atomically
// rewrites the file. We write to a sibling temp path and rename on
// success so a mid-write failure cannot leave the artwork-only PDF
// in a half-rewritten state.
func injectNcodeMasks(pdfPath string, artifacts []*pageArtifact) error {
	pdfCtx, err := api.ReadContextFile(pdfPath)
	if err != nil {
		return fmt.Errorf("reopen for mask inject: %w", err)
	}
	if pdfCtx.XRefTable.PageCount != len(artifacts) {
		return fmt.Errorf("page count mismatch: pdf=%d artifacts=%d",
			pdfCtx.XRefTable.PageCount, len(artifacts))
	}

	for i, art := range artifacts {
		pageNr := i + 1
		pd, _, _, err := pdfCtx.XRefTable.PageDict(pageNr, false)
		if err != nil {
			return fmt.Errorf("page %d dict: %w", pageNr, err)
		}

		maskRef, err := buildImageMaskXObject(pdfCtx, art.mask)
		if err != nil {
			return fmt.Errorf("page %d mask xobject: %w", pageNr, err)
		}

		const maskName = "NcMask"
		if err := addMaskToResources(pdfCtx, pd, maskRef, maskName); err != nil {
			return fmt.Errorf("page %d resources: %w", pageNr, err)
		}

		pw, ph := a4Points(art.orient)
		if err := appendContentStream(pdfCtx, pd, maskName, pw, ph); err != nil {
			return fmt.Errorf("page %d content stream: %w", pageNr, err)
		}
	}

	tmpPath := pdfPath + ".inject.tmp"
	if err := api.WriteContextFile(pdfCtx, tmpPath); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("write merged pdf: %w", err)
	}
	if err := os.Rename(tmpPath, pdfPath); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("rename injected pdf: %w", err)
	}
	return nil
}

// moveFile relocates src to dst, falling back to copy+remove when
// os.Rename fails with EXDEV (cross-device link).
func moveFile(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("open src: %w", err)
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return fmt.Errorf("create dst: %w", err)
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		_ = os.Remove(dst)
		return fmt.Errorf("copy: %w", err)
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(dst)
		return fmt.Errorf("close dst: %w", err)
	}
	_ = os.Remove(src)
	return nil
}
