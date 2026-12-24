// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// cli-printing-press: novel-scaffold-test
// Novel command scaffold tests. Keep the wiring smoke test and add behavior cases as needed.

package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/health/monarch-initiative/internal/cliutil/testenv"
)

// TestNovelExplainMatchHelpWires smoke-tests that the explain-match command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelExplainMatchHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"explain-match", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("explain-match --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "explain-match"} {
		if !strings.Contains(help, want) {
			t.Fatalf("explain-match --help missing %q in output:\n%s", want, help)
		}
	}
}

func serveAssocSlice(w http.ResponseWriter, r *http.Request, total int, all []kgAssoc) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	if limit <= 0 {
		limit = len(all)
	}
	end := offset + limit
	if end > len(all) {
		end = len(all)
	}
	items := []kgAssoc{}
	if offset < len(all) {
		items = all[offset:end]
	}
	_ = json.NewEncoder(w).Encode(kgAssocPage{Total: total, Items: items})
}

func TestNovelExplainMatchMergesStrongestFrequencyBeforeCap(t *testing.T) {
	testenv.Isolate(t)
	// Build 205 distinct phenotypes where HP:0009999 arrives first with weak/empty
	// frequency, followed by 204 Occasional terms, and finally HP:0009999 again
	// with Obligate frequency. Merging strongest frequency before sorting must
	// keep HP:0009999 inside the 200-term cap and list it first as Obligate.
	rows := []kgAssoc{
		{Subject: "MONDO:1", Object: "HP:0009999", ObjectLabel: "", FrequencyQualifier: "HP:0040284", FrequencyQualifierLabel: "Very rare"},
	}
	for i := 1; i <= 204; i++ {
		rows = append(rows, kgAssoc{
			Subject:                 "MONDO:1",
			Object:                  fmt.Sprintf("HP:%07d", i),
			ObjectLabel:             fmt.Sprintf("Feature %d", i),
			FrequencyQualifier:      "HP:0040283",
			FrequencyQualifierLabel: "Occasional",
		})
	}
	rows = append(rows, kgAssoc{
		Subject:                 "MONDO:1",
		Object:                  "HP:0009999",
		ObjectLabel:             "Hallmark sign",
		FrequencyQualifier:      "HP:0040280",
		FrequencyQualifierLabel: "Obligate",
	})

	var comparedObjects string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/v3/api/entity/MONDO:1":
			_ = json.NewEncoder(w).Encode(kgEntity{ID: "MONDO:1", Category: "biolink:Disease", Name: "Test disease"})
		case r.URL.Path == "/v3/api/entity/MONDO:1/"+kgDiseasePheno:
			serveAssocSlice(w, r, len(rows), rows)
		case strings.HasPrefix(r.URL.Path, "/v3/api/semsim/compare/"):
			parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/v3/api/semsim/compare/"), "/")
			if len(parts) == 2 {
				comparedObjects = parts[1]
			}
			_ = json.NewEncoder(w).Encode(semsimCompareResult{
				SubjectBestMatches: map[string]semsimBestMatch{
					"HP:0000001": {MatchSource: "HP:0000001", MatchSourceLabel: "Feature 1", MatchTarget: "HP:0000001", MatchTargetLabel: "Feature 1", Score: 15.0},
				},
				ObjectBestMatches: map[string]semsimBestMatch{
					"HP:0000001": {MatchSource: "HP:0000001", MatchTarget: "HP:0000001", Score: 15.0},
				},
				AverageScore: 15.0,
				BestScore:    15.0,
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	t.Setenv("MONARCH_INITIATIVE_BASE_URL", srv.URL)

	cmd := RootCmd()
	cmd.SetArgs([]string{"explain-match", "MONDO:1", "--patient", "HP:0000001", "--limit", "5", "--json", "--no-cache"})
	var out, errBuf bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errBuf)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("explain-match failed: %v (stderr: %s)", err, errBuf.String())
	}

	if !strings.HasPrefix(comparedObjects, "HP:0009999,") {
		t.Fatalf("expected HP:0009999 to be first compared object after strongest-frequency merge, got prefix %q", comparedObjects[:min(40, len(comparedObjects))])
	}
	var got explainResult
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal explain-match output: %v\nraw: %s", err, out.String())
	}
	if !got.Truncated || !got.DiseaseTruncated || got.PatientTruncated {
		t.Fatalf("truncation flags = {truncated:%v disease:%v patient:%v}, want {true true false}", got.Truncated, got.DiseaseTruncated, got.PatientTruncated)
	}
	if len(got.MissingFeatures) == 0 {
		t.Fatalf("expected missing features, got none")
	}
	first := got.MissingFeatures[0]
	if first.Term != "HP:0009999" || first.Label != "Hallmark sign" || first.Frequency != "Obligate" {
		t.Fatalf("first missing feature = %+v, want HP:0009999 / Hallmark sign / Obligate", first)
	}
}

