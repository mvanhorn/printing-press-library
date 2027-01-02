// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/maps/geo-api-gouv/internal/cliutil/testenv"
	"github.com/mvanhorn/printing-press-library/library/maps/geo-api-gouv/internal/store"
)

func TestSyncUserParamsScopeTheCheckpoint(t *testing.T) {
	filtered := &syncUserParams{flatGlobal: map[string]string{"codeDepartement": "35"}}
	if syncCheckpointScope("communes", false, filtered, nil, nil) == "" {
		t.Fatal("a --param filtered sync must record a non-empty scope key")
	}
	if got := syncCheckpointScope("communes", false, &syncUserParams{}, nil, nil); got != "" {
		t.Fatalf("an unfiltered sync must keep the unscoped key, got %q", got)
	}
}

// A sync filtered to one département records a scoped checkpoint, so
// audit-codes reports a code outside the filter as unverified, not unknown.
func TestFilteredSyncLeavesAuditUnverified(t *testing.T) {
	testenv.Isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/communes":
			if r.URL.Query().Get("codeDepartement") != "35" {
				t.Errorf("filter not sent: %s", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`[{"nom":"Rennes","code":"35238","codeDepartement":"35","population":230890}]`))
		case "/communes_associees_deleguees":
			_, _ = w.Write([]byte(`[]`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	t.Setenv("GEO_API_GOUV_BASE_URL", srv.URL)
	dbPath := filepath.Join(t.TempDir(), "data.db")

	run := func(args ...string) []byte {
		cmd := RootCmd()
		cmd.SetArgs(args)
		var out, errOut bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&errOut)
		if err := cmd.Execute(); err != nil {
			t.Fatalf("%v: %v\n%s", args, err, errOut.String())
		}
		return out.Bytes()
	}
	run("sync", "--resources", "communes,communes-associees-deleguees", "--param", "codeDepartement=35", "--db", dbPath, "--json")

	db, err := store.OpenWithContext(context.Background(), dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := geoMirrorComplete(context.Background(), db, "communes"); err != nil || ok {
		t.Fatalf("filtered sync must not be a complete mirror: ok=%v err=%v", ok, err)
	}
	db.Close()

	var res auditResult
	out := run("audit-codes", "35238", "75056", "--db", dbPath, "--json")
	if err := json.Unmarshal(out, &res); err != nil {
		t.Fatalf("audit-codes json: %v\n%s", err, out)
	}
	if len(res.Codes) != 2 || res.Codes[0].Status != "current" || res.Codes[1].Status != "unverified" || res.Summary.Unknown != 0 {
		t.Fatalf("75056 is outside the filter and must be unverified: %+v", res)
	}
}
