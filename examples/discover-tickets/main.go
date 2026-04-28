// discover-tickets enumerates the (section, owner, book, page) ranges
// that a NeoLAB-issued application key is provisioned for, then
// translates the first one into an `ncode.Ticket` and prints a sample
// `ncode.PageID` to confirm the offset arithmetic.
//
// This example exists because ticket allocation is the production-only
// step that has no offline equivalent: the dot-pattern algorithm runs
// locally inside NeoLABNcodeSDK.dll, but the grant of which Ncode
// coordinates an app key may use is held on NeoLAB's REST service. You
// generally don't hand-pick (owner, book, page) — you call
// GetTickets() to discover what's been provisioned, then carve a
// concrete print run out of one of the returned ranges.
//
// The example shells out to `ncode-cli tickets` (the C# wrapper in
// tools/ncode-cli) and parses its JSON output. The same approach
// works on Linux (Mono), macOS (Mono), and Windows.
//
// # Required env vars
//
//	NCODE_APPKEY        NeoLAB-issued application key
//	NCODE_CLI_EXE       path to ncode-cli.exe
//
// # Output (stdout)
//
//	[#0] N3C6  section=3  owner=100..101  book=0..0  page=0..63
//	      first page id under this ticket: 3.100.0.0
//	[#1] ...
//
// On systems where the wrapper is absent or the key is unprovisioned,
// the underlying CLI exits non-zero and this example surfaces the
// stderr message verbatim — no offline fallback.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"runtime"

	"github.com/Post-Math/Ncode-SDK-for-Linux/ncode"
)

// cliTicket mirrors the JSON shape ncode-cli prints on `tickets`. The
// fields match NeoLAB's NcodeSDK 2.0 TicketInfo struct.
type cliTicket struct {
	NcodeType  string `json:"ncodeType"`
	Section    int    `json:"section"`
	OwnerStart int    `json:"ownerStart"`
	OwnerSize  int    `json:"ownerSize"`
	BookStart  int    `json:"bookStart"`
	BookSize   int    `json:"bookSize"`
	PageStart  int    `json:"pageStart"`
	PageSize   int    `json:"pageSize"`
	Period     int    `json:"period"`
	ExtraInfo  string `json:"extraInfo"`
}

func main() {
	cliExe := mustEnv("NCODE_CLI_EXE")
	appKey := mustEnv("NCODE_APPKEY")

	tickets, err := listTickets(context.Background(), cliExe, appKey)
	if err != nil {
		fatal("%v", err)
	}
	if len(tickets) == 0 {
		fatal("no tickets returned — check that the app key is provisioned")
	}

	for i, t := range tickets {
		fmt.Printf("[#%d] %s  section=%d  owner=%d..%d  book=%d..%d  page=%d..%d  period=%d\n",
			i, t.NcodeType, t.Section,
			t.OwnerStart, t.OwnerStart+t.OwnerSize-1,
			t.BookStart, t.BookStart+t.BookSize-1,
			t.PageStart, t.PageStart+t.PageSize-1,
			t.Period)
		if t.ExtraInfo != "" {
			fmt.Printf("      extraInfo: %s\n", t.ExtraInfo)
		}

		// Translate the cliTicket into the SDK's ncode.Ticket type and
		// resolve the first page in the allotment. This mirrors what
		// the publish example does once a ticket has been picked.
		nt, err := ncode.ParseNcodeType(t.NcodeType)
		if err != nil {
			fmt.Printf("      (skip: %v)\n", err)
			continue
		}
		sdkTicket := ncode.Ticket{
			ID:         fmt.Sprintf("ticket-%d", i),
			Type:       nt,
			Section:    t.Section,
			OwnerStart: t.OwnerStart, OwnerSize: t.OwnerSize,
			BookStart: t.BookStart, BookSize: t.BookSize,
			PageStart: t.PageStart, PageSize: t.PageSize,
			Period:    t.Period,
			ExtraInfo: t.ExtraInfo,
		}
		first, err := sdkTicket.Resolve(0, 0, 0)
		if err != nil {
			fmt.Printf("      (resolve failed: %v)\n", err)
			continue
		}
		fmt.Printf("      first page id under this ticket: %s\n", first)
	}
}

// listTickets runs `ncode-cli tickets --app-key $key` and decodes the
// JSON array printed to stdout. On non-Windows hosts the binary is
// invoked through `mono` — same convention the production
// pattern/neolab generator uses. NCODE_MONO_PATH overrides the mono
// executable lookup; empty falls back to "mono" on PATH.
func listTickets(ctx context.Context, exePath, appKey string) ([]cliTicket, error) {
	if _, err := os.Stat(exePath); err != nil {
		return nil, fmt.Errorf("ncode-cli not found at %s: %w", exePath, err)
	}
	args := []string{"tickets", "--app-key", appKey}

	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(ctx, exePath, args...)
	} else {
		mono := os.Getenv("NCODE_MONO_PATH")
		if mono == "" {
			mono = "mono"
		}
		full := append([]string{exePath}, args...)
		cmd = exec.CommandContext(ctx, mono, full...)
	}

	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("ncode-cli tickets failed: %w\nstderr: %s",
			err, stderr.String())
	}

	var tickets []cliTicket
	if err := json.Unmarshal(bytes.TrimSpace(out), &tickets); err != nil {
		return nil, fmt.Errorf("decode tickets json: %w\nstdout: %s", err, string(out))
	}
	return tickets, nil
}

func mustEnv(k string) string {
	v := os.Getenv(k)
	if v == "" {
		fatal("env %s is required", k)
	}
	return v
}

func fatal(fmtStr string, args ...any) {
	fmt.Fprintf(os.Stderr, "discover-tickets: "+fmtStr+"\n", args...)
	os.Exit(1)
}
