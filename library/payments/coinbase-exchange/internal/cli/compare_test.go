// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// cli-printing-press: novel-scaffold-test
// Novel command scaffold tests. Keep the wiring smoke test and add behavior cases as needed.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/payments/coinbase-exchange/internal/cliutil/testenv"
	"github.com/mvanhorn/printing-press-library/library/payments/coinbase-exchange/internal/store"
)

// TestNovelCompareHelpWires smoke-tests that the compare command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelCompareHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"compare", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("compare --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "compare"} {
		if !strings.Contains(help, want) {
			t.Fatalf("compare --help missing %q in output:\n%s", want, help)
		}
	}
}

// TestCompareCountsMissingWindowEdges verifies that a 7-day local candle
// history queried with --window 90d is flagged sparse with low coverage and
// withheld volatility/correlation, and that --agent preserves note and
// corr_to_first on mixed-coverage runs.
func TestCompareCountsMissingWindowEdges(t *testing.T) {
	testenv.Isolate(t)
	dbPath := filepath.Join(t.TempDir(), "candles.db")
	db, err := store.OpenWithContext(context.Background(), dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := ensureCandleTable(context.Background(), db.DB()); err != nil {
		t.Fatal(err)
	}
	const day = int64(86400)
	today := time.Now().UTC().Truncate(24 * time.Hour).Unix()
	var rows []candle
	for i := 0; i < 7; i++ {
		ts := today - int64(6-i)*day
		rows = append(rows,
			candle{ProductID: "BTC-USD", Granularity: 86400, Time: ts, Low: 95, High: 105, Open: 100, Close: 100 + float64(i*2), Volume: 10},
			candle{ProductID: "ETH-USD", Granularity: 86400, Time: ts, Low: 45, High: 55, Open: 50, Close: 50 + float64(i), Volume: 20},
		)
	}
	if _, err := upsertCandles(context.Background(), db.DB(), rows); err != nil {
		t.Fatal(err)
	}
	// Seed SOL-USD with 3 days only so a 10d comparison mixes full and sparse rows.
	for i := 0; i < 10; i++ {
		ts := today - int64(9-i)*day
		if i < 3 {
			// Add days 0..2 for BTC and ETH to make them 10/10 on --window 10d.
			if _, err := upsertCandles(context.Background(), db.DB(), []candle{
				{ProductID: "BTC-USD", Granularity: 86400, Time: ts, Low: 90, High: 102, Open: 95, Close: 96 + float64(i), Volume: 10},
				{ProductID: "ETH-USD", Granularity: 86400, Time: ts, Low: 40, High: 52, Open: 45, Close: 46 + float64(i), Volume: 20},
			}); err != nil {
				t.Fatal(err)
			}
		} else if i >= 7 {
			if _, err := upsertCandles(context.Background(), db.DB(), []candle{
				{ProductID: "SOL-USD", Granularity: 86400, Time: ts, Low: 10, High: 15, Open: 11, Close: 12 + float64(i-7), Volume: 5},
			}); err != nil {
				t.Fatal(err)
			}
		}
	}
	_ = db.Close()

	runCompare := func(args ...string) []compareRow {
		t.Helper()
		cmd := RootCmd()
		var out, errb bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&errb)
		cmd.SetArgs(args)
		if err := cmd.Execute(); err != nil {
			t.Fatalf("compare %v failed: %v\nstderr: %s\nstdout: %s", args, err, errb.String(), out.String())
		}
		var env struct {
			Results []compareRow `json:"results"`
		}
		if err := json.Unmarshal(out.Bytes(), &env); err != nil {
			t.Fatalf("unmarshal agent output: %v\nraw: %s", err, out.String())
		}
		return env.Results
	}

	// 1) 10 days stored, 90d requested => sparse, volatility & correlation withheld.
	res90 := runCompare("compare", "BTC-USD", "ETH-USD", "--granularity", "86400", "--window", "90d", "--db", dbPath, "--agent")
	if len(res90) != 2 {
		t.Fatalf("want 2 rows, got %d", len(res90))
	}
	for _, r := range res90 {
		if !r.Sparse {
			t.Fatalf("%s with 10d history in 90d window must be sparse: %+v", r.ProductID, r)
		}
		if r.CoveragePct == nil || *r.CoveragePct > 15 {
			t.Fatalf("%s coverage should reflect whole 90d window, got %v", r.ProductID, r.CoveragePct)
		}
		if r.MissingBuckets < 79 {
			t.Fatalf("%s missing_buckets should count missing leading window buckets, got %d", r.ProductID, r.MissingBuckets)
		}
		if r.AnnualVolPct != nil || r.CorrToFirst != nil {
			t.Fatalf("%s sparse row must withhold vol and corr: %+v", r.ProductID, r)
		}
		if r.Note == "" {
			t.Fatalf("%s sparse row must keep note under --agent: %+v", r.ProductID, r)
		}
	}

	// 2) Mixed 10d run: BTC/ETH complete (100%), SOL sparse (30%) => --agent keeps note and corr_to_first.
	res10 := runCompare("compare", "BTC-USD", "ETH-USD", "SOL-USD", "--granularity", "86400", "--window", "10d", "--db", dbPath, "--agent")
	if len(res10) != 3 {
		t.Fatalf("want 3 rows, got %d", len(res10))
	}
	if res10[0].Sparse || res10[0].AnnualVolPct == nil || res10[0].CoveragePct == nil || *res10[0].CoveragePct < 99 {
		t.Fatalf("BTC-USD 10d should be complete: %+v", res10[0])
	}
	if res10[1].Sparse || res10[1].AnnualVolPct == nil || res10[1].CorrToFirst == nil {
		t.Fatalf("ETH-USD 10d should publish vol and corr_to_first under --agent: %+v", res10[1])
	}
	if !res10[2].Sparse || res10[2].AnnualVolPct != nil || res10[2].CorrToFirst != nil || res10[2].Note == "" {
		t.Fatalf("SOL-USD 3d inside 10d window must be sparse with preserved note under --agent: %+v", res10[2])
	}
}
