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
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/health/monarch-initiative/internal/cliutil/testenv"
)

// TestNovelDifferentialHelpWires smoke-tests that the differential command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelDifferentialHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"differential", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("differential --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "differential"} {
		if !strings.Contains(help, want) {
			t.Fatalf("differential --help missing %q in output:\n%s", want, help)
		}
	}
}

func TestNovelDifferentialExcludesNegatedCausalGenes(t *testing.T) {
	testenv.Isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasPrefix(r.URL.Path, "/v3/api/semsim/search/"):
			_, _ = w.Write([]byte(`[{"subject":{"id":"MONDO:0007947","name":"Marfan syndrome"},"score":12.5,"similarity":{"object_best_matches":{"HP:0001166":{"match_source":"HP:0001166","match_source_label":"Arachnodactyly","match_target":"HP:0001166","match_target_label":"Arachnodactyly","score":12.5}}}}]`))
		case r.URL.Path == "/v3/api/entity/MONDO:0007947/"+kgCausalGene:
			_ = json.NewEncoder(w).Encode(kgAssocPage{
				Total: 2,
				Items: []kgAssoc{
					{Subject: "HGNC:3603", SubjectLabel: "FBN1", Object: "MONDO:0007947"},
					{Subject: "HGNC:9999", SubjectLabel: "NEG1", Object: "MONDO:0007947", Negated: true},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	t.Setenv("MONARCH_INITIATIVE_BASE_URL", srv.URL)

	cmd := RootCmd()
	cmd.SetArgs([]string{"differential", "HP:0001166", "--top", "1", "--json", "--no-cache"})
	var out, errBuf bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errBuf)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("differential failed: %v (stderr: %s)", err, errBuf.String())
	}
	var got differentialResult
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(got.Results) != 1 || got.Results[0].GeneCount != 1 || len(got.Results[0].CausalGenes) != 1 || got.Results[0].CausalGenes[0] != "FBN1" {
		t.Fatalf("results = %+v, want only FBN1 (negated gene excluded)", got.Results)
	}
}

func TestNovelDifferentialDryRunValidatesInputs(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"differential", "HP:0001166", "--genes", "-1", "--dry-run", "--json"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	if err := cmd.Execute(); err == nil {
		t.Fatalf("expected validation error for --genes -1 --dry-run")
	}
}

func TestNovelDifferentialKeepsCausalGenesTruncatedInAgentMode(t *testing.T) {
	testenv.Isolate(t)
	hits := make([]map[string]any, 0, 10)
	for i := 1; i <= 10; i++ {
		hits = append(hits, map[string]any{
			"subject": map[string]any{
				"id":   fmt.Sprintf("MONDO:%07d", i),
				"name": fmt.Sprintf("Disease %d", i),
			},
			"score": float64(20 - i),
			"similarity": map[string]any{
				"object_best_matches": map[string]any{
					"HP:0001166": map[string]any{
						"match_source":       "HP:0001166",
						"match_source_label": "Arachnodactyly",
						"match_target":       "HP:0001166",
						"match_target_label": "Arachnodactyly",
						"score":              12.0,
					},
				},
			},
		})
	}
	cappedItems := make([]kgAssoc, 0, kgMaxPageSize)
	for i := 1; i <= kgMaxPageSize; i++ {
		cappedItems = append(cappedItems, kgAssoc{
			Subject:      fmt.Sprintf("HGNC:%d", i),
			SubjectLabel: fmt.Sprintf("GENE%d", i),
			Object:       "MONDO:0000001",
		})
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasPrefix(r.URL.Path, "/v3/api/semsim/search/"):
			_ = json.NewEncoder(w).Encode(hits)
		case r.URL.Path == "/v3/api/entity/MONDO:0000001/"+kgCausalGene:
			_ = json.NewEncoder(w).Encode(kgAssocPage{Total: kgMaxPageSize + 100, Items: cappedItems})
		case strings.HasPrefix(r.URL.Path, "/v3/api/entity/MONDO:") && strings.HasSuffix(r.URL.Path, "/"+kgCausalGene):
			id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/v3/api/entity/"), "/"+kgCausalGene)
			_ = json.NewEncoder(w).Encode(kgAssocPage{
				Total: 1,
				Items: []kgAssoc{{Subject: "HGNC:1", SubjectLabel: "FBN1", Object: id}},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	t.Setenv("MONARCH_INITIATIVE_BASE_URL", srv.URL)

	cmd := RootCmd()
	cmd.SetArgs([]string{"differential", "HP:0001166", "--top", "10", "--agent", "--no-cache"})
	var out, errBuf bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errBuf)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("differential --agent failed: %v (stderr: %s)", err, errBuf.String())
	}

	var env struct {
		Results struct {
			Results []map[string]any `json:"results"`
		} `json:"results"`
	}
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatalf("unmarshal agent output: %v\nraw: %s", err, out.String())
	}
	if len(env.Results.Results) != 10 {
		t.Fatalf("got %d results, want 10", len(env.Results.Results))
	}
	first := env.Results.Results[0]
	trunc, ok := first["causal_genes_truncated"].(bool)
	if !ok || !trunc {
		t.Fatalf("first candidate missing causal_genes_truncated=true in --agent output: %+v", first)
	}
	second := env.Results.Results[1]
	trunc2, ok2 := second["causal_genes_truncated"].(bool)
	if !ok2 || trunc2 {
		t.Fatalf("second candidate causal_genes_truncated = (%v, ok=%v), want (false, ok=true)", trunc2, ok2)
	}

	// Human output must also warn on stderr for the capped candidate.
	hcmd := RootCmd()
	hcmd.SetArgs([]string{"differential", "HP:0001166", "--top", "10", "--human-friendly", "--no-cache"})
	var hout, herr bytes.Buffer
	hcmd.SetOut(&hout)
	hcmd.SetErr(&herr)
	if err := hcmd.Execute(); err != nil {
		t.Fatalf("differential --human-friendly failed: %v", err)
	}
	if !strings.Contains(herr.String(), "warning: causal gene list truncated at 500 association rows for MONDO:0000001") {
		t.Fatalf("human stderr = %q, want truncation warning for MONDO:0000001", herr.String())
	}
}
