// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/travel/tfl/internal/cliutil/testenv"
	"github.com/mvanhorn/printing-press-library/library/travel/tfl/internal/store"
)

func openSnapshotStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.OpenWithContext(context.Background(), filepath.Join(t.TempDir(), "snap.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := store.EnsureTflStatusSnapshots(context.Background(), st.DB()); err != nil {
		t.Fatal(err)
	}
	return st
}

func TestCompareAndSaveSnapshotRejectsOlderObservation(t *testing.T) {
	st := openSnapshotStore(t)
	ctx := context.Background()
	t0 := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	at := func(d time.Duration) string { return t0.Add(d).Format(snapshotTimeLayout) }
	good := []lineStatus{{LineID: "victoria", Name: "Victoria", Mode: "tube", Severity: 10, Status: "Good Service"}}
	bad := []lineStatus{{LineID: "victoria", Name: "Victoria", Mode: "tube", Severity: 6, Status: "Severe Delays"}}

	if v, discarded, err := compareAndSaveSnapshot(ctx, st.DB(), at(0), good); err != nil || discarded || !v.Baseline {
		t.Fatalf("baseline: view=%+v discarded=%v err=%v", v, discarded, err)
	}
	// A newer run observed severe delays at +2m and saved first.
	v, discarded, err := compareAndSaveSnapshot(ctx, st.DB(), at(2*time.Minute), bad)
	if err != nil || discarded || len(v.Changes) != 1 || v.Changes[0].Direction != "worse" {
		t.Fatalf("newer run: view=%+v discarded=%v err=%v", v, discarded, err)
	}
	// A slower overlapping run that fetched at +1m (still good service) must
	// not be saved as the latest snapshot or report a reversal.
	v, discarded, err = compareAndSaveSnapshot(ctx, st.DB(), at(time.Minute), good)
	if err != nil || !discarded || len(v.Changes) != 0 {
		t.Fatalf("stale run: view=%+v discarded=%v err=%v", v, discarded, err)
	}
	prev, err := loadPreviousSnapshots(ctx, st.DB(), []string{"victoria"})
	if err != nil {
		t.Fatal(err)
	}
	if got := prev.rows["victoria"].Status; got != "Severe Delays" || prev.fetchedAt != at(2*time.Minute) {
		t.Fatalf("latest snapshot = %q at %s, want Severe Delays at %s", got, prev.fetchedAt, at(2*time.Minute))
	}
}

func TestCompareAndSaveSnapshotSerializesOverlappingRuns(t *testing.T) {
	st := openSnapshotStore(t)
	ctx := context.Background()
	t0 := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	cur := []lineStatus{{LineID: "dlr", Name: "DLR", Mode: "dlr", Severity: 10, Status: "Good Service"}}
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		go func(i int) {
			_, _, err := compareAndSaveSnapshot(ctx, st.DB(), t0.Add(time.Duration(i)*time.Second).Format(snapshotTimeLayout), cur)
			errs <- err
		}(i)
	}
	for i := 0; i < 8; i++ {
		if err := <-errs; err != nil {
			t.Fatalf("overlapping run failed: %v", err)
		}
	}
}

func TestReliabilityDoesNotCreateSnapshotTable(t *testing.T) {
	testenv.Isolate(t)
	dbPath := filepath.Join(t.TempDir(), "plain.db")
	st, err := store.OpenWithContext(context.Background(), dbPath)
	if err != nil {
		t.Fatal(err)
	}
	_ = st.Close()

	cmd := RootCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"reliability", "--db", dbPath, "--json"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("reliability: %v", err)
	}
	var view reliabilityView
	if err := json.Unmarshal(out.Bytes(), &view); err != nil {
		t.Fatalf("decode %q: %v", out.String(), err)
	}
	if view.Snapshots != 0 || len(view.Lines) != 0 {
		t.Fatalf("view = %+v, want empty history", view)
	}
	ro, err := store.OpenReadOnlyContext(context.Background(), dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer ro.Close()
	if has, err := store.HasTflStatusSnapshots(context.Background(), ro.DB()); err != nil || has {
		t.Fatalf("reliability created tfl_status_snapshots (has=%v err=%v)", has, err)
	}
}

func TestChangedCustomDBLeavesDefaultStoreAlone(t *testing.T) {
	testenv.Isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"id":"victoria","name":"Victoria","modeName":"tube","lineStatuses":[{"statusSeverity":10,"statusSeverityDescription":"Good Service"}]}]`))
	}))
	t.Cleanup(srv.Close)
	t.Setenv("TFL_BASE_URL", srv.URL)

	custom := filepath.Join(t.TempDir(), "snap.db")
	cmd := RootCmd()
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	cmd.SetArgs([]string{"changed", "--db", custom, "--modes", "tube", "--json"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("changed: %v\n%s", err, errOut.String())
	}
	if _, err := os.Stat(custom); err != nil {
		t.Fatalf("custom db not written: %v", err)
	}
	if _, err := os.Stat(defaultDBPath("tfl-pp-cli")); !os.IsNotExist(err) {
		t.Fatalf("default store was touched (stat err=%v)", err)
	}
}
