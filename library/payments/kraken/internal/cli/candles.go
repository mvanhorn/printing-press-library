// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source local

package cli

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/payments/kraken/internal/store"
)

// krakenIntervals are the OHLC intervals (minutes) Kraken serves.
var krakenIntervals = []int{1, 5, 15, 30, 60, 240, 1440, 10080, 21600}

type candle struct {
	Time     int64   `json:"time"`
	TimeUTC  string  `json:"time_utc"`
	Open     float64 `json:"open"`
	High     float64 `json:"high"`
	Low      float64 `json:"low"`
	Close    float64 `json:"close"`
	VWAP     float64 `json:"vwap"`
	Volume   float64 `json:"volume"`
	Count    int64   `json:"count"`
	Complete bool    `json:"complete"`
	// Final is true when the bar was fetched after its period ended, so later
	// trades cannot change it. A bar saved while forming stays non-final until re-pulled.
	Final bool `json:"-"`
	// FetchedAt is the newest fetch time of the stored bars behind this candle.
	FetchedAt int64 `json:"-"`
	// CoverageGap is set when no stored source covers the bucket continuously
	// from its start through its latest data (missing start or internal hole),
	// so open, low, high or volume may be partial.
	CoverageGap bool `json:"coverage_gap,omitempty"`
	// VolumeApproximate is set when a snapshot was extended and the finer bar
	// straddling its fetch time was counted pro-rata by time.
	VolumeApproximate bool `json:"volume_approximate,omitempty"`
}

// canonPair gives one storage key for BTC/USD, btc-usd, XBTUSD.
func canonPair(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	s = strings.NewReplacer("/", "", "-", "", "_", "").Replace(s)
	// Kraken internal names: XXBTZUSD -> XBTUSD, XETHZEUR -> ETHEUR.
	if len(s) == 8 && strings.ContainsRune("XZ", rune(s[0])) && strings.ContainsRune("XZ", rune(s[4])) {
		s = s[1:4] + s[5:8]
	}
	if strings.HasPrefix(s, "BTC") {
		s = "XBT" + strings.TrimPrefix(s, "BTC")
	}
	return s
}

// parseIntervalMinutes accepts plain minutes (60) or durations (4h, 1d, 1w).
func parseIntervalMinutes(s string) (int, error) {
	s = strings.TrimSpace(strings.ToLower(s))
	if n, err := strconv.Atoi(s); err == nil && n > 0 {
		return n, nil
	}
	if strings.HasSuffix(s, "w") {
		n, err := strconv.Atoi(strings.TrimSuffix(s, "w"))
		if err == nil && n > 0 && n <= 100000 {
			return n * 10080, nil
		}
	}
	d, err := parseWindow(s)
	if err != nil || d < time.Minute || d%time.Minute != 0 {
		return 0, fmt.Errorf("invalid interval %q (use minutes like 60 or durations like 4h, 1d, 1w)", s)
	}
	return int(d / time.Minute), nil
}

const candlesSchema = `CREATE TABLE IF NOT EXISTS kraken_candles (
	pair TEXT NOT NULL, interval_min INTEGER NOT NULL, ts INTEGER NOT NULL,
	open REAL, high REAL, low REAL, close REAL, vwap REAL, volume REAL, count INTEGER,
	fetched_at INTEGER NOT NULL,
	PRIMARY KEY (pair, interval_min, ts))`

func openCandleStore(ctx context.Context, path string) (*store.Store, error) {
	db, err := store.OpenWithContext(ctx, path)
	if err != nil {
		return nil, err
	}
	if _, err := db.DB().ExecContext(ctx, candlesSchema); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

// parseOHLCRows reads [time, open, high, low, close, vwap, volume, count].
func parseOHLCRows(raw json.RawMessage) ([]candle, error) {
	var rows [][]any
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, fmt.Errorf("unexpected OHLC shape: %w", err)
	}
	out := make([]candle, 0, len(rows))
	for _, r := range rows {
		if len(r) < 8 {
			continue
		}
		out = append(out, candle{Time: int64(num(r[0])), Open: num(r[1]), High: num(r[2]), Low: num(r[3]), Close: num(r[4]),
			VWAP: num(r[5]), Volume: num(r[6]), Count: int64(num(r[7]))})
	}
	return out, nil
}

