// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/food-and-dining/openbrewerydb/internal/cliutil/testenv"
	"github.com/mvanhorn/printing-press-library/library/food-and-dining/openbrewerydb/internal/store"
)

// seedLocalStore writes one brewery near the origin into the default store.
// complete controls whether a finished breweries sync is recorded.
func seedLocalStore(t *testing.T, complete bool) {
	t.Helper()
	path := defaultDBPath("openbrewerydb-pp-cli")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	db, err := store.OpenWithContext(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	row := `{"id":"b1","name":"Test Brewing","brewery_type":"micro","city":"X","state_province":"Y","country":"United States","latitude":0.001,"longitude":0.001}`
	if err := db.Upsert(breweryResource, "b1", json.RawMessage(row)); err != nil {
		t.Fatal(err)
	}
	if complete {
		err = db.SaveSyncState(breweryResource, "", 1)
	} else {
		err = db.SaveSyncProgress(breweryResource, "", 1)
	}
	if err != nil {
		t.Fatal(err)
	}
}

func runRoot(t *testing.T, args ...string) (string, error) {
	t.Helper()
	cmd := RootCmd()
	cmd.SetArgs(args)
	var out, errb bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errb)
	err := cmd.Execute()
	return out.String(), err
}

func TestNearLocalMarksPartialMirror(t *testing.T) {
	for _, tc := range []struct {
		complete    bool
		wantPartial bool
	}{{false, true}, {true, false}} {
		t.Run(map[bool]string{true: "complete", false: "partial"}[tc.complete], func(t *testing.T) {
			testenv.Isolate(t)
			seedLocalStore(t, tc.complete)
			out, err := runRoot(t, "near", "--data-source", "local", "--lat=0", "--lng=0", "--radius", "5km", "--json")
			if err != nil {
				t.Fatalf("near: %v\n%s", err, out)
			}
			var v nearView
			if err := json.Unmarshal([]byte(out), &v); err != nil {
				t.Fatalf("decode %q: %v", out, err)
			}
			if v.Partial != tc.wantPartial || v.Count != 1 {
				t.Fatalf("partial=%v count=%d, want partial=%v count=1 (note %q)", v.Partial, v.Count, tc.wantPartial, v.Note)
			}
			if tc.wantPartial && !strings.Contains(v.Note, "partial data") {
				t.Fatalf("partial result needs a partial note, got %q", v.Note)
			}
		})
	}
}

func TestMirrorCompleteRequiresFinishedSync(t *testing.T) {
	testenv.Isolate(t)
	ctx := context.Background()
	db, err := store.OpenWithContext(ctx, filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if mirrorComplete(ctx, db) {
		t.Fatal("empty store is not a mirror")
	}
	_ = db.Upsert(breweryResource, "b1", json.RawMessage(`{"id":"b1"}`))
	if mirrorComplete(ctx, db) {
		t.Fatal("rows cached by live calls are not a mirror")
	}
	if err := db.SaveSyncProgress(breweryResource, "", 1); err != nil {
		t.Fatal(err)
	}
	if mirrorComplete(ctx, db) {
		t.Fatal("an unfinished sync is not a mirror")
	}
	if err := db.SaveSyncState(breweryResource, "", 1); err != nil {
		t.Fatal(err)
	}
	if !mirrorComplete(ctx, db) {
		t.Fatal("a finished sync is a complete mirror")
	}
}

func TestChangesRefusesBaselineFromPartialMirror(t *testing.T) {
	testenv.Isolate(t)
	seedLocalStore(t, false)
	if _, err := runRoot(t, "changes", "--save-baseline", "--json"); err == nil {
		t.Fatal("saving a baseline from an unfinished sync must fail")
	}
}

func TestGapsMarksPartialMirror(t *testing.T) {
	testenv.Isolate(t)
	seedLocalStore(t, false)
	out, err := runRoot(t, "gaps", "--json")
	if err != nil {
		t.Fatalf("gaps: %v", err)
	}
	var v gapsView
	if err := json.Unmarshal([]byte(out), &v); err != nil || !v.Partial {
		t.Fatalf("gaps partial_mirror not set: %v %s", err, out)
	}
}

func TestSyncPrunesBreweriesOnFull(t *testing.T) {
	if got := resourceReconcileMode(breweryResource); got != "flat_global" {
		t.Fatalf("breweries reconcile mode = %q, want flat_global so sync --full prunes removed breweries", got)
	}
}

func TestMetaAndRandomRefuseLocalSource(t *testing.T) {
	for _, args := range [][]string{
		{"breweries", "meta", "--data-source", "local", "--json"},
		{"breweries", "random", "--data-source", "local", "--json"},
	} {
		testenv.Isolate(t)
		seedLocalStore(t, true)
		if _, err := runRoot(t, args...); err == nil {
			t.Fatalf("%v: expected an unsupported data-source error", args)
		}
	}
}

func TestBreweryBoundsAreUsageErrors(t *testing.T) {
	for _, args := range [][]string{
		{"breweries", "random", "--size", "51"},
		{"breweries", "random", "--size", "0"},
		{"breweries", "list", "--per-page", "201"},
		{"breweries", "search", "dog", "--per-page", "500"},
	} {
		testenv.Isolate(t)
		_, err := runRoot(t, args...)
		if err == nil || ExitCode(err) != 2 {
			t.Fatalf("%v: want usage error (exit 2), got %v", args, err)
		}
	}
}
