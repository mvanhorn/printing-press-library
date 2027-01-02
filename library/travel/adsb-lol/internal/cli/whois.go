// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/travel/adsb-lol/internal/client"

	"github.com/spf13/cobra"
)

type whoisResult struct {
	Query       string        `json:"query"`
	MatchedBy   string        `json:"matched_by"`
	Hex         string        `json:"hex"`
	Live        bool          `json:"live"`
	Matches     int           `json:"live_matches"`
	Aircraft    *adsbAircraft `json:"aircraft,omitempty"`
	Flags       []string      `json:"flags"`
	Owner       string        `json:"owner_operator,omitempty"`
	Year        string        `json:"year,omitempty"`
	Description string        `json:"description,omitempty"`
	Trace       *traceSummary `json:"recent_trace,omitempty"`
	TraceNote   string        `json:"trace_note,omitempty"`
}

func newNovelWhoisCmd(flags *rootFlags) *cobra.Command {
	var kind string
	cmd := &cobra.Command{
		Use:   "whois <hex|registration|callsign>",
		Short: "One aircraft's live state plus a readable summary of its recent track, from a hex, registration or callsign.",
		Long: strings.Trim(`
Use this command for a one-shot snapshot of one aircraft: current state plus a summary of its recent track.
Do NOT use this command to break a day of flying into separate flights; use 'flight-legs' instead.

The identifier type is detected automatically: 6 hex digits are an ICAO
address, anything with a dash or a leading N plus digits is tried as a
registration, otherwise as a callsign. Override with --kind. Costs two
requests (live lookup and recent trace). Exits 3 when the aircraft is
neither live nor has a recent trace.`, "\n"),
		Example: strings.Trim(`
  adsb-lol-pp-cli whois a03235 --agent
  adsb-lol-pp-cli whois N111ZM
  adsb-lol-pp-cli whois AAL10 --kind callsign`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "id=a03235", "pp:typed-exit-codes": "0,3"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			k := strings.ToLower(strings.TrimSpace(kind))
			auto := k == "" || k == "auto"
			if k == "reg" {
				k = "registration"
			}
			switch k {
			case "", "auto", "hex", "registration", "callsign":
			default:
				return usageErr(fmt.Errorf("--kind must be auto, hex, registration or callsign, got %q", kind))
			}
			var query string
			if len(args) > 0 || !(dryRunOK(flags) && requiredInputWaived()) {
				if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
					_ = cmd.Usage()
					return usageErr(fmt.Errorf("an aircraft hex, registration or callsign is required"))
				}
				query = strings.TrimSpace(args[0])
				if auto {
					k = detectAircraftIDKind(query)
				}
				if k == "hex" && !isHexID(query) {
					return usageErr(fmt.Errorf("--kind hex needs a 6-digit ICAO hex address, got %q", query))
				}
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "whois")
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			resp, err := whoisLookup(ctx, c, k, query)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			// Six-character callsigns can be all hex digits (ACA123); when an
			// auto-detected hex lookup finds nothing, retry once as a callsign.
			if auto && k == "hex" && len(resp.AC) == 0 && startsWithThreeLetters(query) {
				alt, aerr := whoisLookup(ctx, c, "callsign", query)
				if aerr != nil {
					return classifyAPIError(cmd.OutOrStdout(), aerr, flags)
				}
				if len(alt.AC) > 0 {
					k, resp = "callsign", alt
				}
			}
			result := whoisResult{Query: query, MatchedBy: k, Flags: []string{}, Matches: len(resp.AC)}
			if len(resp.AC) > 0 {
				a := resp.AC[0]
				result.Live, result.Aircraft, result.Hex = true, &a, a.Hex
				result.Flags = decodeDBFlags(a.DBFlags)
			} else if k == "hex" {
				result.Hex = strings.ToLower(query)
			}
			if result.Hex == "" {
				return notFoundErr(fmt.Errorf("no live aircraft matches %s %q; it may not be airborne or in coverage", k, query))
			}
			traceData, terr := c.Get(ctx, "/1/trace/recent/"+url.PathEscape(result.Hex), nil)
			if terr != nil {
				var apiErr *client.APIError
				if errors.As(terr, &apiErr) && apiErr.StatusCode == 404 {
					result.TraceNote = "no recent trace recorded"
				} else if !result.Live {
					return classifyAPIError(cmd.OutOrStdout(), terr, flags)
				} else {
					result.TraceNote = "recent trace unavailable: " + cleanRemote(terr.Error())
				}
			} else if tf, points, perr := parseTrace(traceData); perr != nil {
				result.TraceNote = "recent trace could not be decoded"
			} else {
				sum := summarizeTrace(points)
				result.Trace = &sum
				result.Owner, result.Year, result.Description = tf.Owner, tf.Year, tf.Desc
				if len(result.Flags) == 0 {
					result.Flags = decodeDBFlags(tf.DBFlags)
				}
			}
			if !result.Live && result.Trace == nil {
				return notFoundErr(fmt.Errorf("aircraft %s is not live and has no recent trace", result.Hex))
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), result, flags)
			}
			w := cmd.OutOrStdout()
			fmt.Fprintf(w, "hex %s (matched by %s)\n", result.Hex, result.MatchedBy)
			if result.Matches > 1 {
				fmt.Fprintf(w, "  %d live aircraft matched; showing the first (use --json for the hex)\n", result.Matches)
			}
			if a := result.Aircraft; a != nil {
				fmt.Fprintf(w, "  flight %s  reg %s  type %s  squawk %s\n", orDash(a.Flight), orDash(a.Reg), orDash(a.Type), orDash(a.Squawk))
				if a.AltBaro != nil {
					fmt.Fprintf(w, "  alt %v ft", a.AltBaro)
				}
				if a.GS != nil {
					fmt.Fprintf(w, "  gs %.0f kt", *a.GS)
				}
				if a.Lat != nil && a.Lon != nil {
					fmt.Fprintf(w, "  at %.4f, %.4f", *a.Lat, *a.Lon)
				}
				fmt.Fprintln(w)
			} else {
				fmt.Fprintln(w, "  not currently live")
			}
			if result.Description != "" || result.Owner != "" {
				fmt.Fprintf(w, "  %s  %s  %s\n", result.Description, result.Owner, result.Year)
			}
			if len(result.Flags) > 0 {
				fmt.Fprintf(w, "  flags: %s\n", strings.Join(result.Flags, ", "))
			}
			if t := result.Trace; t != nil {
				fmt.Fprintf(w, "  recent trace: %d points over %.1f min, %.1f nm, alt %.0f-%.0f ft\n",
					t.Points, t.SpanMinutes, t.DistanceNM, t.MinAltFt, t.MaxAltFt)
			} else if result.TraceNote != "" {
				fmt.Fprintf(w, "  %s\n", result.TraceNote)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&kind, "kind", "auto", "Identifier kind: auto, hex, registration or callsign")
	return cmd
}

