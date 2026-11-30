package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/client"
	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/config"
	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/snapshots"
	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/vista"
	"github.com/spf13/cobra"
)

func TestVistaSnapshotCaptureMockPreservesScopedHistoryAndMirror(t *testing.T) {
	var calls atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != "POST" || r.URL.Path != "/v2/profiles/search" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.Error(w, "bad route", 400)
			return
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			return
		}
		if body["q"] != "Acme" {
			t.Errorf("filter dropped: %#v", body)
		}
		w.Header().Set("Content-Type", "application/json")
		if offset, _ := body["offset"].(float64); offset > 0 {
			fmt.Fprint(w, `{"ok":true,"data":[]}`)
			return
		}
		fmt.Fprint(w, `{"ok":true,"data":[{"id":12345,"name":"Acme Brand","status":"ok"}]}`)
	}))
	defer srv.Close()
	c, authScope := newVistaSnapshotMockClient(t, srv.URL)
	op, ok := vista.Lookup("profilesSearch")
	if !ok {
		t.Fatal("catalog missing profilesSearch")
	}
	path := filepath.Join(t.TempDir(), "mirror.db")
	result, err := captureVistaSnapshot(context.Background(), c, op, map[string]any{"q": "Acme"}, 5, path, authScope)
	if err != nil {
		t.Fatal(err)
	}
	if !result.Complete || result.Observed != 1 || result.Stored != 1 || result.ID < 1 || calls.Load() != 2 {
		t.Fatalf("wrong capture result=%#v calls=%d", result, calls.Load())
	}
	db, err := snapshots.OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	snap, err := db.Get(context.Background(), result.ID)
	if err != nil {
		t.Fatal(err)
	}
	if snap.Operation != "profilesSearch" || snap.Scope["q"] != "Acme" || snap.Rows[0]["name"] != "Acme Brand" {
		t.Fatalf("scope/row corruption: %#v", snap)
	}
	if snap.Meta["auth_scope"] != authScope {
		t.Fatalf("missing account scope: %#v", snap.Meta)
	}
	if _, ok := snap.Scope["offset"]; ok {
		t.Fatal("pagination key leaked into scope")
	}
	// Prove the generic store used by search/query contains the same real id.
	query := newVistaQuery(&rootFlags{asJSON: true})
	var out bytes.Buffer
	query.SetOut(&out)
	query.SetArgs([]string{"SELECT resource_type,id FROM resources WHERE resource_type='profiles'", "--db", path})
	if err := query.Execute(); err != nil {
		t.Fatal(err)
	}
	var rows []map[string]any
	if err := json.Unmarshal(out.Bytes(), &rows); err != nil {
		t.Fatalf("query JSON=%q err=%v", out.String(), err)
	}
	if len(rows) != 1 || rows[0]["id"] != "12345" {
		t.Fatalf("generic mirror mismatch: %#v", rows)
	}
}

