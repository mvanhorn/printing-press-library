// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command: append live pair state to local SQLite history
// and diff against the previous snapshot. Reads are always live; the store is
// history, never a price cache.
// pp:data-source live

package cli

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/payments/dexscreener/internal/store"

	"github.com/spf13/cobra"
)

const snapshotSchema = `CREATE TABLE IF NOT EXISTS dex_pair_snapshots (
	chain_id TEXT NOT NULL,
	pair_address TEXT NOT NULL,
	taken_at INTEGER NOT NULL,
	base_symbol TEXT,
	quote_symbol TEXT,
	price_usd REAL,
	liquidity_usd REAL,
	volume_h24 REAL,
	buys_h24 INTEGER,
	sells_h24 INTEGER,
	fdv REAL,
	market_cap REAL,
	PRIMARY KEY (chain_id, pair_address, taken_at)
)`

type pairSnapshot struct {
	ChainID      string  `json:"chainId"`
	PairAddress  string  `json:"pairAddress"`
	TakenAt      string  `json:"takenAt"`
	BaseSymbol   string  `json:"baseSymbol"`
	QuoteSymbol  string  `json:"quoteSymbol"`
	PriceUSD     float64 `json:"priceUsd"`
	LiquidityUSD float64 `json:"liquidityUsd"`
	VolumeH24    float64 `json:"volumeH24"`
	BuysH24      int     `json:"buysH24"`
	SellsH24     int     `json:"sellsH24"`
	FDV          float64 `json:"fdv"`
	MarketCap    float64 `json:"marketCap"`
	takenAtMs    int64
}

type snapshotDiff struct {
	PreviousAt      string  `json:"previousAt"`
	PriceChangePct  float64 `json:"priceChangePct"`
	LiquidityChgPct float64 `json:"liquidityChangePct"`
	VolumeH24Delta  float64 `json:"volumeH24Delta"`
}

type snapshotRow struct {
	pairSnapshot
	Diff *snapshotDiff `json:"diff,omitempty"`
}

type snapshotView struct {
	ChainID       string            `json:"chainId"`
	Recorded      int               `json:"recorded"`
	Snapshots     []snapshotRow     `json:"snapshots"`
	NotFound      []string          `json:"not_found"`
	LookupFailed  []string          `json:"lookup_failed"`
	FetchFailures []dexFetchFailure `json:"fetch_failures,omitempty"`
	DB            string            `json:"db"`
}

func pctChange(prev, cur float64) float64 {
	if prev == 0 {
		return 0
	}
	return round2((cur - prev) / prev * 100)
}

func diffSnapshots(prev, cur pairSnapshot) *snapshotDiff {
	return &snapshotDiff{
		PreviousAt:      prev.TakenAt,
		PriceChangePct:  pctChange(prev.PriceUSD, cur.PriceUSD),
		LiquidityChgPct: pctChange(prev.LiquidityUSD, cur.LiquidityUSD),
		VolumeH24Delta:  round2(cur.VolumeH24 - prev.VolumeH24),
	}
}

func newPairSnapshot(p dexPair, now time.Time) pairSnapshot {
	h := p.Txns["h24"]
	return pairSnapshot{
		ChainID: p.ChainID, PairAddress: p.PairAddress, TakenAt: now.UTC().Format(time.RFC3339),
		BaseSymbol: p.BaseToken.Symbol, QuoteSymbol: p.QuoteToken.Symbol, PriceUSD: p.priceUSD(),
		LiquidityUSD: round2(p.liquidityUSD()), VolumeH24: round2(p.Volume["h24"]), BuysH24: h.Buys, SellsH24: h.Sells,
		FDV: p.FDV, MarketCap: p.MarketCap, takenAtMs: now.UnixMilli(),
	}
}

