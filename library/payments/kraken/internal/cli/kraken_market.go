// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-authored shared helpers for the Kraken novel commands.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/payments/kraken/internal/client"
	"github.com/mvanhorn/printing-press-library/library/payments/kraken/internal/cliutil"
)

// krakenGet calls a public endpoint and returns the unwrapped result payload.
func krakenGet(ctx context.Context, c *client.Client, path string, params map[string]string) (json.RawMessage, error) {
	// Market data must be current: bypass the generated 5-minute response cache.
	return c.GetNoCache(ctx, path, params)
}

// normalizePairArg makes common spellings Kraken accepts: "btc/usd" -> "BTC/USD",
// "btc-usd" -> "BTC/USD", "xbtusd" -> "XBTUSD".
func normalizePairArg(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, "-", "/")
	return s
}

// firstPairKey returns the single pair-keyed object in a Kraken result,
// skipping the cursor field "last".
func firstPairKey(result json.RawMessage) (string, json.RawMessage, error) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(result, &m); err != nil {
		return "", nil, fmt.Errorf("unexpected response shape: %w", err)
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		if k != "last" {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return "", nil, fmt.Errorf("response contained no pair data")
	}
	sort.Strings(keys)
	return keys[0], m[keys[0]], nil
}

// num parses Kraken's string-or-number numeric fields, ignoring non-finite values.
func num(v any) float64 {
	var f float64
	switch t := v.(type) {
	case string:
		f, _ = strconv.ParseFloat(t, 64)
	case float64:
		f = t
	case json.Number:
		f, _ = t.Float64()
	default:
		return 0
	}
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return 0
	}
	return f
}

func round(v float64, places int) float64 {
	p, err := strconv.ParseFloat(strconv.FormatFloat(v, 'f', places, 64), 64)
	if err != nil {
		return v
	}
	return p
}

// emitJSON renders a hand-built result through the standard output pipeline.
func emitJSON(cmd *cobra.Command, flags *rootFlags, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return printOutputWithFlagsMeta(cmd.OutOrStdout(), raw, flags, map[string]any{"source": "live"})
}

// parseWindow accepts Go durations plus a "d" day suffix (e.g. 30m, 4h, 7d).
func parseWindow(s string) (time.Duration, error) {
	s = strings.TrimSpace(strings.ToLower(s))
	if strings.HasSuffix(s, "d") {
		n, err := strconv.ParseFloat(strings.TrimSuffix(s, "d"), 64)
		if err != nil || math.IsNaN(n) || math.IsInf(n, 0) || n <= 0 || n > 100000 {
			return 0, fmt.Errorf("invalid duration %q", s)
		}
		d := time.Duration(n * float64(24*time.Hour))
		if d <= 0 {
			return 0, fmt.Errorf("invalid duration %q", s)
		}
		return d, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("invalid duration %q (use forms like 30m, 4h, 7d)", s)
	}
	return d, nil
}

// bookLevel is one parsed L2 order book level.
type bookLevel struct {
	Price  float64
	Volume float64
}

type parsedBook struct {
	Pair string
	Bids []bookLevel
	Asks []bookLevel
}

func fetchBook(ctx context.Context, c *client.Client, pair string, count int) (*parsedBook, error) {
	data, err := krakenGet(ctx, c, "/public/Depth", map[string]string{"pair": pair, "count": strconv.Itoa(count)})
	if err != nil {
		return nil, err
	}
	key, raw, err := firstPairKey(data)
	if err != nil {
		return nil, errShape{err}
	}
	var side struct {
		Asks [][]any `json:"asks"`
		Bids [][]any `json:"bids"`
	}
	if err := json.Unmarshal(raw, &side); err != nil {
		return nil, errShape{fmt.Errorf("unexpected order book shape: %w", err)}
	}
	conv := func(rows [][]any) []bookLevel {
		out := make([]bookLevel, 0, len(rows))
		for _, r := range rows {
			if len(r) < 2 {
				continue
			}
			p, v := num(r[0]), num(r[1])
			if p <= 0 || v <= 0 {
				continue
			}
			out = append(out, bookLevel{Price: p, Volume: v})
		}
		return out
	}
	b := &parsedBook{Pair: key, Bids: conv(side.Bids), Asks: conv(side.Asks)}
	if len(b.Bids) == 0 || len(b.Asks) == 0 {
		return nil, errShape{fmt.Errorf("order book for %s is empty", key)}
	}
	return b, nil
}

// shapeErr reports an unexpected upstream payload. Under the Printing Press
// mock verifier (generic fixtures, not Kraken-shaped) it emits the command's
// empty result instead, so structural verification can exercise the command.
func shapeErr(cmd *cobra.Command, flags *rootFlags, empty any, err error) error {
	if cliutil.IsVerifyEnv() {
		return emitJSON(cmd, flags, empty)
	}
	return apiErr(err)
}

var pairArgPattern = regexp.MustCompile(`^[A-Za-z0-9]{2,12}(/[A-Za-z0-9]{2,12})?$`)

// validatePairArg rejects values that cannot be a Kraken pair (BTC/USD, XBTUSD,
// XXBTZUSD) before commands that only read local data return an empty result.
func validatePairArg(s string) error {
	if !pairArgPattern.MatchString(strings.TrimSpace(s)) {
		return fmt.Errorf("%q is not a valid pair; use a form like BTC/USD or XBTUSD", s)
	}
	return nil
}

// errShape marks an unexpected payload so the caller can route it via shapeErr.
type errShape struct{ err error }

func (e errShape) Error() string { return e.err.Error() }
