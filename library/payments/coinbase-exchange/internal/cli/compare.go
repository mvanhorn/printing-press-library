// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-authored novel command: performance and risk stats from local candles.
// pp:data-source local

package cli

import (
	"fmt"
	"math"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/payments/coinbase-exchange/internal/store"
)

type compareRow struct {
	ProductID      string   `json:"product_id"`
	Candles        int      `json:"candles"`
	From           string   `json:"from,omitempty"`
	To             string   `json:"to,omitempty"`
	FirstClose     *float64 `json:"first_close"`
	LastClose      *float64 `json:"last_close"`
	ReturnPct      *float64 `json:"return_pct"`
	AnnualVolPct   *float64 `json:"annualized_vol_pct"`
	MaxDrawdownPct *float64 `json:"max_drawdown_pct"`
	CorrToFirst    *float64 `json:"corr_to_first,omitempty"`
	MissingBuckets int      `json:"missing_buckets"`
	CoveragePct    *float64 `json:"coverage_pct"`
	Sparse         bool     `json:"sparse"`
	Note           string   `json:"note,omitempty"`
}

// logReturns maps bucket time to the log return versus the immediately
// preceding bucket. Pairs that straddle a missing bucket are skipped so a
// multi-bucket move is never annualized or correlated as a one-bucket return.
func logReturns(cs []candle, granularity int) map[int64]float64 {
	out := map[int64]float64{}
	for i := 1; i < len(cs); i++ {
		if cs[i].Time-cs[i-1].Time != int64(granularity) {
			continue
		}
		if cs[i-1].Close > 0 && cs[i].Close > 0 {
			out[cs[i].Time] = math.Log(cs[i].Close / cs[i-1].Close)
		}
	}
	return out
}

func stdev(xs []float64) float64 {
	if len(xs) < 2 {
		return 0
	}
	var mean float64
	for _, x := range xs {
		mean += x
	}
	mean /= float64(len(xs))
	var ss float64
	for _, x := range xs {
		ss += (x - mean) * (x - mean)
	}
	return math.Sqrt(ss / float64(len(xs)-1))
}

// maxDrawdown returns the largest peak-to-trough decline in percent.
func maxDrawdown(cs []candle) float64 {
	peak, worst := 0.0, 0.0
	for _, c := range cs {
		if c.Close > peak {
			peak = c.Close
		}
		if peak > 0 {
			if dd := (peak - c.Close) / peak * 100; dd > worst {
				worst = dd
			}
		}
	}
	return worst
}

// correlation is the Pearson correlation over buckets present in both series.
func correlation(a, b map[int64]float64) (float64, int) {
	xs, ys := make([]float64, 0), make([]float64, 0)
	for t, x := range a {
		if y, ok := b[t]; ok {
			xs = append(xs, x)
			ys = append(ys, y)
		}
	}
	n := len(xs)
	if n < 3 {
		return 0, n
	}
	var mx, my float64
	for i := range xs {
		mx += xs[i]
		my += ys[i]
	}
	mx /= float64(n)
	my /= float64(n)
	var sxy, sxx, syy float64
	for i := range xs {
		sxy += (xs[i] - mx) * (ys[i] - my)
		sxx += (xs[i] - mx) * (xs[i] - mx)
		syy += (ys[i] - my) * (ys[i] - my)
	}
	if sxx == 0 || syy == 0 {
		return 0, n
	}
	return sxy / math.Sqrt(sxx*syy), n
}

// minCompareCoveragePct is the bucket coverage below which risk stats are withheld.
const minCompareCoveragePct = 80.0

// ceilBucket returns the smallest multiple of g >= ts.
func ceilBucket(ts, g int64) int64 {
	r := ts % g
	if r == 0 {
		return ts
	}
	if ts > 0 {
		return ts + (g - r)
	}
	return ts - r
}

// floorBucket returns the largest multiple of g <= ts.
func floorBucket(ts, g int64) int64 {
	r := ts % g
	if r == 0 {
		return ts
	}
	if ts > 0 {
		return ts - r
	}
	return ts - (g + r)
}

