// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/travel/tfl/internal/client"
)

type commuteLeg struct {
	Mode       string   `json:"mode"`
	Summary    string   `json:"summary"`
	From       string   `json:"from"`
	To         string   `json:"to"`
	Minutes    int      `json:"minutes"`
	LineIDs    []string `json:"line_ids,omitempty"`
	LineStatus string   `json:"line_status,omitempty"`
	Severity   int      `json:"severity,omitempty"`
	Reason     string   `json:"reason,omitempty"`
	Disrupted  bool     `json:"disrupted"`
}

type commuteOption struct {
	Minutes   int          `json:"minutes"`
	Depart    string       `json:"depart"`
	Arrive    string       `json:"arrive"`
	Disrupted bool         `json:"disrupted"`
	Legs      []commuteLeg `json:"legs"`
}

type commuteView struct {
	From    string          `json:"from"`
	To      string          `json:"to"`
	Options []commuteOption `json:"options"`
	Note    string          `json:"note,omitempty"`
}

// journeyLocationLike matches inputs the journey planner accepts directly:
// ICS codes, naptan ids, UK postcodes and lat,lon pairs.
var journeyLocationLike = regexp.MustCompile(`(?i)^(\d{7}|(940G|910G|490|HUB)[A-Z0-9]+|[A-Z]{1,2}\d[A-Z\d]?\s*\d[A-Z]{2}|-?\d+(\.\d+)?,-?\d+(\.\d+)?)$`)

func resolveJourneyLocation(cmd *cobra.Command, c *client.Client, s string) (string, string, error) {
	s = strings.TrimSpace(s)
	id, name := s, s
	if journeyLocationLike.MatchString(s) {
		if !strings.HasPrefix(strings.ToUpper(s), "HUB") {
			return s, s, nil
		}
		id = strings.ToUpper(s)
	} else {
		matches, err := searchStops(cmd.Context(), c, s, "")
		if err != nil {
			return "", "", err
		}
		if len(matches) == 0 {
			return "", "", notFoundErr(fmt.Errorf("no stop matched %q; pass a postcode, lat,lon or naptan id", s))
		}
		id, name = matches[0].ID, matches[0].Name
	}
	if strings.HasPrefix(strings.ToUpper(id), "HUB") {
		// The journey planner answers hub ids with a 300 disambiguation;
		// plan from the hub's tube station when it has one, else its first child.
		children, err := expandHub(cmd.Context(), c, id)
		if err != nil {
			return "", "", err
		}
		for _, ch := range children {
			if strings.HasPrefix(ch, "940G") {
				return ch, name, nil
			}
		}
		if len(children) > 0 {
			return children[0], name, nil
		}
	}
	return id, name, nil
}