// resample aggregates source bars into target-minute buckets. A bucket is
// complete when it holds every source bar it should.
func resample(src []candle, srcMin, dstMin int) []candle {
	return resampleAt(src, srcMin, dstMin, time.Now().Unix())
}

// resampleAt is resample with an explicit clock. A bar is complete only when
// it has every source bar and its period has ended (the newest bar is still forming).
func resampleAt(src []candle, srcMin, dstMin int, now int64) []candle {
	if dstMin == srcMin {
		for i := range src {
			src[i].Complete = src[i].Final && src[i].Time+int64(srcMin)*60 <= now
		}
		return src
	}
	step := int64(dstMin) * 60
	want := int64(dstMin / srcMin)
	var out []candle
	var cur *candle
	var n int64
	var notional float64
	allFinal := true
	flush := func() {
		if cur != nil {
			if cur.Volume > 0 {
				cur.VWAP = round(notional/cur.Volume, 8)
			}
			cur.Complete = n == want && allFinal && cur.Time+step <= now
			out = append(out, *cur)
		}
	}
	for _, b := range src {
		bucket := b.Time - b.Time%step
		if cur == nil || cur.Time != bucket {
			flush()
			cur = &candle{Time: bucket, Open: b.Open, High: b.High, Low: b.Low}
			n, notional, allFinal = 0, 0, true
		}
		allFinal = allFinal && b.Final
		if b.High > cur.High {
			cur.High = b.High
		}
		if b.Low < cur.Low {
			cur.Low = b.Low
		}
		cur.Close = b.Close
		if b.FetchedAt > cur.FetchedAt {
			cur.FetchedAt = b.FetchedAt
		}
		cur.Volume += b.Volume
		cur.Count += b.Count
		notional += b.VWAP * b.Volume
		n++
	}
	flush()
	return out
}

