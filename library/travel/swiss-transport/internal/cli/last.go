// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/travel/swiss-transport/internal/cliutil"
)

type lastView struct {
	From         string         `json:"from"`
	To           string         `json:"to"`
	ServiceDay   string         `json:"service_day"`
	Last         *connectionRow `json:"last"`
	ScannedPages int            `json:"scanned_pages"`
	ScannedConns int            `json:"scanned_connections"`
	Complete     bool           `json:"complete"`
	Note         string         `json:"note,omitempty"`
}

// serviceDayCutoffHour: departures before this hour on the next calendar day
// may still belong to the requested service day (night trains past midnight).
const serviceDayCutoffHour = 4

// overnightGap: a pause this long between departures that crosses into the
// next calendar day marks the end of the service day; what follows is the
// first service of the next morning.
const overnightGap = 90 * time.Minute

type lastCandidate struct {
	conn tConnection
	dep  time.Time
}

// pickLastOfServiceDay returns the last departure before the overnight pause.
// nextDay is midnight after the service day.
func pickLastOfServiceDay(cands []lastCandidate, nextDay time.Time) *lastCandidate {
	if len(cands) == 0 {
		return nil
	}
	sorted := append([]lastCandidate(nil), cands...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].dep.Before(sorted[j].dep) })
	for i := 0; i+1 < len(sorted); i++ {
		next := sorted[i+1].dep
		if !next.Before(nextDay) && next.Sub(sorted[i].dep) >= overnightGap {
			return &sorted[i]
		}
	}
	return &sorted[len(sorted)-1]
}