func whoisLookup(ctx context.Context, c *client.Client, kind, query string) (adsbV2Response, error) {
	var path string
	switch kind {
	case "hex":
		path = "/v2/hex/" + url.PathEscape(strings.ToLower(query))
	case "registration":
		path = "/v2/reg/" + url.PathEscape(strings.ToUpper(query))
	default:
		path = "/v2/callsign/" + url.PathEscape(strings.ToUpper(query))
	}
	data, err := c.Get(ctx, path, nil)
	if err != nil {
		return adsbV2Response{}, err
	}
	return parseAdsbV2(data)
}

func startsWithThreeLetters(s string) bool {
	if len(s) < 3 {
		return false
	}
	for _, r := range s[:3] {
		if (r < 'A' || r > 'Z') && (r < 'a' || r > 'z') {
			return false
		}
	}
	return true
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// detectAircraftIDKind guesses what an identifier is. Registrations usually
// carry a dash (G-KELS) or are US N-numbers; 6 hex digits are an ICAO address.
func detectAircraftIDKind(s string) string {
	u := strings.ToUpper(strings.TrimSpace(s))
	if isHexID(u) {
		return "hex"
	}
	if strings.Contains(u, "-") || looksLikeNNumber(u) {
		return "registration"
	}
	return "callsign"
}

func looksLikeNNumber(u string) bool {
	return len(u) >= 2 && len(u) <= 6 && u[0] == 'N' && u[1] >= '1' && u[1] <= '9'
}