func newNovelCandlesCmd(flags *rootFlags) *cobra.Command {
	var flagInterval, flagFrom, flagDB string
	var flagLimit int

	cmd := &cobra.Command{
		Use:   "candles <pair>",
		Short: "Resample locally stored candle history (filled by candles pull) to any interval such as 2h, 4h, or 12h, past Kraken's 720-bar limit.",
		Long: "Use this command for OHLC history at any interval built from the local store, including beyond Kraken's 720-bar limit.\n" +
			"Do NOT use this command for a live summary of the last few minutes or hours of trading flow; use 'tape' instead.\n\n" +
			"Reads only local data. Fill the store with 'candles pull <pair> --interval <minutes>' (run it on a schedule to keep growing history).",
		Example:     "  kraken-pp-cli candles BTC/USD --interval 4h --agent",
		Args:        cobra.MaximumNArgs(1),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "local", "pp:happy-args": "pair=BTC/USD"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if len(args) == 0 {
				if dryRunOK(flags) || requiredInputWaived() {
					return writeDryRun(cmd.OutOrStdout(), flags, "candles")
				}
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("pair is required, e.g. kraken-pp-cli candles BTC/USD --interval 4h"))
			}
			dst, err := parseIntervalMinutes(flagInterval)
			if err != nil {
				return usageErr(err)
			}
			var since int64
			if flagFrom != "" {
				d, err := parseWindow(flagFrom)
				if err != nil {
					return usageErr(err)
				}
				since = time.Now().Add(-d).Unix()
			}
			if flagLimit < 0 {
				return usageErr(fmt.Errorf("--limit must be 0 or more"))
			}
			if err := validatePairArg(args[0]); err != nil {
				return usageErr(err)
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "candles "+canonPair(args[0]))
			}
			pair := canonPair(args[0])
			path := flagDB
			if path == "" {
				path = defaultDBPath("kraken-pp-cli")
			}
			noData := func() error {
				fmt.Fprintf(os.Stderr, "hint: no local candles for %s that divide %dm. Run: kraken-pp-cli candles pull %s --interval %d\n", pair, dst, args[0], bestPullInterval(dst))
				return emitJSON(cmd, flags, []candle{})
			}
			if _, statErr := os.Stat(path); errors.Is(statErr, os.ErrNotExist) {
				return noData()
			}
			// Reads never create or migrate the store; candles pull owns the schema.
			db, err := store.OpenReadOnlyContext(cmd.Context(), path)
			if err != nil {
				return configErr(fmt.Errorf("open local store: %w", err))
			}
			defer db.Close()
			// Pick the stored source interval (dividing the target) whose history
			// reaches furthest back; ties go to the larger interval.
			srcRows, err := db.DB().QueryContext(cmd.Context(), `SELECT interval_min, MIN(ts) FROM kraken_candles WHERE pair = ? GROUP BY interval_min ORDER BY interval_min DESC`, pair)
			if err != nil {
				if strings.Contains(err.Error(), "no such table") {
					return noData()
				}
				return err
			}
			var stored []int
			earliest := map[int]int64{}
			for srcRows.Next() {
				var m int
				var first int64
				if err := srcRows.Scan(&m, &first); err != nil {
					_ = srcRows.Close()
					return err
				}
				stored = append(stored, m)
				earliest[m] = first
			}
			if err := srcRows.Err(); err != nil {
				_ = srcRows.Close()
				return err
			}
			if err := srcRows.Close(); err != nil {
				return err
			}
			// Use every stored interval that divides the target and merge the
			// resampled buckets, so neither a longer fine history nor a newer
			// coarse pull is hidden.
			var sources []int
			for _, m := range stored {
				if m <= dst && dst%m == 0 {
					sources = append(sources, m)
				}
			}
			if len(sources) == 0 {
				return noData()
			}
			rawBars := map[int][]candle{}
			var newestEnd int64
			for _, src := range sources {
				bars, err := loadCandles(cmd.Context(), db, pair, src, since)
				if err != nil {
					return err
				}
				if n := len(bars); n > 0 {
					if end := bars[n-1].Time + int64(src)*60; end > newestEnd {
						newestEnd = end
					}
				}
				rawBars[src] = bars
			}
			if newestEnd > 0 && flags.maxAge > 0 {
				if age := time.Since(time.Unix(newestEnd, 0)); age > flags.maxAge {
					fmt.Fprintf(os.Stderr, "hint: newest local candle for %s ended %s ago; refresh with: kraken-pp-cli candles pull %s --interval %d\n", pair, age.Round(time.Minute), args[0], bestPullInterval(dst))
				}
			}
			src := pickCandleSource(stored, earliest, dst)
			out := mergeCandleSources(sources, rawBars, dst, time.Now().Unix())
			if flagLimit > 0 && len(out) > flagLimit {
				out = out[len(out)-flagLimit:]
			}
			gaps, approx := 0, 0
			for i := range out {
				out[i].TimeUTC = time.Unix(out[i].Time, 0).UTC().Format(time.RFC3339)
				out[i].Volume = round(out[i].Volume, 8)
				if out[i].CoverageGap {
					gaps++
				}
				if out[i].VolumeApproximate {
					approx++
				}
			}
			if gaps > 0 {
				fmt.Fprintf(os.Stderr, "note: %d bar(s) marked coverage_gap: stored bars do not cover the period continuously, so open, high, low or volume may be partial. Pull a coarser interval to fill them: kraken-pp-cli candles pull %s --interval %d\n", gaps, args[0], bestPullInterval(dst))
			}
			if approx > 0 {
				fmt.Fprintf(os.Stderr, "note: %d bar(s) marked volume_approximate: a saved snapshot was extended with finer bars and the bar straddling the snapshot time was counted pro-rata.\n", approx)
			}
			if out == nil {
				out = []candle{}
			}
			raw, err := json.Marshal(out)
			if err != nil {
				return err
			}
			return printOutputWithFlagsMeta(cmd.OutOrStdout(), raw, flags, map[string]any{"source": "local", "source_interval_min": src, "source_intervals_min": sources})
		},
	}
	cmd.Flags().StringVar(&flagInterval, "interval", "1h", "Output bar size: minutes (60) or duration (2h, 4h, 12h, 1d, 1w)")
	cmd.Flags().StringVar(&flagFrom, "from", "", "Only bars newer than this lookback (e.g. 30d); default all stored history")
	cmd.Flags().IntVar(&flagLimit, "limit", 0, "Return only the most recent N bars (0 = all)")
	cmd.Flags().StringVar(&flagDB, "db", "", "SQLite path (default: the CLI's local store)")
	cmd.AddCommand(newCandlesPullCmd(flags))
	return cmd
}

