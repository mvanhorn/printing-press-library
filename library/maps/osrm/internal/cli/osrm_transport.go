// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"path/filepath"

	"github.com/mvanhorn/printing-press-library/library/maps/osrm/internal/client"
	"github.com/mvanhorn/printing-press-library/library/maps/osrm/internal/cliutil"
)

// Pace demo-server requests across processes, not just within one. Every
// client goes through ApplyClientHooks: CLI commands, the MCP server's own
// clients, and the CLI children its mirrored tools spawn, so all of them share
// one 1 req/s budget for router.project-osrm.org.
func init() {
	registerClientHook(func(c *client.Client) error {
		if c.HTTPClient == nil {
			return nil
		}
		dir, err := cliutil.CacheDir()
		if err != nil {
			return nil
		}
		c.HTTPClient.Transport = client.NewDemoPacer(c.HTTPClient.Transport, filepath.Join(dir, "policy"))
		return nil
	})
}