// summarizeCandles computes the per-product stats for compare over the
// requested window [from, to], counting missing buckets at both window edges
// as well as internal gaps.
func summarizeCandles(id string, cs []candle, granularity int, from, to int64) compareRow {
	r := compareRow{ProductID: id, Candles: len(cs)}
	var firstExpected, lastExpected int64
	hasBounds := from <= to && granularity > 0
	if hasBounds {
		g := int64(granularity)
		firstExpected = ceilBucket(from, g)
		lastExpected = floorBucket(to, g)
		hasBounds = firstExpected <= lastExpected
	}
	if len(cs) < 2 {
		if hasBounds {
			g := int64(granularity)
			expected := int((lastExpected-firstExpected)/g) + 1
			if expected > len(cs) {
				r.MissingBuckets = expected - len(cs)
			}
			cov := round(float64(len(cs))/float64(expected)*100, 2)
			r.CoveragePct = &cov
			r.Sparse = cov < minCompareCoveragePct
		}
		r.Note = fmt.Sprintf("not enough local %ds candles in the window; run backfill first", granularity)
		return r
	}
	r.From = time.Unix(cs[0].Time, 0).UTC().Format(time.RFC3339)
	r.To = time.Unix(cs[len(cs)-1].Time, 0).UTC().Format(time.RFC3339)
	first, last := cs[0].Close, cs[len(cs)-1].Close
	r.FirstClose, r.LastClose = &first, &last
	if first > 0 {
		ret := round((last-first)/first*100, 3)
		r.ReturnPct = &ret
	}
	times := make([]int64, len(cs))
	for i, c := range cs {
		times[i] = c.Time
	}
	internal := countGaps(times, granularity)
	leading, trailing := 0, 0
	if hasBounds {
		g := int64(granularity)
		if cs[0].Time > firstExpected {
			leading = int((cs[0].Time - firstExpected) / g)
		}
		if lastExpected > cs[len(cs)-1].Time {
			trailing = int((lastExpected - cs[len(cs)-1].Time) / g)
		}
	}
	r.MissingBuckets = leading + internal + trailing
	expected := len(cs) + r.MissingBuckets
	cov := round(float64(len(cs))/float64(expected)*100, 2)
	r.CoveragePct = &cov
	dd := round(maxDrawdown(cs), 3)
	r.MaxDrawdownPct = &dd
	rets := make([]float64, 0)
	for _, v := range logReturns(cs, granularity) {
		rets = append(rets, v)
	}
	if cov < minCompareCoveragePct || len(rets) < 2 {
		r.Sparse = true
		r.Note = fmt.Sprintf("only %.1f%% of %ds buckets present (%d missing); volatility and correlation withheld, run backfill to fill the range", cov, granularity, r.MissingBuckets)
		return r
	}
	periodsPerYear := 365.0 * 86400 / float64(granularity)
	vol := round(stdev(rets)*math.Sqrt(periodsPerYear)*100, 3)
	r.AnnualVolPct = &vol
	if internal > 0 {
		r.Note = fmt.Sprintf("%d missing buckets; returns across gaps excluded from volatility and correlation", r.MissingBuckets)
	} else if r.MissingBuckets > 0 {
		r.Note = fmt.Sprintf("%d missing buckets at window edges; stats cover %s to %s", r.MissingBuckets, r.From, r.To)
	}
	return r
}

