// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type emergencyHit struct {
	Hex       string   `json:"hex"`
	Squawk    string   `json:"squawk"`
	Meaning   string   `json:"meaning"`
	Emergency string   `json:"emergency,omitempty"`
	Flight    string   `json:"flight,omitempty"`
	Reg       string   `json:"registration,omitempty"`
	Type      string   `json:"type,omitempty"`
	AltBaro   any      `json:"alt_baro,omitempty"`
	Lat       *float64 `json:"lat,omitempty"`
	Lon       *float64 `json:"lon,omitempty"`
	Flags     []string `json:"flags"`
}

func newNovelEmergenciesCmd(flags *rootFlags) *cobra.Command {
	var codes string
	cmd := &cobra.Command{
		Use:   "emergencies",
		Short: "See every aircraft squawking 7500, 7600 or 7700 worldwide in one answer, with what each code means.",
		Long: strings.Trim(`
Use this command to find aircraft squawking emergency codes anywhere in the world right now.
Do NOT use this command to find unusual traffic around a specific location; use 'notable' instead.

Queries each emergency squawk (7500 hijack, 7600 radio failure, 7700 general
emergency), dedupes by ICAO hex, and annotates each aircraft with the code's
meaning. Costs one API request per code.`, "\n"),
		Example: strings.Trim(`
  adsb-lol-pp-cli emergencies --agent
  adsb-lol-pp-cli emergencies --codes 7700`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "emergencies")
			}
			list := make([]string, 0, 3)
			for _, c := range strings.Split(codes, ",") {
				c = strings.TrimSpace(c)
				if c == "" {
					continue
				}
				if squawkMeaning(c) == "" {
					return usageErr(fmt.Errorf("--codes accepts 7500, 7600 and 7700, got %q", c))
				}
				list = append(list, c)
			}
			if len(list) == 0 {
				return usageErr(fmt.Errorf("--codes must name at least one of 7500, 7600, 7700"))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			hits := make([]emergencyHit, 0)
			seen := map[string]bool{}
			for _, code := range list {
				data, err := c.Get(ctx, "/v2/sqk/"+code, nil)
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				resp, err := parseAdsbV2(data)
				if err != nil {
					return err
				}
				for _, a := range resp.AC {
					if a.Hex == "" || seen[a.Hex] {
						continue
					}
					seen[a.Hex] = true
					hits = append(hits, emergencyHit{
						Hex: a.Hex, Squawk: code, Meaning: squawkMeaning(code), Emergency: a.Emergency,
						Flight: a.Flight, Reg: a.Reg, Type: a.Type, AltBaro: a.AltBaro, Lat: a.Lat, Lon: a.Lon,
						Flags: decodeDBFlags(a.DBFlags),
					})
				}
			}
			sort.SliceStable(hits, func(i, j int) bool {
				if hits[i].Squawk != hits[j].Squawk {
					return hits[i].Squawk < hits[j].Squawk
				}
				return hits[i].Hex < hits[j].Hex
			})
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), hits, flags)
			}
			if len(hits) == 0 {
				fmt.Fprintf(cmd.OutOrStdout(), "No aircraft squawking %s right now.\n", strings.Join(list, ", "))
				return nil
			}
			rows := make([]map[string]any, 0, len(hits))
			for _, h := range hits {
				rows = append(rows, map[string]any{"hex": h.Hex, "squawk": h.Squawk, "meaning": h.Meaning,
					"flight": h.Flight, "type": h.Type, "alt_baro": h.AltBaro})
			}
			return printAutoTable(cmd.OutOrStdout(), rows)
		},
	}
	cmd.Flags().StringVar(&codes, "codes", "7500,7600,7700", "Comma-separated emergency squawk codes to check (7500, 7600, 7700)")
	return cmd
}
