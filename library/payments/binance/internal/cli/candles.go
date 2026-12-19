// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source auto

package cli

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/payments/binance/internal/client"
	"github.com/mvanhorn/printing-press-library/library/payments/binance/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/payments/binance/internal/store"
)

// klineIntervals maps fixed-length Binance kline intervals to milliseconds.
// 1w and 1M are calendar-aligned (Monday / month start) so they are fetched
// live as a range instead of gap-filled on a fixed grid.
var klineIntervals = map[string]int64{
	"1s": 1000, "1m": 60_000, "3m": 180_000, "5m": 300_000, "15m": 900_000, "30m": 1_800_000,
	"1h": 3_600_000, "2h": 7_200_000, "4h": 14_400_000, "6h": 21_600_000, "8h": 28_800_000, "12h": 43_200_000,
	"1d": 86_400_000, "3d": 259_200_000,
}

// klineGridOffset is the open-time offset from the Unix-epoch grid. Binance
// 3d bars open one day off the plain 3-day epoch grid.
var klineGridOffset = map[string]int64{"3d": 86_400_000}

// Bounds that keep gap math and allocations sane for huge lookbacks.
const (
	maxLookback     = 10 * 365 * 24 * time.Hour
	maxExpectedBars = 5_000_000
)

type candle struct {
	Symbol      string `json:"symbol"`
	Interval    string `json:"interval"`
	OpenTime    int64  `json:"open_time"`
	OpenTimeISO string `json:"open_time_utc"`
	Open        string `json:"open"`
	High        string `json:"high"`
	Low         string `json:"low"`
	Close       string `json:"close"`
	Volume      string `json:"volume"`
	CloseTime   int64  `json:"close_time"`
	QuoteVolume string `json:"quote_volume"`
	Trades      int64  `json:"trades"`
}

type candleGap struct {
	From    string `json:"from_utc"`
	To      string `json:"to_utc"`
	Missing int    `json:"missing_bars"`
}

type candleReport struct {
	Symbol      string      `json:"symbol"`
	Interval    string      `json:"interval"`
	From        string      `json:"from_utc"`
	To          string      `json:"to_utc"`
	ExpectedBar int         `json:"expected_bars"`
	CachedBars  int         `json:"cached_bars"`
	FetchedBars int         `json:"fetched_bars"`
	Gaps        []candleGap `json:"gaps"`
	Note        string      `json:"note,omitempty"`
}

// parseLookback accepts Go durations plus d (days) and w (weeks) suffixes.
func parseLookback(s string) (time.Duration, error) {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" {
		return 0, fmt.Errorf("empty duration")
	}
	mult := time.Duration(0)
	switch {
	case strings.HasSuffix(s, "d"):
		mult = 24 * time.Hour
	case strings.HasSuffix(s, "w"):
		mult = 7 * 24 * time.Hour
	}
	if mult > 0 {
		n, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSuffix(s, "d"), "w"), 64)
		if err != nil || n <= 0 {
			return 0, fmt.Errorf("invalid duration %q", s)
		}
		if n*float64(mult) > float64(maxLookback) {
			return 0, fmt.Errorf("lookback %q exceeds 10 years", s)
		}
		return time.Duration(n * float64(mult)), nil
	}
	d, err := time.ParseDuration(s)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("invalid duration %q (use e.g. 90m, 24h, 7d, 2w)", s)
	}
	if d > maxLookback {
		return 0, fmt.Errorf("lookback %q exceeds 10 years", s)
	}
	return d, nil
}

// expectedOpenTimes lists closed-bar open times in [start, end) on the
// interval grid shifted by offset.
func expectedOpenTimes(startMs, endMs, step, offset int64) []int64 {
	first := (startMs-offset+step-1)/step*step + offset
	out := []int64{}
	for t := first; t+step <= endMs; t += step {
		out = append(out, t)
	}
	return out
}

// missingRanges groups expected open times absent from have into contiguous runs.
func missingRanges(expected []int64, have map[int64]bool, step int64) [][2]int64 {
	var out [][2]int64
	for _, t := range expected {
		if have[t] {
			continue
		}
		if n := len(out); n > 0 && out[n-1][1]+step == t {
			out[n-1][1] = t
			continue
		}
		out = append(out, [2]int64{t, t})
	}
	return out
}

