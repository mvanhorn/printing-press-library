// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"path/filepath"

	"github.com/mvanhorn/printing-press-library/library/maps/nominatim/internal/client"
	"github.com/mvanhorn/printing-press-library/library/maps/nominatim/internal/cliutil"
)

// Pace public-server requests across processes, not just within one, so back
// to back CLI runs (shell loops, agents, the MCP server) stay under the OSMF
// limit of 1 request per second.
func init() {
	registerClientHook(func(c *client.Client) error {
		if c.HTTPClient == nil {
			return nil
		}
		dir, err := cliutil.CacheDir()
		if err != nil {
			return nil
		}
		c.HTTPClient.Transport = client.NewPublicPacer(c.HTTPClient.Transport, filepath.Join(dir, "policy"))
		return nil
	})
}
