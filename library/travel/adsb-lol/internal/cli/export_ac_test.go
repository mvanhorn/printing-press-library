// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/travel/adsb-lol/internal/cliutil/testenv"
	"github.com/mvanhorn/printing-press-library/library/travel/adsb-lol/internal/store"
)

func TestExportExtractsV2AircraftArrayAndHonorsLimit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v2/mil", "/v2/ladd", "/v2/pia":
			_, _ = w.Write([]byte(`{
				"ac": [
					{"hex": "4ca87c", "flight": "BAW123  ", "r": "G-KELS", "t": "B738"},
					{"hex": "ae1234", "flight": "RCH01   ", "r": "08-8190", "t": "C17"}
				],
				"ctime": 1730000000000,
				"msg": "No error",
				"now": 1730000000123,
				"ptime": 4,
				"total": 2
			}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	for _, resource := range []string{"military", "ladd", "pia"} {
		t.Run(resource+"_jsonl_all", func(t *testing.T) {
			testenv.Isolate(t)
			t.Setenv("ADSB_LOL_BASE_URL", srv.URL)
			cmd := RootCmd()
			var out, errBuf bytes.Buffer
			cmd.SetOut(&out)
			cmd.SetErr(&errBuf)
			cmd.SetArgs([]string{"export", resource, "--format", "jsonl", "--no-cache", "--no-learn"})
			if err := cmd.Execute(); err != nil {
				t.Fatalf("export %s failed: %v (stderr=%s)", resource, err, errBuf.String())
			}
			lines := strings.Split(strings.TrimSpace(out.String()), "\n")
			if len(lines) != 2 {
				t.Fatalf("export %s lines = %d, want 2:\n%s", resource, len(lines), out.String())
			}
			var first map[string]any
			if err := json.Unmarshal([]byte(lines[0]), &first); err != nil {
				t.Fatalf("line 0 invalid JSON: %v", err)
			}
			if first["hex"] != "4ca87c" {
				t.Fatalf("line 0 hex = %v, want 4ca87c (got wrapper? %s)", first["hex"], lines[0])
			}
			if _, hasAC := first["ac"]; hasAC {
				t.Fatalf("line 0 should be an aircraft object, not envelope wrapper: %s", lines[0])
			}
		})

		t.Run(resource+"_jsonl_limit_1", func(t *testing.T) {
			testenv.Isolate(t)
			t.Setenv("ADSB_LOL_BASE_URL", srv.URL)
			cmd := RootCmd()
			var out, errBuf bytes.Buffer
			cmd.SetOut(&out)
			cmd.SetErr(&errBuf)
			cmd.SetArgs([]string{"export", resource, "--format", "jsonl", "--limit", "1", "--no-cache", "--no-learn"})
			if err := cmd.Execute(); err != nil {
				t.Fatalf("export %s --limit 1 failed: %v (stderr=%s)", resource, err, errBuf.String())
			}
			lines := strings.Split(strings.TrimSpace(out.String()), "\n")
			if len(lines) != 1 {
				t.Fatalf("export %s --limit 1 lines = %d, want 1:\n%s", resource, len(lines), out.String())
			}
			var item map[string]any
			if err := json.Unmarshal([]byte(lines[0]), &item); err != nil {
				t.Fatalf("invalid JSON: %v", err)
			}
			if item["hex"] != "4ca87c" {
				t.Fatalf("hex = %v, want 4ca87c", item["hex"])
			}
		})

		t.Run(resource+"_json_limit_1", func(t *testing.T) {
			testenv.Isolate(t)
			t.Setenv("ADSB_LOL_BASE_URL", srv.URL)
			cmd := RootCmd()
			var out, errBuf bytes.Buffer
			cmd.SetOut(&out)
			cmd.SetErr(&errBuf)
			cmd.SetArgs([]string{"export", resource, "--format", "json", "--limit", "1", "--no-cache", "--no-learn"})
			if err := cmd.Execute(); err != nil {
				t.Fatalf("export %s --format json --limit 1 failed: %v", resource, err)
			}
			var items []map[string]any
			if err := json.Unmarshal(out.Bytes(), &items); err != nil {
				t.Fatalf("invalid JSON array: %v\n%s", err, out.String())
			}
			if len(items) != 1 || items[0]["hex"] != "4ca87c" {
				t.Fatalf("items = %+v, want 1 aircraft with hex 4ca87c", items)
			}
		})
	}
}

func TestExportEmptyV2AircraftArrayWritesNoWrapper(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ac":[],"ctime":1730000000000,"msg":"No error","now":1730000000123,"ptime":1,"total":0}`))
	}))
	defer srv.Close()

	testenv.Isolate(t)
	t.Setenv("ADSB_LOL_BASE_URL", srv.URL)
	cmd := RootCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"export", "ladd", "--format", "jsonl", "--no-cache", "--no-learn"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("export empty ladd failed: %v", err)
	}
	if strings.TrimSpace(out.String()) != "" {
		t.Fatalf("expected empty JSONL for empty ac array, got:\n%s", out.String())
	}

	cmdJSON := RootCmd()
	var outJSON bytes.Buffer
	cmdJSON.SetOut(&outJSON)
	cmdJSON.SetArgs([]string{"export", "ladd", "--format", "json", "--no-cache", "--no-learn"})
	if err := cmdJSON.Execute(); err != nil {
		t.Fatalf("export empty ladd json failed: %v", err)
	}
	var arr []any
	if err := json.Unmarshal(outJSON.Bytes(), &arr); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, outJSON.String())
	}
	if len(arr) != 0 {
		t.Fatalf("expected empty JSON array, got %d items: %s", len(arr), outJSON.String())
	}
}

func TestSyncHandlesV2AircraftAndEmptyAC(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v2/mil":
			_, _ = w.Write([]byte(`{"ac":[{"hex":"ae1234","flight":"RCH01","t":"C17","dbFlags":1}],"ctime":1730000000000,"msg":"No error","now":1730000000123,"ptime":2,"total":1}`))
		case "/v2/ladd", "/v2/pia":
			_, _ = w.Write([]byte(`{"ac":[],"ctime":1730000000000,"msg":"No error","now":1730000000123,"ptime":1,"total":0}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	testenv.Isolate(t)
	t.Setenv("ADSB_LOL_BASE_URL", srv.URL)
	cmd := RootCmd()
	var out, errBuf bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errBuf)
	cmd.SetArgs([]string{"sync", "--resources", "military,ladd,pia", "--concurrency", "1", "--strict", "--no-learn"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("sync with empty ladd/pia ac failed: %v\nout=%s\nerr=%s", err, out.String(), errBuf.String())
	}

	db, err := store.OpenReadOnly(defaultDBPath("adsb-lol-pp-cli"))
	if err != nil {
		t.Fatalf("open synced store: %v", err)
	}
	defer db.Close()
	milCount, err := db.Count("military")
	if err != nil || milCount != 1 {
		t.Fatalf("military count = %d, err = %v, want 1", milCount, err)
	}
	piaCount, err := db.Count("pia")
	if err != nil || piaCount != 0 {
		t.Fatalf("pia count = %d, err = %v, want 0", piaCount, err)
	}
}
