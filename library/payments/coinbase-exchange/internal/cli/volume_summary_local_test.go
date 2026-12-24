// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Regression: products volume-summary --data-source local must read the rows
// that sync stores under products-volume-summary.
func TestVolumeSummaryLocalReadsSyncedRows(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/products/volume-summary":
			_, _ = w.Write([]byte(`[{"id":"BTC-USD","display_name":"BTC-USD","spot_volume_24hour":"123.4"},{"id":"ETH-USD","display_name":"ETH-USD","spot_volume_24hour":"56.7"}]`))
		default:
			_, _ = w.Write([]byte(`[]`))
		}
	}))
	defer srv.Close()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("COINBASE_EXCHANGE_BASE_URL", srv.URL)

	run := func(args ...string) (string, error) {
		root := RootCmd()
		var out, errb bytes.Buffer
		root.SetOut(&out)
		root.SetErr(&errb)
		root.SetArgs(args)
		err := root.Execute()
		return out.String() + errb.String(), err
	}
	if out, err := run("sync", "--resources", "products-volume-summary", "--json"); err != nil {
		t.Fatalf("sync failed: %v\n%s", err, out)
	}
	out, err := run("products", "volume-summary", "--data-source", "local", "--json")
	if err != nil {
		t.Fatalf("local read failed: %v\n%s", err, out)
	}
	start := strings.Index(out, "{")
	var env struct {
		Meta    map[string]any   `json:"meta"`
		Results []map[string]any `json:"results"`
	}
	if start < 0 || json.NewDecoder(strings.NewReader(out[start:])).Decode(&env) != nil {
		t.Fatalf("unexpected output: %s", out)
	}
	if env.Meta["source"] != "local" || len(env.Results) != 2 {
		t.Fatalf("want 2 local rows, got meta=%v rows=%d\n%s", env.Meta, len(env.Results), out)
	}
}
