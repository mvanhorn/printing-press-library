// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/health/ebi-ols/internal/cliutil/testenv"
)

// TestResolvePartialResultsAreDelivered runs resolve through Execute with one
// lookup that fails: the command must exit 5 and --deliver must still write
// every row to the file.
func TestResolvePartialResultsAreDelivered(t *testing.T) {
	testenv.Isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/terms/findByIdAndIsDefiningOntology") && r.URL.Query().Get("obo_id") == "HP:0000001":
			_, _ = w.Write([]byte(`{"_embedded":{"terms":[{"iri":"http://purl.obolibrary.org/obo/HP_0000001","obo_id":"HP:0000001","label":"All","ontology_name":"hp","is_defining_ontology":true}]},"page":{"number":0,"totalPages":1}}`))
		case strings.HasSuffix(r.URL.Path, "/terms/findByIdAndIsDefiningOntology"):
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"boom"}`))
		case strings.Contains(r.URL.Path, "/v2/ontologies/"):
			_, _ = w.Write([]byte(`{"iri":"http://purl.obolibrary.org/obo/HP_0000001"}`))
		default:
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer srv.Close()
	t.Setenv("EBI_OLS_BASE_URL", srv.URL)

	out := filepath.Join(t.TempDir(), "rows.json")
	oldArgs := os.Args
	defer func() { os.Args = oldArgs }()
	os.Args = []string{"ebi-ols-pp-cli", "resolve", "HP:0000001", "HP:0000002", "--json", "--no-cache", "--deliver", "file:" + out}

	err := Execute()
	if err == nil || ExitCode(err) != 5 {
		t.Fatalf("Execute() = %v (exit %d), want a partial-result error with exit 5", err, ExitCode(err))
	}
	data, rerr := os.ReadFile(out)
	if rerr != nil {
		t.Fatalf("--deliver file was not written: %v", rerr)
	}
	var env struct {
		Results []resolveResult `json:"results"`
	}
	var rows []resolveResult
	if json.Unmarshal(data, &env) == nil && len(env.Results) > 0 {
		rows = env.Results
	} else if uerr := json.Unmarshal(data, &rows); uerr != nil {
		t.Fatalf("delivered output is not JSON rows: %v\n%s", uerr, data)
	}
	if len(rows) != 2 {
		t.Fatalf("delivered %d rows, want 2:\n%s", len(rows), data)
	}
	if !rows[0].Found || rows[1].Error == "" {
		t.Fatalf("want row 1 found and row 2 carrying its error, got %+v", rows)
	}
}
