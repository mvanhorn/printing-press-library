// Copyright 2026 ElizabethcStone and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source auto

package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/mvanhorn/printing-press-library/library/marketing/pinclicks/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/marketing/pinclicks/internal/store"
	"github.com/spf13/cobra"
	"time"
)

func newNovelAccountsHistoryCmd(flags *rootFlags) *cobra.Command {
	var since string
	cmd := &cobra.Command{Use: "history <username>", Short: "See how an account's ranking keywords and top-25 gains and losses changed over time.", Example: "  pinclicks-pp-cli accounts history allrecipes --since 30d --agent", Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "auto", "pp:happy-args": "username=allrecipes"}, RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 && !flags.dryRun && cmd.Flags().NFlag() == 0 && cmd.InheritedFlags().NFlag() == 0 {
			return cmd.Help()
		}
		if dryRunOK(flags) {
			return writeDryRun(cmd.OutOrStdout(), flags, "accounts history")
		}
		if len(args) != 1 {
			return usageErr(fmt.Errorf("exactly one username is required"))
		}
		dur, e := cliutil.ParseDurationLoose(since)
		if e != nil || dur <= 0 || dur > 3650*24*time.Hour {
			return usageErr(fmt.Errorf("--since must be a positive duration like 7d"))
		}
		ctx, cancel := boundCtx(cmd.Context(), flags)
		defer cancel()
		var liveJSON json.RawMessage
		var liveErr error
		liveAt := time.Now().UTC().Truncate(time.Second)
		if flags.dataSource != "local" {
			var a map[string]any
			c, e := flags.newClient()
			if e == nil {
				a, e = fetchAccount(ctx, c, args[0])
			}
			if e != nil {
				// An unknown account stays a hard miss; other failures fall back to saved snapshots in auto mode.
				var ce *cliError
				if flags.dataSource == "live" || (errors.As(e, &ce) && ce.code == 3) {
					return e
				}
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: live account fetch failed (%v); showing saved snapshots\n", e)
				liveErr = e
			} else {
				liveJSON, _ = json.Marshal(a)
				captureBestEffort(cmd, flags, func(s *store.Store) error {
					return s.SaveResourceSnapshot(ctx, "account", args[0], liveJSON, liveAt)
				})
			}
		}
		db, e := openStoreForRead(cmd.Context(), "pinclicks-pp-cli") // local read: not bounded by the live --timeout
		if e != nil {
			return e
		}
		snaps := []store.ResourceSnapshot{}
		if db != nil {
			defer db.Close()
			if snaps, e = db.ListResourceSnapshots(cmd.Context(), "account", args[0], time.Now().Add(-dur)); e != nil {
				return e
			}
			if flags.dataSource == "local" {
				hintIfUnsynced(cmd, db, "")
				hintIfStale(cmd, db, "", flags.maxAge)
			}
		}
		snaps = mergeLiveSnapshot(snaps, "account", args[0], liveJSON, liveAt)
		if len(snaps) == 0 && liveErr != nil {
			// Nothing saved to fall back to: report the live failure instead of an empty success.
			return liveErr
		}
		out := map[string]any{"username": args[0], "current_at": nil, "baseline_at": nil, "current": nil, "baseline": nil, "delta": nil}
		if len(snaps) == 0 {
			out["note"] = "no account snapshots in the window"
			return printJSONFiltered(cmd.OutOrStdout(), out, flags)
		}
		var base, cur map[string]any
		_ = json.Unmarshal(snaps[0].Data, &base)
		_ = json.Unmarshal(snaps[len(snaps)-1].Data, &cur)
		perf, _ := cur["performance"].(map[string]any)
		out["current_at"] = snaps[len(snaps)-1].CapturedAt
		out["current"] = perf
		if len(snaps) > 1 {
			bp, _ := base["performance"].(map[string]any)
			out["baseline_at"] = snaps[0].CapturedAt
			baseline, delta := accountHistoryValues(bp, perf, true)
			out["baseline"] = baseline
			out["delta"] = delta
		} else {
			_, out["delta"] = accountHistoryValues(nil, perf, false)
			out["note"] = "only one account snapshot in the window; run this again later to see movement"
		}
		return printJSONFiltered(cmd.OutOrStdout(), out, flags)
	}}
	cmd.Flags().StringVar(&since, "since", "30d", "history window (e.g. 30d)")
	return cmd
}
