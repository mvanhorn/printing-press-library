// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package mcp

import (
	"strings"
	"testing"
)

// ChEMBL's /<resource>/set/{ids} endpoints are batch GET reads. They must not
// be treated as writes, or chembl_read refuses them and read-only MCP mode
// blocks them entirely.
func TestChEMBLBatchSetEndpointsAreReads(t *testing.T) {
	want := map[string]bool{"activity.set": false, "assay.set": false, "drug.set": false, "molecule.set": false, "target.set": false}
	for i := range codeOrchEndpoints {
		ep := &codeOrchEndpoints[i]
		if !strings.HasSuffix(ep.ID, ".set") {
			continue
		}
		want[ep.ID] = true
		if ep.Method != "GET" || ep.Mutating || ep.NeedsConfirm {
			t.Errorf("%s: method=%s mutating=%v needsConfirm=%v, want plain GET read", ep.ID, ep.Method, ep.Mutating, ep.NeedsConfirm)
		}
		for _, env := range []string{"", "1"} {
			t.Setenv("CHEMBL_MCP_READ_ONLY", env)
			if codeOrchRefuseForReadOnlySwitch(ep, ep.Method, false) {
				t.Errorf("%s: refused by read tool with CHEMBL_MCP_READ_ONLY=%q", ep.ID, env)
			}
		}
	}
	for id, seen := range want {
		if !seen {
			t.Errorf("batch endpoint %s missing from codeOrchEndpoints", id)
		}
	}
}