func newNovelCommuteCmd(flags *rootFlags) *cobra.Command {
	var flagModes string
	var flagAt string
	var flagArrive bool
	var flagLimit int

	cmd := &cobra.Command{
		Use:   "commute [from] [to]",
		Short: "Plan a journey and flag legs on lines that are disrupted right now",
		Long: `Use this command to plan A to B and see whether any leg is currently disrupted. Do NOT use it for raw journey planner output with every field; use 'journey results' instead.

From and to accept station names, naptan ids, ICS codes, postcodes or lat,lon.`,
		Example: strings.Trim(`
  tfl-pp-cli commute "kings cross" "oxford circus" --agent
  tfl-pp-cli commute 1000129 1000173 --at 0815 --json --select options.minutes,options.disrupted`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "from=1000129;to=1000173"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "commute")
			}
			if len(args) < 2 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("commute needs a from and a to, e.g. tfl-pp-cli commute \"kings cross\" \"oxford circus\""))
			}
			if flagLimit < 1 {
				return usageErr(fmt.Errorf("--limit must be at least 1"))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			cmd.SetContext(ctx)
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			from, fromName, err := resolveJourneyLocation(cmd, c, args[0])
			if err != nil {
				return classifyAPIError(cmd.ErrOrStderr(), err, flags)
			}
			to, toName, err := resolveJourneyLocation(cmd, c, args[1])
			if err != nil {
				return classifyAPIError(cmd.ErrOrStderr(), err, flags)
			}
			params := map[string]string{}
			if flagModes != "" {
				params["mode"] = flagModes
			}
			if flagAt != "" {
				params["time"] = flagAt
				if flagArrive {
					params["timeIs"] = "Arriving"
				} else {
					params["timeIs"] = "Departing"
				}
			}
			data, err := c.GetNoCache(ctx, "/Journey/JourneyResults/"+url.PathEscape(from)+"/to/"+url.PathEscape(to), params)
			if err != nil {
				return classifyAPIError(cmd.ErrOrStderr(), err, flags)
			}
			var resp struct {
				Type     string `json:"$type"`
				Journeys []struct {
					Duration        int    `json:"duration"`
					StartDateTime   string `json:"startDateTime"`
					ArrivalDateTime string `json:"arrivalDateTime"`
					Legs            []struct {
						Duration    int  `json:"duration"`
						IsDisrupted bool `json:"isDisrupted"`
						Instruction struct {
							Summary string `json:"summary"`
						} `json:"instruction"`
						Mode struct {
							ID string `json:"id"`
						} `json:"mode"`
						DeparturePoint struct {
							CommonName string `json:"commonName"`
						} `json:"departurePoint"`
						ArrivalPoint struct {
							CommonName string `json:"commonName"`
						} `json:"arrivalPoint"`
						RouteOptions []struct {
							LineIdentifier *struct {
								ID string `json:"id"`
							} `json:"lineIdentifier"`
						} `json:"routeOptions"`
					} `json:"legs"`
				} `json:"journeys"`
			}
			if err := json.Unmarshal(data, &resp); err != nil {
				return fmt.Errorf("parsing journey results: %w", err)
			}
			view := commuteView{From: fromName, To: toName, Options: make([]commuteOption, 0)}
			lineSet := map[string]bool{}
			for i, j := range resp.Journeys {
				if i >= flagLimit {
					break
				}
				opt := commuteOption{Minutes: j.Duration, Depart: j.StartDateTime, Arrive: j.ArrivalDateTime, Legs: make([]commuteLeg, 0, len(j.Legs))}
				for _, l := range j.Legs {
					leg := commuteLeg{Mode: l.Mode.ID, Summary: l.Instruction.Summary, From: l.DeparturePoint.CommonName, To: l.ArrivalPoint.CommonName, Minutes: l.Duration, Disrupted: l.IsDisrupted}
					if l.Mode.ID != "walking" && l.Mode.ID != "cycle" {
						for _, ro := range l.RouteOptions {
							if ro.LineIdentifier != nil && ro.LineIdentifier.ID != "" {
								leg.LineIDs = append(leg.LineIDs, ro.LineIdentifier.ID)
								lineSet[ro.LineIdentifier.ID] = true
							}
						}
					}
					opt.Legs = append(opt.Legs, leg)
				}
				view.Options = append(view.Options, opt)
			}
			ids := make([]string, 0, len(lineSet))
			for id := range lineSet {
				ids = append(ids, id)
			}
			sort.Strings(ids)
			statusByLine := map[string]lineStatus{}
			if len(ids) > 0 {
				statuses, err := fetchLineStatusByIDs(ctx, c, ids)
				if err != nil {
					view.Note = "live line status unavailable: " + err.Error()
					fmt.Fprintf(cmd.ErrOrStderr(), "warning: %s\n", view.Note)
				}
				for _, s := range statuses {
					statusByLine[s.LineID] = s
				}
			}
			for oi := range view.Options {
				opt := &view.Options[oi]
				for li := range opt.Legs {
					leg := &opt.Legs[li]
					for _, id := range leg.LineIDs {
						s, ok := statusByLine[id]
						if !ok {
							continue
						}
						if leg.LineStatus == "" || severityRank(s.Severity) < severityRank(leg.Severity) {
							leg.LineStatus, leg.Severity, leg.Reason = s.Status, s.Severity, s.Reason
						}
					}
					if leg.LineStatus != "" && isDisruptedSeverity(leg.Severity) {
						leg.Disrupted = true
					}
					if leg.Disrupted {
						opt.Disrupted = true
					}
				}
			}
			if len(view.Options) == 0 {
				if strings.Contains(resp.Type, "DisambiguationResult") {
					view.Note = strings.TrimSpace(view.Note + " TfL could not pin down one of the locations; pass a naptan id, ICS code, postcode or lat,lon")
				} else {
					view.Note = strings.TrimSpace(view.Note + " no journeys returned for this pair")
				}
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			if len(view.Options) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "No journeys found.")
				return nil
			}
			for i, o := range view.Options {
				flag := ""
				if o.Disrupted {
					flag = "  [DISRUPTED]"
				}
				fmt.Fprintf(cmd.OutOrStdout(), "Option %d: %d min%s\n", i+1, o.Minutes, flag)
				for _, l := range o.Legs {
					st := ""
					if l.LineStatus != "" {
						st = " (" + l.LineStatus + ")"
					}
					fmt.Fprintf(cmd.OutOrStdout(), "  %3d min  %s%s\n", l.Minutes, l.Summary, st)
				}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&flagModes, "modes", "", "Comma-separated modes to allow (e.g. tube,bus,walking)")
	cmd.Flags().StringVar(&flagAt, "at", "", "Time as HHmm, e.g. 0815 (default now)")
	cmd.Flags().BoolVar(&flagArrive, "arrive", false, "Treat --at as an arrival time instead of a departure time")
	cmd.Flags().IntVar(&flagLimit, "limit", 3, "Maximum journey options to return")
	return cmd
}