func parseKlines(data []byte) ([]candle, error) {
	var raw [][]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("parsing klines: %w", err)
	}
	out := make([]candle, 0, len(raw))
	str := func(m json.RawMessage) string {
		var s string
		if json.Unmarshal(m, &s) == nil {
			return s
		}
		return string(m)
	}
	num := func(m json.RawMessage) int64 {
		var n int64
		_ = json.Unmarshal(m, &n)
		return n
	}
	for _, r := range raw {
		if len(r) < 9 {
			continue
		}
		c := candle{OpenTime: num(r[0]), Open: str(r[1]), High: str(r[2]), Low: str(r[3]), Close: str(r[4]), Volume: str(r[5]), CloseTime: num(r[6]), QuoteVolume: str(r[7]), Trades: num(r[8])}
		c.OpenTimeISO = time.UnixMilli(c.OpenTime).UTC().Format(time.RFC3339)
		out = append(out, c)
	}
	return out, nil
}

const klineTableDDL = `CREATE TABLE IF NOT EXISTS binance_klines (
	symbol TEXT NOT NULL, interval TEXT NOT NULL, open_time INTEGER NOT NULL,
	open TEXT, high TEXT, low TEXT, close TEXT, volume TEXT,
	close_time INTEGER, quote_volume TEXT, trades INTEGER,
	fetched_at INTEGER,
	PRIMARY KEY (symbol, interval, open_time))`

