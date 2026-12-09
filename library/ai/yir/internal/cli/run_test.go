// Copyright 2026 GargantuaX and contributors. Licensed under Apache-2.0. See LICENSE.
// cli-printing-press: novel-scaffold-test

package cli

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/ai/yir/internal/cliutil/testenv"
)

// TestNovelRunHelpWires smoke-tests that the run command
// resolves at runtime and renders useful --help output.
func TestNovelRunHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"run", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("run --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "run"} {
		if !strings.Contains(help, want) {
			t.Fatalf("run --help missing %q in output:\n%s", want, help)
		}
	}
}

func TestYirMaxCostFromQuoteRoundsUp(t *testing.T) {
	cases := map[string]string{
		"0.003":     "0.003",
		"0.01296":   "0.01296",
		"1":         "1",
		"0.1234561": "0.123457",
		"2.5000000": "2.5",
		"0":         "0",
	}
	for in, want := range cases {
		got, err := yirMaxCostFromQuote(in)
		if err != nil || got != want {
			t.Fatalf("yirMaxCostFromQuote(%q) = %q, %v; want %q", in, got, err, want)
		}
		if !yirMaxCostPattern(got) {
			t.Fatalf("%q does not satisfy the max_cost pattern", got)
		}
	}
	if _, err := yirMaxCostFromQuote("abc"); err == nil {
		t.Fatal("non-decimal quote accepted")
	}
}

func TestYirMaxCostPattern(t *testing.T) {
	for _, ok := range []string{"0.05", "12", "0.000001"} {
		if !yirMaxCostPattern(ok) {
			t.Fatalf("%q rejected", ok)
		}
	}
	for _, bad := range []string{"", "-1", "0.0000001", "1.", ".5", "1e3", "$1"} {
		if yirMaxCostPattern(bad) {
			t.Fatalf("%q accepted", bad)
		}
	}
}

func TestYirParseParamsTypes(t *testing.T) {
	got, err := yirParseParams([]string{"aspect_ratio=16:9", "n=2", "audio=true", "resolution=1K"}, `{"n":1,"seed":7}`)
	if err != nil {
		t.Fatal(err)
	}
	if got["aspect_ratio"] != "16:9" || got["n"] != float64(2) || got["audio"] != true || got["resolution"] != "1K" || got["seed"] != float64(7) {
		t.Fatalf("unexpected params %#v", got)
	}
	if _, err := yirParseParams([]string{"novalue"}, ""); err == nil {
		t.Fatal("pair without = accepted")
	}
	if _, err := yirParseParams(nil, "[1]"); err == nil {
		t.Fatal("non-object --params-json accepted")
	}
}

func TestYirResolveOperation(t *testing.T) {
	op, err := yirResolveOperation("video", "")
	if err != nil || op.Operation != "generate_video" || op.QuotePath != "/v1/videos/quotes" || op.SubmitPath != "/v1/videos/generations" {
		t.Fatalf("video = %+v, %v", op, err)
	}
	op, err = yirResolveOperation("audio", "generate_speech")
	if err != nil || op.Operation != "generate_speech" || op.SubmitPath != "/v1/audio/generations" {
		t.Fatalf("audio speech = %+v, %v", op, err)
	}
	op, err = yirResolveOperation("3d", "")
	if err != nil || op.QuotePath != "/v1/3d/quotes" {
		t.Fatalf("3d = %+v, %v", op, err)
	}
	if _, err := yirResolveOperation("image", "generate_video"); err == nil {
		t.Fatal("mismatched operation accepted")
	}
	if _, err := yirResolveOperation("gif", ""); err == nil {
		t.Fatal("unknown type accepted")
	}
}

