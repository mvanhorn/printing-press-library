// Copyright 2026 Cathryn Lavery and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func driftTestFlags(t *testing.T, handler http.HandlerFunc) *rootFlags {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("MERCURY_CONFIG", filepath.Join(t.TempDir(), "config.toml"))

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	t.Setenv("MERCURY_BASE_URL", server.URL+"/api/v1")
	t.Setenv("MERCURY_BEARER_AUTH", "test-token")

	return &rootFlags{asJSON: true, noCache: true, dataSource: "live"}
}
