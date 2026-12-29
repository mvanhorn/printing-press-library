// Copyright 2026 Ricardo Batista and contributors. Licensed under Apache-2.0. See LICENSE.
// PATCH(google-infinite-scroll-is-hand-wired-until-the-spec-lists-it): tests for the infiniteScroll body field.

package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/marketing/cloro/internal/cliutil/testenv"
)

// runGoogle runs the google command against a stub server and returns the
// request body that the server got.
func runGoogle(t *testing.T, args ...string) map[string]any {
	t.Helper()
	testenv.Isolate(t)
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"success":true,"result":{"organicResults":[]}}`)
	}))
	defer srv.Close()
	t.Setenv("CLORO_BASE_URL", srv.URL)
	t.Setenv("CLORO_API_KEY", "test-key")

	cmd := RootCmd()
	cmd.SetArgs(append([]string{"google"}, args...))
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("google error = %v\nstderr: %s", err, errOut.String())
	}
	return gotBody
}

// TestGoogleSendsInfiniteScroll checks that --infinite-scroll goes in the body
// as infiniteScroll, with the phone device and the page count.
func TestGoogleSendsInfiniteScroll(t *testing.T) {
	body := runGoogle(t, "--query", "best laptops for programming", "--country", "US",
		"--device", "mobile", "--pages", "6", "--infinite-scroll", "--json")
	if body["infiniteScroll"] != true {
		t.Errorf("body = %v, want infiniteScroll=true", body)
	}
	if body["device"] != "mobile" || body["pages"] != float64(6) {
		t.Errorf("body = %v, want device=mobile and pages=6", body)
	}
}

// TestGoogleOmitsInfiniteScrollByDefault checks that the body has no
// infiniteScroll when the flag is not set.
func TestGoogleOmitsInfiniteScrollByDefault(t *testing.T) {
	body := runGoogle(t, "--query", "best laptops for programming", "--country", "US", "--json")
	if _, ok := body["infiniteScroll"]; ok {
		t.Errorf("body = %v, infiniteScroll must not be sent when the flag is not set", body)
	}
}
