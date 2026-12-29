// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live
// pp:client-call

package cli

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

// windowStats summarizes the priced points of one period.
type windowStats struct {
	Days       int      `json:"days"`
	Points     int      `json:"points"`
	Low        *float64 `json:"low"`
	High       *float64 `json:"high"`
	Average    *float64 `json:"average"`
	Median     *float64 `json:"median"`
	Percentile *float64 `json:"percentile"`
	VsLowPct   *float64 `json:"vs_low_pct"`
	VsAvgPct   *float64 `json:"vs_avg_pct"`
}

type wasCheck struct {
	Claimed      float64 `json:"claimed"`
	SeenAtOrOver bool    `json:"seen_at_or_over"`
	LastSeenAt   string  `json:"last_seen_at,omitempty"`
	HighestSeen  float64 `json:"highest_seen"`
	Days         int     `json:"days"`
	Note         string  `json:"note"`
}

type verdictView struct {
	ASIN        string   `json:"asin"`
	Marketplace string   `json:"marketplace"`
	Currency    string   `json:"currency"`
	Price       *float64 `json:"price"`
	PriceAt     string   `json:"price_at,omitempty"`
	PriceSource string   `json:"price_source"`
	InStock     *bool    `json:"in_stock"`
	// LastKnownPrice is the newest older price when the latest read found no offer.
	LastKnownPrice   *float64      `json:"last_known_price,omitempty"`
	LastKnownPriceAt string        `json:"last_known_price_at,omitempty"`
	Verdict          string        `json:"verdict"`
	Reason           string        `json:"reason"`
	Windows          []windowStats `json:"windows"`
	Was              *wasCheck     `json:"was,omitempty"`
	HistoryDays      int           `json:"history_days"`
	HistoryLimited   bool          `json:"history_limited"`
	Note             string        `json:"note,omitempty"`
}

// parseDaysList parses "30,90,365" into sorted, de-duplicated periods.
func parseDaysList(s string) ([]int, error) {
	seen := map[int]bool{}
	var out []int
	for _, part := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' }) {
		n, err := strconv.Atoi(strings.TrimSuffix(strings.TrimSpace(part), "d"))
		if err != nil || n < 1 || n > 730 {
			return nil, usageErr(fmt.Errorf("invalid --days %q: use periods of 1 to 730 days, such as 30,90,365", s))
		}
		if !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	if len(out) == 0 {
		return nil, usageErr(fmt.Errorf("--days needs at least one period, such as 30,90,365"))
	}
	sort.Ints(out)
	return out, nil
}

