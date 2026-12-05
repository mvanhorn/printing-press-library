// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// cli-printing-press: novel-scaffold-test
// Novel command scaffold tests. Keep the wiring smoke test and add behavior cases as needed.

package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/health/monarch-initiative/internal/cliutil/testenv"
)

// TestNovelDossierHelpWires smoke-tests that the dossier command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelDossierHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"dossier", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("dossier --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "dossier"} {
		if !strings.Contains(help, want) {
			t.Fatalf("dossier --help missing %q in output:\n%s", want, help)
		}
	}
}

func TestNovelDossierExcludesNegatedAndExcludedFrequency(t *testing.T) {
	testenv.Isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v3/api/entity/MONDO:0007947":
			_ = json.NewEncoder(w).Encode(kgEntity{
				ID:       "MONDO:0007947",
				Category: "biolink:Disease",
				Name:     "Marfan syndrome",
			})
		case "/v3/api/entity/MONDO:0007947/" + kgCausalGene:
			_ = json.NewEncoder(w).Encode(kgAssocPage{
				Total: 2,
				Items: []kgAssoc{
					{Subject: "HGNC:3603", SubjectLabel: "FBN1", Object: "MONDO:0007947", PrimaryKnowledgeSource: "infores:omim"},
					{Subject: "HGNC:9999", SubjectLabel: "NEGATED_GENE", Object: "MONDO:0007947", Negated: true, PrimaryKnowledgeSource: "infores:omim"},
				},
			})
		case "/v3/api/entity/MONDO:0007947/" + kgDiseasePheno:
			_ = json.NewEncoder(w).Encode(kgAssocPage{
				Total: 4,
				Items: []kgAssoc{
					{Subject: "MONDO:0007947", Object: "HP:0001166", ObjectLabel: "", FrequencyQualifier: "HP:0040283", FrequencyQualifierLabel: "Occasional", PrimaryKnowledgeSource: "infores:orphanet"},
					{Subject: "MONDO:0007947", Object: "HP:0001166", ObjectLabel: "Arachnodactyly", FrequencyQualifier: "HP:0040281", FrequencyQualifierLabel: "Very frequent", PrimaryKnowledgeSource: "infores:hpoa"},
					{Subject: "MONDO:0007947", Object: "HP:0000002", ObjectLabel: "Negated feature", FrequencyQualifier: "HP:0040280", FrequencyQualifierLabel: "Obligate", Negated: true, PrimaryKnowledgeSource: "infores:hpoa"},
					{Subject: "MONDO:0007947", Object: "HP:0000003", ObjectLabel: "Excluded feature", FrequencyQualifier: "HP:0040285", FrequencyQualifierLabel: "Excluded", PrimaryKnowledgeSource: "infores:hpoa"},
				},
			})
		case "/v3/api/histopheno/MONDO:0007947":
			_, _ = w.Write([]byte(`{"items":[{"label":"Skeletal","count":1}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	t.Setenv("MONARCH_INITIATIVE_BASE_URL", srv.URL)

	cmd := RootCmd()
	cmd.SetArgs([]string{"dossier", "MONDO:0007947", "--json", "--no-cache"})
	var out, errBuf bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errBuf)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("dossier failed: %v (stderr: %s)", err, errBuf.String())
	}

	var got dossierResult
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal dossier output: %v\nraw: %s", err, out.String())
	}
	if got.Genes == nil || got.Genes.Total != 1 || len(got.Genes.Items) != 1 || got.Genes.Items[0].ID != "HGNC:3603" {
		t.Fatalf("causal_genes = %+v, want only HGNC:3603 (negated gene excluded)", got.Genes)
	}
	if got.Phenotypes == nil || got.Phenotypes.Total != 1 || len(got.Phenotypes.Items) != 1 {
		t.Fatalf("phenotypes = %+v, want 1 positive phenotype (negated and Excluded rows filtered)", got.Phenotypes)
	}
	p := got.Phenotypes.Items[0]
	if p.ID != "HP:0001166" || p.Label != "Arachnodactyly" || p.Frequency != "Very frequent" {
		t.Fatalf("phenotype item = %+v, want HP:0001166 / Arachnodactyly / Very frequent", p)
	}
	if len(p.Sources) != 2 {
		t.Fatalf("phenotype sources = %v, want 2 merged sources", p.Sources)
	}
}

func TestNovelDossierDryRunValidatesInputs(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"dossier", "MONDO:0007947", "--top", "0", "--dry-run", "--json"})
	var out, errBuf bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errBuf)
	if err := cmd.Execute(); err == nil {
		t.Fatalf("expected validation error for --top 0 --dry-run, got nil (stdout: %s)", out.String())
	}
}
