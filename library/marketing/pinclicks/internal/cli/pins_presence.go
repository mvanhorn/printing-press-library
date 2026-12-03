// Copyright 2026 ElizabethcStone and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source auto

package cli

import (
	"fmt"
	"github.com/mvanhorn/printing-press-library/library/marketing/pinclicks/internal/cliutil"
	"github.com/spf13/cobra"
	"strings"
	"time"
)

func newNovelPinsPresenceCmd(flags *rootFlags) *cobra.Command {
	var domains string
	var refresh bool
	var maxLive int
	cmd := &cobra.Command{Use: "presence <keyword>...", Short: "Find where your own sites appear in any keyword's top pins without using Rank Tracker slots.", Example: "  pinclicks-pp-cli pins presence --domain allrecipes 'dinner ideas' --agent", Long: "Use this command to check where your domains appear in any keyword's top pins without spending Rank Tracker slots. Do NOT use it for history of keywords already tracked in PinClicks; use 'rankings history' instead.", Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "auto", "pp:happy-args": "keywords=self care,self care routine;--domain=allrecipes"}, RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 && !flags.dryRun && cmd.Flags().NFlag() == 0 && cmd.InheritedFlags().NFlag() == 0 {
			return cmd.Help()
		}
		if dryRunOK(flags) {
			return writeDryRun(cmd.OutOrStdout(), flags, "pins presence")
		}
		if len(args) == 0 {
			return usageErr(fmt.Errorf("at least one keyword is required"))
		}
		wanted := strings.Split(domains, ",")
		if maxLive < 0 {
			return usageErr(fmt.Errorf("--max-live must be non-negative"))
		}
		clean := make([]string, 0, len(wanted))
		for _, d := range wanted {
			d = strings.TrimSpace(d)
			if d != "" {
				clean = append(clean, d)
			}
		}
		if len(clean) == 0 {
			return usageErr(fmt.Errorf("--domain is required"))
		}
		ctx := cmd.Context()
		capLive := maxLive
		if cliutil.IsDogfoodEnv() && capLive > 2 {
			capLive = 2
		}
		live := 0
		rows := make([]map[string]any, 0, len(args))
		without := make([]string, 0)
		fail := make([]map[string]any, 0)
		for _, kw := range args {
			itemCtx, itemCancel := perItemCtx(ctx, flags)
			itemCmd := *cmd
			itemCmd.SetContext(itemCtx)
			var pins []map[string]any
			var at time.Time
			var src string
			ds, e := capLiveDataSource(flags.dataSource, live, capLive)
			if e == nil {
				pins, at, src, e = loadOrFetchTopPins(&itemCmd, flags, nil, kw, refresh, ds)
			}
			itemCancel()
			if e != nil {
				fail = append(fail, map[string]any{"keyword": kw, "reason": e.Error()})
				rows = append(rows, map[string]any{"keyword": kw, "found": false, "error": e.Error(), "hits": make([]map[string]any, 0)})
				continue
			}
			if src == "live" {
				live++
			}
			hits := make([]map[string]any, 0)
			for _, p := range pins {
				for _, d := range clean {
					if domainMatches(asString(p["domain"]), d) {
						var pinURL any
						if id := p["numeric_pin_id"]; id != nil && fmt.Sprint(id) != "" {
							pinURL = "https://www.pinterest.com/pin/" + fmt.Sprint(id) + "/"
						}
						hits = append(hits, map[string]any{"position": p["position"], "title": p["title"], "pin_url": pinURL, "total_saves": p["total_saves"], "pin_score": p["pin_score"], "domain": p["domain"]})
						break
					}
				}
			}
			if len(pins) == 0 {
				reason := "no top-pin data available"
				fail = append(fail, map[string]any{"keyword": kw, "reason": reason})
				rows = append(rows, map[string]any{"keyword": kw, "found": false, "error": reason, "hits": hits})
				continue
			}
			found := len(hits) > 0
			if !found {
				without = append(without, kw)
			}
			rows = append(rows, map[string]any{"keyword": kw, "found": found, "hits": hits, "top_pins_checked": len(pins), "captured_at": at, "source": src})
		}
		out := map[string]any{"domains": clean, "keywords": rows, "keywords_without_presence": without, "fetch_failures": fail}
		return printJSONFiltered(cmd.OutOrStdout(), out, flags)
	}}
	cmd.Flags().StringVar(&domains, "domain", "", "comma-separated domains to match")
	cmd.Flags().BoolVar(&refresh, "refresh", false, "force live top-pin fetches")
	cmd.Flags().IntVar(&maxLive, "max-live", 10, "maximum live top-pin fetches")
	return cmd
}