func newNovelCompareCmd(flags *rootFlags) *cobra.Command {
	var flagGranularity int
	var flagWindow string
	var dbPath string

	cmd := &cobra.Command{
		Use:   "compare [product_id...]",
		Short: "Return, volatility, drawdown and correlation from locally backfilled candles",
		Long: `Compute total return, annualized realized volatility, max drawdown and the
correlation of log returns to the first pair, using only candles stored locally
by 'backfill'. No network calls; run backfill with the same --granularity first.`,
		Example: strings.Trim(`
  coinbase-exchange-pp-cli compare BTC-USD ETH-USD --granularity 86400 --window 90d --agent
  coinbase-exchange-pp-cli compare BTC-USD --granularity 3600 --window 7d`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "local", "pp:happy-args": "a=BTC-USD;--granularity=86400;--window=20d"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "compare")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("at least one product_id is required, for example BTC-USD"))
			}
			if !validGranularities[flagGranularity] {
				return usageErr(fmt.Errorf("--granularity must be one of 60, 300, 900, 3600, 21600, 86400 (got %d)", flagGranularity))
			}
			window, err := parseLookback(flagWindow)
			if err != nil {
				return usageErr(fmt.Errorf("--window: %w", err))
			}
			ids := make([]string, 0, len(args))
			for _, raw := range args {
				id, err := validateProductID(raw)
				if err != nil {
					return err
				}
				ids = append(ids, id)
			}
			now := time.Now().UTC()
			to := now.Unix()
			from := now.Add(-window).Unix()
			if dbPath == "" {
				dbPath = defaultDBPath("coinbase-exchange-pp-cli")
			}
			if _, statErr := os.Stat(dbPath); os.IsNotExist(statErr) {
				fmt.Fprintf(cmd.ErrOrStderr(), "no local mirror at %s\nrun: coinbase-exchange-pp-cli backfill %s --granularity %d --since %s\n", dbPath, strings.Join(ids, " "), flagGranularity, sanitizeText(flagWindow))
				rows := make([]compareRow, 0, len(ids))
				for _, id := range ids {
					r := summarizeCandles(id, nil, flagGranularity, from, to)
					r.Note = fmt.Sprintf("no local %ds candles; run backfill first", flagGranularity)
					rows = append(rows, r)
				}
				return emitRowsKeep(cmd, flags, rows, "No local candles.", "corr_to_first", "note", "from", "to")
			}
			db, err := store.OpenWithContext(cmd.Context(), dbPath)
			if err != nil {
				return fmt.Errorf("opening local store: %w", err)
			}
			defer db.Close()
			hasCandles, err := tableExists(cmd.Context(), db.DB(), "cbx_candles")
			if err != nil {
				return err
			}
			rows := make([]compareRow, 0, len(ids))
			var baseReturns map[int64]float64
			missing := 0
			for i, id := range ids {
				var cs []candle
				if hasCandles {
					cs, err = loadCandles(cmd.Context(), db.DB(), id, flagGranularity, from, to)
					if err != nil {
						return fmt.Errorf("reading candles for %s: %w", id, err)
					}
				}
				r := summarizeCandles(id, cs, flagGranularity, from, to)
				if len(cs) < 2 {
					missing++
				}
				rets := logReturns(cs, flagGranularity)
				if r.Sparse {
					rets = map[int64]float64{}
				}
				if i == 0 {
					baseReturns = rets
				} else if len(baseReturns) > 0 && len(rets) > 0 {
					if corr, n := correlation(baseReturns, rets); n >= 3 {
						v := round(corr, 4)
						r.CorrToFirst = &v
					}
				}
				rows = append(rows, r)
			}
			if missing > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "hint: %d product(s) lack local candles; run: coinbase-exchange-pp-cli backfill %s --granularity %d --since %s\n", missing, strings.Join(ids, " "), flagGranularity, sanitizeText(flagWindow))
			}
			return emitRowsKeep(cmd, flags, rows, "No local candles in range.", "corr_to_first", "note", "from", "to")
		},
	}
	cmd.Flags().IntVar(&flagGranularity, "granularity", 86400, "Candle width in seconds to read (must match what backfill stored)")
	cmd.Flags().StringVar(&flagWindow, "window", "90d", "Lookback window ending now, for example 30d, 90d or 1w")
	cmd.Flags().StringVar(&dbPath, "db", "", "SQLite database file path (default: resolved data directory data.db)")
	return cmd
}
