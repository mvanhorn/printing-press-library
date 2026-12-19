// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/other/opendatasoft/internal/cliutil/testenv"
	"github.com/mvanhorn/printing-press-library/library/other/opendatasoft/internal/store"
)

func runODSCmd(t *testing.T, args ...string) (string, error) {
	t.Helper()
	cmd := RootCmd()
	cmd.SetArgs(args)
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	err := cmd.Execute()
	return out.String(), err
}

// get-records --select is the API column list; --agent must not compact the
// explicitly requested columns away.
func TestGetRecordsAgentKeepsAPISelectedColumns(t *testing.T) {
	testenv.Isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"total_count":3,"results":[{"name":"a","population":1},{"name":"b","population":2},{"name":"c","population":3}]}`))
	}))
	defer srv.Close()
	t.Setenv("OPENDATASOFT_BASE_URL", srv.URL)
	out, err := runODSCmd(t, "catalog", "get-records", "ds", "--select", "name,population", "--agent")
	if err != nil {
		t.Fatalf("get-records: %v\n%s", err, out)
	}
	if strings.Count(out, `"population"`) != 3 {
		t.Fatalf("population column dropped under --agent:\n%s", out)
	}
}

// shape --agent must keep min/max even when only one profiled column has them.
func TestShapeAgentKeepsSparseStatistics(t *testing.T) {
	view := shapeView{DatasetID: "ds", Title: "T", RecordsCount: 10, FieldCount: 6, ProfiledCount: 6}
	for _, n := range []string{"a", "b", "c", "d", "e"} {
		view.Fields = append(view.Fields, shapeField{Name: n, Type: "text"})
	}
	view.Fields = append(view.Fields, shapeField{Name: "pop", Type: "int", Min: 1, Max: 9})
	var out bytes.Buffer
	flags := &rootFlags{asJSON: true, compact: true, agent: true}
	if err := printJSONFilteredKeep(&out, view, flags, shapeKeepFields...); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"min"`) || !strings.Contains(out.String(), `"max"`) {
		t.Fatalf("sparse min/max dropped under --agent:\n%s", out.String())
	}
}

// has-field in default auto mode answered from a synced catalog must report
// meta.source=local, not live.
func TestHasFieldAutoFromSyncedCatalogReportsLocal(t *testing.T) {
	testenv.Isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected network call %s", r.URL)
		http.Error(w, "no", http.StatusInternalServerError)
	}))
	defer srv.Close()
	t.Setenv("OPENDATASOFT_BASE_URL", srv.URL)
	dbPath := filepath.Join(t.TempDir(), "data.db")
	db, err := store.OpenWithContext(context.Background(), dbPath)
	if err != nil {
		t.Fatal(err)
	}
	ds := json.RawMessage(`{"dataset_id":"cities","metas":{"default":{"title":"Cities","records_count":5}},"fields":[{"name":"population","type":"int","label":"Population"}]}`)
	if err := db.Upsert("catalog", "cities", ds); err != nil {
		t.Fatal(err)
	}
	if err := db.SaveSyncState("catalog", "", 1); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	out, err := runODSCmd(t, "has-field", "population", "--db", dbPath, "--agent")
	if err != nil {
		t.Fatalf("has-field: %v\n%s", err, out)
	}
	if !regexp.MustCompile(`"source":\s*"local"`).MatchString(out) {
		t.Fatalf("expected meta.source=local for synced catalog read:\n%s", out)
	}
}
