// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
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