// pickCandleSource returns the stored interval (descending in stored) that
// divides dst and has the earliest first bar, so a newer coarse pull does not
// hide longer fine-grained history. Ties keep the larger interval.
func pickCandleSource(stored []int, earliest map[int]int64, dst int) int {
	src := 0
	for _, m := range stored {
		if m > dst || dst%m != 0 {
			continue
		}
		if src == 0 || earliest[m] < earliest[src] {
			src = m
		}
	}
	return src
}

// loadCandles reads stored bars for one interval, marking each final when it
// was fetched after its period ended.
func loadCandles(ctx context.Context, db *store.Store, pair string, src int, since int64) ([]candle, error) {
	rows, err := db.DB().QueryContext(ctx, `SELECT ts, open, high, low, close, vwap, volume, count, fetched_at FROM kraken_candles
		WHERE pair = ? AND interval_min = ? AND ts >= ? ORDER BY ts`, pair, src, since)
	if err != nil {
		return nil, err
	}
	var bars []candle
	for rows.Next() {
		var b candle
		var vwap, vol sql.NullFloat64
		var fetchedAt int64
		if err := rows.Scan(&b.Time, &b.Open, &b.High, &b.Low, &b.Close, &vwap, &vol, &b.Count, &fetchedAt); err != nil {
			_ = rows.Close()
			return nil, err
		}
		b.VWAP, b.Volume = vwap.Float64, vol.Float64
		b.Final = fetchedAt >= b.Time+int64(src)*60
		b.FetchedAt = fetchedAt
		bars = append(bars, b)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	return bars, rows.Close()
}

// mergeCandleSources resamples raw bars from every stored source interval
// (sources in descending interval order) to dstMin buckets and combines them
// per bucket instead of picking one source:
//
//   - A complete bucket from any source wins (coarsest first).
//   - Otherwise the base is chosen from sources whose bars start at the bucket
//     start: a finer source replaces a coarser snapshot only when its
//     contiguous (gap-free) coverage from the bucket start covers at least as
//     much history as the current base, so a newer fine pull with holes never
//     drops saved volume or price extremes. Ties keep the coarser source. If no
//     source covers the start, the source whose first bar is earliest is the base.
//   - A coarser base is an older snapshot of the forming bar, so it is extended
//     with the finer bars that start at or after the snapshot's covered end:
//     high is the max, low the min, close the latest bar's close, volume the
//     snapshot volume plus those bars, and fetched_at the max.
//
// Only finer bars fetched after the snapshot extend it, so close always comes
// from the most recently fetched data.
// The finer bar that straddles the snapshot's covered end is added pro-rata by
// time (its share after the snapshot), so volume is an estimate and the bucket
// carries volume_approximate. A bucket with missing leading bars or an internal
// hole carries coverage_gap and is never complete.
func mergeCandleSources(sources []int, raw map[int][]candle, dstMin int, now int64) []candle {
	step := int64(dstMin) * 60
	type bucketBars struct {
		agg  candle
		bars []candle
	}
	perSource := map[int]map[int64]*bucketBars{}
	times := map[int64]bool{}
	for _, src := range sources {
		bars := append([]candle(nil), raw[src]...)
		m := map[int64]*bucketBars{}
		for _, b := range bars {
			t := b.Time - b.Time%step
			if m[t] == nil {
				m[t] = &bucketBars{}
			}
			m[t].bars = append(m[t].bars, b)
		}
		for _, agg := range resampleAt(bars, src, dstMin, now) {
			if m[agg.Time] != nil {
				m[agg.Time].agg = agg
				times[agg.Time] = true
			}
		}
		perSource[src] = m
	}
	out := make([]candle, 0, len(times))
	for t := range times {
		out = append(out, combineBucket(t, sources, func(src int) (candle, []candle, bool) {
			bb := perSource[src][t]
			if bb == nil {
				return candle{}, nil, false
			}
			return bb.agg, bb.bars, true
		}))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Time < out[j].Time })
	return out
}