func TestYirBuildRequest(t *testing.T) {
	body, err := yirBuildRequest("prodia/flux-fast-schnell", "an apple", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	input := body["input"].(map[string]any)
	if input["type"] != "text" || input["prompt"] != "an apple" || body["parameters"] == nil {
		t.Fatalf("unexpected body %#v", body)
	}
	if _, err := yirBuildRequest("m", "", "", nil); err == nil {
		t.Fatal("missing prompt accepted")
	}
	body, err = yirBuildRequest("m", "", `{"type":"reference","prompt":"p","references":[{"file_id":"file_1"}]}`, nil)
	if err != nil || body["input"].(map[string]any)["type"] != "reference" {
		t.Fatalf("input-json body = %#v, %v", body, err)
	}
}

func TestYirFileExtension(t *testing.T) {
	cases := []struct{ media, url, want string }{
		{"image/png", "https://x/y", "png"},
		{"video/mp4", "https://x/y", "mp4"},
		{"application/octet-stream", "https://x/model.GLB?sig=1", "glb"},
		{"", "https://x/noext", "bin"},
	}
	for _, c := range cases {
		if got := yirFileExtension(c.media, c.url); got != c.want {
			t.Fatalf("yirFileExtension(%q,%q) = %q, want %q", c.media, c.url, got, c.want)
		}
	}
}

func TestYirMaxCostWithHeadroom(t *testing.T) {
	cases := []struct {
		amount  string
		percent int
		want    string
	}{
		{"0.003", 25, "0.00375"},
		{"0.003", 0, "0.003"},
		{"0.0000011", 25, "0.000002"},
		{"1", 25, "1.25"},
		{"0.05268", 25, "0.06585"},
	}
	for _, tc := range cases {
		got, err := yirMaxCostWithHeadroom(tc.amount, tc.percent)
		if err != nil || got != tc.want {
			t.Errorf("yirMaxCostWithHeadroom(%q, %d) = %q, %v; want %q", tc.amount, tc.percent, got, err, tc.want)
		}
		if !yirMaxCostPattern(got) {
			t.Errorf("%q does not match the max_cost pattern", got)
		}
	}
	if _, err := yirMaxCostWithHeadroom("abc", 25); err == nil {
		t.Error("expected an error for a non-decimal quote")
	}
	if _, err := yirMaxCostWithHeadroom("1", -1); err == nil {
		t.Error("expected an error for negative headroom")
	}
}

func TestYirSubmitAPIErrorIgnoresIdempotent(t *testing.T) {
	flags := &rootFlags{asJSON: true, idempotent: true}
	var out bytes.Buffer
	err := yirSubmitAPIError(&out, errors.New("POST /v1/images/generations returned HTTP 409: idempotency key reused"), flags)
	if err == nil {
		t.Fatal("a 409 on a billable submit must stay an error under --idempotent")
	}
	if strings.Contains(out.String(), "no-op") {
		t.Errorf("unexpected no-op envelope: %s", out.String())
	}
}

func TestNovelRunDryRunValidates(t *testing.T) {
	testenv.Isolate(t)
	t.Setenv("PRINTING_PRESS_VERIFY", "")
	t.Setenv("PRINTING_PRESS_DOGFOOD", "")
	flags := &rootFlags{dryRun: true, asJSON: true}
	cmd := newNovelRunCmd(flags)
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"--model", "prodia/flux-fast-schnell", "--prompt", "x", "--max-cost", "abc"})
	if err := cmd.Execute(); err == nil {
		t.Fatalf("--dry-run with an invalid --max-cost should fail; got %s", out.String())
	}
	out.Reset()
	cmd = newNovelRunCmd(flags)
	cmd.SetOut(&out)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"--model", "prodia/flux-fast-schnell", "--prompt", "x"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("valid --dry-run failed: %v", err)
	}
	if !strings.Contains(out.String(), "/v1/images/quotes") || !strings.Contains(out.String(), "/v1/images/generations") {
		t.Errorf("dry-run plan is missing the quote or submit request: %s", out.String())
	}
}

func TestYirDurationValue(t *testing.T) {
	if got := yirDurationValue("5"); got != 5 {
		t.Errorf("yirDurationValue(\"5\") = %#v; want int 5", got)
	}
	if got := yirDurationValue("auto"); got != "auto" {
		t.Errorf("yirDurationValue(\"auto\") = %#v; want \"auto\"", got)
	}
}
