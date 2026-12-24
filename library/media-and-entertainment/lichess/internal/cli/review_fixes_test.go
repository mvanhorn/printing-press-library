// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/lichess/internal/cliutil/testenv"
)

func runLichessCLI(t *testing.T, server *httptest.Server, args ...string) (string, error) {
	t.Helper()
	testenv.Isolate(t)
	t.Setenv("LICHESS_BASE_URL", server.URL)
	cmd := RootCmd()
	cmd.SetArgs(args)
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	err := cmd.Execute()
	if err != nil {
		t.Logf("stderr: %s", errOut.String())
	}
	return out.String(), err
}

// Plain-string filters must reach the API unchanged, and --perf-type accepts
// a comma-separated list validated entry by entry.
func TestGamesPlainStringFilters(t *testing.T) {
	var mu sync.Mutex
	var got map[string]string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		got = map[string]string{"vs": r.URL.Query().Get("vs"), "perfType": r.URL.Query().Get("perfType"), "color": r.URL.Query().Get("color")}
		mu.Unlock()
		w.Header().Set("Content-Type", "application/x-ndjson")
		_, _ = w.Write([]byte(`{"id":"g1"}` + "\n"))
	}))
	defer server.Close()

	if _, err := runLichessCLI(t, server, "games", "alice", "--perf-type", "blitz,rapid", "--color", "white", "--vs", "penguingim1", "--json", "--data-source", "live"); err != nil {
		t.Fatalf("games with plain filters failed: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if got["vs"] != "penguingim1" || got["perfType"] != "blitz,rapid" || got["color"] != "white" {
		t.Fatalf("unexpected query %v", got)
	}

	if _, err := runLichessCLI(t, server, "games", "alice", "--perf-type", "blitz,nope", "--json"); err == nil || !strings.Contains(err.Error(), `"nope"`) {
		t.Fatalf("expected per-entry perf-type rejection, got %v", err)
	}
}

func TestTeamTournamentPlainStringFilters(t *testing.T) {
	for _, sub := range []string{"arena", "swiss"} {
		t.Run(sub, func(t *testing.T) {
			var gotQuery string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotQuery = r.URL.RawQuery
				w.Header().Set("Content-Type", "application/x-ndjson")
				_, _ = w.Write([]byte(`{"id":"t1"}` + "\n"))
			}))
			defer server.Close()
			if _, err := runLichessCLI(t, server, "team", sub, "team", "lichess-swiss", "--status", "finished", "--created-by", "thibault", "--name", "Weekly Blitz", "--json", "--data-source", "live"); err != nil {
				t.Fatalf("team %s with plain filters failed: %v", sub, err)
			}
			for _, want := range []string{"status=finished", "createdBy=thibault", "name=Weekly"} {
				if !strings.Contains(gotQuery, want) {
					t.Fatalf("query %q missing %q", gotQuery, want)
				}
			}
		})
	}
}

// broadcast top --all must walk past.currentPageResults via past.nextPage,
// not re-collect the active snapshot.
func TestBroadcastTopAllWalksHistory(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Query().Get("page") {
		case "", "1":
			_, _ = w.Write([]byte(`{"active":[{"tour":{"id":"live1"}}],"past":{"currentPage":1,"currentPageResults":[{"tour":{"id":"p1"}},{"tour":{"id":"p2"}}],"nextPage":2}}`))
		case "2":
			_, _ = w.Write([]byte(`{"active":[{"tour":{"id":"live1"}}],"past":{"currentPage":2,"currentPageResults":[{"tour":{"id":"p3"}}],"nextPage":null}}`))
		default:
			http.Error(w, "unexpected page", http.StatusBadRequest)
		}
	}))
	defer server.Close()

	out, err := runLichessCLI(t, server, "broadcast", "top", "--all", "--json", "--data-source", "live")
	if err != nil {
		t.Fatalf("broadcast top --all failed: %v", err)
	}
	var ids []string
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			if tour, ok := x["tour"].(map[string]any); ok {
				ids = append(ids, tour["id"].(string))
				return
			}
			for _, child := range x {
				walk(child)
			}
		case []any:
			for _, child := range x {
				walk(child)
			}
		}
	}
	var parsed any
	if err := json.Unmarshal([]byte(out), &parsed); err != nil {
		t.Fatalf("output not JSON: %v\n%s", err, out)
	}
	walk(parsed)
	if strings.Join(ids, ",") != "p1,p2,p3" {
		t.Fatalf("history ids = %v, want p1,p2,p3\n%s", ids, out)
	}
}

