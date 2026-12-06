// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"strings"
	"testing"
)

func TestNormalizeNDC(t *testing.T) {
	cases := map[string]string{
		"0071-0155-23":  "00071015523",
		"00071-155-23":  "00071015523",
		"00071-0155-3":  "00071015503",
		"00071-0155-23": "00071015523",
		"00071015523":   "00071015523",
	}
	for in, want := range cases {
		got, err := normalizeNDC(in)
		if err != nil || got != want {
			t.Errorf("normalizeNDC(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"0071015523", "12345", "abcd-efgh-ij", "1-2-3"} {
		if _, err := normalizeNDC(bad); err == nil {
			t.Errorf("normalizeNDC(%q) accepted invalid input", bad)
		}
	}
}

func TestLooksLikeNDC(t *testing.T) {
	if !looksLikeNDC("0071-0155-23") || !looksLikeNDC("00071015523") {
		t.Fatal("expected NDC shapes to match")
	}
	if looksLikeNDC("617314") || looksLikeNDC("lipitor") {
		t.Fatal("RXCUI or name misdetected as NDC")
	}
}

func TestCollectInputs(t *testing.T) {
	got, err := collectInputs([]string{" aspirin "}, "-", strings.NewReader("# header\nlipitor\n\nambien\n"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, ",") != "aspirin,lipitor,ambien" {
		t.Fatalf("collectInputs = %v", got)
	}
}

func TestParseCSVSet(t *testing.T) {
	s := parseCSVSet("", defaultClassTypes)
	if !s["ATC1-4"] || !s["EPC"] || s["DISEASE"] {
		t.Fatalf("default class types wrong: %v", s)
	}
	if s := parseCSVSet("epc, moa", nil); !s["EPC"] || !s["MOA"] || len(s) != 2 {
		t.Fatalf("parseCSVSet custom = %v", s)
	}
}
