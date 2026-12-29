// Copyright 2026 github-actionsbot and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command: lockout-risk pacing check from local history.
// pp:data-source local

package cli

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

// Flow's "unusual activity" refusals, as measured by gflow-cli
// (ACCOUNT_SAFETY): more than 8 submits in 120 s, 14 in 90 s, about 90
// images a day; a refusal lasts about 20 minutes. Free accounts cannot
// generate video during peak hours, roughly 14:00-17:00 UTC.
var paceLimits = []paceLimit{
	{Name: "120s", Window: 120 * time.Second, Trigger: 9, Unit: "submits", Source: "more than 8 submits in 120 s"},
	{Name: "90s", Window: 90 * time.Second, Trigger: 14, Unit: "submits", Source: "14 submits in 90 s"},
	{Name: "24h_images", Window: 24 * time.Hour, Trigger: 90, Unit: "images", Source: "about 90 images a day"},
}

const (
	paceRefusalWindow = 20 * time.Minute
	pacePeakStartUTC  = 14
	pacePeakEndUTC    = 17
	paceElevatedRatio = 0.75
)

type paceLimit struct {
	Name    string
	Window  time.Duration
	Trigger int // this many in the window draws a refusal
	Unit    string
	Source  string
}

// paceEvent is one submit at a time. Outputs is how many results the
// submit asked for (0 means 1): it counts toward the images-per-day window
// only, since one submit is one request whatever its output count.
type paceEvent struct {
	At      time.Time
	Image   bool
	Outputs int
}

func (e paceEvent) weight(imagesOnly bool) int {
	if imagesOnly && e.Outputs > 1 {
		return e.Outputs
	}
	return 1
}

type paceWindow struct {
	Window        string `json:"window"`
	Count         int    `json:"count"`
	FromMedia     int    `json:"from_media"`
	FromHandoffs  int    `json:"from_handoffs"`
	Threshold     int    `json:"refused_at"`
	Unit          string `json:"unit"`
	Basis         string `json:"basis"`
	NextSafeAt    string `json:"next_safe_at"`
	AtOrOverLimit bool   `json:"at_or_over_limit"`
}

type paceReport struct {
	Now              string       `json:"now"`
	Risk             string       `json:"risk"`
	NextSafeAt       string       `json:"next_safe_at"`
	WaitSeconds      int          `json:"wait_seconds"`
	Windows          []paceWindow `json:"windows"`
	PeakWindowActive bool         `json:"peak_window_active"`
	PeakWindow       string       `json:"peak_window"`
	LastSubmitAt     string       `json:"last_submit_at,omitempty"`
	Notes            []string     `json:"notes"`
}

// windowCount counts events in (now-w, now], optionally images only.
func windowCount(events []paceEvent, now time.Time, w time.Duration, imagesOnly bool) int {
	n := 0
	for _, e := range events {
		if imagesOnly && !e.Image {
			continue
		}
		if e.At.After(now.Add(-w)) && !e.At.After(now) {
			n += e.weight(imagesOnly)
		}
	}
	return n
}

// nextSafeFor is the earliest time >= now when one more event keeps the
// window under trigger: the oldest events must age out first.
func nextSafeFor(events []paceEvent, now time.Time, l paceLimit, imagesOnly bool) time.Time {
	var in []time.Time
	for _, e := range events {
		if imagesOnly && !e.Image {
			continue
		}
		if e.At.After(now.Add(-l.Window)) && !e.At.After(now) {
			for k := 0; k < e.weight(imagesOnly); k++ {
				in = append(in, e.At)
			}
		}
	}
	sort.Slice(in, func(i, j int) bool { return in[i].Before(in[j]) })
	allowed := l.Trigger - 1 // events allowed in the window including the next one
	if len(in)+1 <= allowed {
		return now
	}
	drop := len(in) + 1 - allowed
	return in[drop-1].Add(l.Window).Add(time.Second)
}

// computePace turns the two event sources into the report. Media records
// and handoff events describe the same submits from two sides, so each
// window uses the larger of the two counts rather than their sum.
func computePace(media, handoffs []paceEvent, now time.Time) paceReport {
	r := paceReport{Now: now.Format(time.RFC3339), Windows: make([]paceWindow, 0, len(paceLimits)), Notes: make([]string, 0),
		PeakWindow: fmt.Sprintf("%02d:00-%02d:00 UTC", pacePeakStartUTC, pacePeakEndUTC)}
	safe := now
	risk := 0 // 0 low, 1 elevated, 2 high
	var last time.Time
	for _, src := range [][]paceEvent{media, handoffs} {
		for _, e := range src {
			if e.At.After(last) && !e.At.After(now) {
				last = e.At
			}
		}
	}
	for _, l := range paceLimits {
		images := l.Unit == "images"
		fm, fh := windowCount(media, now, l.Window, images), windowCount(handoffs, now, l.Window, images)
		src := media
		if fh > fm {
			src = handoffs
		}
		count := fm
		if fh > count {
			count = fh
		}
		ns := nextSafeFor(src, now, l, images)
		w := paceWindow{Window: l.Name, Count: count, FromMedia: fm, FromHandoffs: fh, Threshold: l.Trigger, Unit: l.Unit,
			Basis: l.Source, NextSafeAt: ns.Format(time.RFC3339), AtOrOverLimit: count >= l.Trigger}
		r.Windows = append(r.Windows, w)
		switch {
		case count >= l.Trigger || count+1 >= l.Trigger:
			risk = 2
		case float64(count+1) >= paceElevatedRatio*float64(l.Trigger) && risk < 1:
			risk = 1
		}
		if ns.After(safe) {
			safe = ns
		}
		if count >= l.Trigger && !last.IsZero() {
			if t := last.Add(paceRefusalWindow); t.After(safe) {
				safe = t
			}
			r.Notes = append(r.Notes, fmt.Sprintf("the %s window is at or over Flow's limit (%s); if Flow showed \"unusual activity\", the refusal lasts about 20 minutes", l.Name, l.Source))
		}
	}
	for _, w := range r.Windows {
		if w.FromHandoffs > 0 {
			r.Notes = append(r.Notes, "handoff counts are items handed off, actual submit time unknown: 'queue handoff' records when the prompts were handed to the browser, not when each was submitted")
			break
		}
	}
	r.Risk = []string{"low", "elevated", "high"}[risk]
	r.NextSafeAt = safe.Format(time.RFC3339)
	r.WaitSeconds = int(safe.Sub(now).Round(time.Second).Seconds())
	if !last.IsZero() {
		r.LastSubmitAt = last.Format(time.RFC3339)
	}
	h := now.UTC().Hour()
	r.PeakWindowActive = h >= pacePeakStartUTC && h < pacePeakEndUTC
	if r.PeakWindowActive {
		r.Notes = append(r.Notes, "peak window is active: free accounts cannot generate video until 17:00 UTC")
	}
	return r
}

func newNovelPaceCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "pace",
		Short: "Estimate how close you are to Flow's 'unusual activity' lockout and the earliest safe next submit, from the submits this CLI has recorded.",
		Long: strings.Trim(`
Estimate how close you are to Flow's 'unusual activity' lockout and the
earliest safe next submit, from the submits this CLI has recorded.

Counts your recent submits from local history: generations the store has seen
(media created_at) and items opened with 'queue handoff' (one submit per item;
its output count only for the images-per-day window; the handoff time stands
in for the unknown submit time).
The two sources describe the same submits, so each window uses the larger
count. The counts are compared with the thresholds gflow-cli measured: more
than 8 submits in 120 s, 14 in 90 s, about 90 images a day; a refusal lasts
about 20 minutes. Output is a risk level (low, elevated, high), the earliest
safe next submit, and whether the free-tier video peak window (14:00-17:00
UTC) is active. Counts only cover what this CLI has recorded; run
'flow-pp-cli sync' first when you submitted from elsewhere.`, "\n"),
		Example: strings.Trim(`
  flow-pp-cli pace --agent
  flow-pp-cli pace --json --select risk,next_safe_at,wait_seconds`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "local"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "pace")
			}
			if len(args) > 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("pace takes no arguments (got %q)", strings.Join(args, " ")))
			}
			now := time.Now().UTC()
			since := now.Add(-24 * time.Hour)
			var media, handoffs []paceEvent
			s, path, exists, err := localStore(cmd.Context())
			if err != nil {
				return err
			}
			if s != nil {
				defer s.Close()
				rows, err := loadLocalMedia(s, mediaFilter{Since: since})
				if err != nil {
					return fmt.Errorf("reading media from %s: %w", path, err)
				}
				for _, m := range rows {
					if t, ok := parseFlowTime(m.CreatedAt); ok {
						media = append(media, paceEvent{At: t, Image: m.Kind == "image"})
					}
				}
				evs, err := loadHandoffEvents(s, since)
				if err != nil {
					return fmt.Errorf("reading handoff events from %s: %w", path, err)
				}
				for _, e := range evs {
					// One handed-off item is one submit; its output count only
					// matters for the images-per-day budget.
					handoffs = append(handoffs, paceEvent{At: e.Time, Image: e.Kind == "image", Outputs: e.Count})
				}
			}
			report := computePace(media, handoffs, now)
			if !exists {
				noLocalMirrorHint(cmd.ErrOrStderr(), path, "run: flow-pp-cli sync to record recent generations")
				report.Notes = append(report.Notes, "no local history yet; counts are zero only because nothing has been recorded")
			} else if len(media) == 0 && len(handoffs) == 0 {
				report.Notes = append(report.Notes, "no submits recorded in the last 24 h; run `flow-pp-cli sync` if you generated from the browser")
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), report, flags)
			}
			w := cmd.OutOrStdout()
			fmt.Fprintf(w, "Risk: %s. Next safe submit: %s", report.Risk, report.NextSafeAt)
			if report.WaitSeconds > 0 {
				fmt.Fprintf(w, " (wait %s)", humanDuration(time.Duration(report.WaitSeconds)*time.Second))
			}
			fmt.Fprintln(w)
			tw := newTabWriter(w)
			fmt.Fprintln(tw, "WINDOW\tCOUNT\tREFUSED AT\tMEDIA\tHANDOFFS\tBASIS")
			for _, x := range report.Windows {
				fmt.Fprintf(tw, "%s\t%d %s\t%d\t%d\t%d\t%s\n", x.Window, x.Count, x.Unit, x.Threshold, x.FromMedia, x.FromHandoffs, x.Basis)
			}
			_ = tw.Flush()
			fmt.Fprintf(w, "Peak window (%s, free accounts, video): active=%v\n", report.PeakWindow, report.PeakWindowActive)
			for _, n := range report.Notes {
				fmt.Fprintf(w, "note: %s\n", n)
			}
			return nil
		},
	}
	return cmd
}