// barCoverageEnd returns the timestamp through which bar b observed trades.
// A final bar covers its full period; a forming bar covers up to its fetch time
// (clamped to [b.Time, b.Time+span]).
func barCoverageEnd(b candle, span int64) int64 {
	end := b.Time + span
	if b.Final || b.FetchedAt >= end {
		return end
	}
	if b.FetchedAt > b.Time {
		return b.FetchedAt
	}
	return b.Time
}

// sourceCoverage returns how far bars cover a bucket starting at t without
// holes (contiguousEnd), the end of the last bar in bars (maxEnd), and whether
// bars miss the bucket start or contain any internal gap.
func sourceCoverage(t int64, srcMin int, bars []candle) (contiguousEnd, maxEnd int64, hasGap bool) {
	if len(bars) == 0 {
		return t, t, true
	}
	span := int64(srcMin) * 60
	maxEnd = barCoverageEnd(bars[len(bars)-1], span)
	if bars[0].Time != t {
		return t, maxEnd, true
	}
	expected := t
	contiguousEnd = t
	for i, b := range bars {
		if b.Time != expected {
			hasGap = true
			break
		}
		end := barCoverageEnd(b, span)
		contiguousEnd = end
		// A non-final bar followed by later bars leaves trades between its
		// fetch time and the next bar's start unrecorded.
		if end < b.Time+span && i+1 < len(bars) {
			hasGap = true
			break
		}
		expected = b.Time + span
	}
	return contiguousEnd, maxEnd, hasGap
}

