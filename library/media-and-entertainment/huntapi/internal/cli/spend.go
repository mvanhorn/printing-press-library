// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source auto

package cli

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/huntapi/internal/config"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/huntapi/internal/store"
)

type spendGroup struct {
	Key       string `json:"key"`
	Jobs      int    `json:"jobs"`
	Completed int    `json:"completed"`
	Failed    int    `json:"failed"`
	Pending   int    `json:"pending"`
}

type spendBalance struct {
	Remaining   *int64 `json:"remaining"`
	TotalUsed   *int64 `json:"total_used"`
	RenewalDate string `json:"renewal_date,omitempty"`
	Source      string `json:"source"`
	AsOf        string `json:"as_of,omitempty"`
}

type spendDrift struct {
	APIUsedInWindow  *int64 `json:"api_used_in_window"`
	LocalJobsInSpan  int    `json:"local_jobs_in_span"`
	UntrackedCredits *int64 `json:"untracked_credits"`
	Note             string `json:"note,omitempty"`
}

type spendOutput struct {
	Since          string       `json:"since"`
	By             string       `json:"by"`
	Groups         []spendGroup `json:"groups"`
	JobsSubmitted  int          `json:"jobs_submitted"`
	WindowDays     float64      `json:"window_days"`
	BurnPerDay     float64      `json:"burn_per_day"`
	Balance        spendBalance `json:"balance"`
	RunwayDays     *float64     `json:"runway_days"`
	DaysToRenewal  *float64     `json:"days_to_renewal"`
	LastsToRenewal *bool        `json:"lasts_to_renewal"`
	Drift          spendDrift   `json:"drift"`
}

