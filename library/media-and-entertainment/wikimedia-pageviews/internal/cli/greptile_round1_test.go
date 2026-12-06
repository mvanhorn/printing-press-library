// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/wikimedia-pageviews/internal/cliutil/testenv"
)

// flatAQS serves 100 views a day for 2026-09-01..2026-11-10 on any per-article path
// and counts every request.
func flatAQS(t *testing.T) *int32 {
	t.Helper()
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		var b strings.Builder
		b.WriteString(`{"items":[`)
		for d := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC); !d.After(time.Date(2026, 11, 10, 0, 0, 0, 0, time.UTC)); d = d.AddDate(0, 0, 1) {
			if b.Len() > 10 {
				b.WriteString(",")
			}
			b.WriteString(`{"timestamp":"` + d.Format("20060102") + `00","views":100}`)
		}
		b.WriteString(`]}`)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, b.String())
	}))
	t.Cleanup(srv.Close)
	t.Setenv("WIKIMEDIA_PAGEVIEWS_BASE_URL", srv.URL)
	return &hits
}

func runRoot(t *testing.T, args ...string) (string, error) {
	t.Helper()
	cmd := RootCmd()
	var out, errb bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errb)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), err
}

func forceTerminal(t *testing.T) {
	t.Helper()
	prev := outputIsTerminal
	outputIsTerminal = func(io.Writer) bool { return true }
	t.Cleanup(func() { outputIsTerminal = prev })
}

func TestBreakdownCSVOmitsBotSuspectProse(t *testing.T) {
	testenv.Isolate(t)
	flatAQS(t)
	forceTerminal(t)
	out, err := runRoot(t, "breakdown", "Albert_Einstein", "--start", "2026-11-01", "--end", "2026-11-10", "--csv")
	if err != nil {
		t.Fatalf("breakdown --csv: %v", err)
	}
	if strings.Contains(out, "bot_suspect") {
		t.Fatalf("CSV output contains prose block:\n%s", out)
	}
}

func TestSpikesCSVWritesHeaderWithZeroRows(t *testing.T) {
	testenv.Isolate(t)
	flatAQS(t)
	forceTerminal(t)
	out, err := runRoot(t, "spikes", "Albert_Einstein", "--start", "2026-11-01", "--end", "2026-11-10", "--min-views", "1", "--csv")
	if err != nil {
		t.Fatalf("spikes --csv: %v", err)
	}
	if strings.Contains(out, "No spikes") {
		t.Fatalf("CSV output contains prose sentence:\n%s", out)
	}
	if strings.TrimSpace(out) != "DATE,VIEWS,BASELINE,MULTIPLIER" {
		t.Fatalf("want only the CSV header, got:\n%s", out)
	}
}

func TestSpikesTableKeepsNoSpikesSentence(t *testing.T) {
	testenv.Isolate(t)
	flatAQS(t)
	forceTerminal(t)
	out, err := runRoot(t, "spikes", "Albert_Einstein", "--start", "2026-11-01", "--end", "2026-11-10", "--min-views", "1")
	if err != nil {
		t.Fatalf("spikes: %v", err)
	}
	if !strings.Contains(out, "No spikes") {
		t.Fatalf("table output should explain the empty result, got:\n%s", out)
	}
}

func TestShouldSaveTopListsHonorsLocalDataSwitch(t *testing.T) {
	testenv.Isolate(t)
	if !shouldSaveTopLists(false) {
		t.Fatal("default should save")
	}
	if shouldSaveTopLists(true) {
		t.Fatal("--no-save should not save")
	}
	t.Setenv(noLocalDataEnvVar, "1")
	if shouldSaveTopLists(false) {
		t.Fatal("local-data switch should disable saving")
	}
}

func TestTopHistoryRejectsFetchWhenLocalDataDisabled(t *testing.T) {
	testenv.Isolate(t)
	hits := flatAQS(t)
	t.Setenv(noLocalDataEnvVar, "1")
	_, err := runRoot(t, "top-history", "Albert_Einstein", "--fetch-days", "2")
	if err == nil || !strings.Contains(err.Error(), noLocalDataEnvVar) {
		t.Fatalf("want local-data rejection, got %v", err)
	}
	if n := atomic.LoadInt32(hits); n != 0 {
		t.Fatalf("made %d API requests before rejecting", n)
	}
}

func TestTopHistoryDataSourceValidation(t *testing.T) {
	cases := []struct {
		name    string
		args    []string
		wantErr string
	}{
		{"local with fetch", []string{"--data-source", "local", "--fetch-days", "2"}, "local data source"},
		{"live without fetch", []string{"--data-source", "live"}, "--fetch-days N"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			testenv.Isolate(t)
			hits := flatAQS(t)
			_, err := runRoot(t, append([]string{"top-history", "Albert_Einstein"}, tc.args...)...)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("want error containing %q, got %v", tc.wantErr, err)
			}
			if n := atomic.LoadInt32(hits); n != 0 {
				t.Fatalf("made %d API requests before rejecting", n)
			}
			if _, statErr := os.Stat(filepath.Join(os.Getenv("HOME"), ".local", "share", "wikimedia-pageviews-pp-cli")); statErr == nil {
				t.Fatal("opened the local store before validating")
			}
		})
	}
	if err := topHistorySourceErr("live", true, 3); err != nil {
		t.Fatalf("live with --fetch-days should be allowed: %v", err)
	}
	if err := topHistorySourceErr("auto", false, 0); err != nil {
		t.Fatalf("default should be allowed: %v", err)
	}
}

// TestTopHistoryHonorsDataSourceEnv checks that the source check resolves the
// effective source like the root does: flag, then env var, then default.
func TestTopHistoryHonorsDataSourceEnv(t *testing.T) {
	cases := []struct {
		name    string
		env     string
		args    []string
		wantErr string // empty means the source check must pass
	}{
		{"env live without fetch", "live", nil, "--fetch-days N"},
		{"env local with fetch", "local", []string{"--fetch-days", "2"}, "local data source"},
		{"env live with fetch", "live", []string{"--fetch-days", "2"}, ""},
		{"flag outranks env", "live", []string{"--data-source", "auto"}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			testenv.Isolate(t)
			hits := flatAQS(t)
			t.Setenv(dataSourceEnvVar, tc.env)
			_, err := runRoot(t, append([]string{"top-history", "Albert_Einstein", "--dry-run"}, tc.args...)...)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("source check should pass, got %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("want error containing %q, got %v", tc.wantErr, err)
			}
			if n := atomic.LoadInt32(hits); n != 0 {
				t.Fatalf("made %d API requests before rejecting", n)
			}
		})
	}
	t.Run("forced live under local-data switch is not a request", func(t *testing.T) {
		testenv.Isolate(t)
		t.Setenv(noLocalDataEnvVar, "1")
		t.Setenv(dataSourceEnvVar, "live")
		cmd := RootCmd()
		if dataSourceRequested(cmd) {
			t.Fatal("env var is ignored under the local-data switch, so it is not a request")
		}
	})
}
