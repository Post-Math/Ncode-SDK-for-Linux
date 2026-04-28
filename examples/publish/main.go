// publish is the production end-to-end example for the Postmath
// Ncode SDK. It opens an input PDF, generates Ncode bitmaps via the
// NeoLAB subprocess generator, applies the production-default 3-pixel
// triangle alternating dilation kernel, and writes a pen-readable
// two-layer Ncoded PDF to disk.
//
// This example **requires** NeoLAB-issued assets (see runtime
// requirements in the repository README). It does not fall back to
// any offline stub — if any required env var is missing the example
// fails fast with a clear message. For offline / CI smoke tests run
// the SDK's own test suite instead: `go test ./...` exercises the
// PDF pipeline end-to-end without NeoLAB credentials, using the
// internal stub Generator in `pattern/stub`.
//
// # Required env vars
//
//	NCODE_APPKEY        NeoLAB-issued application key
//	NCODE_CLI_EXE       path to ncode-cli.exe (run under Mono on Linux/macOS)
//	NCODE_INPUT_PDF     source PDF path
//	NCODE_OUTPUT_PDF    destination PDF path
//	NCODE_SECTION       int — first axis of the NeoLAB-granted range
//	NCODE_OWNER         absolute owner index for this print run
//	NCODE_BOOK          absolute book index
//	NCODE_PAGE_START    first page index
//	NCODE_PAGE_SIZE     ticket page-axis size; must be ≥ PDF page count
//
// # Optional env vars
//
//	NCODE_TYPE          N3C6 / G3C6 / S1C6 / P1C6 (default: N3C6)
//	NCODE_TICKET_IDX    GetTickets() index when the app key has multiple
//	                    provisioned ranges (default: 0)
//	NCODE_MONO_PATH     mono executable path on Linux/macOS (default: "mono"
//	                    looked up via PATH; ignored on Windows)
//
// To discover what (section, owner, book, page) ranges your app key
// is provisioned for, run the companion `discover-tickets` example
// first.
package main

import (
	"context"
	"fmt"
	"os"
	"strconv"

	"github.com/Post-Math/Ncode-SDK-for-Linux/ncode"
	"github.com/Post-Math/Ncode-SDK-for-Linux/pattern/kernels"
	"github.com/Post-Math/Ncode-SDK-for-Linux/pattern/neolab"
	"github.com/Post-Math/Ncode-SDK-for-Linux/pdf"
)

func main() {
	cliExe := mustEnv("NCODE_CLI_EXE")
	appKey := mustEnv("NCODE_APPKEY")
	input := mustEnv("NCODE_INPUT_PDF")
	output := mustEnv("NCODE_OUTPUT_PDF")

	typeName := envOr("NCODE_TYPE", "N3C6")
	ncodeType, err := ncode.ParseNcodeType(typeName)
	if err != nil {
		fatal("NCODE_TYPE: %v", err)
	}

	section := mustEnvInt("NCODE_SECTION")
	owner := mustEnvInt("NCODE_OWNER")
	book := mustEnvInt("NCODE_BOOK")
	pageStart := mustEnvInt("NCODE_PAGE_START")
	pageSize := mustEnvInt("NCODE_PAGE_SIZE")

	gen := neolab.Generator{
		ExePath:   cliExe,
		AppKey:    appKey,
		TicketIdx: envOrInt("NCODE_TICKET_IDX", 0),
		MonoPath:  os.Getenv("NCODE_MONO_PATH"),
	}

	ticket := ncode.Ticket{
		ID:         "publish",
		Type:       ncodeType,
		Section:    section,
		OwnerStart: owner, OwnerSize: 1,
		BookStart: book, BookSize: 1,
		PageStart: pageStart, PageSize: pageSize,
	}

	req := pdf.PublishRequest{
		Input:           input,
		Output:          output,
		Generator:       gen,
		Ticket:          ticket,
		DPI:             600,
		DotMode:         ncode.DotModeLine,
		Bold:            false,
		DilationKernel:  kernels.Tri3Up,
		DilationKernelB: kernels.Tri3Down,
	}
	// Line mode is N3C6/G3C6 only. Other types fall back to dot mode
	// at the SDK layer; reflect that here so the example "just works"
	// regardless of the type the caller selected.
	if !ncodeType.SupportsLineMode() {
		req.DotMode = ncode.DotModeDot
	}

	pages, err := pdf.Publish(context.Background(), req, func(e pdf.ProgressEvent) {
		fmt.Printf("[%d/%d] page %s\n", e.PageIndex+1, e.PageCount, e.PageID)
	})
	if err != nil {
		fatal("publish: %v", err)
	}
	fmt.Printf("done: %d pages → %s\n", pages, output)
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func envOrInt(k string, def int) int {
	v := os.Getenv(k)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		fatal("env %s: %v", k, err)
	}
	return n
}

func mustEnv(k string) string {
	v := os.Getenv(k)
	if v == "" {
		fatal("env %s is required", k)
	}
	return v
}

func mustEnvInt(k string) int {
	v := mustEnv(k)
	n, err := strconv.Atoi(v)
	if err != nil {
		fatal("env %s: %v", k, err)
	}
	return n
}

func fatal(fmtStr string, args ...any) {
	fmt.Fprintf(os.Stderr, "publish: "+fmtStr+"\n", args...)
	os.Exit(1)
}
