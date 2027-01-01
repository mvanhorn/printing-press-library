// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

type portRestriction struct {
	Start string `json:"start"`
	End   string `json:"end"`
	Text  string `json:"text"`
}

type portBoardView struct {
	Locode        string            `json:"locode"`
	Name          string            `json:"name"`
	Window        string            `json:"window"`
	Source        string            `json:"source"`
	Arrivals      []portVisit       `json:"arrivals"`
	Departures    []portVisit       `json:"departures"`
	InPort        []portVisit       `json:"in_port"`
	Restrictions  []portRestriction `json:"winter_restrictions"`
	FetchFailures []fetchFailure    `json:"fetch_failures,omitempty"`
}

var locodeRe = regexp.MustCompile(`^[A-Za-z]{5}$`)

func newNovelPortCmd(flags *rootFlags) *cobra.Command {
	var flagHours int
	var flagLimit int

	cmd := &cobra.Command{
		Use:   "port [port]",
		Short: "Arrivals, departures and ships in port for one Finnish port with vessel names and winter navigation restrictions.",
		Long: `Port board for one Finnish port (UN/LOCODE like FIHEL, or a port name like Turku):
ships expected to arrive or depart (optionally within --hours), ships currently in port,
and current or upcoming winter navigation restrictions.

Use this command for what is due in or out of one port.
Do NOT use it to track one named vessel; use 'vessel' instead.`,
		Example: `  digitraffic-fi-pp-cli port FIHEL
  digitraffic-fi-pp-cli port Turku --hours 168 --agent`,
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "port=FIHEL;--limit=5"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "port")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("port LOCODE (e.g. FIHEL) or name is required"))
			}
			if flagHours < 0 {
				return usageErr(fmt.Errorf("--hours must be zero (no window) or more"))
			}
			if flagLimit < 1 {
				return usageErr(fmt.Errorf("--limit must be at least 1"))
			}
			q := strings.TrimSpace(strings.Join(args, " "))
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()

			locode, name := strings.ToUpper(q), ""
			var ports struct {
				SsnLocations struct {
					Features []struct {
						Locode     string `json:"locode"`
						Properties struct {
							LocationName string `json:"locationName"`
							Country      string `json:"country"`
						} `json:"properties"`
					} `json:"features"`
				} `json:"ssnLocations"`
			}
			if err := dtGet(ctx, c, dtMarineBase+"/api/port-call/v2/ports", nil, &ports); err != nil {
				if !locodeRe.MatchString(q) {
					return classifyAPIErrorOnly(fmt.Errorf("fetching port list to resolve %q: %w", q, err))
				}
			} else {
				found := false
				lq := strings.ToLower(q)
				// Exact locode first, then Finnish ports by name, then any port by name.
				for pass := 0; pass < 3 && !found; pass++ {
					for _, f := range ports.SsnLocations.Features {
						n := strings.ToLower(f.Properties.LocationName)
						ok := false
						switch pass {
						case 0:
							ok = strings.EqualFold(f.Locode, q)
						case 1:
							ok = strings.HasPrefix(f.Locode, "FI") && (n == lq || strings.HasPrefix(n, lq))
						case 2:
							ok = strings.Contains(n, lq)
						}
						if ok {
							locode, name, found = f.Locode, f.Properties.LocationName, true
							break
						}
					}
				}
				if !found {
					return notFoundErr(fmt.Errorf("no port matches %q; try a UN/LOCODE like FIHEL", q))
				}
			}

			now := time.Now().UTC()
			window := "all known upcoming calls"
			if flagHours > 0 {
				window = fmt.Sprintf("next %dh", flagHours)
			}
			view := portBoardView{Locode: locode, Name: name, Window: window, Source: "port-call v1",
				Arrivals: []portVisit{}, Departures: []portVisit{}, InPort: []portVisit{}, Restrictions: []portRestriction{}}

			// The v1 port-calls feed carries the live agent and port timestamps;
			// v2 visits is sparse today. Fall back to v2 when v1 is unavailable
			// (Digitraffic removes v1 after 2027-07-01).
			visits, err := fetchPortCallsV1(ctx, c, map[string]string{"locode": locode}, 30, 14, 7)
			if err != nil {
				view.FetchFailures = append(view.FetchFailures, fetchFailure{Source: "port-call v1", Error: err.Error()})
				view.Source = "port-call v2 visits"
				if err := dtGet(ctx, c, dtMarineBase+"/api/port-call/v2/visits", map[string]string{"portOfCall": locode}, &visits); err != nil {
					return classifyAPIErrorOnly(fmt.Errorf("fetching port calls for %s: %w", locode, err))
				}
			}
			var limit time.Time
			if flagHours > 0 {
				limit = now.Add(time.Duration(flagHours) * time.Hour)
			}
			inWindow := func(ts string) bool {
				if limit.IsZero() {
					return true
				}
				t, ok := tsTime(ts)
				return ok && !t.After(limit)
			}
			// An expected arrival more than 12h overdue is stale agent data.
			staleBefore := now.Add(-12 * time.Hour)
			for _, v := range visits {
				if view.Name == "" && v.PortName != "" {
					view.Name = v.PortName
				}
				if strings.EqualFold(v.Status, "cancelled") || v.ATD != "" {
					continue
				}
				if v.ATA != "" {
					// An arrival with no departure after 30 days is a record
					// the agent never closed, not a ship still alongside.
					if ata, ok := tsTime(v.ATA); ok && ata.Before(now.AddDate(0, 0, -30)) {
						continue
					}
					view.InPort = append(view.InPort, v)
					if etd, ok := tsTime(v.ETD); ok && etd.After(staleBefore) && inWindow(v.ETD) {
						view.Departures = append(view.Departures, v)
					}
					continue
				}
				if eta, ok := tsTime(v.ETA); ok && eta.After(staleBefore) && inWindow(v.ETA) {
					view.Arrivals = append(view.Arrivals, v)
				}
			}
			byTime := func(xs []portVisit, key func(portVisit) string) {
				sort.SliceStable(xs, func(i, j int) bool {
					ti, _ := tsTime(key(xs[i]))
					tj, _ := tsTime(key(xs[j]))
					return ti.Before(tj)
				})
			}
			byTime(view.Arrivals, func(v portVisit) string { return v.ETA })
			byTime(view.Departures, func(v portVisit) string { return v.ETD })
			byTime(view.InPort, func(v portVisit) string { return v.ATA })
			view.Arrivals = boundedTake(view.Arrivals, flagLimit)
			view.Departures = boundedTake(view.Departures, flagLimit)
			view.InPort = boundedTake(view.InPort, flagLimit)

			var wn struct {
				Properties struct {
					Name         string `json:"name"`
					Restrictions []struct {
						StartTime       string `json:"startTime"`
						EndTime         string `json:"endTime"`
						TextCompilation string `json:"textCompilation"`
					} `json:"restrictions"`
				} `json:"properties"`
			}
			if strings.HasPrefix(locode, "FI") {
				if err := dtGet(ctx, c, dtMarineBase+"/api/winter-navigation/v2/locations/"+locode, nil, &wn); err == nil {
					for _, r := range wn.Properties.Restrictions {
						end, err := time.Parse(time.RFC3339, r.EndTime)
						if r.EndTime != "" && err == nil && end.Before(now) {
							continue // expired
						}
						view.Restrictions = append(view.Restrictions, portRestriction{Start: r.StartTime, End: r.EndTime, Text: r.TextCompilation})
					}
					if view.Name == "" {
						view.Name = wn.Properties.Name
					}
				} else if !isNotFound(err) {
					view.FetchFailures = append(view.FetchFailures, fetchFailure{Source: "winter-navigation", Error: err.Error()})
				}
			}
			if len(view.FetchFailures) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d lookups failed; see fetch_failures\n", len(view.FetchFailures))
			}
			return printJSONFilteredKeep(cmd.OutOrStdout(), view, flags, portVisitKeepFields...)
		},
	}
	cmd.Flags().IntVar(&flagHours, "hours", 0, "Only arrivals/departures within the next N hours (0 = every known upcoming call)")
	cmd.Flags().IntVar(&flagLimit, "limit", 20, "Maximum ships to list in each of arrivals, departures and in port")
	return cmd
}