func parseLooseTime(v string) (time.Time, bool) {
	v = strings.TrimSpace(v)
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02"} {
		if t, err := time.Parse(layout, v); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func spendKey(j huntJob, by string) string {
	t, ok := parseLooseTime(firstNonEmpty(j.SubmittedAt, j.CreatedAt, j.UpdatedAt))
	switch by {
	case "endpoint":
		return firstNonEmpty(j.Endpoint, "unknown")
	case "extractor":
		return firstNonEmpty(strings.ToLower(j.Extractor), "unknown")
	case "week":
		if !ok {
			return "unknown"
		}
		y, w := t.UTC().ISOWeek()
		return fmt.Sprintf("%d-W%02d", y, w)
	default:
		if !ok {
			return "unknown"
		}
		return t.UTC().Format("2006-01-02")
	}
}

func newNovelSpendCmd(flags *rootFlags) *cobra.Command {
	var flagBy, flagSince string
	var flagNoLive bool

	cmd := &cobra.Command{
		Use:   "spend",
		Short: "See credits spent per day, week, endpoint or platform, your burn rate and how many days the balance lasts until renewal.",
		Long: `Group the download jobs in local history (1 credit each) by day, week,
endpoint or platform (extractor), compute the burn rate over the window, and
compare it with your balance: live from /v1/usage unless --no-live or
--data-source local, else the latest recorded snapshot (--data-source live
fails instead of using a snapshot). Runway is how many days the balance lasts
at that rate; drift compares the API's own usage counter with local jobs to show
credits spent outside this CLI.

Use this command for spend history, burn rate and runway. Do NOT use it for the
raw current balance; use 'usage' instead.`,
		Example: `  huntapi-pp-cli spend --by week --since 30d --agent
  huntapi-pp-cli spend --by extractor --no-live`,
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "auto",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "spend")
			}
			by := strings.ToLower(firstNonEmpty(flagBy, "day"))
			switch by {
			case "day", "week", "endpoint", "extractor":
			default:
				return usageErr(fmt.Errorf("invalid --by %q: use day, week, endpoint or extractor", flagBy))
			}
			sinceRaw := firstNonEmpty(flagSince, "30d")
			since, err := parseSinceFlag(sinceRaw)
			if err != nil {
				return err
			}
			ctx := withNoRecord(cmd.Context())
			stderr := cmd.ErrOrStderr()
			out := spendOutput{Since: since.UTC().Format(time.RFC3339), By: by, Groups: make([]spendGroup, 0), Balance: spendBalance{Source: "none"}}

			// Live balance first, recorded as a snapshot so it is part of drift.
			var db *store.Store
			var err2 error
			liveProblem, noKey := "", false
			// --data-source local never calls the API; live never falls back
			// to a recorded snapshot.
			if flagNoLive && flags.dataSource == "live" {
				return usageErr(fmt.Errorf("--no-live and --data-source live contradict each other"))
			}
			noLive := flagNoLive || flags.dataSource == "local"
			if !noLive {
				db = openHuntStoreForWrite(ctx, stderr)
				c, cErr := flags.newClient()
				if cfg, lErr := config.Load(flags.configPath); lErr == nil && strings.TrimSpace(cfg.HuntapiApiKey) == "" {
					cErr = fmt.Errorf("%s", noAuthSetupHint)
					noKey = true
				}
				if cErr == nil {
					if u, uErr := fetchUsage(ctx, c, db); uErr == nil {
						rem, used := u.Remaining, u.TotalUsed
						out.Balance = spendBalance{Remaining: &rem, TotalUsed: &used, RenewalDate: u.RenewalDate, Source: "live", AsOf: nowUTC()}
					} else {
						liveProblem = apiErrorText(uErr)
					}
				} else {
					liveProblem = cErr.Error()
				}
			} else if db, err2 = openHuntStoreIfPresent(ctx); err2 != nil {
				return err2
			}
			var jobs []huntJob
			var snaps []huntUsageSnapshot
			if db != nil {
				defer db.Close()
				all, err := listHuntJobs(ctx, db, huntJobFilter{Since: since})
				if err != nil {
					return err
				}
				// Only jobs this machine submitted cost a credit here; jobs that
				// were only polled (submitted elsewhere) are not spend.
				jobs = make([]huntJob, 0, len(all))
				for _, j := range all {
					if j.SubmittedAt != "" {
						jobs = append(jobs, j)
					}
				}
				if snaps, err = listUsageSnapshots(ctx, db, time.Time{}); err != nil {
					return err
				}
			} else {
				fmt.Fprintf(stderr, "no local history yet at %s; spend counts jobs this CLI records\n", huntDBPath())
			}
			if liveProblem != "" && flags.dataSource == "live" {
				if noKey {
					return authErr(fmt.Errorf("--data-source live needs the live balance: %s", liveProblem))
				}
				return apiErr(fmt.Errorf("--data-source live needs the live balance: %s", liveProblem))
			}
			if liveProblem != "" {
				if len(snaps) > 0 {
					warnf(stderr, "live balance unavailable (%s); using the latest recorded snapshot", liveProblem)
				} else {
					warnf(stderr, "live balance unavailable (%s); no recorded balance either, so runway is unknown", liveProblem)
				}
			}
			if out.Balance.Source == "none" && len(snaps) > 0 {
				last := snaps[len(snaps)-1]
				rem, used := last.Remaining, last.TotalUsed
				out.Balance = spendBalance{Remaining: &rem, TotalUsed: &used, RenewalDate: last.RenewalDate, Source: "snapshot", AsOf: last.TakenAt}
				if t, ok := parseLooseTime(last.TakenAt); ok && flags.maxAge > 0 && time.Since(t) > flags.maxAge {
					fmt.Fprintf(stderr, "balance snapshot is %s old (over --max-age %s); run spend without --no-live, or usage, to refresh it\n", time.Since(t).Round(time.Minute), flags.maxAge)
				}
			}

			groups := map[string]*spendGroup{}
			earliest := time.Now()
			for _, j := range jobs {
				k := spendKey(j, by)
				g := groups[k]
				if g == nil {
					g = &spendGroup{Key: k}
					groups[k] = g
				}
				g.Jobs++
				switch {
				case j.Status == "CompletedJob":
					g.Completed++
				case isTerminalStatus(j.Status):
					g.Failed++
				default:
					g.Pending++
				}
				if t, ok := parseLooseTime(firstNonEmpty(j.SubmittedAt, j.CreatedAt, j.UpdatedAt)); ok && t.Before(earliest) {
					earliest = t
				}
			}
			for _, g := range groups {
				out.Groups = append(out.Groups, *g)
			}
			sort.Slice(out.Groups, func(a, b int) bool {
				if by == "day" || by == "week" {
					return out.Groups[a].Key < out.Groups[b].Key
				}
				return out.Groups[a].Jobs > out.Groups[b].Jobs
			})
			out.JobsSubmitted = len(jobs)

			start := since
			if !cmd.Flags().Changed("since") && len(jobs) > 0 && earliest.After(since) {
				start = earliest
			}
			out.WindowDays = math.Max(1, time.Since(start).Hours()/24)
			out.WindowDays = math.Round(out.WindowDays*10) / 10
			out.BurnPerDay = math.Round(float64(len(jobs))/out.WindowDays*100) / 100

			if out.Balance.Remaining != nil && out.BurnPerDay > 0 {
				r := math.Round(float64(*out.Balance.Remaining)/out.BurnPerDay*10) / 10
				out.RunwayDays = &r
			}
			if t, ok := parseLooseTime(out.Balance.RenewalDate); ok {
				d := math.Round(time.Until(t).Hours()/24*10) / 10
				out.DaysToRenewal = &d
				if out.Balance.Remaining != nil {
					lasts := out.RunwayDays == nil || *out.RunwayDays >= d
					out.LastsToRenewal = &lasts
				}
			}

			// Drift: API usage counter growth vs jobs recorded locally over the same span.
			var inWindow []huntUsageSnapshot
			for _, s := range snaps {
				if t, ok := parseLooseTime(s.TakenAt); ok && !t.Before(since) {
					inWindow = append(inWindow, s)
				}
			}
			if len(inWindow) >= 2 {
				first, last := inWindow[0], inWindow[len(inWindow)-1]
				used := last.TotalUsed - first.TotalUsed
				t0, _ := parseLooseTime(first.TakenAt)
				t1, _ := parseLooseTime(last.TakenAt)
				local := 0
				for _, j := range jobs {
					if t, ok := parseLooseTime(firstNonEmpty(j.SubmittedAt, j.CreatedAt)); ok && t.After(t0) && !t.After(t1) {
						local++
					}
				}
				untracked := used - int64(local)
				out.Drift = spendDrift{APIUsedInWindow: &used, LocalJobsInSpan: local, UntrackedCredits: &untracked}
				if untracked > 0 {
					out.Drift.Note = fmt.Sprintf("%d credits were spent outside this CLI (dashboard, SDKs, other keys) between %s and %s", untracked, first.TakenAt, last.TakenAt)
				}
			} else {
				out.Drift.Note = "needs two usage snapshots in the window; each 'usage' or 'spend' run records one"
			}

			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				line := fmt.Sprintf("%d jobs over %.1f days, %.2f credits/day", out.JobsSubmitted, out.WindowDays, out.BurnPerDay)
				if out.Balance.Remaining != nil {
					line += fmt.Sprintf("; %d remaining (%s)", *out.Balance.Remaining, out.Balance.Source)
				}
				if out.RunwayDays != nil {
					line += fmt.Sprintf(", runway %.1f days", *out.RunwayDays)
				}
				if out.DaysToRenewal != nil {
					line += fmt.Sprintf(", renewal in %.1f days", *out.DaysToRenewal)
				}
				fmt.Fprintln(stderr, line)
				if out.Drift.UntrackedCredits != nil && *out.Drift.UntrackedCredits > 0 {
					fmt.Fprintln(stderr, out.Drift.Note)
				}
			}
			// The --agent envelope reports where the balance really came from.
			if out.Balance.Source == "live" {
				flags.agentSource = "live"
			} else {
				flags.agentSource = "local"
			}
			rows := make([]map[string]any, 0, len(out.Groups))
			for _, g := range out.Groups {
				rows = append(rows, toRow(g))
			}
			return emitResult(cmd, flags, out, rows, "no jobs in the window")
		},
	}
	cmd.Flags().StringVar(&flagBy, "by", "day", "Group by day, week, endpoint or extractor (platform)")
	cmd.Flags().StringVar(&flagSince, "since", "30d", "Window to look at: 30d, 2w, 12h or a date (2026-11-01)")
	cmd.Flags().BoolVar(&flagNoLive, "no-live", false, "Do not call /v1/usage; use the latest recorded snapshot")
	return cmd
}
