// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// cli-printing-press: novel-scaffold-test
// Novel command scaffold tests. Keep the wiring smoke test and add behavior cases as needed.

package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/rijksmuseum/internal/cliutil/testenv"
)

// TestNovelObjectRelatedHelpWires smoke-tests that the object related command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelObjectRelatedHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"object", "related", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("object related --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "related"} {
		if !strings.Contains(help, want) {
			t.Fatalf("object related --help missing %q in output:\n%s", want, help)
		}
	}
}

// object related must page past the first 100 search hits when --limit asks
// for more than one page of related works.
func TestObjectRelatedPagesPastFirstSearchPage(t *testing.T) {
	testenv.Isolate(t)
	var srv *httptest.Server
	searchPages := 0
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/search/collection" {
			searchPages++
			start, n, next := 1, 100, `, "next": {"id": "`+srv.URL+`/search/collection?pageToken=p2"}`
			if r.URL.Query().Get("pageToken") == "p2" {
				start, n, next = 101, 50, ""
			}
			items := make([]string, 0, n)
			for i := start; i < start+n; i++ {
				items = append(items, fmt.Sprintf(`{"id": "https://id.rijksmuseum.nl/%d", "type": "HumanMadeObject"}`, i))
			}
			fmt.Fprintf(w, `{"partOf": {"totalItems": 150}, "orderedItems": [%s]%s}`, strings.Join(items, ","), next)
			return
		}
		id := strings.TrimPrefix(r.URL.Path, "/")
		fmt.Fprint(w, strings.Replace(nightWatchFixture, "https://id.rijksmuseum.nl/200107928", "https://id.rijksmuseum.nl/"+id, 1))
	}))
	defer srv.Close()
	t.Setenv("RIJKSMUSEUM_BASE_URL", srv.URL)

	cmd := RootCmd()
	cmd.SetArgs([]string{"object", "related", "200107928", "--by", "maker", "--limit", "120", "--json", "--rate-limit", "0", "--concurrency", "16"})
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("object related: %v\nstderr: %s", err, errOut.String())
	}
	var view relatedView
	if err := json.Unmarshal(out.Bytes(), &view); err != nil {
		t.Fatalf("decode: %v\n%s", err, out.String())
	}
	if len(view.Items) != 120 {
		t.Fatalf("items = %d, want 120 (search pages read: %d)", len(view.Items), searchPages)
	}
	if searchPages != 2 {
		t.Fatalf("search pages = %d, want 2", searchPages)
	}
}

func TestRelatedSearchPages(t *testing.T) {
	for _, tc := range []struct{ limit, want int }{{1, 1}, {99, 1}, {100, 2}, {199, 2}, {200, 3}} {
		if got := relatedSearchPages(tc.limit); got != tc.want {
			t.Errorf("relatedSearchPages(%d) = %d, want %d", tc.limit, got, tc.want)
		}
	}
}
