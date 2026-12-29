// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/rijksmuseum/internal/cliutil/testenv"
)

// A record is saved under its full PID, so the numeric ID that fetched it must
// also find it again.
func TestEntityReadsBackTheRecordItSaved(t *testing.T) {
	testenv.Isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"https://id.rijksmuseum.nl/200107928","type":"HumanMadeObject"}`))
	}))
	defer srv.Close()
	t.Setenv("RIJKSMUSEUM_BASE_URL", srv.URL)

	run := func(args ...string) (string, error) {
		cmd := RootCmd()
		cmd.SetArgs(append([]string{"entity", "200107928", "--json"}, args...))
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&bytes.Buffer{})
		err := cmd.Execute()
		return out.String(), err
	}
	if _, err := run(); err != nil {
		t.Fatalf("live read: %v", err)
	}
	out, err := run("--data-source", "local")
	if err != nil {
		t.Fatalf("local read: %v", err)
	}
	if !strings.Contains(out, "https://id.rijksmuseum.nl/200107928") || !strings.Contains(out, `"local"`) {
		t.Fatalf("local read did not return the saved record:\n%s", out)
	}
	// Automatic fallback uses the same lookup once the API is gone.
	srv.Close()
	if out, err = run("--no-cache"); err != nil || !strings.Contains(out, "https://id.rijksmuseum.nl/200107928") {
		t.Fatalf("fallback read: %v\n%s", err, out)
	}
}
