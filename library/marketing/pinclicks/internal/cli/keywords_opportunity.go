// Copyright 2026 ElizabethcStone and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source auto

package cli

import (
	"fmt"
	"github.com/mvanhorn/printing-press-library/library/marketing/pinclicks/internal/client"
	"github.com/mvanhorn/printing-press-library/library/marketing/pinclicks/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/marketing/pinclicks/internal/store"
	"github.com/spf13/cobra"
	"strings"
	"time"
)

func newNovelKeywordsOpportunityCmd(flags *rootFlags) *cobra.Command {
	var refresh bool
	var maxLive int
	cmd := &cobra.Command{Use: "opportunity <keyword>...", Short: "Rank candidate keywords by search volume against how strong their current top pins are.", Example: "  pinclicks-pp-cli keywords opportunity 'self care' 'self care routine' --agent", Long: "Compute opportunity as search_volume / (1 + median top-pin saves). Formula: search_volume / (1 + median top-pin saves).", Annotations: map[string]string{"pp:no-error-path-probe": "true", "mcp:read-only": "true", "pp:data-source": "auto", "pp:happy-args": "keywords=self care,self care routine"}, RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 && !flags.dryRun && cmd.Flags().NFlag() == 0 && cmd.InheritedFlags().NFlag() == 0 {
			return cmd.Help()
		}
		if dryRunOK(flags) {
			return writeDryRun(cmd.OutOrStdout(), flags, "keywords opportunity")
		}
		if len(args) == 0 {
			return usageErr(fmt.Errorf("at least one keyword is required"))
		}
		ctx := cmd.Context()
		var c *client.Client
		db, e := openStoreForRead(ctx, "pinclicks-pp-cli")
		if e != nil {
			return e
		}
		if db != nil {
			defer db.Close()
		}
		capLive := maxLive
		if cliutil.IsDogfoodEnv() && capLive > 2 {
			capLive = 2
		}
		if maxLive < 0 {
			return usageErr(fmt.Errorf("--max-live must be non-negative"))
		}
		live := 0
		rows := make([]map[string]any, 0, len(args))
		fail := make([]map[string]any, 0)
		for _, kw := range args {
			itemCtx, itemCancel := perItemCtx(ctx, flags)
			itemCmd := *cmd
			itemCmd.SetContext(itemCtx)
			reasons := make([]string, 0, 2)
			var volume any
			var gotMetric bool
			if db != nil && flags.dataSource != "live" && (flags.dataSource == "local" || !refresh) {
				m, ok, err := db.LatestKeywordMetric(ctx, kw)
				if err != nil {
					itemCancel()
					return err
				}
				stale := ok && flags.maxAge > 0 && time.Since(m.CapturedAt) > flags.maxAge
				if ok && stale && flags.dataSource == "local" {
					fmt.Fprintf(cmd.ErrOrStderr(), "note: search volume for %q captured %s ago\n", kw, time.Since(m.CapturedAt).Round(time.Minute))
				}
				// In auto mode a metric older than --max-age is refetched so old volume is not mixed with fresh pins.
				if ok && (!stale || flags.dataSource == "local") {
					volume = m.SearchVolume
					gotMetric = true
				}
			}
			if !gotMetric && flags.dataSource != "local" && live < capLive {
				if c == nil {
					var err error
					c, err = flags.newClient()
					if err != nil {
						itemCancel()
						return err
					}
				}
				m, _, err := fetchKeywordMetric(itemCtx, c, kw)
				if err == nil {
					volume = m.SearchVolume
					m.CapturedAt = time.Now().UTC()
					if m.InterestID != "" || m.SearchVolume != nil || m.FollowerCount != nil {
						captureBestEffort(&itemCmd, flags, func(s *store.Store) error { return s.SaveKeywordMetrics(itemCtx, m) })
					}
					live++
					gotMetric = true
				} else {
					reasons = append(reasons, err.Error())
				}
			}
			ds := flags.dataSource
			if ds != "local" && live >= capLive {
				ds = "local"
			}
			pins, _, pinSource, err := loadOrFetchTopPins(&itemCmd, flags, c, kw, refresh, ds)
			itemCancel()
			if pinSource == "live" {
				live++
			}
			if err != nil {
				reasons = append(reasons, err.Error())
				pins = make([]map[string]any, 0)
			}
			if len(pins) == 0 {
				reasons = append(reasons, "no top-pin data available")
			}
			if len(reasons) > 0 {
				fail = append(fail, map[string]any{"keyword": kw, "reason": strings.Join(reasons, "; ")})
			}
			row := map[string]any{"keyword": kw, "search_volume": volume}
			for k, v := range opportunityMetrics(pins, volume) {
				row[k] = v
			}
			rows = append(rows, row)
		}
		sortOpportunityRows(rows)
		if err := printJSONFiltered(cmd.OutOrStdout(), map[string]any{"keywords": rows, "fetch_failures": fail, "formula": "search_volume / (1 + median top-pin saves)"}, flags); err != nil {
			return err
		}
		if len(fail) == len(rows) {
			return notFoundErr(fmt.Errorf("no keyword data found for any of %d keywords", len(rows)))
		}
		return nil
	}}
	cmd.Flags().BoolVar(&refresh, "refresh", false, "force live top-pin and keyword metric fetches")
	cmd.Flags().IntVar(&maxLive, "max-live", 10, "maximum live requests for metrics and top pins")
	return cmd
}
