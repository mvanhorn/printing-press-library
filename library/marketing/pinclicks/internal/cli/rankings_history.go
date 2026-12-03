// Copyright 2026 ElizabethcStone and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source auto

package cli

import (
	"encoding/json"
	"fmt"
	"github.com/mvanhorn/printing-press-library/library/marketing/pinclicks/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/marketing/pinclicks/internal/store"
	"github.com/spf13/cobra"
	"strings"
	"time"
)

func newNovelRankingsHistoryCmd(flags *rootFlags) *cobra.Command {
	var since string
	cmd := &cobra.Command{Use: "history [keyword]", Short: "See how every tracked keyword moved since last week.", Example: "  pinclicks-pp-cli rankings history --since 7d --agent", Long: "Use this command for changes over time in Rank Tracker keywords. Do NOT use it for keywords that are not tracked in PinClicks; use 'pins presence' instead.", Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "auto"}, RunE: func(cmd *cobra.Command, args []string) error {
		if dryRunOK(flags) {
			return writeDryRun(cmd.OutOrStdout(), flags, "rankings history")
		}
		if len(args) > 1 {
			return usageErr(fmt.Errorf("at most one keyword is accepted"))
		}
		dur, e := cliutil.ParseDurationLoose(since)
		if e != nil || dur <= 0 || dur > 3650*24*time.Hour {
			return usageErr(fmt.Errorf("--since must be a positive duration like 7d"))
		}
		ctx, cancel := boundCtx(cmd.Context(), flags)
		defer cancel()
		var liveRows []map[string]any
		var liveJSON json.RawMessage
		var liveErr error
		liveAt := time.Now().UTC().Truncate(time.Second)
		if flags.dataSource != "local" {
			c, e := flags.newClient()
			if e == nil {
				liveRows, e = fetchRankings(ctx, c)
			}
			if e != nil {
				// auto mode falls back to saved snapshots; live mode reports the failure.
				if flags.dataSource == "live" {
					return e
				}
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: live rankings fetch failed (%v); showing saved snapshots\n", e)
				liveErr = e
			} else {
				liveJSON, _ = json.Marshal(liveRows)
				captureBestEffort(cmd, flags, func(s *store.Store) error { return s.SaveResourceSnapshot(ctx, "rankings", "all", liveJSON, liveAt) })
			}
		}
		db, e := openStoreForRead(cmd.Context(), "pinclicks-pp-cli") // local read: not bounded by the live --timeout
		if e != nil {
			return e
		}
		snaps := []store.ResourceSnapshot{}
		if db != nil {
			defer db.Close()
			if snaps, e = db.ListResourceSnapshots(cmd.Context(), "rankings", "all", time.Now().Add(-dur)); e != nil {
				return e
			}
			if flags.dataSource == "local" {
				hintIfUnsynced(cmd, db, "")
				hintIfStale(cmd, db, "", flags.maxAge)
			}
		}
		snaps = mergeLiveSnapshot(snaps, "rankings", "all", liveJSON, liveAt)
		if len(snaps) == 0 && liveErr != nil {
			// Nothing saved to fall back to: report the live failure instead of an empty success.
			return liveErr
		}
		if len(args) == 1 {
			series := make([]map[string]any, 0)
			for _, s := range snaps {
				var rs []map[string]any
				_ = json.Unmarshal(s.Data, &rs)
				for _, r := range rs {
					if strings.EqualFold(asString(r["keyword"]), args[0]) {
						series = append(series, map[string]any{"captured_at": s.CapturedAt, "position": r["position"]})
					}
				}
			}
			if err := printJSONFiltered(cmd.OutOrStdout(), map[string]any{"keyword": args[0], "series": series}, flags); err != nil {
				return err
			}
			if len(series) == 0 {
				return notFoundErr(fmt.Errorf("%q is not a tracked keyword in any rankings snapshot", args[0]))
			}
			return nil
		}
		var before, now []map[string]any
		var ba, ca any
		if len(snaps) > 0 {
			ba = snaps[0].CapturedAt
			ca = snaps[len(snaps)-1].CapturedAt
			_ = json.Unmarshal(snaps[0].Data, &before)
			_ = json.Unmarshal(snaps[len(snaps)-1].Data, &now)
		}
		movers := buildRankMovers(before, now, len(snaps) == 1)
		out := map[string]any{"since": since, "snapshots": len(snaps), "current_at": ca, "baseline_at": ba, "movers": movers}
		if note := rankingsHistoryNote(len(snaps)); note != nil {
			out["note"] = note
		}
		return printJSONFiltered(cmd.OutOrStdout(), out, flags)
	}}
	cmd.Flags().StringVar(&since, "since", "7d", "history window (e.g. 7d)")
	return cmd
}
func mathAbs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
