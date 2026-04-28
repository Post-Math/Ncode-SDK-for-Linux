// Package stub provides a development-only pattern.Generator that
// paints a deterministic pseudo-dot pattern.
//
// The output is **NOT** recognizable by the Neo smartpen — it exists
// so the PDF pipeline, downstream applications, and tests can be
// exercised without a NeoLAB-issued appSecretKey, the proprietary
// NeoLABNcodeSDK.dll, or the Mono runtime.
//
// Use this generator for:
//
//   - CI / unit tests that need a Generator but cannot reach NeoLAB.
//   - Local development on the PDF assembly path, the dilation
//     kernels, or downstream wrappers when iteration speed matters
//     more than pen-readability.
//   - Bootstrapping new contributors who have not yet been provisioned
//     with NeoLAB credentials.
//
// Do **not** use this generator for any printed artefact you intend
// to scan with a Neo smartpen. The dot field is uniform-grid noise; it
// is not an Anoto pattern and the pen will reject it.
package stub

import (
	"context"
	"fmt"
	"hash/fnv"
	"log/slog"
	"math/rand/v2"

	"github.com/Post-Math/Ncode-SDK-for-Linux/pattern"
)

// Generator paints a stable, page-derived pseudo-random dot field.
//
// The seed is derived from the page identifier so the same page always
// yields identical output — useful for golden tests.
type Generator struct {
	// Logger receives the "stub generator in use" warning. Optional;
	// nil falls back to slog.Default(). Set to a discarded handler in
	// tests if the warning noise is undesirable.
	Logger *slog.Logger
}

// Name identifies this generator in logs and UI.
func (g Generator) Name() string { return "stub" }

// Generate writes a deterministic pseudo-random dot field sized for
// the requested page. Output is NOT pen-readable. ctx is honoured
// before any work starts so a Publish-level cancellation aborts
// per-page generation cleanly.
func (g Generator) Generate(ctx context.Context, req pattern.Request) (pattern.Bitmap, error) {
	if err := ctx.Err(); err != nil {
		return pattern.Bitmap{}, err
	}
	if err := req.Validate(); err != nil {
		return pattern.Bitmap{}, err
	}

	logger := g.Logger
	if logger == nil {
		logger = slog.Default()
	}
	logger.Warn(
		"stub pattern generator in use — output is NOT readable by Neo smartpen",
		"page", req.Page.ID.String(),
		"dpi", req.DPI,
	)

	width := int(req.Page.WidthInch*float64(req.DPI) + 0.5)
	height := int(req.Page.HeightInch*float64(req.DPI) + 0.5)
	bm := pattern.NewBlankBitmap(width, height, req.DPI)

	rng := rand.New(rand.NewPCG(seedFromPageID(req), 0xC0FFEE))
	step := 8
	if req.Bold {
		step = 6
	}
	for y := step / 2; y < height; y += step {
		for x := step / 2; x < width; x += step {
			jx := x + int(rng.IntN(3)) - 1
			jy := y + int(rng.IntN(3)) - 1
			if jx >= 0 && jx < width && jy >= 0 && jy < height {
				bm.SetPixel(jx, jy, 0)
			}
		}
	}
	return bm, nil
}

func seedFromPageID(req pattern.Request) uint64 {
	h := fnv.New64a()
	fmt.Fprintf(h, "%d/%s/%v/%v", req.Page.Type, req.Page.ID, req.DotMode, req.Bold)
	return h.Sum64()
}