func newNovelLastCmd(flags *rootFlags) *cobra.Command {
	var date string
	var via string
	var modes string
	var maxScanPages int

	cmd := &cobra.Command{
		Use:   "last <from> <to>",
		Short: "Find the last connection of the day between two stations.",
		Long: strings.Trim(`
Finds the final connection of a service day between two stations. It asks for
late-evening connections and moves forward in time until results leave the
service day.
Trains after midnight count; the day ends at the first pause of 90 minutes or
more that runs into the next morning (and at 04:00 at the latest).

Use this command for the final connection of the service day.
Do NOT use this command for upcoming departures now; use 'next' instead.`, "\n"),
		Example: strings.Trim(`
  swiss-transport-pp-cli last "Zürich HB" Winterthur
  swiss-transport-pp-cli last Bern Thun --date 2026-12-24 --agent`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "from=Zürich HB;to=Winterthur",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "last")
			}
			from, to, err := twoStationArgs(args)
			if err != nil {
				_ = cmd.Usage()
				return err
			}
			zurich, lerr := time.LoadLocation("Europe/Zurich")
			if lerr != nil {
				zurich = time.FixedZone("CET", 3600)
			}
			day := time.Now().In(zurich)
			if date == "" && day.Hour() < serviceDayCutoffHour {
				// Just after midnight the running service day began yesterday.
				day = day.AddDate(0, 0, -1)
			}
			if date != "" {
				d, perr := time.ParseInLocation("2006-01-02", date, zurich)
				if perr != nil {
					return usageErr(fmt.Errorf("--date must be YYYY-MM-DD, got %q", date))
				}
				day = d
			}
			if maxScanPages < 1 || maxScanPages > 10 {
				return usageErr(fmt.Errorf("--max-scan-pages must be between 1 and 10, got %d", maxScanPages))
			}
			if cliutil.IsDogfoodEnv() && maxScanPages > 2 {
				maxScanPages = 2
			}
			dayStr := day.Format("2006-01-02")
			start := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, zurich)
			// Calendar arithmetic, not 24h: DST changeover days are 23 or 25 hours.
			nextMidnight := time.Date(day.Year(), day.Month(), day.Day()+1, 0, 0, 0, 0, zurich)
			cutoff := time.Date(day.Year(), day.Month(), day.Day()+1, serviceDayCutoffHour, 0, 0, 0, zurich)

			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			// Real-time data: never answer from the 5-minute response cache.
			c.NoCache = true
			view := lastView{From: from, To: to, ServiceDay: dayStr, Complete: true}
			var cands []lastCandidate
			seen := map[string]bool{}
			// scan reads the connections departing from at onwards and reports
			// whether it reached past the service day, whether it held any
			// in-day departure, and the latest departure it saw. The API
			// ignores "page" for longer result lists, so callers move a time
			// cursor instead of paging.
			scan := func(at time.Time) (pastCutoff bool, found bool, latest time.Time, err error) {
				conns, _, ferr := fetchConnections(ctx, c, connectionQuery{
					From: from, To: to, Via: via, Transportations: modes,
					Date: at.Format("2006-01-02"), Time: at.Format("15:04"), Limit: 16,
				})
				if ferr != nil {
					return false, false, latest, ferr
				}
				view.ScannedPages++
				view.ScannedConns += len(conns)
				pastCutoff = len(conns) == 0
				for i := range conns {
					dep, ok := parseAPITime(conns[i].From.Departure)
					if !ok {
						continue
					}
					if dep.After(latest) {
						latest = dep
					}
					if !dep.Before(cutoff) {
						pastCutoff = true
						continue
					}
					if dep.Before(start) {
						continue
					}
					found = true
					key := conns[i].From.Departure + "|" + conns[i].To.Arrival + "|" + strings.Join(conns[i].Products, ",")
					if !seen[key] {
						seen[key] = true
						cands = append(cands, lastCandidate{conn: conns[i], dep: dep})
					}
				}
				return pastCutoff, found, latest, nil
			}
			reachedEnd := false
			cursor := time.Date(day.Year(), day.Month(), day.Day(), 22, 30, 0, 0, zurich)
			for page := 0; page < maxScanPages; page++ {
				pastCutoff, _, latest, ferr := scan(cursor)
				if ferr != nil {
					if page == 0 {
						return classifyAPIError(cmd.OutOrStdout(), ferr, flags)
					}
					fmt.Fprintf(cmd.ErrOrStderr(), "warning: page %d failed (%v); using the pages read so far\n", page, ferr)
					break
				}
				if pastCutoff {
					reachedEnd = true
					break
				}
				next := latest.In(zurich).Truncate(time.Minute).Add(time.Minute)
				if !next.After(cursor) {
					// No later departure came back: the route has ended.
					reachedEnd = true
					break
				}
				cursor = next
			}
			// The route may stop running before 22:30: step back three hours
			// at a time until a batch holds an in-day departure, then walk
			// forward from that batch so a frequent service is read to its end.
			if len(cands) == 0 {
				// Completion is decided by the backward walk below, not by the
				// empty after-22:30 scan: only a walk that reads to the end of
				// the service may claim complete.
				reachedEnd = false
				backAnchor := time.Date(day.Year(), day.Month(), day.Day(), 22, 30, 0, 0, zurich)
				var fwd time.Time
				for step := 1; step <= maxScanPages; step++ {
					at := backAnchor.Add(-3 * time.Hour * time.Duration(step))
					if at.Before(start) {
						at = start
					}
					_, found, latest, ferr := scan(at)
					if ferr != nil {
						fmt.Fprintf(cmd.ErrOrStderr(), "warning: earlier search failed (%v)\n", ferr)
						break
					}
					if found {
						fwd = latest.In(zurich).Truncate(time.Minute).Add(time.Minute)
						break
					}
					if at.Equal(start) {
						break
					}
				}
				if !fwd.IsZero() {
					for page := 0; page < maxScanPages; page++ {
						before := len(cands)
						pastCutoff, _, latest, ferr := scan(fwd)
						if ferr != nil {
							fmt.Fprintf(cmd.ErrOrStderr(), "warning: forward search failed (%v)\n", ferr)
							break
						}
						next := latest.In(zurich).Truncate(time.Minute).Add(time.Minute)
						if pastCutoff || len(cands) == before || !next.After(fwd) {
							reachedEnd = true
							break
						}
						fwd = next
					}
				} else {
					// No in-day departure anywhere: nothing more to find.
					reachedEnd = true
				}
			}
			if best := pickLastOfServiceDay(cands, nextMidnight); best != nil {
				row := newConnectionRow(best.conn)
				view.Last = &row
				view.From = row.From
				view.To = row.To
				for _, cd := range cands {
					if cd.dep.After(best.dep) {
						// A later departure was seen after the overnight gap.
						reachedEnd = true
						break
					}
				}
				if !reachedEnd {
					view.Complete = false
					view.Note = fmt.Sprintf("scanned %d pages without reaching the end of the service day; a later connection may exist", view.ScannedPages)
					if maxScanPages < 10 {
						view.Note += " (raise --max-scan-pages)"
					}
					fmt.Fprintln(cmd.ErrOrStderr(), "warning: "+view.Note)
				}
			} else {
				return notFoundErr(fmt.Errorf("no connection found on service day %s within %d pages; raise --max-scan-pages or check the names with: swiss-transport-pp-cli locations --query %q", dayStr, maxScanPages, from))
			}
			var human []map[string]any
			if view.Last != nil {
				human = []map[string]any{rowToMap(*view.Last)}
			}
			return emitView(cmd, flags, view, human)
		},
	}
	cmd.Flags().StringVar(&date, "date", "", "Service day, YYYY-MM-DD (default today)")
	cmd.Flags().StringVar(&via, "via", "", "Up to two stations to pass through, separated by ; (station names may contain commas)")
	cmd.Flags().StringVar(&modes, "modes", "", "Only these means of transport, comma-separated: train,tram,ship,bus,cableway")
	cmd.Flags().IntVar(&maxScanPages, "max-scan-pages", 3, "Most result pages to read after 22:30 while looking for the last departure (1-10)")
	return cmd
}