func TestVistaSnapshotRepeatedProfileServerStopsAfterTwoCalls(t *testing.T) {
	var calls atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"ok":true,"data":[{"id":12345,"name":"Brand A","status":"ok"},{"id":12346,"name":"Brand B","status":"warning"},{"id":12347,"name":"Brand C","status":"ok"}]}`)
	}))
	defer srv.Close()
	c, authScope := newVistaSnapshotMockClient(t, srv.URL)
	op, ok := vista.Lookup("profilesSearch")
	if !ok {
		t.Fatal("catalog missing profilesSearch")
	}
	path := filepath.Join(t.TempDir(), "mirror.db")
	result, err := captureVistaSnapshot(context.Background(), c, op, map[string]any{}, 5, path, authScope)
	if err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 || result.Complete || result.Observed != 3 || result.Stored != 3 {
		t.Fatalf("calls=%d result=%#v; want2,partial,3unchangedrows", calls.Load(), result)
	}
	if result.Meta["repeated_page"] != true || !strings.Contains(fmt.Sprint(result.Meta["completeness_reason"]), "repeated") {
		t.Fatalf("missing explicit repetition reason: %#v", result.Meta)
	}
	db, err := snapshots.OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	snap, err := db.Get(context.Background(), result.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Rows) != 3 || snap.Rows[0]["name"] != "Brand A" || snap.Rows[1]["status"] != "warning" || snap.Rows[2]["name"] != "Brand C" {
		t.Fatalf("repeated server changed records: %#v", snap.Rows)
	}
}

func TestVistaSnapshotDryRunAndEmptyListDoNotCreateMirror(t *testing.T) {
	for _, kind := range []string{"capture", "list"} {
		t.Run(kind, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "absent.db")
			flags := &rootFlags{asJSON: true, dryRun: kind == "capture"}
			var cmd *cobra.Command
			if kind == "capture" {
				cmd = newVistaSnapshotCapture(flags, &path)
			} else {
				cmd = newVistaSnapshotList(flags, &path)
			}
			var out, hints bytes.Buffer
			cmd.SetOut(&out)
			cmd.SetErr(&hints)
			if err := cmd.Execute(); err != nil {
				t.Fatal(err)
			}
			if !json.Valid(out.Bytes()) {
				t.Fatalf("not JSON: %q", out.String())
			}
			if kind == "list" && strings.TrimSpace(out.String()) != "[]" {
				t.Fatalf("missing mirror should produce [], got %s", out.String())
			}
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Fatalf("read/dry-run created mirror: %v", err)
			}
		})
	}
}

func TestVistaSyncRejectsUnsafeOrUnselectedInputsBeforeNetwork(t *testing.T) {
	cases := [][]string{
		{"--resources", "postsDelete"},
		{"--resources", "profiles", "--resource-param", "inbox:has_replies=false"},
		{"--resources", "inbox"},
		{"--resources", "profiles", "--since", "7d"},
		{"--resources", "profiles", "--max-pages", "0"},
		{"--resources", "unknownResource"},
	}
	for _, args := range cases {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "absent.db")
			cmd := newVistaSyncCmd(&rootFlags{asJSON: true})
			cmd.SetArgs(append(args, "--db", path))
			cmd.SetOut(&bytes.Buffer{})
			cmd.SetErr(&bytes.Buffer{})
			err := cmd.Execute()
			if err == nil || ExitCode(err) != 2 {
				t.Fatalf("expected usage error before auth/network, got %v", err)
			}
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Fatalf("invalid input created mirror: %v", err)
			}
		})
	}
}

func TestVistaSyncParameterParsingAndResourceSelection(t *testing.T) {
	cases := []struct {
		raw, key string
		want     any
	}{{"profile_id=[12345]", "profile_id", []any{json.Number("12345")}}, {"has_replies=false", "has_replies", false}, {"dateFrom=2026-11-02", "dateFrom", "2026-11-02"}, {"q=summer=sale", "q", "summer=sale"}}
	for _, tt := range cases {
		t.Run(tt.raw, func(t *testing.T) {
			key, value, err := parseVistaSyncParam(tt.raw)
			if err != nil || key != tt.key {
				t.Fatalf("key=%q err=%v", key, err)
			}
			a, _ := json.Marshal(value)
			b, _ := json.Marshal(tt.want)
			if !bytes.Equal(a, b) {
				t.Fatalf("value=%s want %s", a, b)
			}
		})
	}
	for _, resource := range []string{"profiles", "posts", "inbox", "projects", "profile-groups", "profilesSearch"} {
		if op, ok := vistaSyncOperation(resource); !ok || !op.ReadOnly {
			t.Fatalf("no safe read for %s: %#v", resource, op)
		}
	}
	if _, _, err := parseVistaSyncParam("no-equals"); err == nil {
		t.Fatal("malformed parameter accepted")
	}
}

func newVistaSnapshotMockClient(t *testing.T, baseURL string) (*client.Client, string) {
	t.Helper()
	t.Setenv("VISTA_SOCIAL_API_KEY", "")
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := vista.SaveCredentials(path, &vista.Credentials{AccessToken: "synthetic-snapshot-token", ClientID: "public", SessionID: strings.Repeat("a", 32), Expiry: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	scope, err := vista.ScopeKey(path)
	if err != nil {
		t.Fatal(err)
	}
	return client.New(&config.Config{BaseURL: baseURL, Path: path}, 10*time.Second, 0), scope
}
