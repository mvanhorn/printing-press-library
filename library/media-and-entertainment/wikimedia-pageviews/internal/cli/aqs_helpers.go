// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written shared helpers for the AQS novel commands.

package cli

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/wikimedia-pageviews/internal/client"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/wikimedia-pageviews/internal/cliutil"
)

const aqsDay = "20060102"

// aqsDataLag is how far behind "today" daily AQS data reliably lands. Data for
// a day loads after the day ends and can take up to 24 hours, so the default
// window ends two days ago to avoid counting an unloaded day as zero.
const aqsDataLag = 2

// aqsFirstDay is the first day of AQS per-article pageview data.
var aqsFirstDay = time.Date(2015, 7, 1, 0, 0, 0, 0, time.UTC)

// noiseTitles are pages that dominate top lists without reflecting reader
// interest in a topic. Namespace prefixes are the English names, so other
// language projects keep their localized special pages.
var noiseTitles = map[string]bool{"Main_Page": true, "-": true}

var noisePrefixes = []string{"Special:", "Wikipedia:", "File:", "Portal:", "Help:", "Talk:", "User:", "Template:", "Category:", "Draft:", "Module:", "MediaWiki:"}

func isNoiseTitle(t string) bool {
	if noiseTitles[t] {
		return true
	}
	for _, p := range noisePrefixes {
		if strings.HasPrefix(t, p) {
			return true
		}
	}
	return false
}

// parseAQSDate accepts YYYY-MM-DD or YYYYMMDD.
func parseAQSDate(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	for _, layout := range []string{"2006-01-02", aqsDay} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("invalid date %q: use YYYY-MM-DD or YYYYMMDD", s)
}

func defaultEndDay() time.Time {
	now := time.Now().UTC()
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, -aqsDataLag)
}

// resolveWindow turns --days/--start/--end into an inclusive day range.
func resolveWindow(days int, start, end string) (time.Time, time.Time, error) {
	endT := defaultEndDay()
	if end != "" {
		t, err := parseAQSDate(end)
		if err != nil {
			return time.Time{}, time.Time{}, err
		}
		endT = t
	}
	var startT time.Time
	if start != "" {
		t, err := parseAQSDate(start)
		if err != nil {
			return time.Time{}, time.Time{}, err
		}
		startT = t
	} else {
		if days <= 0 {
			return time.Time{}, time.Time{}, fmt.Errorf("--days must be a positive number")
		}
		startT = endT.AddDate(0, 0, -(days - 1))
	}
	if latest := defaultEndDay(); endT.After(latest) {
		return time.Time{}, time.Time{}, fmt.Errorf("end %s is after %s, the latest day AQS has reliably loaded; days not loaded yet would count as zero", endT.Format("2006-01-02"), latest.Format("2006-01-02"))
	}
	if startT.Before(aqsFirstDay) {
		return time.Time{}, time.Time{}, fmt.Errorf("start %s is before %s, when AQS pageview data begins", startT.Format("2006-01-02"), aqsFirstDay.Format("2006-01-02"))
	}
	if startT.After(endT) {
		return time.Time{}, time.Time{}, fmt.Errorf("start %s is after end %s", startT.Format("2006-01-02"), endT.Format("2006-01-02"))
	}
	if endT.Sub(startT) > 3660*24*time.Hour {
		return time.Time{}, time.Time{}, fmt.Errorf("window is longer than 10 years; narrow --start/--end")
	}
	return startT, endT, nil
}

// normalizeTitle converts spaces to underscores, the form AQS expects.
func normalizeTitle(t string) string {
	return strings.ReplaceAll(strings.TrimSpace(t), " ", "_")
}

func isNotFound(err error) bool {
	var apiErr *client.APIError
	return errors.As(err, &apiErr) && apiErr.StatusCode == 404
}

type dayPoint struct {
	Date  string `json:"date"`
	Views int64  `json:"views"`
}

// fetchArticleDaily returns a zero-filled daily series. AQS omits zero days
// and answers 404 when the whole window is zero, not yet loaded, or the title
// does not exist (titles are case-sensitive). Use fetchArticleDailyFound when
// the caller must tell those cases apart from real data.
func fetchArticleDaily(ctx context.Context, c *client.Client, project, article, access, agent string, start, end time.Time) ([]dayPoint, error) {
	s, _, err := fetchArticleDailyFound(ctx, c, project, article, access, agent, start, end)
	return s, err
}

// fetchArticleDailyFound is fetchArticleDaily plus found=false when the
// window has no views at all: AQS answers 404, or (for wrong-case or
// redirect titles) 200 with every day at zero. Both usually mean the title is
// wrong rather than that nobody read the page.
func fetchArticleDailyFound(ctx context.Context, c *client.Client, project, article, access, agent string, start, end time.Time) ([]dayPoint, bool, error) {
	path := "/metrics/pageviews/per-article/" + cliutil.EscapePathParam(project) + "/" + cliutil.EscapePathParam(access) + "/" +
		cliutil.EscapePathParam(agent) + "/" + cliutil.EscapePathParam(normalizeTitle(article)) + "/daily/" + start.Format(aqsDay) + "/" + end.Format(aqsDay)
	got := map[string]int64{}
	raw, err := c.Get(ctx, path, nil)
	if err != nil && !isNotFound(err) {
		return nil, false, err
	}
	if err == nil {
		var resp struct {
			Items []struct {
				Timestamp string `json:"timestamp"`
				Views     int64  `json:"views"`
			} `json:"items"`
		}
		if jerr := json.Unmarshal(raw, &resp); jerr != nil {
			return nil, false, fmt.Errorf("parsing pageviews response: %w", jerr)
		}
		for _, it := range resp.Items {
			if len(it.Timestamp) >= 8 {
				got[it.Timestamp[:8]] += it.Views
			}
		}
	}
	var out []dayPoint
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		k := d.Format(aqsDay)
		out = append(out, dayPoint{Date: d.Format("2006-01-02"), Views: got[k]})
	}
	var total int64
	for _, p := range out {
		total += p.Views
	}
	return out, total > 0, nil
}

