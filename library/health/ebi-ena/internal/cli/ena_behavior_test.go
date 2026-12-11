// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

// Behavior tests for the ENA novel commands and the patched top-level search,
// run against a fake ENA Portal API server.

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/health/ebi-ena/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/health/ebi-ena/internal/cliutil/testenv"
)

type fakeENA struct {
	mu       sync.Mutex
	requests []*http.Request
	handle   func(w http.ResponseWriter, r *http.Request)
}

func newFakeENA(t *testing.T, handle func(w http.ResponseWriter, r *http.Request)) *fakeENA {
	t.Helper()
	testenv.Isolate(t)
	// Dogfood mode disables client retries so 5xx cases stay fast.
	t.Setenv(cliutil.DogfoodEnvVar, "1")
	f := &fakeENA{handle: handle}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.requests = append(f.requests, r.Clone(r.Context()))
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		f.handle(w, r)
	}))
	t.Cleanup(srv.Close)
	t.Setenv("EBI_ENA_BASE_URL", srv.URL)
	return f
}

func (f *fakeENA) find(path string) *http.Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, r := range f.requests {
		if r.URL.Path == path {
			return r
		}
	}
	return nil
}

func runENA(t *testing.T, args ...string) (string, string, error) {
	t.Helper()
	cmd := RootCmd()
	cmd.SetArgs(append(args, "--no-cache"))
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	err := cmd.Execute()
	return out.String(), errOut.String(), err
}

func TestSearchLiveSendsResultType(t *testing.T) {
	f := newFakeENA(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("result") == "" {
			w.WriteHeader(400)
			_, _ = w.Write([]byte(`{"message":"result is required"}`))
			return
		}
		_, _ = w.Write([]byte(`[{"run_accession":"SRR1","description":"x"}]`))
	})
	out, _, err := runENA(t, "search", `study_accession="PRJNA1"`, "--data-source", "live", "--json")
	if err != nil {
		t.Fatalf("live search failed: %v", err)
	}
	if !strings.Contains(out, "SRR1") {
		t.Fatalf("live search output missing row: %s", out)
	}
	q := f.find("/search").URL.Query()
	if q.Get("result") != "read_run" || q.Get("format") != "json" {
		t.Fatalf("search params = %v, want result=read_run and format=json", q)
	}

	f2 := newFakeENA(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[{"study_accession":"PRJNA1"}]`))
	})
	if _, _, err := runENA(t, "search", `study_accession="PRJNA1"`, "--type", "study", "--data-source", "live", "--json"); err != nil {
		t.Fatalf("search --type study failed: %v", err)
	}
	if got := f2.find("/search").URL.Query().Get("result"); got != "study" {
		t.Fatalf("--type study sent result=%q, want study", got)
	}
}

func TestSearchAutoDoesNotSubstituteLocalOnServerError(t *testing.T) {
	newFakeENA(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(503)
		_, _ = w.Write([]byte(`{"message":"unavailable"}`))
	})
	out, _, err := runENA(t, "search", `study_accession="PRJNA1"`, "--json")
	if err == nil {
		t.Fatalf("a 503 for an ENA query must be an error, not a local FTS answer; got %s", out)
	}
	if strings.Contains(out, `"source": "local"`) {
		t.Fatalf("ENA failure was answered from local FTS: %s", out)
	}
}

func TestSearchAutoPlainWordsStayLocal(t *testing.T) {
	f := newFakeENA(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[]`))
	})
	if _, _, err := runENA(t, "search", "faecal microbiota", "--json"); err != nil {
		t.Fatalf("plain-word auto search should run locally: %v", err)
	}
	if r := f.find("/search"); r != nil {
		t.Fatalf("plain-word auto search called ENA: %s", r.URL)
	}
	for q, want := range map[string]bool{`study_accession="PRJNA1"`: true, "tax_tree(9606)": true, "read_count>=10": true, "faecal microbiota": false} {
		if got := isENAQuery(q); got != want {
			t.Errorf("isENAQuery(%q) = %v, want %v", q, got, want)
		}
	}
}

