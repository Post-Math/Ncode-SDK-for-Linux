// Package neolab implements pattern.Generator on top of NeoLAB's
// official .NET dot-pattern algorithm.
//
// NeoLAB ships the algorithm only as a managed Windows DLL
// (NeoLABNcodeSDK.dll), so this package shells out to a small C#
// console wrapper (tools/ncode-cli) once per page. The wrapper runs
// directly on Windows; on Linux/macOS this package prefixes it with
// "mono" — see docs/linux-support.md and tools/ncode-cli/MONO_PATH_WORKAROUND.md
// for the path-handling quirk that has to be patched for the SDK to
// run under Mono at all.
//
// Until an appSecretKey is provisioned, Generate returns a descriptive
// error so callers can route the user to a settings screen.
package neolab

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/Post-Math/Ncode-SDK-for-Linux/ncode"
	"github.com/Post-Math/Ncode-SDK-for-Linux/pattern"
)

// Generator drives ncode-cli.exe to produce a single-page Ncode PNG and
// converts it into pattern.Bitmap. Zero-value fields make Generate fail
// with a clear message so a frontend can prompt for configuration.
type Generator struct {
	// ExePath is the absolute path to ncode-cli.exe. Required.
	ExePath string

	// AppKey is the NeoLAB-issued appSecretKey. Required; the CLI
	// passes it to CNcodeSDK.Init and then GetTickets(), both of
	// which validate against the REST endpoint.
	AppKey string

	// TicketIdx selects which entry of GetTickets() to use. 0 picks
	// the first available ticket; surface this in the UI for users
	// with multiple provisioned ranges.
	TicketIdx int

	// MonoPath overrides the "mono" binary used on non-Windows hosts.
	// Empty means look up "mono" on PATH.
	MonoPath string
}

// Name identifies this generator for logs and UI badges.
func (Generator) Name() string { return "neolab" }

// cliResponse mirrors the JSON ncode-cli prints to stdout on success.
type cliResponse struct {
	PageID     string  `json:"pageId"`
	PngPath    string  `json:"pngPath"`
	WidthInch  float64 `json:"widthInch"`
	HeightInch float64 `json:"heightInch"`
	DPI        int     `json:"dpi"`
}

// Generate runs ncode-cli once per page. The CLI writes the PNG to a
// path we pass in; we then decode it into a 1-bpp Bitmap (dot=0). The
// passed ctx is propagated into exec.CommandContext so a caller can
// cancel a stuck CLI subprocess.
func (g Generator) Generate(ctx context.Context, req pattern.Request) (pattern.Bitmap, error) {
	if err := req.Validate(); err != nil {
		return pattern.Bitmap{}, err
	}
	if g.ExePath == "" {
		return pattern.Bitmap{}, errors.New("neolab: ExePath is empty — set it before calling Generate")
	}
	if g.AppKey == "" {
		return pattern.Bitmap{}, errors.New("neolab: AppKey is empty — provision one from NeoLAB")
	}
	if _, err := os.Stat(g.ExePath); err != nil {
		return pattern.Bitmap{}, fmt.Errorf("neolab: ncode-cli not found at %s: %w", g.ExePath, err)
	}

	tmpDir, err := os.MkdirTemp("", "ncode-cli-*")
	if err != nil {
		return pattern.Bitmap{}, fmt.Errorf("neolab: temp dir: %w", err)
	}
	defer os.RemoveAll(tmpDir)
	outPNG := filepath.Join(tmpDir, "page.png")

	args := buildArgs(g, req, outPNG)

	cmd := cmdBuilder(ctx, g, args)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return pattern.Bitmap{}, fmt.Errorf("neolab: ncode-cli failed: %w\nstderr: %s", err, stderr.String())
	}

	var resp cliResponse
	if err := json.Unmarshal(bytes.TrimSpace(out), &resp); err != nil {
		return pattern.Bitmap{}, fmt.Errorf("neolab: parse cli json: %w\nstdout: %s", err, string(out))
	}

	bm, err := loadPNGAsBitmap(resp.PngPath, req.DPI)
	if err != nil {
		return pattern.Bitmap{}, fmt.Errorf("neolab: decode png: %w", err)
	}
	return bm, nil
}

// buildArgs constructs the ncode-cli `generate` argument vector. Pure
// function — no I/O — so tests can inspect the args directly without
// invoking a subprocess.
func buildArgs(g Generator, req pattern.Request, outPNG string) []string {
	args := []string{
		"generate",
		"--app-key", g.AppKey,
		"--ticket-idx", fmt.Sprintf("%d", g.TicketIdx),
		"--type", req.Page.Type.String(),
		"--section", fmt.Sprintf("%d", req.Page.ID.Section),
		"--owner", fmt.Sprintf("%d", req.Page.ID.Owner),
		"--book", fmt.Sprintf("%d", req.Page.ID.Book),
		"--page", fmt.Sprintf("%d", req.Page.ID.Page),
		"--width-inch", fmt.Sprintf("%.6f", req.Page.WidthInch),
		"--height-inch", fmt.Sprintf("%.6f", req.Page.HeightInch),
		"--dpi", fmt.Sprintf("%d", req.DPI),
		"--out-png", outPNG,
	}
	if req.Bold {
		args = append(args, "--bold")
	}
	if req.DotMode == ncode.DotModeLine {
		args = append(args, "--line-mode")
	}
	return args
}

// cmdBuilder composes the exec.Cmd that invokes ncode-cli. On Windows
// the .exe runs natively; on Linux/macOS it runs under Mono. Override
// MonoPath to point at a non-default mono runtime.
//
// Exposed as a package-level var so tests can swap in a fake builder
// that returns a synthetic command (e.g., one that prints canned JSON
// to stdout). The default value behaves identically to a method.
var cmdBuilder = func(ctx context.Context, g Generator, args []string) *exec.Cmd {
	if runtime.GOOS == "windows" {
		return exec.CommandContext(ctx, g.ExePath, args...)
	}
	mono := g.MonoPath
	if mono == "" {
		mono = "mono"
	}
	full := append([]string{g.ExePath}, args...)
	return exec.CommandContext(ctx, mono, full...)
}

// loadPNGAsBitmap reads a PNG produced by CNcodeSDK.GetImage and encodes
// it as a 1-bpp pattern.Bitmap following the "0 = dot" convention. The
// SDK writes black dots on white; any pixel darker than mid-grey is
// treated as a dot.
func loadPNGAsBitmap(path string, dpi int) (pattern.Bitmap, error) {
	f, err := os.Open(path)
	if err != nil {
		return pattern.Bitmap{}, err
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		return pattern.Bitmap{}, err
	}
	b := img.Bounds()
	bm := pattern.NewBlankBitmap(b.Dx(), b.Dy(), dpi)
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			r, g, bl, _ := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
			avg := (int(r>>8) + int(g>>8) + int(bl>>8)) / 3
			if avg < 128 {
				bm.SetPixel(x, y, 0)
			}
		}
	}
	return bm, nil
}
