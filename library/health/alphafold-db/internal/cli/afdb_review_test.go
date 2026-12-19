// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/health/alphafold-db/internal/cliutil/testenv"
)

// fakeAFDB serves /prediction/P00520 with one model and 404s every other accession.
func fakeAFDB(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/prediction/P00520" {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `[{"modelEntityId":"AF-P00520-F1","uniprotAccession":"P00520","gene":"Abl1","globalMetricValue":71.25,"fractionPlddtVeryHigh":0.42,"latestVersion":6,"allVersions":[1,2,3,4,5,6],"cifUrl":"https://alphafold.ebi.ac.uk/files/AF-P00520-F1-model_v6.cif"}]`)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func runAgent(t *testing.T, srv *httptest.Server, args ...string) map[string]any {
	t.Helper()
	testenv.Isolate(t)
	t.Setenv("ALPHAFOLD_DB_BASE_URL", srv.URL)
	cmd := RootCmd()
	cmd.SetArgs(append(args, "--agent"))
	var out, errb bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errb)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("%v: %v\nstderr: %s", args, err, errb.String())
	}
	var env map[string]any
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatalf("decode %q: %v", out.String(), err)
	}
	return env
}

// findRow walks the agent envelope for the results row whose accession matches.
func findRow(v any, acc string) map[string]any {
	switch x := v.(type) {
	case map[string]any:
		if x["accession"] == acc && x["status"] != nil {
			return x
		}
		for _, c := range x {
			if r := findRow(c, acc); r != nil {
				return r
			}
		}
	case []any:
		for _, c := range x {
			if r := findRow(c, acc); r != nil {
				return r
			}
		}
	}
	return nil
}

func TestBatchAgentKeepsSparseModelFields(t *testing.T) {
	srv := fakeAFDB(t)
	env := runAgent(t, srv, "batch", "P00520", "Q5VSL9", "P04637")
	row := findRow(env, "P00520")
	if row == nil {
		t.Fatalf("found row missing from agent output: %v", env)
	}
	for _, k := range []string{"model_id", "latest_version", "mean_plddt", "cif_url", "gene"} {
		if _, ok := row[k]; !ok {
			t.Errorf("batch --agent dropped %q from the found row: %v", k, row)
		}
	}
	if row["cif_url"] != "https://alphafold.ebi.ac.uk/files/AF-P00520-F1-model_v6.cif" {
		t.Errorf("cif_url = %v", row["cif_url"])
	}
}

func TestVersionCheckAgentKeepsSparseVersionFields(t *testing.T) {
	srv := fakeAFDB(t)
	env := runAgent(t, srv, "version-check", "P00520", "Q5VSL9", "P04637", "--pin", "4")
	row := findRow(env, "P00520")
	if row == nil {
		t.Fatalf("found row missing from agent output: %v", env)
	}
	for _, k := range []string{"model_id", "latest_version", "all_versions", "pinned_cif_file", "latest_cif_url"} {
		if _, ok := row[k]; !ok {
			t.Errorf("version-check --agent dropped %q from the found row: %v", k, row)
		}
	}
	if !strings.Contains(fmt.Sprint(row["pinned_cif_file"]), "v4") {
		t.Errorf("pinned_cif_file = %v, want the v4 file name", row["pinned_cif_file"])
	}
}

func TestPinRedirectsToOriginRefusesOtherHosts(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "not alphafold")
	}))
	defer other.Close()
	files := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/files/offsite.cif":
			http.Redirect(w, r, other.URL+"/x.cif", http.StatusFound)
		case "/files/moved.cif":
			http.Redirect(w, r, "/files/real.cif", http.StatusFound)
		default:
			fmt.Fprint(w, "data_AF")
		}
	}))
	defer files.Close()

	hc := &http.Client{}
	pinRedirectsToOrigin(hc, files.URL+"/files/offsite.cif")
	if _, err := hc.Get(files.URL + "/files/offsite.cif"); err == nil || !strings.Contains(err.Error(), "refusing redirect") {
		t.Fatalf("offsite redirect err = %v, want refusal", err)
	}

	hc = &http.Client{}
	pinRedirectsToOrigin(hc, files.URL+"/files/moved.cif")
	resp, err := hc.Get(files.URL + "/files/moved.cif")
	if err != nil {
		t.Fatalf("same-origin redirect refused: %v", err)
	}
	resp.Body.Close()
	if resp.Request.URL.Path != "/files/real.cif" {
		t.Fatalf("final path = %s", resp.Request.URL.Path)
	}
}