func TestSearchAutoDoesNotHideBadQuery(t *testing.T) {
	newFakeENA(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(400)
		_, _ = w.Write([]byte(`{"message":"Invalid query"}`))
	})
	if _, _, err := runENA(t, "search", `nope=`, "--json"); err == nil {
		t.Fatal("a 400 from ENA must surface as an error, not a silent local fallback")
	}
}

func TestFieldsCheckVocabFailureIsNotApproval(t *testing.T) {
	newFakeENA(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/searchFields":
			_, _ = w.Write([]byte(`[{"columnId":"library_strategy"}]`))
		case "/controlledVocab":
			w.WriteHeader(500)
			_, _ = w.Write([]byte(`{"message":"boom"}`))
		}
	})
	out, _, err := runENA(t, "fields", "check", "read_run", "--query", `library_strategy="RNA-Sq"`, "--json")
	if err == nil {
		t.Fatalf("vocab fetch failure must exit non-zero; output: %s", out)
	}
	if strings.Contains(out, `"valid": true`) {
		t.Fatalf("vocab fetch failure reported valid: %s", out)
	}
}

func TestFieldsCheckEmptyVocabIsFreeTextAndBadValueFails(t *testing.T) {
	newFakeENA(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/searchFields":
			_, _ = w.Write([]byte(`[{"columnId":"country"},{"columnId":"library_strategy"}]`))
		case "/controlledVocab":
			if r.URL.Query().Get("field") == "country" {
				_, _ = w.Write([]byte(`[]`))
				return
			}
			_, _ = w.Write([]byte(`[{"value":"RNA-Seq"},{"value":"WGS"}]`))
		}
	})
	if out, _, err := runENA(t, "fields", "check", "read_run", "--query", `country="Kenya"`, "--json"); err != nil {
		t.Fatalf("free-text field should pass: %v %s", err, out)
	}
	out, _, err := runENA(t, "fields", "check", "read_run", "--query", `library_strategy="RNA-Sq"`, "--json")
	if err == nil || !strings.Contains(out, "RNA-Seq") {
		t.Fatalf("bad vocab value should fail with a suggestion; err=%v out=%s", err, out)
	}
}