func broadcastHistoryServer(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Query().Get("page") {
		case "", "1":
			_, _ = w.Write([]byte(`{"active":[{"tour":{"id":"live1"}}],"past":{"currentPage":1,"currentPageResults":[{"tour":{"id":"p1"}},{"tour":{"id":"p2"}}],"nextPage":2}}`))
		case "2":
			_, _ = w.Write([]byte(`{"active":[],"past":{"currentPage":2,"currentPageResults":[{"tour":{"id":"p3"}}],"nextPage":3}}`))
		default:
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"resource too old"}`))
		}
	}))
}

// Lichess answers 400 "resource too old" past its history window: --all
// returns the served pages and flags the result as truncated.
func TestBroadcastTopAllStopsAtHistoryWindow(t *testing.T) {
	server := broadcastHistoryServer(t)
	defer server.Close()
	testenv.Isolate(t)
	t.Setenv("LICHESS_BASE_URL", server.URL)
	cmd := RootCmd()
	cmd.SetArgs([]string{"broadcast", "top", "--all", "--json", "--data-source", "live"})
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("broadcast top --all failed: %v\n%s", err, errOut.String())
	}
	for _, id := range []string{"p1", "p2", "p3"} {
		if !strings.Contains(out.String(), `"`+id+`"`) {
			t.Fatalf("output missing %s:\n%s", id, out.String())
		}
	}
	if strings.Contains(out.String(), "live1") {
		t.Fatalf("--all output should hold history only:\n%s", out.String())
	}
	if !strings.Contains(errOut.String(), "lichess_history_window") {
		t.Fatalf("expected truncation event on stderr, got:\n%s", errOut.String())
	}
}

// Sync must follow past.nextPage even when a page is shorter than the sync
// limit, and stop with a warning (not an error) at the history window.
func TestSyncBroadcastWalksHistoryToWindow(t *testing.T) {
	server := broadcastHistoryServer(t)
	defer server.Close()
	out, err := runLichessCLIStderr(t, server, "sync", "--resources", "broadcast")
	if err != nil {
		t.Fatalf("sync failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, `"reason":"lichess_history_window"`) || !strings.Contains(out, `"total":3`) || !strings.Contains(out, `"success":1`) {
		t.Fatalf("expected 3 history rows and a history-window warning, got:\n%s", out)
	}
}

func teamDirectoryServer(t *testing.T, pages *[]string, mu *sync.Mutex) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page := r.URL.Query().Get("page")
		mu.Lock()
		*pages = append(*pages, page)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch page {
		case "", "1":
			_, _ = w.Write([]byte(`{"currentPage":1,"currentPageResults":[{"id":"t1","name":"T1"}],"nextPage":2,"nbResults":3,"nbPages":3}`))
		case "2":
			_, _ = w.Write([]byte(`{"currentPage":2,"currentPageResults":[{"id":"t2","name":"T2"}],"nextPage":3,"nbResults":3,"nbPages":3}`))
		default:
			_, _ = w.Write([]byte(`{"currentPage":3,"currentPageResults":[{"id":"t3","name":"T3"}],"nextPage":null,"nbResults":3,"nbPages":3}`))
		}
	}))
}

// Omitted --max-pages: the team directory syncs one page and says so.
func TestSyncTeamDefaultCapIsReported(t *testing.T) {
	var pages []string
	var mu sync.Mutex
	server := teamDirectoryServer(t, &pages, &mu)
	defer server.Close()
	out, err := runLichessCLIStderr(t, server, "sync", "--resources", "team")
	if err != nil {
		t.Fatalf("sync failed: %v\n%s", err, out)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(pages) != 1 || !strings.Contains(out, "Lichess team directory; data is partial") {
		t.Fatalf("expected one page and a partial-data warning, pages=%v out:\n%s", pages, out)
	}
}

// Explicit --max-pages 0 means unlimited, for the team directory too.
func TestSyncTeamExplicitZeroIsUnlimited(t *testing.T) {
	var pages []string
	var mu sync.Mutex
	server := teamDirectoryServer(t, &pages, &mu)
	defer server.Close()
	out, err := runLichessCLIStderr(t, server, "sync", "--resources", "team", "--max-pages", "0")
	if err != nil {
		t.Fatalf("sync failed: %v\n%s", err, out)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(pages) != 3 || strings.Contains(out, "max_pages_cap_hit") || !strings.Contains(out, `"total":3`) {
		t.Fatalf("expected all 3 pages with no cap warning, pages=%v out:\n%s", pages, out)
	}
}

func TestSyncRejectsNegativeMaxPages(t *testing.T) {
	var pages []string
	var mu sync.Mutex
	server := teamDirectoryServer(t, &pages, &mu)
	defer server.Close()
	if out, err := runLichessCLIStderr(t, server, "sync", "--resources", "team", "--max-pages", "-1"); err == nil {
		t.Fatalf("expected --max-pages -1 to be rejected:\n%s", out)
	}
	if len(pages) != 0 {
		t.Fatalf("rejected sync must not call the API, got pages %v", pages)
	}
}

func runLichessCLIStderr(t *testing.T, server *httptest.Server, args ...string) (string, error) {
	t.Helper()
	testenv.Isolate(t)
	t.Setenv("LICHESS_BASE_URL", server.URL)
	cmd := RootCmd()
	cmd.SetArgs(args)
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	err := cmd.Execute()
	return buf.String(), err
}
