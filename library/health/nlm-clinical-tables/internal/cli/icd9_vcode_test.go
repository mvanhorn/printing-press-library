// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/health/nlm-clinical-tables/internal/cliutil/testenv"
)

// fakeICD9Server answers ICD-9 diagnosis searches with a V09.2 row and every
// other table with an empty result, recording each request.
func fakeICD9Server(t *testing.T) (*httptest.Server, func() []*http.Request) {
	t.Helper()
	var mu sync.Mutex
	var reqs []*http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		reqs = append(reqs, r.Clone(r.Context()))
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(r.URL.Path, "/icd9cm_dx/") {
			_, _ = w.Write([]byte(`[1,["V092"],null,[["V09.2","Pedestrian injured in traffic accident"]]]`))
			return
		}
		_, _ = w.Write([]byte(`[0,[],null,[]]`))
	}))
	t.Cleanup(srv.Close)
	return srv, func() []*http.Request {
		mu.Lock()
		defer mu.Unlock()
		return append([]*http.Request(nil), reqs...)
	}
}

func runRoot(t *testing.T, args ...string) (string, error) {
	t.Helper()
	cmd := RootCmd()
	cmd.SetArgs(args)
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	err := cmd.Execute()
	return out.String(), err
}

func TestIdentifyDottedICD9VCode(t *testing.T) {
	testenv.Isolate(t)
	srv, requests := fakeICD9Server(t)
	t.Setenv("NLM_CLINICAL_TABLES_BASE_URL", srv.URL)
	out, err := runRoot(t, "identify", "V09.2", "--json")
	if err != nil {
		t.Fatalf("identify V09.2: %v\n%s", err, out)
	}
	if !strings.Contains(out, `"icd9cm-dx"`) || !strings.Contains(out, "Pedestrian injured") {
		t.Fatalf("identify V09.2 did not match the ICD-9 table:\n%s", out)
	}
	sawICD9 := false
	for _, r := range requests() {
		if strings.Contains(r.URL.Path, "/icd9cm_dx/") && strings.Contains(r.URL.Query().Get("q"), `code_dotted:"V09.2"`) {
			sawICD9 = true
		}
	}
	if !sawICD9 {
		t.Fatal("identify V09.2 never ran an exact ICD-9 code_dotted lookup")
	}
}

func TestCrosswalkDottedICD9VCodeUsesCodeMode(t *testing.T) {
	testenv.Isolate(t)
	srv, requests := fakeICD9Server(t)
	t.Setenv("NLM_CLINICAL_TABLES_BASE_URL", srv.URL)
	out, err := runRoot(t, "crosswalk", "V09.2", "--json")
	if err != nil && !strings.Contains(out, "V09.2") {
		t.Fatalf("crosswalk V09.2: %v\n%s", err, out)
	}
	if !strings.Contains(out, `"mode"`) || strings.Contains(out, `"mode": "term"`) || strings.Contains(out, `"mode":"term"`) {
		t.Fatalf("crosswalk V09.2 should not run in term mode:\n%s", out)
	}
	sawExact := false
	for _, r := range requests() {
		q := r.URL.Query()
		if strings.Contains(r.URL.Path, "/conditions/") && q.Get("sf") == "term_icd9_code" && strings.Contains(q.Get("q"), `term_icd9_code:"V09.2"`) {
			sawExact = true
		}
	}
	if !sawExact {
		t.Fatal("crosswalk V09.2 did not run an exact term_icd9_code lookup")
	}
}
