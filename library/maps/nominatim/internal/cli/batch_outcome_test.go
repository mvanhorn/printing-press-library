// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/maps/nominatim/internal/cliutil/testenv"
)

// A per-row timeout fails only the slow row; later rows still run.
func TestRunBatchRowsPerRowTimeout(t *testing.T) {
	view := batchView{}
	fetch := func(parent context.Context, in string) ([]geoPlace, error) {
		ctx, cancel := context.WithTimeout(parent, 50*time.Millisecond)
		defer cancel()
		if in == "slow" {
			<-ctx.Done()
			return nil, ctx.Err()
		}
		return []geoPlace{{Lat: "1", Lon: "2", PlaceRank: 30, Importance: 0.9}}, nil
	}
	runBatchRows(context.Background(), &view, []string{"a", "slow", "b"}, fetch)
	if view.Total != 3 || view.Matched != 2 || view.Failed != 1 || view.NotRun != 0 {
		t.Fatalf("view = %+v", view)
	}
	err := batchOutcomeErr(view)
	var ce *cliError
	if !errors.As(err, &ce) || ce.code != 5 || !strings.Contains(err.Error(), "1 of 3 rows did not complete") {
		t.Fatalf("err = %v", err)
	}
}

// When the whole run is cancelled, remaining rows are reported as not_run
// and the command exits non-zero even though earlier rows succeeded.
func TestRunBatchRowsParentCancelMarksNotRun(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	view := batchView{}
	fetch := func(_ context.Context, in string) ([]geoPlace, error) {
		if in == "first" {
			cancel()
		}
		return []geoPlace{{Lat: "1", Lon: "2", PlaceRank: 30, Importance: 0.9}}, nil
	}
	runBatchRows(ctx, &view, []string{"first", "second", "third"}, fetch)
	if view.Total != 3 || view.Matched != 1 || view.NotRun != 2 {
		t.Fatalf("view = %+v", view)
	}
	if view.Rows[2].Status != "not_run" {
		t.Fatalf("row 3 status = %q", view.Rows[2].Status)
	}
	if err := batchOutcomeErr(view); err == nil || !strings.Contains(err.Error(), "2 not run") {
		t.Fatalf("err = %v", err)
	}
}

func TestBatchOutcomeErrAllComplete(t *testing.T) {
	if err := batchOutcomeErr(batchView{Total: 2, Matched: 1, NoMatch: 1}); err != nil {
		t.Fatalf("complete batch returned %v", err)
	}
}

// A partial batch (2 rows matched, 1 failed) still delivers its report to
// --deliver and exits 5.
func TestBatchPartialFailureStillDelivers(t *testing.T) {
	testenv.Isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("q") == "Broken Row" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":{"code":400,"message":"bad query"}}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"place_id":1,"osm_type":"way","osm_id":5,"lat":"48.8","lon":"2.3","category":"tourism","type":"attraction","place_rank":30,"importance":0.9,"display_name":"Somewhere"}]`))
	}))
	defer srv.Close()
	t.Setenv("NOMINATIM_BASE_URL", srv.URL)

	outFile := filepath.Join(t.TempDir(), "report.json")
	cmd := RootCmd()
	cmd.SetArgs([]string{"batch", "--addresses", "Eiffel Tower|Broken Row|Louvre Museum", "--json", "--deliver", "file:" + outFile})
	var stderr bytes.Buffer
	cmd.SetErr(&stderr)
	err := cmd.Execute()
	var ce *cliError
	if !errors.As(err, &ce) || ce.code != 5 {
		t.Fatalf("err = %v, want exit 5", err)
	}
	raw, rerr := os.ReadFile(outFile)
	if rerr != nil {
		t.Fatalf("--deliver file not written: %v", rerr)
	}
	var got batchView
	if jerr := json.Unmarshal(raw, &got); jerr != nil {
		t.Fatalf("delivered report is not JSON: %v\n%s", jerr, raw)
	}
	if got.Total != 3 || got.Matched != 2 || got.Failed != 1 {
		t.Fatalf("delivered report counts = %+v", got)
	}
}
