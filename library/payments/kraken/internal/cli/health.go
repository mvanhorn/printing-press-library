// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

type maintenanceEvent struct {
	EventID           int      `json:"event_id"`
	Title             string   `json:"title,omitempty"`
	ExpectedStartUTC  string   `json:"expected_start_utc"`
	ExpectedEndUTC    string   `json:"expected_end_utc"`
	Phase             string   `json:"phase,omitempty"`
	AffectedServices  []string `json:"affected_services,omitempty"`
	OrderSubmission   string   `json:"order_submission,omitempty"`
	RecommendedAction string   `json:"recommended_action,omitempty"`
	CancelBeforeUTC   string   `json:"cancel_before_utc,omitempty"`
	SourceURL         string   `json:"source_url,omitempty"`
}

type pairHealth struct {
	Pair       string `json:"pair"`
	KrakenPair string `json:"kraken_pair,omitempty"`
	Status     string `json:"status"`
	OK         bool   `json:"ok"`
}

type healthReport struct {
	Go          bool               `json:"go"`
	Status      string             `json:"status"`
	CheckedAt   string             `json:"checked_at"`
	Within      string             `json:"within"`
	Reasons     []string           `json:"reasons"`
	Warnings    []string           `json:"warnings"`
	Maintenance []maintenanceEvent `json:"maintenance_in_window"`
	Emergencies []json.RawMessage  `json:"emergencies"`
	Pairs       []pairHealth       `json:"pairs,omitempty"`
}

// evaluateHealth decides go/no-go. Events whose recommended_action is
// "continue" are warnings only; any other event overlapping the window blocks.
func evaluateHealth(now time.Time, within time.Duration, status string, events []maintenanceEvent, emergencies []json.RawMessage, pairs []pairHealth) healthReport {
	r := healthReport{Status: status, CheckedAt: now.UTC().Format(time.RFC3339), Within: within.String(),
		Reasons: []string{}, Warnings: []string{}, Maintenance: []maintenanceEvent{}, Emergencies: emergencies, Pairs: pairs}
	if r.Emergencies == nil {
		r.Emergencies = []json.RawMessage{}
	}
	if status != "online" {
		r.Reasons = append(r.Reasons, fmt.Sprintf("system status is %q", status))
	}
	horizon := now.Add(within)
	seen := map[int]bool{}
	for _, e := range events {
		if seen[e.EventID] {
			continue
		}
		seen[e.EventID] = true
		start, err1 := time.Parse(time.RFC3339, e.ExpectedStartUTC)
		end, err2 := time.Parse(time.RFC3339, e.ExpectedEndUTC)
		if err1 != nil || err2 != nil {
			r.Maintenance = append(r.Maintenance, e)
			r.Reasons = append(r.Reasons, fmt.Sprintf("maintenance event %d has an unreadable schedule (start %q, end %q)", e.EventID, e.ExpectedStartUTC, e.ExpectedEndUTC))
			continue
		}
		if start.After(horizon) || end.Before(now) {
			continue
		}
		r.Maintenance = append(r.Maintenance, e)
		label := fmt.Sprintf("maintenance %q %s to %s", e.Title, e.ExpectedStartUTC, e.ExpectedEndUTC)
		if strings.EqualFold(e.RecommendedAction, "continue") {
			r.Warnings = append(r.Warnings, label+" (recommended action: continue)")
		} else {
			r.Reasons = append(r.Reasons, label)
		}
	}
	if len(r.Emergencies) > 0 {
		r.Reasons = append(r.Reasons, fmt.Sprintf("%d unresolved status-page incident(s)", len(r.Emergencies)))
	}
	for _, p := range pairs {
		if !p.OK {
			r.Reasons = append(r.Reasons, fmt.Sprintf("pair %s status is %q", p.Pair, p.Status))
		}
	}
	r.Go = len(r.Reasons) == 0
	return r
}

