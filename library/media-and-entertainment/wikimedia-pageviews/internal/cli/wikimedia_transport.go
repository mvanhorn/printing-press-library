// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"os"
	"path/filepath"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/wikimedia-pageviews/internal/client"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/wikimedia-pageviews/internal/cliutil"
)

// Pace wikimedia.org requests across processes, not just within one. Every
// client goes through ApplyClientHooks: CLI commands (including the
// multi-request novel commands such as health-report and breakdown), the MCP
// server's own clients, and the CLI children its mirrored tools spawn.
func init() {
	registerClientHook(func(c *client.Client) error {
		if c.HTTPClient == nil {
			return nil
		}
		dir, err := cliutil.CacheDir()
		if err != nil {
			dir = filepath.Join(os.TempDir(), "wikimedia-pageviews-pp-cli")
		}
		c.HTTPClient.Transport = client.NewWikimediaPacer(c.HTTPClient.Transport, filepath.Join(dir, "policy"))
		return nil
	})
}
