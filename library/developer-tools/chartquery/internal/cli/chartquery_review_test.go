// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Resumed outputs keep their bytes when a new input shares their slug.
func TestBatchSlugTwinsKeepSeparateFiles(t *testing.T) {
	m, home := setupCQ(t)
	outDir := filepath.Join(home, "qr")
	var rep batchReport
	decodeJSON(t, mustRun(t, "batch", "qrcode", "https://example.com/a", "--out-dir", outDir, "--format", "png", "--json"), &rep)
	first := rep.Items[0].Output
	before, err := os.ReadFile(first)
	if err != nil {
		t.Fatal(err)
	}
	decodeJSON(t, mustRun(t, "batch", "qrcode", "http://example.com/a", "https://example.com/a", "--out-dir", outDir, "--format", "png", "--json"), &rep)
	if rep.Rendered != 1 || rep.Resumed != 1 || m.count("/v1/qrcode") != 2 {
		t.Fatalf("second run = %+v, calls %d", rep, m.count("/v1/qrcode"))
	}
	if rep.Items[0].Output == rep.Items[1].Output {
		t.Fatalf("http and https variants share %s", rep.Items[0].Output)
	}
	after, err := os.ReadFile(first)
	if err != nil || string(after) != string(before) {
		t.Fatalf("resumed image %s was overwritten (err %v)", first, err)
	}
}

// Identical inputs in one run are rendered once and copied.
func TestBatchDuplicatesRenderOnce(t *testing.T) {
	m, home := setupCQ(t)
	outDir := filepath.Join(home, "dup")
	var rep batchReport
	decodeJSON(t, mustRun(t, "batch", "qrcode", "https://a.example", "https://a.example", "https://a.example", "--concurrency", "1", "--out-dir", outDir, "--format", "png", "--json"), &rep)
	if m.count("/v1/qrcode") != 1 || rep.Credits != 3 || rep.Rendered != 1 || rep.Reused != 2 {
		t.Fatalf("duplicates = %+v, calls %d", rep, m.count("/v1/qrcode"))
	}
	seen := map[string]bool{}
	for _, it := range rep.Items {
		if it.Status != "done" || seen[it.Output] {
			t.Fatalf("item %+v", it)
		}
		seen[it.Output] = true
		if _, err := os.Stat(it.Output); err != nil {
			t.Fatal(err)
		}
	}
}

// A value longer than the scanner limit is an input error, not a silent cut.
func TestBatchRejectsOverlongInput(t *testing.T) {
	m, home := setupCQ(t)
	in := filepath.Join(home, "values.txt")
	long := strings.Repeat("x", bufio.MaxScanTokenSize*80)
	if err := os.WriteFile(in, []byte("https://a.example\n"+long+"\nhttps://b.example\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, _, err := runCQ(t, "batch", "qrcode", "--file", in, "--out-dir", filepath.Join(home, "o"), "--json")
	if exitCodeOf(err) != 2 || m.count("/v1/qrcode") != 0 {
		t.Fatalf("overlong value: exit %d (%v), calls %d", exitCodeOf(err), err, m.count("/v1/qrcode"))
	}
	jl := filepath.Join(home, "bodies.jsonl")
	if err := os.WriteFile(jl, []byte(`{"data":"`+strings.Repeat("y", 17<<20)+`"}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, _, err = runCQ(t, "batch", "chart", "--file", jl, "--out-dir", filepath.Join(home, "o2"), "--json")
	if exitCodeOf(err) != 2 {
		t.Fatalf("overlong JSON line: exit %d (%v)", exitCodeOf(err), err)
	}
}

// A parse failure is not a valid file, and a stop on credits exits non-zero.
func TestLabelLintParseFailureAndStop(t *testing.T) {
	_, home := setupCQ(t)
	good := filepath.Join(home, "good.zpl")
	pf := filepath.Join(home, "parsefail.zpl")
	nc := filepath.Join(home, "nocredits.zpl")
	_ = os.WriteFile(good, []byte("^XA^FDHello^FS^XZ"), 0o600)
	_ = os.WriteFile(pf, []byte("^XA^FDPARSEFAIL^FS^XZ"), 0o600)
	_ = os.WriteFile(nc, []byte("^XA^FDNOCREDITS^FS^XZ"), 0o600)

	var rep lintReport
	out, _, err := runCQ(t, "label", "lint", good, pf, "--json")
	decodeJSON(t, out, &rep)
	if exitCodeOf(err) != 5 || rep.Valid != 1 || rep.Failed != 1 {
		t.Fatalf("parse failure: exit %d report %+v", exitCodeOf(err), rep)
	}

	out, _, err = runCQ(t, "label", "lint", good, nc, good, "--json")
	decodeJSON(t, out, &rep)
	if err == nil || len(rep.Skipped) != 1 || rep.Failed != 1 {
		t.Fatalf("credit stop: err %v report %+v", err, rep)
	}
}

// local-data purge erases stored render images with the store.
func TestLocalDataPurgeRemovesRenders(t *testing.T) {
	_, home := setupCQ(t)
	mustRun(t, "plot", "--labels", "A,B", "--data", "1,2", "-o", filepath.Join(home, "p.png"), "--json")
	dir := blobDir()
	if entries, err := os.ReadDir(dir); err != nil || len(entries) == 0 {
		t.Fatalf("no stored render in %s (%v)", dir, err)
	}
	out := mustRun(t, "local-data", "purge", "--json")
	if !strings.Contains(out, dir) {
		t.Fatalf("dry run does not list %s:\n%s", dir, out)
	}
	mustRun(t, "local-data", "purge", "--yes", "--json")
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("renders dir still present: %v", err)
	}
}

// Changing --engine rebuilds an unchanged source.
func TestBuildRebuildsOnEngineChange(t *testing.T) {
	m, home := setupCQ(t)
	docs := filepath.Join(home, "docs")
	_ = os.MkdirAll(docs, 0o750)
	src := filepath.Join(docs, "flow.txt")
	_ = os.WriteFile(src, []byte("graph TD; A-->B"), 0o600)
	mustRun(t, "build", src, "--engine", "mermaid", "--json")
	mustRun(t, "build", src, "--engine", "mermaid", "--json")
	if m.count("/v1/diagram") != 1 {
		t.Fatalf("unchanged rebuild called the API: %d", m.count("/v1/diagram"))
	}
	mustRun(t, "build", src, "--engine", "d2", "--json")
	if m.count("/v1/diagram") != 2 || anyString(m.lastBody("/v1/diagram")["diagram_type"]) != "d2" {
		t.Fatalf("engine change not rebuilt: calls %d body %v", m.count("/v1/diagram"), m.lastBody("/v1/diagram"))
	}
}
