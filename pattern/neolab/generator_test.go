package neolab

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/Post-Math/Ncode-SDK-for-Linux/ncode"
	"github.com/Post-Math/Ncode-SDK-for-Linux/pattern"
)

func samplePage() pattern.Request {
	return pattern.Request{
		Page: ncode.Page{
			Type:       ncode.NcodeTypeN3C6,
			ID:         ncode.PageID{Section: 3, Owner: 100, Book: 5, Page: 7},
			WidthInch:  8.27,
			HeightInch: 11.69,
		},
		DPI:     600,
		DotMode: ncode.DotModeDot,
	}
}

func argValue(args []string, flag string) (string, bool) {
	for i := range args {
		if args[i] == flag && i+1 < len(args) {
			return args[i+1], true
		}
	}
	return "", false
}

func argHas(args []string, flag string) bool {
	return slices.Contains(args, flag)
}

func TestBuildArgsBaseline(t *testing.T) {
	g := Generator{AppKey: "secret-key", TicketIdx: 2}
	args := buildArgs(g, samplePage(), "/tmp/out.png")

	if got := args[0]; got != "generate" {
		t.Errorf("args[0] = %q, want \"generate\"", got)
	}

	cases := map[string]string{
		"--app-key":     "secret-key",
		"--ticket-idx":  "2",
		"--type":        "N3C6",
		"--section":     "3",
		"--owner":       "100",
		"--book":        "5",
		"--page":        "7",
		"--width-inch":  "8.270000",
		"--height-inch": "11.690000",
		"--dpi":         "600",
		"--out-png":     "/tmp/out.png",
	}
	for flag, want := range cases {
		got, ok := argValue(args, flag)
		if !ok {
			t.Errorf("flag %s missing from args: %v", flag, args)
			continue
		}
		if got != want {
			t.Errorf("%s = %q, want %q", flag, got, want)
		}
	}

	if argHas(args, "--bold") {
		t.Error("--bold should not be present when Bold=false")
	}
	if argHas(args, "--line-mode") {
		t.Error("--line-mode should not be present when DotMode=Dot")
	}
}

func TestBuildArgsBoldAndLineMode(t *testing.T) {
	g := Generator{AppKey: "k"}
	req := samplePage()
	req.Bold = true
	req.DotMode = ncode.DotModeLine

	args := buildArgs(g, req, "/tmp/p.png")
	if !argHas(args, "--bold") {
		t.Error("--bold missing when Bold=true")
	}
	if !argHas(args, "--line-mode") {
		t.Error("--line-mode missing when DotMode=Line")
	}
}

func TestCmdBuilderMonoPrefixOnNonWindows(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("non-Windows behaviour only")
	}
	g := Generator{ExePath: "/opt/ncode/ncode-cli.exe"}
	cmd := cmdBuilder(context.Background(), g, []string{"generate", "--app-key", "x"})
	if !strings.HasSuffix(cmd.Path, "mono") && !strings.Contains(cmd.Path, "mono") {
		t.Errorf("non-Windows cmd.Path = %q, want mono", cmd.Path)
	}
	if cmd.Args[0] == "" || !strings.Contains(cmd.Args[0], "mono") {
		t.Errorf("cmd.Args[0] = %q, want mono", cmd.Args[0])
	}
	if cmd.Args[1] != "/opt/ncode/ncode-cli.exe" {
		t.Errorf("cmd.Args[1] = %q, want exe path", cmd.Args[1])
	}
}

func TestCmdBuilderMonoPathOverride(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("non-Windows behaviour only")
	}
	g := Generator{ExePath: "/opt/ncode/ncode-cli.exe", MonoPath: "/usr/local/bin/mono"}
	cmd := cmdBuilder(context.Background(), g, []string{"generate"})
	// exec.LookPath is bypassed when an absolute path is given, so cmd.Path
	// reflects the override directly.
	if cmd.Path != "/usr/local/bin/mono" {
		t.Errorf("cmd.Path = %q, want /usr/local/bin/mono", cmd.Path)
	}
}

func TestGenerateValidatesExePath(t *testing.T) {
	g := Generator{AppKey: "k", ExePath: ""}
	_, err := g.Generate(context.Background(), samplePage())
	if err == nil || !strings.Contains(err.Error(), "ExePath") {
		t.Errorf("expected ExePath error, got: %v", err)
	}
}