func TestRunsForSamplesheetKeepsUnpairedFastq(t *testing.T) {
	newFakeENA(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[{"run_accession":"SRR7","sample_accession":"SAMN1","library_layout":"PAIRED",
			"fastq_ftp":"ftp.sra.ebi.ac.uk/vol1/SRR7.fastq.gz;ftp.sra.ebi.ac.uk/vol1/SRR7_1.fastq.gz;ftp.sra.ebi.ac.uk/vol1/SRR7_2.fastq.gz",
			"fastq_md5":"a;b;c","fastq_bytes":"1;2;3"}]`))
	})
	out, errOut, err := runENA(t, "runs-for", "SRR7", "--as", "samplesheet")
	if err != nil {
		t.Fatalf("runs-for failed: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 3 {
		t.Fatalf("want header + paired row + unpaired row, got:\n%s", out)
	}
	if !strings.HasPrefix(lines[1], "SRR7,ftp://ftp.sra.ebi.ac.uk/vol1/SRR7_1.fastq.gz,ftp://ftp.sra.ebi.ac.uk/vol1/SRR7_2.fastq.gz,false") {
		t.Fatalf("paired row = %q", lines[1])
	}
	if lines[2] != "SRR7_unpaired,ftp://ftp.sra.ebi.ac.uk/vol1/SRR7.fastq.gz,,true" {
		t.Fatalf("unpaired row = %q", lines[2])
	}
	if !strings.Contains(errOut, "unsuffixed FASTQ") {
		t.Fatalf("expected a note about the extra row, stderr = %s", errOut)
	}
}

func TestTallyCountsBuckets(t *testing.T) {
	newFakeENA(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/controlledVocab":
			_, _ = w.Write([]byte(`[{"value":"PAIRED"},{"value":"SINGLE"}]`))
		case "/count":
			q := r.URL.Query().Get("query")
			n := "10"
			switch {
			case strings.Contains(q, `"PAIRED"`):
				n = "7"
			case strings.Contains(q, `"SINGLE"`):
				n = "2"
			}
			_, _ = w.Write([]byte(`{"count":"` + n + `"}`))
		}
	})
	out, _, err := runENA(t, "tally", "read_run", "--by", "library_layout", "--json")
	if err != nil {
		t.Fatalf("tally failed: %v", err)
	}
	var v tallyView
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("tally output not JSON: %v\n%s", err, out)
	}
	if v.Total != 10 || v.Unmatched != 1 || !v.Complete || len(v.Buckets) != 2 || v.Buckets[0].Value != "PAIRED" {
		t.Fatalf("tally view = %+v", v)
	}
}

func TestResolveFindsAndMisses(t *testing.T) {
	f := newFakeENA(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Query().Get("query"), "SRR1") {
			_, _ = w.Write([]byte(`[{"run_accession":"SRR1553610"}]`))
			return
		}
		_, _ = w.Write([]byte(`[]`))
	})
	out, _, err := runENA(t, "resolve", "SRR1553610", "--json")
	if err != nil || !strings.Contains(out, `"found": true`) {
		t.Fatalf("resolve hit: err=%v out=%s", err, out)
	}
	if got := f.find("/search").URL.Query().Get("result"); got != "read_run" {
		t.Fatalf("resolve sent result=%q", got)
	}
	if _, _, err := runENA(t, "resolve", "ERR9999999", "--json"); err == nil {
		t.Fatal("resolve of a missing accession should exit non-zero")
	}
}

func TestAuditFillRates(t *testing.T) {
	newFakeENA(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/count":
			_, _ = w.Write([]byte(`{"count":"2"}`))
		case "/search":
			_, _ = w.Write([]byte(`[{"run_accession":"SRR1","country":"Kenya"},{"run_accession":"SRR2","country":""}]`))
		}
	})
	out, _, err := runENA(t, "audit", "PRJNA1", "--result", "read_run", "--fields", "country", "--json")
	if err != nil {
		t.Fatalf("audit failed: %v", err)
	}
	var v auditView
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("audit output not JSON: %v\n%s", err, out)
	}
	if v.RowsScanned != 2 || len(v.Fields) != 1 || v.Fields[0].FillRate != 0.5 || len(v.Fields[0].Missing) != 1 || v.Fields[0].Missing[0] != "SRR2" {
		t.Fatalf("audit view = %+v", v)
	}
}

func TestNovelCommandsRefuseLocalAndValidateBeforeDryRun(t *testing.T) {
	f := newFakeENA(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[]`))
	})
	for _, args := range [][]string{
		{"resolve", "SRR1553610", "--data-source", "local"},
		{"tally", "read_run", "--by", "library_layout", "--data-source", "local"},
		{"runs-for", "SRR1553610", "--data-source", "local"},
		{"audit", "PRJNA1", "--data-source", "local"},
		{"fields", "check", "read_run", "--fields", "run_accession", "--data-source", "local"},
	} {
		if _, _, err := runENA(t, args...); err == nil {
			t.Errorf("%v: live-only command accepted --data-source local", args)
		}
	}
	if r := f.find("/search"); r != nil {
		t.Errorf("--data-source local reached the network: %s", r.URL)
	}
	for _, args := range [][]string{
		{"runs-for", "SRR1", "--as", "bogus", "--dry-run"},
		{"tally", "read_run", "--by", "bad field", "--dry-run"},
		{"audit", "SRR1553610", "--dry-run"},
	} {
		if _, _, err := runENA(t, args...); err == nil {
			t.Errorf("%v: invalid input passed --dry-run", args)
		}
	}
}
