// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

type osrmStep struct {
	Distance float64 `json:"distance"`
	Duration float64 `json:"duration"`
	Name     string  `json:"name"`
	Ref      string  `json:"ref"`
	Maneuver struct {
		Type     string `json:"type"`
		Modifier string `json:"modifier"`
		Exit     int    `json:"exit"`
	} `json:"maneuver"`
}

type osrmRouteResp struct {
	Routes []osrmRouteObj `json:"routes"`
}

type directionStep struct {
	Step        int     `json:"step"`
	Leg         int     `json:"leg"`
	Instruction string  `json:"instruction"`
	Road        string  `json:"road"`
	DistanceM   float64 `json:"distance_m"`
	DurationS   float64 `json:"duration_s"`
}

type directionsResult struct {
	From      string          `json:"from"`
	To        string          `json:"to"`
	Via       []string        `json:"via"`
	DurationS float64         `json:"total_duration_s"`
	DistanceM float64         `json:"total_distance_m"`
	Steps     []directionStep `json:"steps"`
}

func stepRoad(s osrmStep) string {
	name := cleanRemoteText(s.Name)
	ref := cleanRemoteText(s.Ref)
	switch {
	case name != "" && ref != "" && !strings.Contains(name, ref):
		return name + " (" + ref + ")"
	case name != "":
		return name
	default:
		return ref
	}
}

// stepInstruction renders an OSRM maneuver as an English sentence.
func stepInstruction(s osrmStep, lastLeg bool) string {
	road := stepRoad(s)
	onto := ""
	if road != "" {
		onto = " onto " + road
	}
	mod := cleanRemoteText(s.Maneuver.Modifier)
	modWord := ""
	if mod != "" {
		modWord = " " + mod
	}
	switch cleanRemoteText(s.Maneuver.Type) {
	case "depart":
		if road != "" {
			return "Head out on " + road
		}
		return "Head out"
	case "arrive":
		if lastLeg {
			return "Arrive at your destination"
		}
		return "Arrive at the waypoint"
	case "turn":
		if mod == "uturn" {
			return "Make a U-turn" + onto
		}
		return "Turn" + modWord + onto
	case "new name":
		return "Continue" + onto
	case "continue":
		return "Continue" + modWord + onto
	case "merge":
		return "Merge" + modWord + onto
	case "on ramp":
		return "Take the ramp" + modWord + onto
	case "off ramp":
		return "Take the exit" + modWord + onto
	case "fork":
		return "Keep" + modWord + " at the fork" + onto
	case "end of road":
		return "At the end of the road turn" + modWord + onto
	case "roundabout", "rotary":
		if s.Maneuver.Exit > 0 {
			return fmt.Sprintf("At the roundabout take exit %d%s", s.Maneuver.Exit, onto)
		}
		return "Enter the roundabout" + onto
	case "roundabout turn":
		return "At the roundabout turn" + modWord + onto
	case "exit roundabout", "exit rotary":
		return "Exit the roundabout" + onto
	default:
		return "Continue" + onto
	}
}

func buildDirections(resp osrmRouteResp) (directionsResult, error) {
	if len(resp.Routes) == 0 {
		return directionsResult{}, fmt.Errorf("OSRM returned no route")
	}
	r := resp.Routes[0]
	res := directionsResult{Via: make([]string, 0), DurationS: round1(r.Duration), DistanceM: round1(r.Distance), Steps: make([]directionStep, 0)}
	n := 0
	for li, leg := range r.Legs {
		for _, s := range leg.Steps {
			n++
			res.Steps = append(res.Steps, directionStep{Step: n, Leg: li + 1, Instruction: stepInstruction(s, li == len(r.Legs)-1), Road: stepRoad(s), DistanceM: round1(s.Distance), DurationS: round1(s.Duration)})
		}
	}
	return res, nil
}

func newNovelDirectionsCmd(flags *rootFlags) *cobra.Command {
	var flagProfile, flagExclude string

	cmd := &cobra.Command{
		Use:   "directions <from> <to> [via...]",
		Short: "Numbered turn-by-turn instructions with road names and distances for a drive.",
		Long: `Print numbered turn-by-turn instructions for a drive, from one OSRM route call with steps.
Coordinates are lon,lat; extra coordinates after <to> are visited in order after it.
Put -- before the coordinates when the first one is negative.`,
		Example:     "  osrm-pp-cli directions 13.388860,52.517037 13.397634,52.529407",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "from=13.388860,52.517037;to=13.397634,52.529407"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "directions")
			}
			coords, err := parseOSRMCoords(args)
			if err != nil {
				return osrmMissingInput(cmd, flags, "directions", err)
			}
			if len(coords) < 2 {
				return osrmMissingInput(cmd, flags, "directions", fmt.Errorf("need <from> and <to> coordinates"))
			}
			params := map[string]string{"steps": "true", "overview": "false"}
			if flagExclude != "" {
				params["exclude"] = flagExclude
			}
			var resp osrmRouteResp
			if err := osrmCall(cmd, flags, "route", flagProfile, coords, params, &resp); err != nil {
				return err
			}
			res, err := buildDirections(resp)
			if err != nil {
				return apiErr(err)
			}
			res.From, res.To = coords[0].Input, coords[len(coords)-1].Input
			for _, v := range coords[1 : len(coords)-1] {
				res.Via = append(res.Via, v.Input)
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), res, flags)
			}
			out := cmd.OutOrStdout()
			if len(res.Via) > 0 {
				fmt.Fprintf(out, "From %s to %s (via %s)\nTotal: %s, %s\n\n", res.From, res.To, strings.Join(res.Via, ", "), humanDuration(res.DurationS), humanDistance(res.DistanceM))
			} else {
				fmt.Fprintf(out, "From %s to %s\nTotal: %s, %s\n\n", res.From, res.To, humanDuration(res.DurationS), humanDistance(res.DistanceM))
			}
			for _, s := range res.Steps {
				if s.DistanceM > 0 {
					fmt.Fprintf(out, "%3d. %s (%s)\n", s.Step, s.Instruction, humanDistance(s.DistanceM))
				} else {
					fmt.Fprintf(out, "%3d. %s\n", s.Step, s.Instruction)
				}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&flagProfile, "routing-profile", "driving", "OSRM routing profile (the public demo serves driving only)")
	cmd.Flags().StringVar(&flagExclude, "exclude", "", "Comma-separated road classes to avoid, e.g. motorway,toll,ferry")
	return cmd
}
