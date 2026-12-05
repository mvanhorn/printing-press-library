// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// cli-printing-press: novel-scaffold-test
// Novel command scaffold tests. Keep the wiring smoke test and add behavior cases as needed.

package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/rijksmuseum/internal/cliutil/testenv"
)

// TestNovelCollectionWallpapersHelpWires smoke-tests that the collection wallpapers command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelCollectionWallpapersHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"collection", "wallpapers", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("collection wallpapers --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "wallpapers"} {
		if !strings.Contains(help, want) {
			t.Fatalf("collection wallpapers --help missing %q in output:\n%s", want, help)
		}
	}
}

type stubIIIF struct{ calls int }

func (s *stubIIIF) RoundTrip(r *http.Request) (*http.Response, error) {
	s.calls++
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}},
		Body: io.NopCloser(strings.NewReader(`{"width": 4000, "height": 3000}`)), Request: r}, nil
}

// When --max-scan stops the scan after some but fewer than --limit images,
// the cap note must reach the user in human table output as well as JSON.
func TestCollectionWallpapersCapNoteShownInEveryMode(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/search/collection" {
			items := make([]string, 0, 100)
			for i := 1; i <= 100; i++ {
				items = append(items, fmt.Sprintf(`{"id": "https://id.rijksmuseum.nl/%d", "type": "HumanMadeObject"}`, i))
			}
			fmt.Fprintf(w, `{"partOf": {"totalItems": 100}, "orderedItems": [%s]}`, strings.Join(items, ","))
			return
		}
		fmt.Fprint(w, nightWatchFixture)
	}))
	defer srv.Close()
	stub := &stubIIIF{}
	orig := iiifHTTP.Transport
	iiifHTTP.Transport = stub
	t.Cleanup(func() { iiifHTTP.Transport = orig; humanFriendly = false })

	run := func(extra ...string) (string, string) {
		t.Helper()
		testenv.Isolate(t)
		t.Setenv("RIJKSMUSEUM_BASE_URL", srv.URL)
		cmd := RootCmd()
		args := append([]string{"collection", "wallpapers", "--creator", "Rembrandt", "--limit", "3", "--max-scan", "2", "--concurrency", "1", "--rate-limit", "0", "--no-cache"}, extra...)
		cmd.SetArgs(args)
		var out, errOut bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&errOut)
		if err := cmd.Execute(); err != nil {
			t.Fatalf("wallpapers %v: %v\nstderr: %s", extra, err, errOut.String())
		}
		return out.String(), errOut.String()
	}

	out, errOut := run("--human-friendly")
	if !strings.Contains(out, "SK-C-5") {
		t.Fatalf("human output missing rows:\n%s", out)
	}
	if !strings.Contains(errOut, "--max-scan 2") || !strings.Contains(errOut, "found 2 of 3") {
		t.Fatalf("human mode hid the cap note; stderr:\n%s", errOut)
	}

	humanFriendly = false
	out, errOut = run("--json")
	var view wallpapersView
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("decode JSON: %v\n%s", err, out)
	}
	if len(view.Items) != 2 || !strings.Contains(view.Note, "--max-scan 2") {
		t.Fatalf("items=%d note=%q; want 2 items and the cap note", len(view.Items), view.Note)
	}
	if !strings.Contains(errOut, "--max-scan 2") {
		t.Fatalf("JSON mode stderr missing cap note: %s", errOut)
	}
	if stub.calls != 4 {
		t.Fatalf("IIIF calls = %d, want 4 (2 per run)", stub.calls)
	}
}