// combineBucket applies the mergeCandleSources rules to one bucket.
func combineBucket(t int64, sources []int, get func(int) (candle, []candle, bool)) candle {
	// Complete beats incomplete.
	for _, src := range sources {
		if agg, _, ok := get(src); ok && agg.Complete {
			return agg
		}
	}
	base, baseSrc := candle{}, 0
	var baseCovEnd, baseMaxEnd int64
	var baseHasGap bool
	for _, src := range sources {
		agg, bars, ok := get(src)
		if !ok || len(bars) == 0 || bars[0].Time != t {
			continue
		}
		covEnd, maxEnd, hasGap := sourceCoverage(t, src, bars)
		if baseSrc == 0 {
			base, baseSrc, baseCovEnd, baseMaxEnd, baseHasGap = agg, src, covEnd, maxEnd, hasGap
			continue
		}
		// Never replace a snapshot with a finer source whose contiguous prefix
		// ends earlier (e.g. early minute bars + a later pull after a hole).
		if covEnd < baseCovEnd {
			continue
		}
		if covEnd > baseCovEnd || (!hasGap && baseHasGap) || (hasGap == baseHasGap && agg.FetchedAt > base.FetchedAt) {
			base, baseSrc, baseCovEnd, baseMaxEnd, baseHasGap = agg, src, covEnd, maxEnd, hasGap
		}
	}
	if baseSrc == 0 {
		var first int64
		for _, src := range sources {
			agg, bars, ok := get(src)
			if !ok || len(bars) == 0 {
				continue
			}
			if baseSrc == 0 || bars[0].Time < first {
				base, baseSrc, first = agg, src, bars[0].Time
				baseMaxEnd = barCoverageEnd(bars[len(bars)-1], int64(src)*60)
			}
		}
		// Nothing covers the bucket start: never present it as a full candle.
		base.CoverageGap = true
		base.Complete = false
	} else if baseHasGap {
		base.CoverageGap = true
		base.Complete = false
	}
	// Extend an older coarser snapshot with the freshest finer source. The
	// finer bar that straddles the snapshot's covered end is added pro-rata by
	// the share of it after the snapshot, and the bucket is marked approximate.
	snapEnd := baseMaxEnd
	snapAt := base.FetchedAt
	var ext []candle
	var extLastEnd int64
	var extHasGap bool
	var straddle *candle
	var straddleShare float64
	for _, src := range sources {
		if src >= baseSrc {
			continue
		}
		_, bars, ok := get(src)
		if !ok {
			continue
		}
		var after []candle
		var st *candle
		var share float64
		span := int64(src) * 60
		for i, b := range bars {
			if b.Time >= snapEnd {
				// Only include bars with observations after snapEnd.
				if b.FetchedAt <= snapEnd {
					continue
				}
				after = append(after, b)
			} else if b.Time+span > snapEnd {
				// Only a straddling bar fetched after the snapshot can extend it;
				// an earlier fetch would roll prices back.
				if b.FetchedAt <= snapEnd || b.FetchedAt <= snapAt {
					continue
				}
				barEnd := barCoverageEnd(b, span)
				if barEnd > snapEnd && barEnd > b.Time {
					st, share = &bars[i], float64(barEnd-snapEnd)/float64(barEnd-b.Time)
				}
			}
		}
		lastEnd := int64(-1)
		if n := len(after); n > 0 {
			lastEnd = barCoverageEnd(after[n-1], span)
		} else if st != nil {
			lastEnd = barCoverageEnd(*st, span)
		}
		if lastEnd < 0 {
			continue
		}
		gap := false
		var expect int64
		if st != nil {
			if barCoverageEnd(*st, span) < st.Time+span && len(after) > 0 {
				gap = true
			}
			expect = st.Time + span
		} else if len(after) > 0 {
			if after[0].Time > snapEnd {
				gap = true
			}
			expect = after[0].Time
		}
		for i, b := range after {
			if b.Time != expect {
				gap = true
			}
			if barCoverageEnd(b, span) < b.Time+span && i+1 < len(after) {
				gap = true
			}
			expect = b.Time + span
		}
		if extLastEnd == 0 || lastEnd > extLastEnd || (lastEnd == extLastEnd && !gap && extHasGap) {
			ext, extLastEnd, extHasGap, straddle, straddleShare = after, lastEnd, gap, st, share
		}
	}
	if len(ext) == 0 && straddle == nil {
		return base
	}
	if extHasGap {
		base.CoverageGap = true
	}
	notional := base.VWAP * base.Volume
	if straddle != nil {
		b := *straddle
		if b.High > base.High {
			base.High = b.High
		}
		if b.Low < base.Low {
			base.Low = b.Low
		}
		// Its close is only used when it is the newest data overall (no later
		// bars extend the snapshot); otherwise the last later bar sets close.
		if len(ext) == 0 && b.FetchedAt > base.FetchedAt {
			base.Close = b.Close
		}
		base.Volume += b.Volume * straddleShare
		base.Count += int64(math.Round(float64(b.Count) * straddleShare))
		notional += b.VWAP * b.Volume * straddleShare
		if b.FetchedAt > base.FetchedAt {
			base.FetchedAt = b.FetchedAt
		}
		base.VolumeApproximate = true
	}
	for _, b := range ext {
		if b.High > base.High {
			base.High = b.High
		}
		if b.Low < base.Low {
			base.Low = b.Low
		}
		base.Close = b.Close
		base.Volume += b.Volume
		base.Count += b.Count
		notional += b.VWAP * b.Volume
		if b.FetchedAt > base.FetchedAt {
			base.FetchedAt = b.FetchedAt
		}
	}
	if base.Volume > 0 {
		base.VWAP = round(notional/base.Volume, 8)
	}
	base.Complete = false
	return base
}

func bestPullInterval(dst int) int {
	best := 1
	for _, m := range krakenIntervals {
		if m <= dst && dst%m == 0 {
			best = m
		}
	}
	return best
}

type pullReport struct {
	Pair        string `json:"pair"`
	IntervalMin int    `json:"interval_min"`
	Fetched     int    `json:"fetched"`
	StoredTotal int    `json:"stored_total"`
	Oldest      string `json:"oldest_utc,omitempty"`
	Newest      string `json:"newest_utc,omitempty"`
	DB          string `json:"db"`
}