func loadCachedCandles(ctx context.Context, db *sql.DB, symbol, interval string, startMs, endMs int64) ([]candle, error) {
	rows, err := db.QueryContext(ctx, `SELECT open_time, open, high, low, close, volume, close_time, quote_volume, trades
		FROM binance_klines WHERE symbol = ? AND interval = ? AND open_time >= ? AND open_time < ? ORDER BY open_time`, symbol, interval, startMs, endMs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []candle{}
	for rows.Next() {
		var c candle
		if err := rows.Scan(&c.OpenTime, &c.Open, &c.High, &c.Low, &c.Close, &c.Volume, &c.CloseTime, &c.QuoteVolume, &c.Trades); err != nil {
			return nil, err
		}
		c.Symbol, c.Interval = symbol, interval
		c.OpenTimeISO = time.UnixMilli(c.OpenTime).UTC().Format(time.RFC3339)
		out = append(out, c)
	}
	return out, rows.Err()
}

func saveCandles(ctx context.Context, db *sql.DB, symbol, interval string, cs []candle, nowMs int64) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	stmt, err := tx.PrepareContext(ctx, `INSERT OR REPLACE INTO binance_klines
		(symbol, interval, open_time, open, high, low, close, volume, close_time, quote_volume, trades, fetched_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	defer stmt.Close()
	for _, c := range cs {
		if c.CloseTime >= nowMs { // still-open bar: never cache a partial candle
			continue
		}
		if _, err := stmt.ExecContext(ctx, symbol, interval, c.OpenTime, c.Open, c.High, c.Low, c.Close, c.Volume, c.CloseTime, c.QuoteVolume, c.Trades, nowMs); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

// fetchKlineRange pages /api/v3/klines (1000 bars per call) across [fromMs, toMs].
// truncated reports that maxBars stopped the walk before toMs was reached.
func fetchKlineRange(ctx context.Context, c *client.Client, symbol, interval string, fromMs, toMs int64, maxBars int) (out []candle, truncated bool, err error) {
	out = []candle{}
	cursor := fromMs
	for cursor <= toMs {
		if len(out) >= maxBars {
			truncated = true
			break
		}
		data, err := c.GetNoCache(ctx, "/api/v3/klines", map[string]string{
			"symbol": symbol, "interval": interval, "limit": "1000",
			"startTime": strconv.FormatInt(cursor, 10), "endTime": strconv.FormatInt(toMs, 10),
		})
		if err != nil {
			return out, false, err
		}
		page, err := parseKlines(data)
		if err != nil {
			return out, false, err
		}
		if len(page) == 0 {
			break
		}
		out = append(out, page...)
		next := page[len(page)-1].OpenTime + 1
		if next <= cursor {
			break
		}
		cursor = next
		if len(page) < 1000 {
			break
		}
	}
	if len(out) > maxBars {
		out = out[:maxBars]
		truncated = true
	}
	return out, truncated, nil
}

func closedOnly(cs []candle, nowMs int64) []candle {
	out := make([]candle, 0, len(cs))
	for _, c := range cs {
		if c.CloseTime < nowMs {
			out = append(out, c)
		}
	}
	return out
}

func writeCandles(cmd *cobra.Command, flags *rootFlags, symbol, interval string, cs []candle, fetched, gaps int) error {
	if !wantsHumanTable(cmd.OutOrStdout(), flags) {
		return printJSONFiltered(cmd.OutOrStdout(), cs, flags)
	}
	fmt.Fprintf(cmd.ErrOrStderr(), "%s %s: %d bars (%d fetched, %d gaps before fill)\n", symbol, interval, len(cs), fetched, gaps)
	if len(cs) == 0 {
		fmt.Fprintln(cmd.OutOrStdout(), "No candles in this window.")
		return nil
	}
	items := make([]map[string]any, 0, len(cs))
	for _, c := range cs {
		items = append(items, map[string]any{"open_time_utc": c.OpenTimeISO, "open": c.Open, "high": c.High, "low": c.Low, "close": c.Close, "volume": c.Volume})
	}
	return printAutoTable(cmd.OutOrStdout(), items)
}

func newNovelCandlesCmd(flags *rootFlags) *cobra.Command {
	var interval, since, dbPath string
	var gapsOnly, offline bool
	var maxBars int

	cmd := &cobra.Command{
		Use:   "candles [symbol]",
		Short: "Candle history served from a local cache, fetching only missing bars, with a gap report.",
		Long: "Return closed klines for one symbol, interval and lookback window from a local SQLite cache, fetching only the bars that are missing (1000 per request) and storing them for next time. " +
			"--gaps reports cached coverage and holes without fetching anything.\n\n" +
			"Use this command to get a cached candle series for one symbol/interval/range, filling only missing bars. Do NOT use it for the live latest candle; use 'klines'.\n\n" +
			"--data-source local (or --offline) reads only the cache; --data-source live refetches the whole window; auto (default) fills gaps. " +
			"1w and 1M candles are calendar-aligned, so they are always refetched for the window.",
		Example: strings.Trim(`
  binance-pp-cli candles BTCUSDT --interval 1h --since 7d --agent
  binance-pp-cli candles BTCUSDT --interval 1h --since 7d --csv
  binance-pp-cli candles ETHUSDT --interval 1d --since 90d --agent --select open_time_utc,close
  binance-pp-cli candles BTCUSDT --interval 1h --since 30d --gaps`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "auto", "pp:happy-args": "symbol=BTCUSDT;--interval=1h;--since=1d"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "candles")
			}
			syms := normalizeSymbols(args)
			if len(syms) != 1 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("candles takes exactly one symbol, e.g. BTCUSDT"))
			}
			symbol := syms[0]
			step, fixed := klineIntervals[interval]
			if !fixed && interval != "1w" && interval != "1M" {
				return usageErr(fmt.Errorf("--interval %q is not a Binance kline interval (1s 1m 3m 5m 15m 30m 1h 2h 4h 6h 8h 12h 1d 3d 1w 1M)", interval))
			}
			lookback, err := parseLookback(since)
			if err != nil {
				return usageErr(fmt.Errorf("--since: %w", err))
			}
			if maxBars <= 0 {
				return usageErr(fmt.Errorf("--max-bars must be positive"))
			}
			mode := flags.dataSource
			if offline {
				mode = "local"
			}
			if cliutil.IsDogfoodEnv() && maxBars > 1000 {
				maxBars = 1000
			}
			now := time.Now().UTC()
			nowMs := now.UnixMilli()
			startMs := now.Add(-lookback).UnixMilli()
			offset := klineGridOffset[interval]
			if fixed && (nowMs-startMs)/step > maxExpectedBars {
				return usageErr(fmt.Errorf("--since %s at --interval %s spans more than %d bars; use a shorter window or a larger interval", since, interval, maxExpectedBars))
			}
			ctx := cmd.Context()
			// With local data disabled (BINANCE_NO_LOCAL_DATA), serve the window
			// live and never touch SQLite.
			if localDataDisabled() {
				if mode == "local" || gapsOnly {
					return usageErr(fmt.Errorf("local data is disabled; --gaps, --offline and --data-source local need the local candle cache"))
				}
				c, err := flags.newClient()
				if err != nil {
					return err
				}
				got, truncated, err := fetchKlineRange(ctx, c, symbol, interval, startMs, nowMs, maxBars)
				if err != nil {
					return marketErr(cmd.OutOrStdout(), err, flags)
				}
				if truncated {
					fmt.Fprintf(cmd.ErrOrStderr(), "warning: --max-bars %d reached; the most recent bars are missing, narrow --since or raise --max-bars\n", maxBars)
				}
				got = closedOnly(got, nowMs)
				for i := range got {
					got[i].Symbol, got[i].Interval = symbol, interval
				}
				return writeCandles(cmd, flags, symbol, interval, got, len(got), 0)
			}
			if dbPath == "" {
				dbPath = defaultDBPath("binance-pp-cli")
			}
			report := candleReport{Symbol: symbol, Interval: interval, From: time.UnixMilli(startMs).UTC().Format(time.RFC3339), To: now.Format(time.RFC3339), Gaps: []candleGap{}}
			if mode == "local" || gapsOnly {
				if _, statErr := os.Stat(dbPath); os.IsNotExist(statErr) {
					fmt.Fprintf(cmd.ErrOrStderr(), "no local candle cache at %s\nrun: binance-pp-cli candles %s --interval %s --since %s\n", dbPath, symbol, interval, since)
					if !wantsHumanTable(cmd.OutOrStdout(), flags) {
						if gapsOnly {
							report.Note = "no local candle cache yet"
							return printJSONFiltered(cmd.OutOrStdout(), report, flags)
						}
						return printJSONFiltered(cmd.OutOrStdout(), make([]candle, 0), flags)
					}
					return nil
				}
			}
			st, err := store.OpenWithContext(ctx, dbPath)
			if err != nil {
				return fmt.Errorf("opening local store %s: %w", dbPath, err)
			}
			defer st.Close()
			db := st.DB()
			if _, err := db.ExecContext(ctx, klineTableDDL); err != nil {
				return fmt.Errorf("preparing candle cache: %w", err)
			}
			cached, err := loadCachedCandles(ctx, db, symbol, interval, startMs, nowMs)
			if err != nil {
				return fmt.Errorf("reading candle cache: %w", err)
			}
			report.CachedBars = len(cached)
			have := map[int64]bool{}
			for _, c := range cached {
				have[c.OpenTime] = true
			}
			var ranges [][2]int64
			if fixed {
				expected := expectedOpenTimes(startMs, nowMs, step, offset)
				report.ExpectedBar = len(expected)
				ranges = missingRanges(expected, have, step)
				for _, r := range ranges {
					report.Gaps = append(report.Gaps, candleGap{From: time.UnixMilli(r[0]).UTC().Format(time.RFC3339), To: time.UnixMilli(r[1]).UTC().Format(time.RFC3339), Missing: int((r[1]-r[0])/step) + 1})
				}
			}
			if gapsOnly {
				if !fixed {
					report.Note = "1w and 1M candles are calendar-aligned; gap detection covers fixed intervals only"
				}
				if !wantsHumanTable(cmd.OutOrStdout(), flags) {
					return printJSONFiltered(cmd.OutOrStdout(), report, flags)
				}
				fmt.Fprintf(cmd.OutOrStdout(), "%s %s %s..%s: %d/%d bars cached, %d gaps\n", symbol, interval, report.From, report.To, report.CachedBars, report.ExpectedBar, len(report.Gaps))
				for _, g := range report.Gaps {
					fmt.Fprintf(cmd.OutOrStdout(), "  %s .. %s  (%d bars)\n", g.From, g.To, g.Missing)
				}
				return nil
			}
			if mode != "local" {
				if mode == "live" || !fixed {
					ranges = [][2]int64{{startMs, nowMs}}
				}
				if len(ranges) > 0 {
					c, err := flags.newClient()
					if err != nil {
						return err
					}
					budget := maxBars
					truncated := false
					for i, r := range ranges {
						if budget <= 0 {
							truncated = i < len(ranges)
							break
						}
						end := r[1]
						if fixed && !(mode == "live") {
							end = r[1] + step - 1
						}
						page, cut, ferr := fetchKlineRange(ctx, c, symbol, interval, r[0], end, budget)
						// Save what arrived before any error so a later failure
						// does not discard earlier pages.
						if serr := saveCandles(ctx, db, symbol, interval, page, nowMs); serr != nil {
							return fmt.Errorf("saving candles: %w", serr)
						}
						report.FetchedBars += len(page)
						budget -= len(page)
						if ferr != nil {
							return marketErr(cmd.OutOrStdout(), ferr, flags)
						}
						if cut {
							truncated = true
						}
					}
					if truncated {
						fmt.Fprintf(cmd.ErrOrStderr(), "warning: --max-bars %d reached before the window was filled; the most recent bars may be missing, rerun to continue or raise --max-bars\n", maxBars)
					}
					if cached, err = loadCachedCandles(ctx, db, symbol, interval, startMs, nowMs); err != nil {
						return fmt.Errorf("reading candle cache: %w", err)
					}
				}
			}
			return writeCandles(cmd, flags, symbol, interval, cached, report.FetchedBars, len(report.Gaps))
		},
	}
	cmd.Flags().StringVar(&interval, "interval", "1h", "Kline interval: 1s 1m 3m 5m 15m 30m 1h 2h 4h 6h 8h 12h 1d 3d 1w 1M")
	cmd.Flags().StringVar(&since, "since", "7d", "Lookback window ending now, e.g. 90m, 24h, 7d, 2w")
	cmd.Flags().BoolVar(&gapsOnly, "gaps", false, "Report cached coverage and missing bar ranges without fetching")
	cmd.Flags().BoolVar(&offline, "offline", false, "Read only the local cache (same as --data-source local)")
	cmd.Flags().IntVar(&maxBars, "max-bars", 20000, "Maximum bars to fetch in one run (each 1000 bars costs 2 request weight)")
	cmd.Flags().StringVar(&dbPath, "db", "", "SQLite database file path (default: resolved data directory data.db)")
	return cmd
}
