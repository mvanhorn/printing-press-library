// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/travel/adsb-lol/internal/cliutil"

	"github.com/spf13/cobra"
)

type flightLegsResult struct {
	Hex    string      `json:"hex"`
	Reg    string      `json:"registration,omitempty"`
	Type   string      `json:"type,omitempty"`
	Owner  string      `json:"owner_operator,omitempty"`
	Points int         `json:"points"`
	Legs   []flightLeg `json:"legs"`
}

func newNovelFlightLegsCmd(flags *rootFlags) *cobra.Command {
	var gapStr string
	cmd := &cobra.Command{
		Use:   "flight-legs <hex>",
		Short: "Break an aircraft's full-day trace into separate flights with times, endpoints, max altitude and distance.",
		Long: strings.Trim(`
Use this command to break an aircraft's full-day trace into individual flights.
Do NOT use this command for an aircraft's current state; use 'whois' instead.

Fetches the full readsb trace for one ICAO hex address and splits it into
legs at readsb new-leg markers, ground stops, and time gaps longer than --gap.
Costs one request.`, "\n"),
		Example: strings.Trim(`
  adsb-lol-pp-cli flight-legs a03235 --agent
  adsb-lol-pp-cli flight-legs a03235 --gap 20m`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "hex=a03235"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			gap, err := cliutil.ParseDurationLoose(gapStr)
			if err != nil || gap <= 0 {
				return usageErr(fmt.Errorf("--gap must be a positive duration like 10m, got %q", gapStr))
			}
			if len(args) > 0 || !(dryRunOK(flags) && requiredInputWaived()) {
				if len(args) == 0 || !isHexID(strings.TrimPrefix(strings.TrimSpace(args[0]), "~")) {
					_ = cmd.Usage()
					return usageErr(fmt.Errorf("a 6-digit ICAO hex address is required, e.g. a03235 (use 'whois' to resolve a registration)"))
				}
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "flight-legs")
			}
			hex := strings.ToLower(strings.TrimSpace(args[0]))
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			data, err := c.Get(ctx, "/1/trace/full/"+url.PathEscape(hex), nil)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			tf, points, err := parseTrace(data)
			if err != nil {
				return err
			}
			result := flightLegsResult{Hex: hex, Reg: tf.Reg, Type: tf.Type, Owner: tf.Owner, Points: len(points),
				Legs: splitLegs(points, gap)}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), result, flags)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s %s %s: %d legs from %d trace points\n", hex, result.Reg, result.Type, len(result.Legs), result.Points)
			if len(result.Legs) == 0 {
				return nil
			}
			rows := make([]map[string]any, 0, len(result.Legs))
			for _, l := range result.Legs {
				rows = append(rows, map[string]any{"leg": l.Leg, "start": tableTime(l.Start), "end": tableTime(l.End),
					"duration_min": l.DurationMin, "max_alt_ft": l.MaxAltFt, "distance_nm": l.DistanceNM})
			}
			return printAutoTable(cmd.OutOrStdout(), rows)
		},
	}
	cmd.Flags().StringVar(&gapStr, "gap", "10m", "Start a new leg after a silence longer than this (e.g. 10m, 1h)")
	return cmd
}