func newNovelHealthCmd(flags *rootFlags) *cobra.Command {
	var flagPairs, flagWithin string

	cmd := &cobra.Command{
		Use:   "health",
		Short: "One verdict and exit code covering exchange status, scheduled maintenance, and whether your pairs are trading normally.",
		Long: "Checks Kraken system status, scheduled maintenance inside --within, unresolved incidents, and (with --pairs) each pair's trading status.\n" +
			"Exit 0 means go. Exit 1 means no-go; the JSON report lists the reasons.",
		Example:     "  kraken-pp-cli health --pairs BTC/USD,ETH/USD --within 24h --agent",
		Args:        cobra.NoArgs,
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:typed-exit-codes": "0,1,2"},
		RunE: func(cmd *cobra.Command, args []string) error {
			within, err := parseWindow(flagWithin)
			if err != nil {
				return usageErr(err)
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "health")
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			statusData, err := krakenGet(ctx, c, "/public/SystemStatus", nil)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			var sys struct {
				Status      string             `json:"status"`
				Upcoming    []maintenanceEvent `json:"upcoming_maintenance"`
				Emergencies []json.RawMessage  `json:"emergency"`
			}
			if err := json.Unmarshal(statusData, &sys); err != nil {
				return shapeErr(cmd, flags, healthReport{Reasons: []string{}, Warnings: []string{}, Maintenance: []maintenanceEvent{}, Emergencies: []json.RawMessage{}}, fmt.Errorf("unexpected SystemStatus response: %w", err))
			}
			events := sys.Upcoming
			schedData, err := krakenGet(ctx, c, "/public/MaintenanceSchedule", nil)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			var sched struct {
				Events []maintenanceEvent `json:"events"`
			}
			if err := json.Unmarshal(schedData, &sched); err != nil {
				return shapeErr(cmd, flags, healthReport{Reasons: []string{}, Warnings: []string{}, Maintenance: []maintenanceEvent{}, Emergencies: []json.RawMessage{}}, fmt.Errorf("unexpected MaintenanceSchedule response: %w", err))
			}
			events = append(events, sched.Events...)
			var pairs []pairHealth
			var names []string
			for _, p := range strings.Split(flagPairs, ",") {
				if p = strings.TrimSpace(p); p != "" {
					names = append(names, normalizePairArg(p))
				}
			}
			if len(names) > 0 {
				pairData, err := krakenGet(ctx, c, "/public/AssetPairs", map[string]string{"pair": strings.Join(names, ",")})
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				var info map[string]assetPairInfo
				if err := json.Unmarshal(pairData, &info); err != nil {
					return shapeErr(cmd, flags, healthReport{Reasons: []string{}, Warnings: []string{}, Maintenance: []maintenanceEvent{}, Emergencies: []json.RawMessage{}}, fmt.Errorf("unexpected AssetPairs response: %w", err))
				}
				keys := make([]string, 0, len(info))
				for k := range info {
					keys = append(keys, k)
				}
				sort.Strings(keys)
				for _, k := range keys {
					st := info[k].Status
					if st == "" {
						st = "unknown" // the schema does not require status, so do not assume online
					}
					pairs = append(pairs, pairHealth{Pair: k, KrakenPair: info[k].Wsname, Status: st, OK: st == "online"})
				}
			}
			r := evaluateHealth(time.Now(), within, sys.Status, events, sys.Emergencies, pairs)
			if err := emitJSON(cmd, flags, r); err != nil {
				return err
			}
			if !r.Go {
				return &cliError{code: 1, err: fmt.Errorf("no-go: %s", strings.Join(r.Reasons, "; "))}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&flagPairs, "pairs", "", "Comma-separated pairs whose trading status must be online (e.g. BTC/USD,ETH/USD)")
	cmd.Flags().StringVar(&flagWithin, "within", "24h", "Maintenance horizon: block when maintenance overlaps now..now+within (e.g. 2h, 24h, 3d)")
	return cmd
}
