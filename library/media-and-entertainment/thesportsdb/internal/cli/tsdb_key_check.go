// Copyright 2026 surgeongg and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"fmt"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/thesportsdb/internal/client"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/thesportsdb/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/thesportsdb/internal/config"
)

// The API key is placed in the URL path, so a key with '/', '?' or '#' would
// change which URL is called. Refuse such keys before any request.
func init() {
	registerClientHook(func(c *client.Client) error {
		// The verify harness uses a placeholder key; there is no real URL to protect.
		if c == nil || c.Config == nil || cliutil.IsVerifyEnv() {
			return nil
		}
		key := c.Config.PremiumKey()
		for _, r := range key {
			if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r == '-' || r == '_') {
				return configErr(fmt.Errorf("%s must contain only letters, digits, '-' and '_'", config.FreeKeyEnvVar))
			}
		}
		return nil
	})
}
