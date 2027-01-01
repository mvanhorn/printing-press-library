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

// TestNovelGenePanelHelpWires smoke-tests that the gene-panel command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelGenePanelHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"gene-panel", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("gene-panel --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "gene-panel"} {
		if !strings.Contains(help, want) {
			t.Fatalf("gene-panel --help missing %q in output:\n%s", want, help)
		}
	}
}

func TestNovelGenePanelExcludesNegatedAssociations(t *testing.T) {
	testenv.Isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v3/api/entity/MONDO:1":
			_ = json.NewEncoder(w).Encode(kgEntity{ID: "MONDO:1", Category: "biolink:Disease", Name: "D1"})
		case "/v3/api/entity/MONDO:1/" + kgCausalGene:
			_ = json.NewEncoder(w).Encode(kgAssocPage{
				Total: 2,
				Items: []kgAssoc{
					{Subject: "HGNC:3603", SubjectLabel: "FBN1", Object: "MONDO:1", PrimaryKnowledgeSource: "infores:omim"},
					{Subject: "HGNC:9999", SubjectLabel: "NEG1", Object: "MONDO:1", Negated: true, PrimaryKnowledgeSource: "infores:omim"},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	t.Setenv("MONARCH_INITIATIVE_BASE_URL", srv.URL)

	cmd := RootCmd()
	cmd.SetArgs([]string{"gene-panel", "MONDO:1", "--json", "--no-cache"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("gene-panel failed: %v", err)
	}
	var got genePanelResult
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(got.Genes) != 1 || got.Genes[0].Gene != "HGNC:3603" {
		t.Fatalf("genes = %+v, want only HGNC:3603 (negated association excluded)", got.Genes)
	}
}

func TestNovelGenePanelDryRunValidatesInputs(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"gene-panel", "not-a-curie", "--dry-run", "--json"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	if err := cmd.Execute(); err == nil {
		t.Fatalf("expected validation error for non-CURIE with --dry-run")
	}
}