func newCandlesPullCmd(flags *rootFlags) *cobra.Command {
	var flagInterval int
	var flagDB string

	cmd := &cobra.Command{
		Use:   "pull <pair>",
		Short: "Fetch the latest OHLC bars (up to 720) for a pair and add them to local candle history.",
		Long: "Calls Kraken's public OHLC endpoint and upserts the bars into the local store, so repeated pulls grow history past the API's 720-bar window.\n" +
			"The newest bar is still forming; later pulls overwrite it with the final values.",
		Example:     "  kraken-pp-cli candles pull BTC/USD --interval 60",
		Args:        cobra.MaximumNArgs(1),
		Annotations: map[string]string{"mcp:read-only": "false", "pp:data-source": "live", "pp:happy-args": "pair=BTC/USD;--interval=60"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if len(args) == 0 {
				if dryRunOK(flags) || requiredInputWaived() {
					return writeDryRun(cmd.OutOrStdout(), flags, "candles pull")
				}
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("pair is required, e.g. kraken-pp-cli candles pull BTC/USD --interval 60"))
			}
			valid := false
			for _, m := range krakenIntervals {
				valid = valid || m == flagInterval
			}
			if !valid {
				return usageErr(fmt.Errorf("--interval must be one of %v minutes", krakenIntervals))
			}
			if err := validatePairArg(args[0]); err != nil {
				return usageErr(err)
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "candles pull "+canonPair(args[0]))
			}
			if localDataDisabled() {
				return configErr(fmt.Errorf("%s is set, so candles pull will not write local history; unset it or use 'public get-ohlcdata' for a live read", noLocalDataEnvVar))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			data, err := krakenGet(cmd.Context(), c, "/public/OHLC", map[string]string{"pair": normalizePairArg(args[0]), "interval": strconv.Itoa(flagInterval)})
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			_, raw, err := firstPairKey(data)
			if err != nil {
				return shapeErr(cmd, flags, pullReport{Pair: canonPair(args[0]), IntervalMin: flagInterval}, err)
			}
			bars, err := parseOHLCRows(raw)
			if err != nil {
				return shapeErr(cmd, flags, pullReport{Pair: canonPair(args[0]), IntervalMin: flagInterval}, err)
			}
			path := flagDB
			if path == "" {
				path = defaultDBPath("kraken-pp-cli")
			}
			db, err := openCandleStore(cmd.Context(), path)
			if err != nil {
				return configErr(fmt.Errorf("open local store: %w", err))
			}
			defer db.Close()
			pair := canonPair(args[0])
			tx, err := db.DB().BeginTx(cmd.Context(), nil)
			if err != nil {
				return err
			}
			now := time.Now().Unix()
			for _, b := range bars {
				if _, err := tx.ExecContext(cmd.Context(), `INSERT OR REPLACE INTO kraken_candles
					(pair, interval_min, ts, open, high, low, close, vwap, volume, count, fetched_at) VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
					pair, flagInterval, b.Time, b.Open, b.High, b.Low, b.Close, b.VWAP, b.Volume, b.Count, now); err != nil {
					_ = tx.Rollback()
					return err
				}
			}
			if err := tx.Commit(); err != nil {
				return err
			}
			r := pullReport{Pair: pair, IntervalMin: flagInterval, Fetched: len(bars), DB: path}
			var oldest, newest sql.NullInt64
			if err := db.DB().QueryRowContext(cmd.Context(), `SELECT COUNT(*), MIN(ts), MAX(ts) FROM kraken_candles WHERE pair = ? AND interval_min = ?`, pair, flagInterval).Scan(&r.StoredTotal, &oldest, &newest); err != nil {
				return err
			}
			if oldest.Valid {
				r.Oldest = time.Unix(oldest.Int64, 0).UTC().Format(time.RFC3339)
				r.Newest = time.Unix(newest.Int64, 0).UTC().Format(time.RFC3339)
			}
			return emitJSON(cmd, flags, r)
		},
	}
	cmd.Flags().IntVar(&flagInterval, "interval", 60, "Kraken OHLC interval in minutes (1, 5, 15, 30, 60, 240, 1440, 10080, 21600)")
	cmd.Flags().StringVar(&flagDB, "db", "", "SQLite path (default: the CLI's local store)")
	return cmd
}