func TestNovelExplainMatchTracksPatientDiseaseTruncation(t *testing.T) {
	testenv.Isolate(t)

	// Target MONDO:1 has 2 phenotypes (not truncated).
	targetRows := []kgAssoc{
		{Subject: "MONDO:1", Object: "HP:0000001", ObjectLabel: "Pheno 1", FrequencyQualifier: "HP:0040280", FrequencyQualifierLabel: "Obligate"},
		{Subject: "MONDO:1", Object: "HP:0000002", ObjectLabel: "Pheno 2", FrequencyQualifier: "HP:0040281", FrequencyQualifierLabel: "Very frequent"},
	}

	// Patient MONDO:2 has 250 distinct phenotypes (> maxCompareTerms=200), and
	// Patient MONDO:3 has 250 association rows covering only 120 distinct phenotypes
	// (no truncation once we fetch up to 1000 rows instead of stopping at 200).
	// Patient MONDO:4 reports total=1200 (> maxExplainAssocRows=1000 fetch cap).
	patientRows250 := make([]kgAssoc, 0, 250)
	for i := 1; i <= 250; i++ {
		patientRows250 = append(patientRows250, kgAssoc{
			Subject:                 "MONDO:2",
			Object:                  fmt.Sprintf("HP:%07d", i),
			ObjectLabel:             fmt.Sprintf("P %d", i),
			FrequencyQualifier:      "HP:0040282",
			FrequencyQualifierLabel: "Frequent",
		})
	}
	patientRowsDup := make([]kgAssoc, 0, 250)
	for i := 1; i <= 120; i++ {
		patientRowsDup = append(patientRowsDup, kgAssoc{Subject: "MONDO:3", Object: fmt.Sprintf("HP:%07d", i), ObjectLabel: fmt.Sprintf("P %d", i)})
	}
	for i := 1; i <= 130; i++ {
		patientRowsDup = append(patientRowsDup, kgAssoc{Subject: "MONDO:3", Object: fmt.Sprintf("HP:%07d", (i%120)+1), ObjectLabel: "dup"})
	}
	patientRows1200 := make([]kgAssoc, 0, 1000)
	for i := 1; i <= 1000; i++ {
		patientRows1200 = append(patientRows1200, kgAssoc{Subject: "MONDO:4", Object: fmt.Sprintf("HP:%07d", (i%50)+1), ObjectLabel: "P"})
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/v3/api/entity/MONDO:1":
			_ = json.NewEncoder(w).Encode(kgEntity{ID: "MONDO:1", Category: "biolink:Disease", Name: "Target"})
		case r.URL.Path == "/v3/api/entity/MONDO:2":
			_ = json.NewEncoder(w).Encode(kgEntity{ID: "MONDO:2", Category: "biolink:Disease", Name: "Large patient"})
		case r.URL.Path == "/v3/api/entity/MONDO:3":
			_ = json.NewEncoder(w).Encode(kgEntity{ID: "MONDO:3", Category: "biolink:Disease", Name: "Dup patient"})
		case r.URL.Path == "/v3/api/entity/MONDO:4":
			_ = json.NewEncoder(w).Encode(kgEntity{ID: "MONDO:4", Category: "biolink:Disease", Name: "Huge patient"})
		case r.URL.Path == "/v3/api/entity/MONDO:1/"+kgDiseasePheno:
			serveAssocSlice(w, r, len(targetRows), targetRows)
		case r.URL.Path == "/v3/api/entity/MONDO:2/"+kgDiseasePheno:
			serveAssocSlice(w, r, len(patientRows250), patientRows250)
		case r.URL.Path == "/v3/api/entity/MONDO:3/"+kgDiseasePheno:
			serveAssocSlice(w, r, len(patientRowsDup), patientRowsDup)
		case r.URL.Path == "/v3/api/entity/MONDO:4/"+kgDiseasePheno:
			serveAssocSlice(w, r, 1200, patientRows1200)
		case strings.HasPrefix(r.URL.Path, "/v3/api/semsim/compare/"):
			_ = json.NewEncoder(w).Encode(semsimCompareResult{
				SubjectBestMatches: map[string]semsimBestMatch{
					"HP:0000001": {MatchSource: "HP:0000001", MatchTarget: "HP:0000001", Score: 12.0},
				},
				ObjectBestMatches: map[string]semsimBestMatch{
					"HP:0000001": {MatchSource: "HP:0000001", MatchTarget: "HP:0000001", Score: 12.0},
				},
				AverageScore: 10.0,
				BestScore:    12.0,
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	t.Setenv("MONARCH_INITIATIVE_BASE_URL", srv.URL)

	t.Run("patient disease over 200 distinct phenotypes sets patient_truncated and warns", func(t *testing.T) {
		cmd := RootCmd()
		cmd.SetArgs([]string{"explain-match", "MONDO:1", "--patient", "MONDO:2", "--json", "--no-cache"})
		var out, errBuf bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&errBuf)
		if err := cmd.Execute(); err != nil {
			t.Fatalf("explain-match failed: %v", err)
		}
		var got explainResult
		if err := json.Unmarshal(out.Bytes(), &got); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if !got.Truncated || got.DiseaseTruncated || !got.PatientTruncated {
			t.Fatalf("flags = {truncated:%v disease:%v patient:%v}, want {true false true}", got.Truncated, got.DiseaseTruncated, got.PatientTruncated)
		}
		if got.PatientDisease != "MONDO:2" || got.PatientTermsTotal != 250 || got.PatientComparedTerms != 200 {
			t.Fatalf("patient counts = {disease:%q total:%d compared:%d}, want MONDO:2 / 250 / 200", got.PatientDisease, got.PatientTermsTotal, got.PatientComparedTerms)
		}
		if len(got.Warnings) == 0 || !strings.Contains(got.Warnings[0], "MONDO:2") {
			t.Fatalf("warnings = %v, want patient profile MONDO:2 truncation warning", got.Warnings)
		}

		// Human mode must also emit the patient-side warning to stderr.
		hcmd := RootCmd()
		hcmd.SetArgs([]string{"explain-match", "MONDO:1", "--patient", "MONDO:2", "--human-friendly", "--no-cache"})
		var hout, herr bytes.Buffer
		hcmd.SetOut(&hout)
		hcmd.SetErr(&herr)
		if err := hcmd.Execute(); err != nil {
			t.Fatalf("human explain-match failed: %v", err)
		}
		if !strings.Contains(herr.String(), "warning: patient profile MONDO:2 truncated") {
			t.Fatalf("human stderr = %q, want patient profile truncation warning", herr.String())
		}
	})

	t.Run("patient disease with 250 duplicate rows but 120 distinct phenotypes is not truncated", func(t *testing.T) {
		cmd := RootCmd()
		cmd.SetArgs([]string{"explain-match", "MONDO:1", "--patient", "MONDO:3", "--json", "--no-cache"})
		var out bytes.Buffer
		cmd.SetOut(&out)
		if err := cmd.Execute(); err != nil {
			t.Fatalf("explain-match failed: %v", err)
		}
		var got explainResult
		if err := json.Unmarshal(out.Bytes(), &got); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if got.Truncated || got.PatientTruncated || got.PatientTermsTotal != 120 || got.PatientComparedTerms != 120 {
			t.Fatalf("got {truncated:%v patient_trunc:%v total:%d compared:%d}, want {false false 120 120}", got.Truncated, got.PatientTruncated, got.PatientTermsTotal, got.PatientComparedTerms)
		}
	})

	t.Run("patient disease exceeding 1000-row fetch cap sets patient_truncated even with <200 distinct terms", func(t *testing.T) {
		cmd := RootCmd()
		cmd.SetArgs([]string{"explain-match", "MONDO:1", "--patient", "MONDO:4", "--agent", "--no-cache"})
		var out bytes.Buffer
		cmd.SetOut(&out)
		if err := cmd.Execute(); err != nil {
			t.Fatalf("explain-match --agent failed: %v", err)
		}
		var env struct {
			Results explainResult `json:"results"`
		}
		if err := json.Unmarshal(out.Bytes(), &env); err != nil {
			t.Fatalf("unmarshal agent output: %v\nraw: %s", err, out.String())
		}
		if !env.Results.PatientTruncated || !env.Results.Truncated || len(env.Results.Warnings) == 0 || !strings.Contains(env.Results.Warnings[0], "1000 of 1200 association rows") {
			t.Fatalf("agent results missing patient fetch-cap warning: %+v", env.Results)
		}
	})
}

func TestNovelExplainMatchDryRunValidatesInputs(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"explain-match", "MONDO:1", "--patient", "HP:1", "--min-score", "-1", "--dry-run", "--json"})
	var out, errBuf bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errBuf)
	if err := cmd.Execute(); err == nil {
		t.Fatalf("expected validation error for negative --min-score with --dry-run")
	}
}