type seriesStats struct {
	Total     int64   `json:"total"`
	Days      int     `json:"days"`
	DailyAvg  float64 `json:"daily_avg"`
	Median    float64 `json:"median"`
	PeakDate  string  `json:"peak_date,omitempty"`
	PeakViews int64   `json:"peak_views"`
	ZeroDays  int     `json:"zero_days"`
}

func computeStats(s []dayPoint) seriesStats {
	st := seriesStats{Days: len(s)}
	if len(s) == 0 {
		return st
	}
	vals := make([]float64, 0, len(s))
	for _, p := range s {
		st.Total += p.Views
		if p.Views == 0 {
			st.ZeroDays++
		}
		if p.Views > st.PeakViews || st.PeakDate == "" {
			st.PeakViews, st.PeakDate = p.Views, p.Date
		}
		vals = append(vals, float64(p.Views))
	}
	if st.PeakViews == 0 {
		st.PeakDate = ""
	}
	st.DailyAvg = round2(float64(st.Total) / float64(len(s)))
	st.Median = median(vals)
	return st
}

func median(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	c := append([]float64(nil), v...)
	sort.Float64s(c)
	n := len(c)
	if n%2 == 1 {
		return c[n/2]
	}
	return (c[n/2-1] + c[n/2]) / 2
}

func round2(f float64) float64 {
	if f >= 0 {
		return float64(int64(f*100+0.5)) / 100
	}
	return -float64(int64(-f*100+0.5)) / 100
}

func pctChange(cur, prev int64) *float64 {
	if prev == 0 {
		return nil
	}
	v := round2(float64(cur-prev) / float64(prev) * 100)
	return &v
}

// wantJSON mirrors the generated commands: JSON when asked or when stdout is
// not a terminal.
// outputIsTerminal is a seam so tests can exercise terminal-only output.
var outputIsTerminal = isTerminal

func wantJSON(cmd *cobra.Command, flags *rootFlags) bool {
	return flags.asJSON || flags.selectFields != "" || !outputIsTerminal(cmd.OutOrStdout())
}

// emit prints v as JSON (honoring --select/--compact) or as a table.
func emit(cmd *cobra.Command, flags *rootFlags, v any, headers []string, rows [][]string) error {
	if flags.csv {
		cw := csv.NewWriter(cmd.OutOrStdout())
		_ = cw.Write(headers)
		for _, r := range rows {
			safe := make([]string, len(r))
			for i, c := range r {
				safe[i] = csvSafeCell(cliutil.ScrubTerminal(c))
			}
			_ = cw.Write(safe)
		}
		cw.Flush()
		return cw.Error()
	}
	if flags.plain {
		return writeTable(cmd.OutOrStdout(), headers, rows)
	}
	if wantJSON(cmd, flags) {
		return printJSONFiltered(cmd.OutOrStdout(), v, flags)
	}
	return writeTable(cmd.OutOrStdout(), headers, rows)
}

func writeTable(w io.Writer, headers []string, rows [][]string) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, strings.Join(headers, "\t"))
	for _, r := range rows {
		safe := make([]string, len(r))
		for i, c := range r {
			safe[i] = cliutil.ScrubTerminal(c)
		}
		fmt.Fprintln(tw, strings.Join(safe, "\t"))
	}
	return tw.Flush()
}

func fmtPct(p *float64) string {
	if p == nil {
		return "n/a"
	}
	return fmt.Sprintf("%+.1f%%", *p)
}

func i64(v int64) string { return fmt.Sprintf("%d", v) }

// windowFlags holds the shared article-window flags; each command declares
// them inline so help and verify-skill see them.
type windowFlags struct {
	project, access, agent, start, end string
	days                               int
}

// errNoArticleData explains a whole-window 404, which usually means a typo or
// wrong-case title rather than zero readers.
func errNoArticleData(article, project string, start, end time.Time) error {
	return notFoundErr(fmt.Errorf("no pageviews for %q on %s between %s and %s (AQS titles are case-sensitive and use underscores for spaces)", article, project, start.Format("2006-01-02"), end.Format("2006-01-02")))
}

// lastCompleteMonthEnd is the last day of the previous calendar month. AQS
// loads edit metrics monthly, so edits for the current month are missing.
func lastCompleteMonthEnd(now time.Time) time.Time {
	first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	return first.AddDate(0, 0, -1)
}

// humanTableOutput reports whether the command is printing the padded human
// table, the only mode where extra prose lines may follow the rows.
func humanTableOutput(cmd *cobra.Command, flags *rootFlags) bool {
	return !flags.csv && !flags.plain && !wantJSON(cmd, flags)
}
