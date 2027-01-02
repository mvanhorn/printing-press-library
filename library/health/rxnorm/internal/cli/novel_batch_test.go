// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Behavior tests for the batch novel commands against a fake RxNav server.

package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/health/rxnorm/internal/cliutil/testenv"
)

func fakeRxNav(t *testing.T, h http.HandlerFunc) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	t.Setenv("RXNORM_BASE_URL", srv.URL)
}

func runRx(t *testing.T, args ...string) (string, error) {
	t.Helper()
	cmd := RootCmd()
	cmd.SetArgs(append(args, "--no-cache", "--json"))
	var out, errb bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errb)
	err := cmd.Execute()
	return out.String(), err
}

// --timeout bounds each lookup, so a batch whose total time exceeds it still
// completes every row.
func TestResolveBatchTimeoutIsPerLookup(t *testing.T) {
	testenv.Isolate(t)
	fakeRxNav(t, func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(120 * time.Millisecond)
		switch r.URL.Path {
		case "/rxcui.json":
			_, _ = w.Write([]byte(`{"idGroup":{"rxnormId":["1191"]}}`))
		case "/rxcui/1191/properties.json":
			_, _ = w.Write([]byte(`{"properties":{"rxcui":"1191","name":"aspirin","tty":"IN"}}`))
		default:
			http.NotFound(w, r)
		}
	})
	// 4 inputs x 2 requests x 120ms is ~960ms, well over the 500ms --timeout.
	out, err := runRx(t, "resolve", "aspirin", "aspirin", "aspirin", "aspirin", "--timeout", "500ms")
	if err != nil {
		t.Fatalf("resolve batch failed: %v\n%s", err, out)
	}
	var rows []resolveResult
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatalf("decode: %v\n%s", err, out)
	}
	if len(rows) != 4 {
		t.Fatalf("got %d rows, want 4", len(rows))
	}
	for i, r := range rows {
		if r.Error != "" || r.RxCUI != "1191" {
			t.Fatalf("row %d = %+v; want rxcui 1191 with no error", i, r)
		}
	}
}

// --changed-only hides successful active rows but must not turn a partial
// success into an all-lookups-failed exit.
func TestRemapChangedOnlyKeepsPartialSuccess(t *testing.T) {
	testenv.Isolate(t)
	fakeRxNav(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/rxcui/1191/historystatus.json":
			_, _ = w.Write([]byte(`{"rxcuiStatusHistory":{"metaData":{"status":"Active","isCurrent":"YES"},"attributes":{"name":"aspirin","tty":"IN"}}}`))
		default:
			http.Error(w, `{"error":"bad request"}`, http.StatusBadRequest)
		}
	})
	out, err := runRx(t, "remap", "1191", "999", "--changed-only")
	if err != nil {
		t.Fatalf("remap --changed-only exited with error despite one success: %v\n%s", err, out)
	}
	var rows []remapRow
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatalf("decode: %v\n%s", err, out)
	}
	if len(rows) != 1 || rows[0].Input != "999" || rows[0].Error == "" {
		t.Fatalf("rows = %+v; want only the failed 999 row", rows)
	}

	// Every lookup failing still exits non-zero.
	if _, err := runRx(t, "remap", "998", "999", "--changed-only"); err == nil {
		t.Fatal("remap with every lookup failing exited 0")
	}
}

// class-overlap uses numeric RXCUIs directly instead of searching them as names.
func TestClassOverlapAcceptsRxCUI(t *testing.T) {
	testenv.Isolate(t)
	var mu sync.Mutex
	var nameLookups []string
	fakeRxNav(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/rxcui.json":
			mu.Lock()
			nameLookups = append(nameLookups, r.URL.Query().Get("name"))
			mu.Unlock()
			_, _ = w.Write([]byte(`{"idGroup":{}}`))
		case "/rxcui/29046/properties.json":
			_, _ = w.Write([]byte(`{"properties":{"rxcui":"29046","name":"lisinopril","tty":"IN"}}`))
		case "/rxcui/18867/properties.json":
			_, _ = w.Write([]byte(`{"properties":{"rxcui":"18867","name":"benazepril","tty":"IN"}}`))
		case "/rxclass/class/byRxcui.json":
			rx := r.URL.Query().Get("rxcui")
			_, _ = w.Write([]byte(`{"rxclassDrugInfoList":{"rxclassDrugInfo":[{"minConcept":{"rxcui":"` + rx + `","name":"x","tty":"IN"},"rxclassMinConceptItem":{"classId":"N0000175562","className":"ACE Inhibitor","classType":"EPC"},"relaSource":"DAILYMED"}]}}`))
		default:
			http.NotFound(w, r)
		}
	})
	out, err := runRx(t, "class-overlap", "29046", "18867")
	if err != nil {
		t.Fatalf("class-overlap with RXCUIs failed: %v\n%s", err, out)
	}
	if len(nameLookups) != 0 {
		t.Fatalf("numeric RXCUIs were searched as names: %v", nameLookups)
	}
	var view overlapView
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("decode: %v\n%s", err, out)
	}
	if len(view.Drugs) != 2 || len(view.Overlaps) != 1 || !strings.Contains(view.Overlaps[0].ClassName, "ACE") {
		t.Fatalf("view = %+v; want both drugs and one shared EPC class", view)
	}
}