func parseTime(s string) (time.Time, bool) {
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05", "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// pricesSince returns the non-null prices of points at or after since.
func pricesSince(pts []pricePoint, since time.Time) []float64 {
	var out []float64
	for _, p := range pts {
		if p.Price == nil {
			continue
		}
		if t, ok := parseTime(p.CheckedAt); ok && t.Before(since) {
			continue
		}
		out = append(out, *p.Price)
	}
	return out
}

// percentileOf returns the share of prices strictly below v, in percent.
func percentileOf(prices []float64, v float64) float64 {
	if len(prices) == 0 {
		return 0
	}
	below := 0
	for _, p := range prices {
		if p < v-1e-9 {
			below++
		}
	}
	return round2(100 * float64(below) / float64(len(prices)))
}

// quantile returns the q-th quantile (0..1) of prices, nearest rank.
func quantile(prices []float64, q float64) float64 {
	s := append([]float64(nil), prices...)
	sort.Float64s(s)
	if len(s) == 0 {
		return 0
	}
	i := int(math.Ceil(q*float64(len(s)))) - 1
	if i < 0 {
		i = 0
	}
	if i >= len(s) {
		i = len(s) - 1
	}
	return s[i]
}

func statsFor(days int, prices []float64, current *float64) windowStats {
	ws := windowStats{Days: days, Points: len(prices)}
	if len(prices) == 0 {
		return ws
	}
	lo, hi, sum := prices[0], prices[0], 0.0
	for _, p := range prices {
		lo, hi, sum = math.Min(lo, p), math.Max(hi, p), sum+p
	}
	avg := round2(sum / float64(len(prices)))
	ws.Low, ws.High, ws.Average = f64(lo), f64(hi), f64(avg)
	ws.Median = f64(quantile(prices, 0.5))
	if current != nil {
		ws.Percentile = f64(percentileOf(prices, *current))
		if lo > 0 {
			ws.VsLowPct = f64(round2((*current - lo) / lo * 100))
		}
		if avg > 0 {
			ws.VsAvgPct = f64(round2((*current - avg) / avg * 100))
		}
	}
	return ws
}

// decideVerdict applies the buy/wait/fair rule to the longest period with
// enough reads.
func decideVerdict(windows []windowStats, current *float64) (string, string) {
	if current == nil {
		return "unknown", "no current price: the product has no offer right now or nobody read it yet"
	}
	var w *windowStats
	for i := len(windows) - 1; i >= 0; i-- {
		if windows[i].Points >= 5 && windows[i].VsLowPct != nil && windows[i].VsAvgPct != nil {
			w = &windows[i]
			break
		}
	}
	if w == nil {
		return "unknown", "fewer than 5 price reads in every period; not enough history to judge"
	}
	switch {
	case *w.VsLowPct <= 2 || *w.Percentile <= 10:
		return "buy", fmt.Sprintf("at or near the %d-day low (%.2f%% above it; %.0f%% of reads were cheaper)", w.Days, *w.VsLowPct, *w.Percentile)
	case *w.Percentile >= 60 || *w.VsAvgPct >= 5:
		return "wait", fmt.Sprintf("%.2f%% from the %d-day average; %.0f%% of reads were cheaper", *w.VsAvgPct, w.Days, *w.Percentile)
	default:
		return "fair", fmt.Sprintf("within the usual %d-day range: %.0f%% of reads were cheaper, %.2f%% from the average", w.Days, *w.Percentile, *w.VsAvgPct)
	}
}

func checkWas(pts []pricePoint, claimed float64, days int) *wasCheck {
	wc := &wasCheck{Claimed: claimed, Days: days}
	since := time.Now().AddDate(0, 0, -days)
	for _, p := range pts {
		if p.Price == nil {
			continue
		}
		if t, ok := parseTime(p.CheckedAt); ok && t.Before(since) {
			continue
		}
		if *p.Price > wc.HighestSeen {
			wc.HighestSeen = *p.Price
		}
		if *p.Price >= claimed*0.99 {
			wc.SeenAtOrOver = true
			wc.LastSeenAt = p.CheckedAt
		}
	}
	if wc.SeenAtOrOver {
		wc.Note = fmt.Sprintf("the price really was %.2f or more in the last %d days (last on %s)", claimed, days, wc.LastSeenAt)
	} else {
		wc.Note = fmt.Sprintf("never at %.2f in the last %d days; the highest read was %.2f", claimed, days, wc.HighestSeen)
	}
	return wc
}

// historyDoc is the answer of GET /history.
type historyDoc struct {
	ASIN           string       `json:"asin"`
	Marketplace    string       `json:"marketplace"`
	Currency       string       `json:"currency"`
	HistoryDays    int          `json:"history_days"`
	HistoryLimited bool         `json:"history_limited"`
	History        []pricePoint `json:"history"`
}

// lastPrice returns the newest history entry's price, time and stock state.
// The price is nil when the newest read found no offer: the product is not
// buyable now, so an older price must not stand in for it.
func (h historyDoc) lastPrice() (*float64, string, *bool) {
	if len(h.History) == 0 {
		return nil, "", nil
	}
	p := h.History[len(h.History)-1]
	return p.Price, p.CheckedAt, p.InStock
}

// lastKnownPrice returns the newest point that has a price, for comparison
// and for discount target rules.
func (h historyDoc) lastKnownPrice() (*float64, string) {
	for i := len(h.History) - 1; i >= 0; i-- {
		if p := h.History[i]; p.Price != nil {
			return p.Price, p.CheckedAt
		}
	}
	return nil, ""
}

// buildVerdict turns a history answer into the verdict view.
func buildVerdict(ref productRef, raw json.RawMessage, days []int, priceOverride *float64, was *float64) (verdictView, error) {
	var h historyDoc
	if err := json.Unmarshal(raw, &h); err != nil {
		return verdictView{}, fmt.Errorf("reading the history answer: %w", err)
	}
	v := verdictView{
		ASIN: firstNonEmptyStr(h.ASIN, ref.ASIN), Marketplace: firstNonEmptyStr(h.Marketplace, ref.Marketplace),
		Currency: firstNonEmptyStr(h.Currency, asMarketplaceCurrency[ref.Marketplace]), HistoryDays: h.HistoryDays,
		HistoryLimited: h.HistoryLimited, PriceSource: "history",
	}
	v.Price, v.PriceAt, v.InStock = h.lastPrice()
	if v.Price == nil {
		v.LastKnownPrice, v.LastKnownPriceAt = h.lastKnownPrice()
	}
	if priceOverride != nil {
		v.Price, v.PriceAt, v.PriceSource = priceOverride, "", "--price"
	}
	now := time.Now()
	for _, d := range days {
		v.Windows = append(v.Windows, statsFor(d, pricesSince(h.History, now.AddDate(0, 0, -d)), v.Price))
	}
	v.Verdict, v.Reason = decideVerdict(v.Windows, v.Price)
	if was != nil {
		v.Was = checkWas(h.History, *was, days[len(days)-1])
	}
	switch {
	case len(h.History) == 0:
		v.Note = "nobody tracked this ASIN on this marketplace yet, so Asin has no history; 'asin-pp-cli watch add " + v.ASIN + " --apply' starts it"
	case h.HistoryLimited:
		v.Note = fmt.Sprintf("the free plan reads the last %d days; longer periods were cut", h.HistoryDays)
	}
	return v, nil
}

func newNovelVerdictCmd(flags *rootFlags) *cobra.Command {
	var flagMarketplace, flagDays string
	var flagWas, flagPrice float64

	cmd := &cobra.Command{
		Use:   "verdict [asin-or-link]",
		Short: "See where today's price sits against its 30, 90 and 365-day low, high and average, with a buy, wait or fair call.",
		Long: `Use this command to judge whether a price is good. Do NOT use it for the raw
price-point list; use 'history' instead.

Reads GET /history once (free, no credit, nothing read from Amazon) and
compares the latest price with each period's low, high, average and median.
percentile is the share of reads cheaper than today. The call is a fixed rule
on the longest period with at least 5 reads: buy when within 2% of the low or
when at most 10% of reads were cheaper, wait when 60% of reads were cheaper or
the price is 5% over the average, fair otherwise. --was checks a claimed "was"
price against the real reads; --price judges a price seen elsewhere. Accepts an
ASIN or an Amazon product link (the link sets the marketplace).`,
		Example: strings.Trim(`
  asin-pp-cli verdict B09DFCB66S --marketplace com
  asin-pp-cli verdict https://www.amazon.de/dp/B09DFCB66S --days 30,90 --agent
  asin-pp-cli verdict B09DFCB66S --was 79.99 --json --select verdict,reason,was.note`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "product=B09DFCB66S;--marketplace=com",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && !hasChangedLocalFlags(cmd) && !flags.dryRun {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "verdict")
			}
			if len(args) != 1 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("verdict takes one ASIN or Amazon link, such as B09DFCB66S"))
			}
			market, err := normalizeMarketplace(flagMarketplace)
			if err != nil {
				return err
			}
			ref, err := requireASIN(args[0], market)
			if err != nil {
				return err
			}
			days, err := parseDaysList(flagDays)
			if err != nil {
				return err
			}
			var was, price *float64
			if cmd.Flags().Changed("was") {
				if flagWas <= 0 {
					return usageErr(fmt.Errorf("--was must be a positive price"))
				}
				was = f64(flagWas)
			}
			if cmd.Flags().Changed("price") {
				if flagPrice <= 0 {
					return usageErr(fmt.Errorf("--price must be a positive price"))
				}
				price = f64(flagPrice)
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := workContext(cmd, flags)
			defer cancel()
			raw, err := c.Get(ctx, "/history", map[string]string{
				"asin": ref.ASIN, "marketplace": ref.Marketplace, "days": strconv.Itoa(days[len(days)-1]),
			})
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			v, err := buildVerdict(ref, raw, days, price, was)
			if err != nil {
				return apiErr(err)
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) && !flags.csv {
				w := cmd.OutOrStdout()
				fmt.Fprintf(w, "%s on amazon.%s: %s (%s)\n", v.ASIN, v.Marketplace, strings.ToUpper(v.Verdict), fmtMoney(v.Price, v.Currency))
				fmt.Fprintf(w, "  %s\n", v.Reason)
				if v.Was != nil {
					fmt.Fprintf(w, "  was %.2f: %s\n", v.Was.Claimed, v.Was.Note)
				}
				if v.Note != "" {
					fmt.Fprintf(w, "  note: %s\n", v.Note)
				}
			}
			rows := make([]map[string]any, 0, len(v.Windows))
			for _, ws := range v.Windows {
				rows = append(rows, map[string]any{"days": ws.Days, "points": ws.Points, "low": nullable(ws.Low), "high": nullable(ws.High),
					"average": nullable(ws.Average), "median": nullable(ws.Median), "percentile": nullable(ws.Percentile),
					"vs_low_pct": nullable(ws.VsLowPct), "vs_avg_pct": nullable(ws.VsAvgPct)})
			}
			return emitView(cmd, flags, v, rows, []string{"days", "points", "low", "high", "average", "median", "percentile", "vs_low_pct", "vs_avg_pct"}, "")
		},
	}
	cmd.Flags().StringVar(&flagMarketplace, "marketplace", "com", "Amazon store: com, co.uk, de, fr, it, es, ca, co.jp, com.br, com.mx or in (a link sets it)")
	cmd.Flags().StringVar(&flagDays, "days", "30,90,365", "Periods to compare, in days (1-730); the free plan reads the last 30")
	cmd.Flags().Float64Var(&flagWas, "was", 0, "Claimed list or 'was' price to check against the real reads")
	cmd.Flags().Float64Var(&flagPrice, "price", 0, "Judge this price instead of the latest read (a price seen elsewhere)")
	return cmd
}
