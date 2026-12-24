// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/maps/ban-adresse/internal/client"
	"github.com/mvanhorn/printing-press-library/library/maps/ban-adresse/internal/config"
)

func TestGeocodeCSVChunkedMergesInOrder(t *testing.T) {
	var sawBOM, calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Errorf("parse multipart: %v", err)
			return
		}
		f, _, err := r.FormFile("data")
		if err != nil {
			t.Errorf("data part: %v", err)
			return
		}
		body, _ := io.ReadAll(f)
		if bytes.HasPrefix(body, []byte("\ufeff")) {
			sawBOM++
		}
		in, err := readCSVTable(bytes.NewReader(body))
		if err == nil && in.Comma != ',' {
			t.Errorf("chunk delimiter = %q, want ','", in.Comma)
		}
		if err != nil {
			t.Errorf("chunk csv: %v", err)
			return
		}
		var out bytes.Buffer
		out.WriteString("\ufeff")
		in.Header = append(in.Header, "result_label")
		for i := range in.Rows {
			in.Rows[i] = append(in.Rows[i], strings.ToUpper(in.Rows[i][0]))
		}
		_ = writeCSVTable(&out, in)
		w.Header().Set("Content-Type", "text/csv")
		_, _ = w.Write(out.Bytes())
	}))
	defer srv.Close()

	cfg := &config.Config{BaseURL: srv.URL}
	c := client.New(cfg, 5*time.Second, 0)
	src := "adresse;cp\na;1\nb;2\nc é;3\nd;4\ne;5\n"
	in, err := readCSVTable(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	if in.Comma != ';' {
		t.Fatalf("delimiter = %q, want ;", in.Comma)
	}
	got, chunks, err := geocodeCSVChunked(context.Background(), c, in, csvGeocodeOptions{Columns: []string{"adresse"}, ChunkSize: 2})
	if err != nil {
		t.Fatal(err)
	}
	if chunks != 3 || calls != 3 || sawBOM != 3 {
		t.Fatalf("chunks=%d calls=%d bom=%d, want 3/3/3", chunks, calls, sawBOM)
	}
	want := []string{"A", "B", "C É", "D", "E"}
	if len(got.Rows) != len(want) {
		t.Fatalf("rows = %d, want %d", len(got.Rows), len(want))
	}
	for i, w := range want {
		if l := got.get(got.Rows[i], "result_label"); l != w {
			t.Fatalf("row %d label = %q, want %q", i, l, w)
		}
	}
	if got.Header[0] != "adresse" {
		t.Fatalf("header[0] = %q, BOM not stripped", got.Header[0])
	}
}

func TestReadCSVTableLinesWithQuotedNewline(t *testing.T) {
	tbl, err := readCSVTable(strings.NewReader("a,b\n\"x\ny\",1\nz,2\n"))
	if err != nil {
		t.Fatal(err)
	}
	if tbl.lineOf(0) != 2 || tbl.lineOf(1) != 4 {
		t.Fatalf("lines = %v, want [2 4]", tbl.Lines)
	}
}

func TestDetectDelimiterIgnoresQuotedSeparators(t *testing.T) {
	if got := detectDelimiter([]byte("\"adresse;voie;complement\",cp\n")); got != ',' {
		t.Fatalf("delimiter = %q, want ','", got)
	}
	if got := detectDelimiter([]byte("adresse;cp;ville\n")); got != ';' {
		t.Fatalf("delimiter = %q, want ';'", got)
	}
}

func chunkTestServer(t *testing.T, mutate func(call int, in *csvTable)) (*client.Client, func()) {
	t.Helper()
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Errorf("parse multipart: %v", err)
			return
		}
		f, _, err := r.FormFile("data")
		if err != nil {
			t.Errorf("data part: %v", err)
			return
		}
		in, err := readCSVTable(f)
		if err != nil {
			t.Errorf("chunk csv: %v", err)
			return
		}
		in.Header = append(in.Header, "result_label", "result_score")
		for i := range in.Rows {
			in.Rows[i] = append(in.Rows[i], strings.ToUpper(in.Rows[i][0]), "0.9")
		}
		mutate(calls, &in)
		var out bytes.Buffer
		_ = writeCSVTable(&out, in)
		w.Header().Set("Content-Type", "text/csv")
		_, _ = w.Write(out.Bytes())
	}))
	return client.New(&config.Config{BaseURL: srv.URL}, 5*time.Second, 0), srv.Close
}

func TestGeocodeCSVChunkedRejectsShortChunk(t *testing.T) {
	c, done := chunkTestServer(t, func(call int, in *csvTable) {
		if call == 2 {
			in.Rows = in.Rows[:1]
		}
	})
	defer done()
	in, _ := readCSVTable(strings.NewReader("adresse\na\nb\nc\nd\n"))
	_, _, err := geocodeCSVChunked(context.Background(), c, in, csvGeocodeOptions{ChunkSize: 2})
	if err == nil || !strings.Contains(err.Error(), "returned 1 rows, want 2") {
		t.Fatalf("err = %v, want short-chunk error", err)
	}
}

func TestGeocodeCSVChunkedRejectsReorderedHeader(t *testing.T) {
	c, done := chunkTestServer(t, func(call int, in *csvTable) {
		if call == 2 {
			n := len(in.Header)
			in.Header[n-1], in.Header[n-2] = in.Header[n-2], in.Header[n-1]
		}
	})
	defer done()
	in, _ := readCSVTable(strings.NewReader("adresse\na\nb\nc\nd\n"))
	_, _, err := geocodeCSVChunked(context.Background(), c, in, csvGeocodeOptions{ChunkSize: 2})
	if err == nil || !strings.Contains(err.Error(), "different column header") {
		t.Fatalf("err = %v, want header-mismatch error", err)
	}
}
