// Copyright 2026 surgeongg and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/thesportsdb/internal/client"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/thesportsdb/internal/pace"
)

// Space requests to TheSportsDB across all processes of this CLI so scripts
// that call it in a loop stay inside the per-minute limit.
func init() {
	registerClientHook(func(c *client.Client) error {
		if c == nil || c.HTTPClient == nil {
			return nil
		}
		gap := pace.FreeGap
		if c.Config != nil && c.Config.PremiumKey() != "" {
			gap = pace.PremiumGap
		}
		// THESPORTSDB_MIN_GAP (for example 6s) sets a longer gap for long batch runs.
		if v := strings.TrimSpace(os.Getenv("THESPORTSDB_MIN_GAP")); v != "" {
			d, err := time.ParseDuration(v)
			if err != nil || d < 0 {
				return configErr(fmt.Errorf("THESPORTSDB_MIN_GAP %q is not a duration like 6s", v))
			}
			if d > gap {
				gap = d
			}
		}
		base := c.HTTPClient.Transport
		if base == nil {
			base = http.DefaultTransport
		}
		c.HTTPClient.Transport = &pace.Transport{Base: base, Gap: gap, StatePath: pace.DefaultStatePath()}
		return nil
	})
}
