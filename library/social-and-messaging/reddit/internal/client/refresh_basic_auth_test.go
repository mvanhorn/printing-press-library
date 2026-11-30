// Copyright 2026 Mini and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-authored: Reddit's token endpoint requires HTTP Basic client auth on
// refresh, not form-field credentials.

package client

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/reddit/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/reddit/internal/cliutil/testenv"
	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/reddit/internal/config"
)

func TestRefreshUsesBasicClientAuth(t *testing.T) {
	for _, secret := range []string{"test-client-secret", ""} {
		t.Run(fmt.Sprintf("secret=%q", secret), func(t *testing.T) {
			var gotUser, gotPass, formSecret string
			var gotBasic bool
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotUser, gotPass, gotBasic = r.BasicAuth()
				_ = r.ParseForm()
				formSecret = r.PostForm.Get("client_secret")
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, `{"access_token":"fresh-token","expires_in":3600}`)
			}))
			defer srv.Close()

			restore, err := cliutil.SetHomeOverride("")
			if err != nil {
				t.Fatalf("reset home override: %v", err)
			}
			t.Cleanup(restore)
			home := testenv.Isolate(t, cliutil.ConfigDir, cliutil.DataDir, cliutil.StateDir, cliutil.CacheDir)
			t.Setenv("LOCALAPPDATA", filepath.Join(home, "localapp"))
			t.Setenv("APPDATA", filepath.Join(home, "appdata"))

			cfg := &config.Config{
				BaseURL:      srv.URL,
				TokenURL:     srv.URL + "/token",
				ClientID:     "test-client-id",
				ClientSecret: secret,
				AccessToken:  "stale-token",
				RefreshToken: "stale-refresh",
				TokenExpiry:  time.Now().Add(-time.Minute),
				Path:         filepath.Join(home, "config.toml"),
			}
			c := New(cfg, 5*time.Second, 0)
			c.HTTPClient = srv.Client()
			if err := c.refreshAccessToken(context.Background()); err != nil {
				t.Fatalf("refresh: %v", err)
			}
			if !gotBasic || gotUser != "test-client-id" || gotPass != secret {
				t.Fatalf("basic auth = (%v, %q, %q), want (true, test-client-id, %q)", gotBasic, gotUser, gotPass, secret)
			}
			if formSecret != "" {
				t.Fatalf("client_secret leaked into form body")
			}
		})
	}
}
