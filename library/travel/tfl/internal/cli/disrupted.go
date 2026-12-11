// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type disruptedRow struct {
	Kind     string `json:"kind"`
	ID       string `json:"id"`
	Name     string `json:"name"`
	Mode     string `json:"mode"`
	Severity int    `json:"severity"`
	Status   string `json:"status"`
	Reason   string `json:"reason,omitempty"`
	rank     int
}

type disruptedView struct {
	Modes         string         `json:"modes"`
	LinesChecked  int            `json:"lines_checked"`
	RoadsChecked  int            `json:"roads_checked"`
	Disrupted     []disruptedRow `json:"disrupted"`
	FetchFailures []string       `json:"fetch_failures,omitempty"`
}

// roadSeverityRank maps TfL road severities onto the line severity scale so
// rail and road rows can be ranked together (lower is worse).
var roadSeverityRank = map[string]int{"Closure": 1, "Severe": 3, "Serious": 6, "Moderate": 9, "Minimal": 9}

func newNovelDisruptedCmd(flags *rootFlags) *cobra.Command {
	var flagModes string
	var flagRoads bool

	cmd := &cobra.Command{
		Use:   "disrupted",
		Short: "Everything not on Good Service across rail modes (and roads), worst first",
		Long: `Use this command for a one-shot picture of everything currently disrupted across rail modes and roads. Do NOT use it to see what changed since your last check; use 'changed' instead.

Severity is TfL's raw statusSeverity code (10 is Good Service); results are ordered worst first.`,
		Example: strings.Trim(`
  tfl-pp-cli disrupted --modes tube,dlr,overground,elizabeth-line --roads --agent
  tfl-pp-cli disrupted --modes tube --json --select disrupted.name,disrupted.status`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "disrupted")
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			view := disruptedView{Modes: normalizeModes(flagModes), Disrupted: make([]disruptedRow, 0)}
			lines, err := fetchLineStatusByMode(ctx, c, view.Modes)
			if err != nil {
				return classifyAPIError(cmd.ErrOrStderr(), err, flags)
			}
			view.LinesChecked = len(lines)
			for _, l := range lines {
				if !isDisruptedSeverity(l.Severity) {
					continue
				}
				view.Disrupted = append(view.Disrupted, disruptedRow{Kind: "line", ID: l.LineID, Name: l.Name, Mode: l.Mode, Severity: l.Severity, Status: l.Status, Reason: l.Reason, rank: severityRank(l.Severity)})
			}
			if flagRoads {
				data, err := c.GetNoCache(ctx, "/Road/all/Status", nil)
				if err != nil {
					view.FetchFailures = append(view.FetchFailures, "roads: "+err.Error())
					fmt.Fprintf(cmd.ErrOrStderr(), "warning: road status fetch failed; showing rail only: %v\n", err)
				} else {
					var roads []struct {
						ID                        string `json:"id"`
						DisplayName               string `json:"displayName"`
						StatusSeverity            string `json:"statusSeverity"`
						StatusSeverityDescription string `json:"statusSeverityDescription"`
					}
					if err := json.Unmarshal(data, &roads); err != nil {
						view.FetchFailures = append(view.FetchFailures, "roads: parsing road status: "+err.Error())
						fmt.Fprintf(cmd.ErrOrStderr(), "warning: road status unreadable; showing rail only: %v\n", err)
						roads = nil
					}
					view.RoadsChecked = len(roads)
					for _, r := range roads {
						rank, bad := roadSeverityRank[r.StatusSeverity]
						if !bad {
							continue
						}
						view.Disrupted = append(view.Disrupted, disruptedRow{Kind: "road", ID: r.ID, Name: r.DisplayName, Mode: "road", Severity: rank, Status: r.StatusSeverity, Reason: r.StatusSeverityDescription, rank: rank})
					}
				}
			}
			sort.SliceStable(view.Disrupted, func(i, j int) bool {
				if view.Disrupted[i].rank != view.Disrupted[j].rank {
					return view.Disrupted[i].rank < view.Disrupted[j].rank
				}
				return view.Disrupted[i].Name < view.Disrupted[j].Name
			})
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			if len(view.Disrupted) == 0 {
				fmt.Fprintf(cmd.OutOrStdout(), "Good Service on all %d lines checked (%s).\n", view.LinesChecked, view.Modes)
				return nil
			}
			for _, d := range view.Disrupted {
				fmt.Fprintf(cmd.OutOrStdout(), "%-5s %-22s %-20s %s\n", d.Kind, d.Name, d.Status, truncateText(d.Reason, 90))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&flagModes, "modes", "", "Comma-separated TfL modes to check (default tube,dlr,overground,elizabeth-line,tram)")
	cmd.Flags().BoolVar(&flagRoads, "roads", false, "Also include major road corridors that are not Good")
	return cmd
}

func truncateText(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