func TestGenerateValidatesAppKey(t *testing.T) {
	tmp := t.TempDir()
	exe := filepath.Join(tmp, "ncode-cli.exe")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	g := Generator{AppKey: "", ExePath: exe}
	_, err := g.Generate(context.Background(), samplePage())
	if err == nil || !strings.Contains(err.Error(), "AppKey") {
		t.Errorf("expected AppKey error, got: %v", err)
	}
}

func TestGenerateMissingExeFile(t *testing.T) {
	g := Generator{AppKey: "k", ExePath: "/nope/does-not-exist.exe"}
	_, err := g.Generate(context.Background(), samplePage())
	if err == nil || !strings.Contains(err.Error(), "ncode-cli not found") {
		t.Errorf("expected not-found error, got: %v", err)
	}
}

// TestGenerateEndToEndWithFakeCLI swaps cmdBuilder for a fake that
// (a) writes a tiny PNG to the path the real CLI would have written,
// (b) prints canned JSON pointing at that PNG, exiting 0. This covers
// the full Generate happy path without touching NeoLAB.
func TestGenerateEndToEndWithFakeCLI(t *testing.T) {
	tmp := t.TempDir()
	exe := filepath.Join(tmp, "ncode-cli.exe")
	if err := os.WriteFile(exe, []byte("placeholder"), 0o644); err != nil {
		t.Fatal(err)
	}

	orig := cmdBuilder
	defer func() { cmdBuilder = orig }()

	cmdBuilder = func(ctx context.Context, g Generator, args []string) *exec.Cmd {
		// Find --out-png to know where to drop the fake PNG.
		outPNG, ok := argValue(args, "--out-png")
		if !ok {
			t.Fatalf("fake cli: --out-png not in args: %v", args)
		}
		if err := writeMonochromePNG(outPNG, 4, 4); err != nil {
			t.Fatalf("fake cli: write png: %v", err)
		}
		// Print canned JSON to stdout that the real CLI would have written.
		json := `{"pageId":"3.100.5.7","pngPath":"` + outPNG +
			`","dpi":600,"widthInch":8.27,"heightInch":11.69}`
		// `printf` keeps the test portable on non-Windows. Skip on Windows.
		if runtime.GOOS == "windows" {
			t.Skip("fake-cli test relies on POSIX printf")
		}
		return exec.CommandContext(ctx, "printf", "%s", json)
	}

	g := Generator{AppKey: "k", ExePath: exe}
	bm, err := g.Generate(context.Background(), samplePage())
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if bm.Width != 4 || bm.Height != 4 || bm.DPI != 600 {
		t.Errorf("returned bitmap = %dx%d@%d, want 4x4@600", bm.Width, bm.Height, bm.DPI)
	}
}

// writeMonochromePNG writes an RGBA PNG of the given size, all white.
// loadPNGAsBitmap should classify every pixel as background (1).
func writeMonochromePNG(path string, w, h int) error {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	white := color.RGBA{255, 255, 255, 255}
	for y := range h {
		for x := range w {
			img.Set(x, y, white)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

func TestLoadPNGAsBitmapDotDetection(t *testing.T) {
	tmp := t.TempDir()
	p := filepath.Join(tmp, "dots.png")

	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	white := color.RGBA{255, 255, 255, 255}
	black := color.RGBA{0, 0, 0, 255}
	for y := range 4 {
		for x := range 4 {
			img.Set(x, y, white)
		}
	}
	img.Set(1, 1, black)
	img.Set(3, 0, black)

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	bm, err := loadPNGAsBitmap(p, 600)
	if err != nil {
		t.Fatalf("loadPNGAsBitmap: %v", err)
	}
	if bm.PixelAt(1, 1) != 0 {
		t.Error("(1,1) black pixel did not classify as dot (0)")
	}
	if bm.PixelAt(3, 0) != 0 {
		t.Error("(3,0) black pixel did not classify as dot (0)")
	}
	if bm.PixelAt(0, 0) != 1 {
		t.Error("(0,0) white pixel did not classify as background (1)")
	}
}
