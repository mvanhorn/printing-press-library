// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/health/chembl/internal/cliutil/testenv"
)

func TestExportAssayClassUnwrapsAndPaginatesChEMBLPages(t *testing.T) {
	testenv.Isolate(t)

	var offsets []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/assay_class" {
			http.NotFound(w, r)
			return
		}
		offsetStr := r.URL.Query().Get("offset")
		offsets = append(offsets, offsetStr)
		offset, _ := strconv.Atoi(offsetStr)

		const total = 22
		const pageSize = 20
		rows := make([]map[string]any, 0)
		for i := offset; i < offset+pageSize && i < total; i++ {
			rows = append(rows, map[string]any{
				"assay_class_id": i + 1,
				"l1":             "In vivo",
				"l2":             "Class " + strconv.Itoa(i+1),
			})
		}
		var next any
		if offset+len(rows) < total {
			next = "/chembl/api/data/assay_class?limit=20&offset=" + strconv.Itoa(offset+pageSize)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"assay_classifications": rows,
			"page_meta": map[string]any{
				"limit":       pageSize,
				"next":        next,
				"offset":      offset,
				"previous":    nil,
				"total_count": total,
			},
		})
	}))
	defer srv.Close()
	t.Setenv("CHEMBL_BASE_URL", srv.URL)

	cmd := RootCmd()
	cmd.SetArgs([]string{"export", "assay-class", "--format", "jsonl", "--no-cache"})
	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("export assay-class failed: %v\nstderr: %s", err, stderr.String())
	}

	if len(offsets) != 2 || offsets[0] != "0" || offsets[1] != "20" {
		t.Fatalf("expected 2 pages with offsets [0 20], got %v", offsets)
	}

	lines := strings.Split(strings.TrimSpace(stdout.String()), "\n")
	if len(lines) != 22 {
		t.Fatalf("want 22 JSONL records, got %d:\n%s", len(lines), stdout.String())
	}
	var first, last map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &first); err != nil {
		t.Fatalf("invalid first JSONL line: %v", err)
	}
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &last); err != nil {
		t.Fatalf("invalid last JSONL line: %v", err)
	}
	if _, hasMeta := first["page_meta"]; hasMeta {
		t.Fatalf("exported record wrapped raw ChEMBL page envelope: %v", first)
	}
	if first["assay_class_id"] != float64(1) || last["assay_class_id"] != float64(22) {
		t.Fatalf("unexpected first/last assay_class_id: first=%v last=%v", first["assay_class_id"], last["assay_class_id"])
	}
}

func TestExtractResourcePageAcceptsChEMBLPageMetaFallback(t *testing.T) {
	raw := json.RawMessage(`{"assay_classifications":[{"assay_class_id":1}],"page_meta":{"limit":20,"offset":0,"total_count":1}}`)
	items, _, _ := extractResourcePage(raw, resourceReadConfig{paginationType: "offset", cursorParam: "offset", limitParam: "limit", pageSize: 20})
	if len(items) != 1 {
		t.Fatalf("fallback extraction should ignore sibling page_meta and return 1 item, got %d", len(items))
	}
}

func TestSyncAssayClassResponsePathAndPageMeta(t *testing.T) {
	paths := responsePathForResource("assay-class", "/assay_class")
	if len(paths) != 1 || paths[0] != "assay_classifications" {
		t.Fatalf("responsePathForResource(assay-class) = %v, want [assay_classifications]", paths)
	}
	if !pageEnvelopeMetadataKeys["page_meta"] {
		t.Fatalf("pageEnvelopeMetadataKeys missing page_meta")
	}
}
