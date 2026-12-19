// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package mcp

import (
	"context"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/maps/nominatim/internal/cliutil/testenv"
	"github.com/mvanhorn/printing-press-library/library/maps/nominatim/internal/config"
)

// Typed MCP tools keep the response cache on for the public server (OSMF
// policy) unless the operator set NOMINATIM_NO_LOCAL_DATA=1.
func TestMCPClientHonorsNoLocalData(t *testing.T) {
	for _, tc := range []struct {
		env         string
		wantNoCache bool
	}{{"", false}, {"1", true}} {
		testenv.Isolate(t)
		t.Setenv("NOMINATIM_NO_LOCAL_DATA", tc.env)
		cfg := &config.Config{BaseURL: "https://nominatim.openstreetmap.org"}
		c, session, err := newMCPClientFromConfig(context.Background(), cfg)
		if err != nil {
			t.Fatalf("env=%q: %v", tc.env, err)
		}
		if session != nil {
			session.ZeroCredentials()
		}
		if c.NoCache != tc.wantNoCache {
			t.Fatalf("NOMINATIM_NO_LOCAL_DATA=%q: NoCache = %v, want %v", tc.env, c.NoCache, tc.wantNoCache)
		}
	}
}
