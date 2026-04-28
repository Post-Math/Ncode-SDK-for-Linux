package ncode

import (
	"errors"
	"testing"
)

func TestNcodeTypeStringRoundTrip(t *testing.T) {
	cases := []struct {
		name string
		in   NcodeType
	}{
		{"NONE", NcodeTypeNone},
		{"N3C6", NcodeTypeN3C6},
		{"G3C6", NcodeTypeG3C6},
		{"S1C6", NcodeTypeS1C6},
		{"P1C6", NcodeTypeP1C6},
	}
	for _, c := range cases {
		if got := c.in.String(); got != c.name {
			t.Errorf("%v.String() = %q, want %q", c.in, got, c.name)
		}
		parsed, err := ParseNcodeType(c.name)
		if err != nil {
			t.Errorf("ParseNcodeType(%q) error: %v", c.name, err)
			continue
		}
		if parsed != c.in {
			t.Errorf("ParseNcodeType(%q) = %v, want %v", c.name, parsed, c.in)
		}
	}
}

func TestParseNcodeTypeUnknown(t *testing.T) {
	if _, err := ParseNcodeType("XYZ7"); err == nil {
		t.Error("ParseNcodeType(\"XYZ7\") should error")
	}
}

func TestParseNcodeTypeMixedCase(t *testing.T) {
	for _, s := range []string{"N3c6", "n3C6", "g3C6", "s1C6", "P1c6"} {
		if _, err := ParseNcodeType(s); err != nil {
			t.Errorf("ParseNcodeType(%q) unexpectedly errored: %v", s, err)
		}
	}
}

func TestSupportsLineMode(t *testing.T) {
	cases := map[NcodeType]bool{
		NcodeTypeNone: false,
		NcodeTypeN3C6: true,
		NcodeTypeG3C6: true,
		NcodeTypeS1C6: false,
		NcodeTypeP1C6: false,
	}
	for k, want := range cases {
		if got := k.SupportsLineMode(); got != want {
			t.Errorf("%v.SupportsLineMode() = %v, want %v", k, got, want)
		}
	}
}

func TestSupportsPostscript(t *testing.T) {
	cases := map[NcodeType]bool{
		NcodeTypeNone: false,
		NcodeTypeN3C6: false,
		NcodeTypeG3C6: false,
		NcodeTypeS1C6: true,
		NcodeTypeP1C6: true,
	}
	for k, want := range cases {
		if got := k.SupportsPostscript(); got != want {
			t.Errorf("%v.SupportsPostscript() = %v, want %v", k, got, want)
		}
	}
}

func TestTicketContains(t *testing.T) {
	tk := Ticket{
		Section:    3,
		OwnerStart: 100, OwnerSize: 2,
		BookStart: 0, BookSize: 1,
		PageStart: 0, PageSize: 64,
	}
	if !tk.Contains(100, 0, 0) {
		t.Error("expected Contains(100, 0, 0) true (start of range)")
	}
	if !tk.Contains(101, 0, 63) {
		t.Error("expected Contains(101, 0, 63) true (end of range)")
	}
	if tk.Contains(102, 0, 0) {
		t.Error("Contains(102, 0, 0) should be false (owner past end)")
	}
	if tk.Contains(99, 0, 0) {
		t.Error("Contains(99, 0, 0) should be false (owner before start)")
	}
	if tk.Contains(100, 1, 0) {
		t.Error("Contains(100, 1, 0) should be false (book past end)")
	}
	if tk.Contains(100, 0, 64) {
		t.Error("Contains(100, 0, 64) should be false (page == start+size)")
	}
}

func TestTicketResolve(t *testing.T) {
	tk := Ticket{
		Section:    3,
		OwnerStart: 100, OwnerSize: 2,
		BookStart: 5, BookSize: 1,
		PageStart: 10, PageSize: 4,
	}

	id, err := tk.Resolve(0, 0, 0)
	if err != nil {
		t.Fatalf("Resolve(0,0,0) error: %v", err)
	}
	if id != (PageID{Section: 3, Owner: 100, Book: 5, Page: 10}) {
		t.Errorf("Resolve(0,0,0) = %v, want section=3 owner=100 book=5 page=10", id)
	}

	id, err = tk.Resolve(1, 0, 3)
	if err != nil {
		t.Fatalf("Resolve(1,0,3) error: %v", err)
	}
	if id.Owner != 101 || id.Page != 13 {
		t.Errorf("Resolve(1,0,3) = %v, want owner=101 page=13", id)
	}

	for _, bad := range [][3]int{
		{-1, 0, 0},
		{2, 0, 0},  // ownerOffset == OwnerSize
		{0, 1, 0},  // bookOffset == BookSize
		{0, 0, 4},  // pageOffset == PageSize
		{0, 0, -1}, // negative
	} {
		if _, err := tk.Resolve(bad[0], bad[1], bad[2]); !errors.Is(err, ErrOffsetOutOfRange) {
			t.Errorf("Resolve%v err = %v, want ErrOffsetOutOfRange", bad, err)
		}
	}
}

func TestPageIDString(t *testing.T) {
	id := PageID{Section: 3, Owner: 100, Book: 5, Page: 10}
	if got, want := id.String(), "3.100.5.10"; got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
}

func TestDotModeString(t *testing.T) {
	if DotModeDot.String() != "dot" {
		t.Errorf("DotModeDot.String() = %q", DotModeDot.String())
	}
	if DotModeLine.String() != "line" {
		t.Errorf("DotModeLine.String() = %q", DotModeLine.String())
	}
}