func previousSnapshot(ctx context.Context, db *sql.DB, chainID, pair string) (pairSnapshot, bool, error) {
	var s pairSnapshot
	err := db.QueryRowContext(ctx, `SELECT chain_id, pair_address, taken_at, base_symbol, quote_symbol, price_usd, liquidity_usd, volume_h24, buys_h24, sells_h24, fdv, market_cap
		FROM dex_pair_snapshots WHERE chain_id = ? AND pair_address = ? ORDER BY taken_at DESC LIMIT 1`, chainID, pair).
		Scan(&s.ChainID, &s.PairAddress, &s.takenAtMs, &s.BaseSymbol, &s.QuoteSymbol, &s.PriceUSD, &s.LiquidityUSD, &s.VolumeH24, &s.BuysH24, &s.SellsH24, &s.FDV, &s.MarketCap)
	if err == sql.ErrNoRows {
		return s, false, nil
	}
	if err != nil {
		return s, false, err
	}
	s.TakenAt = time.UnixMilli(s.takenAtMs).UTC().Format(time.RFC3339)
	return s, true, nil
}

func newNovelSnapshotCmd(flags *rootFlags) *cobra.Command {
	var file string
	var diff bool
	var dbPath string
	cmd := &cobra.Command{
		Use:   "snapshot [chainId] [pairAddress,...]",
		Short: "Record pair state locally and see what changed since the last snapshot.",
		Long: strings.Trim(`
Fetch the current state of up to 30 pairs per call (price, liquidity, 24h
volume and trades, FDV, market cap) and append it to a local SQLite history
table. With --diff, each row also shows the change since that pair's previous
snapshot. The API has no history endpoints; run this on a schedule to build one.

Use this command to record pair state and, with --diff, see what changed since your last snapshot.
Do NOT use it just to read current prices; use 'price' instead.`, "\n"),
		Example: strings.Trim(`
  dexscreener-pp-cli snapshot solana HktfL7iwGKT5QHjywQkcDnZXScoh811k7akrMZJkCcEF --diff --agent
  dexscreener-pp-cli snapshot base --file pairs.txt --diff`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "false",
			"pp:data-source": "live",
			"pp:happy-args":  "chainId=solana;pairAddress=HktfL7iwGKT5QHjywQkcDnZXScoh811k7akrMZJkCcEF;--diff",
			// Writes only the CLI's own local SQLite history; the API call is a free keyless read.
			"pp:live-happy-path": "true",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) && requiredInputWaived() {
				return writeDryRun(cmd.OutOrStdout(), flags, "snapshot")
			}
			if len(args) < 1 || strings.TrimSpace(args[0]) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("snapshot needs <chainId> and pair addresses (positional or --file)"))
			}
			chainID := strings.TrimSpace(args[0])
			pairsWanted := splitAddressesForChain(chainID, args[1:]...)
			if file != "" {
				fromFile, err := readAddressFileForChain(chainID, file)
				if err != nil {
					return usageErr(fmt.Errorf("reading --file %s: %w", file, err))
				}
				pairsWanted = splitAddressesForChain(chainID, append(pairsWanted, fromFile...)...)
			}
			if len(pairsWanted) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("no pair addresses given; pass them comma-separated or with --file"))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "snapshot")
			}
			if dbPath == "" {
				dbPath = defaultDBPath("dexscreener-pp-cli")
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()

			var fetched []dexPair
			var failures []dexFetchFailure
			for start := 0; start < len(pairsWanted); start += dexTokensBatchLimit {
				end := start + dexTokensBatchLimit
				if end > len(pairsWanted) {
					end = len(pairsWanted)
				}
				segs := make([]string, 0, end-start)
				for _, p := range pairsWanted[start:end] {
					segs = append(segs, dexPathSegment(p))
				}
				path := dexPath("/latest/dex/pairs/{chainId}/{pairId}", "{chainId}", dexPathSegment(chainID), "{pairId}", strings.Join(segs, ","))
				raw, err := dexGet(ctx, c, path, nil)
				if err == nil {
					var got []dexPair
					if got, err = decodeDexPairs(raw); err == nil {
						fetched = append(fetched, got...)
						continue
					}
				}
				// Keep going: chunks that succeeded are still recorded.
				failures = append(failures, dexFetchFailure{Request: fmt.Sprintf("%s pairs %d-%d", chainID, start+1, end), Tokens: pairsWanted[start:end], Error: err.Error()})
			}
			requests := (len(pairsWanted) + dexTokensBatchLimit - 1) / dexTokensBatchLimit
			if len(failures) >= requests {
				return fmt.Errorf("all %d pair lookups failed: %s", len(failures), failures[0].Error)
			}

			db, err := store.OpenWithContext(ctx, dbPath)
			if err != nil {
				return fmt.Errorf("opening local store %s: %w", dbPath, err)
			}
			defer db.Close()
			if _, err := db.DB().ExecContext(ctx, snapshotSchema); err != nil {
				return fmt.Errorf("creating snapshot table: %w", err)
			}

			now := time.Now()
			view := snapshotView{ChainID: chainID, Snapshots: []snapshotRow{}, NotFound: []string{}, LookupFailed: []string{}, FetchFailures: failures, DB: dbPath}
			failed := failedTokenSet(chainID, failures)
			byAddr := map[string]dexPair{}
			for _, p := range fetched {
				byAddr[addressKey(chainID, p.PairAddress)] = p
			}
			for _, want := range pairsWanted {
				wantKey := addressKey(chainID, want)
				p, ok := byAddr[wantKey]
				if !ok {
					if failed[wantKey] {
						view.LookupFailed = append(view.LookupFailed, want)
					} else {
						view.NotFound = append(view.NotFound, want)
					}
					continue
				}
				cur := newPairSnapshot(p, now)
				row := snapshotRow{pairSnapshot: cur}
				if diff {
					prev, found, err := previousSnapshot(ctx, db.DB(), cur.ChainID, cur.PairAddress)
					if err != nil {
						return fmt.Errorf("reading previous snapshot: %w", err)
					}
					if found {
						row.Diff = diffSnapshots(prev, cur)
					}
				}
				if _, err := db.DB().ExecContext(ctx, `INSERT OR REPLACE INTO dex_pair_snapshots
					(chain_id, pair_address, taken_at, base_symbol, quote_symbol, price_usd, liquidity_usd, volume_h24, buys_h24, sells_h24, fdv, market_cap)
					VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
					cur.ChainID, cur.PairAddress, cur.takenAtMs, cur.BaseSymbol, cur.QuoteSymbol, cur.PriceUSD, cur.LiquidityUSD,
					cur.VolumeH24, cur.BuysH24, cur.SellsH24, cur.FDV, cur.MarketCap); err != nil {
					return fmt.Errorf("saving snapshot: %w", err)
				}
				view.Recorded++
				view.Snapshots = append(view.Snapshots, row)
			}
			if len(failures) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d of %d lookups failed; recorded %d pairs\n", len(failures), requests, view.Recorded)
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				w := cmd.OutOrStdout()
				for _, s := range view.Snapshots {
					fmt.Fprintf(w, "%s/%s %s  price $%g  liquidity $%.0f  vol24h $%.0f",
						terminalText(w, s.BaseSymbol), terminalText(w, s.QuoteSymbol), terminalText(w, s.PairAddress),
						s.PriceUSD, s.LiquidityUSD, s.VolumeH24)
					if s.Diff != nil {
						fmt.Fprintf(w, "  since %s: price %+.2f%% liquidity %+.2f%%", terminalText(w, s.Diff.PreviousAt), s.Diff.PriceChangePct, s.Diff.LiquidityChgPct)
					} else if diff {
						fmt.Fprint(w, "  (first snapshot)")
					}
					fmt.Fprintln(w)
				}
				if len(view.NotFound) > 0 {
					fmt.Fprintf(w, "not found: %s\n", terminalText(w, strings.Join(view.NotFound, ", ")))
				}
				if len(view.LookupFailed) > 0 {
					fmt.Fprintf(w, "lookup failed: %s\n", terminalText(w, strings.Join(view.LookupFailed, ", ")))
				}
				return nil
			}
			return printJSONFilteredKeep(cmd.OutOrStdout(), view, flags, "diff")
		},
	}
	cmd.Flags().StringVar(&file, "file", "", "File with pair addresses, one per line or comma-separated")
	cmd.Flags().BoolVar(&diff, "diff", false, "Show the change since each pair's previous snapshot")
	cmd.Flags().StringVar(&dbPath, "db", "", "SQLite database path (default: the CLI's local store)")
	return cmd
}
