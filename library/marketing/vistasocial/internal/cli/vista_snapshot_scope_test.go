package cli

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/client"
	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/config"
	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/vista"
)

type vistaSnapshotRoundTripFunc func(*http.Request) (*http.Response, error)

func (f vistaSnapshotRoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func emptyVistaSnapshotResponse(r *http.Request) *http.Response {
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"ok":true,"data":[]}`)), Request: r}
}

func TestVistaSnapshotAbortsOAuthScopeChangesWithoutCreatingMirror(t *testing.T) {
	for _, stage := range []string{"before-fetch", "after-fetch"} {
		t.Run(stage, func(t *testing.T) {
			c, scope := newVistaSnapshotMockClient(t, "https://snapshot.invalid")
			changed := func() {
				if err := vista.SaveCredentials(c.Config.Path, &vista.Credentials{AccessToken: "different-synthetic-token", ClientID: "public", SessionID: strings.Repeat("b", 32), Expiry: time.Now().Add(time.Hour)}); err != nil {
					t.Fatal(err)
				}
			}
			calls := 0
			c.HTTPClient.Transport = vistaSnapshotRoundTripFunc(func(r *http.Request) (*http.Response, error) {
				calls++
				if stage == "after-fetch" {
					changed()
				}
				return emptyVistaSnapshotResponse(r), nil
			})
			if stage == "before-fetch" {
				changed()
			}
			path := filepath.Join(t.TempDir(), "must-not-exist.db")
			op, _ := vista.Lookup("profilesSearch")
			_, err := captureVistaSnapshot(context.Background(), c, op, map[string]any{}, 1, path, scope)
			if err == nil {
				t.Fatal("changed login was saved under the old scope")
			}
			expected := 0
			if stage == "after-fetch" {
				expected = 1
			}
			if calls != expected {
				t.Fatalf("mock transport calls=%d want%d", calls, expected)
			}
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Fatal("scope mismatch created a snapshot/mirror database")
			}
		})
	}
}

func writeVistaSnapshotRESTConfig(t *testing.T, path, key string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("social_api_key = \""+key+"\"\n"), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestVistaSnapshotRejectsBoundRESTClientFromOtherScope(t *testing.T) {
	t.Setenv("VISTA_SOCIAL_API_KEY", "")
	path := filepath.Join(t.TempDir(), "config.toml")
	writeVistaSnapshotRESTConfig(t, path, "synthetic-rest-a")
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	cfg.BaseURL = "https://snapshot.invalid"
	c := client.New(cfg, time.Second, 0)
	// A command may retain client A while a subsequent scope lookup sees B.
	writeVistaSnapshotRESTConfig(t, path, "synthetic-rest-b")
	scopeB, err := vista.ScopeKey(path)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	c.HTTPClient.Transport = vistaSnapshotRoundTripFunc(func(r *http.Request) (*http.Response, error) { calls++; return emptyVistaSnapshotResponse(r), nil })
	db := filepath.Join(t.TempDir(), "must-not-exist.db")
	op, _ := vista.Lookup("profilesSearch")
	_, err = captureVistaSnapshot(context.Background(), c, op, map[string]any{}, 1, db, scopeB)
	if err == nil || calls != 0 {
		t.Fatalf("immutable client A used scope B: err=%v calls=%d", err, calls)
	}
	if _, err := os.Stat(db); !os.IsNotExist(err) {
		t.Fatal("bound REST mismatch created snapshot/mirror")
	}
}

func TestVistaSnapshotAbortsRESTChangeAfterResponse(t *testing.T) {
	t.Setenv("VISTA_SOCIAL_API_KEY", "")
	path := filepath.Join(t.TempDir(), "config.toml")
	writeVistaSnapshotRESTConfig(t, path, "synthetic-rest-a")
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	cfg.BaseURL = "https://snapshot.invalid"
	c := client.New(cfg, time.Second, 0)
	scope, err := vista.ScopeKey(path)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	c.HTTPClient.Transport = vistaSnapshotRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		writeVistaSnapshotRESTConfig(t, path, "synthetic-rest-b")
		return emptyVistaSnapshotResponse(r), nil
	})
	db := filepath.Join(t.TempDir(), "must-not-exist.db")
	op, _ := vista.Lookup("profilesSearch")
	_, err = captureVistaSnapshot(context.Background(), c, op, map[string]any{}, 1, db, scope)
	if err == nil || calls != 1 {
		t.Fatalf("REST change survived persistence check: err=%v calls=%d", err, calls)
	}
	if _, err := os.Stat(db); !os.IsNotExist(err) {
		t.Fatal("REST change created snapshot/mirror")
	}
}

func TestVistaSnapshotBoundRESTScopeMatchesStableCapture(t *testing.T) {
	t.Setenv("VISTA_SOCIAL_API_KEY", "")
	path := filepath.Join(t.TempDir(), "config.toml")
	writeVistaSnapshotRESTConfig(t, path, "synthetic-rest-stable")
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	cfg.BaseURL = "https://snapshot.invalid"
	c := client.New(cfg, time.Second, 0)
	scope, err := vista.ScopeKey(path)
	if err != nil {
		t.Fatal(err)
	}
	c.HTTPClient.Transport = vistaSnapshotRoundTripFunc(func(r *http.Request) (*http.Response, error) { return emptyVistaSnapshotResponse(r), nil })
	db := filepath.Join(t.TempDir(), "mirror.db")
	op, _ := vista.Lookup("profilesSearch")
	result, err := captureVistaSnapshot(context.Background(), c, op, map[string]any{}, 1, db, scope)
	if err != nil || result.ID == 0 || result.Meta["auth_scope"] != scope {
		t.Fatalf("stable REST capture rejected: result=%#v err=%v", result, err)
	}
}
