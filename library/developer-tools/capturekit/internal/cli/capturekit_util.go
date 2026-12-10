// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

// Small parsing and output helpers shared by the CaptureKit novel commands.

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/capturekit/internal/cliutil"
)

// parseSinceFlag accepts "7d", "12h", "2w", a Go duration, an RFC 3339 time
// or a YYYY-MM-DD date, and returns the window start as a tsLayout string.
// An empty value returns "" (no lower bound).
func parseSinceFlag(name, v string) (string, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return "", nil
	}
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return t.UTC().Format(tsLayout), nil
	}
	if t, err := time.Parse("2006-01-02", v); err == nil {
		return t.UTC().Format(tsLayout), nil
	}
	d, err := cliutil.ParseDurationLoose(v)
	if err != nil || d < 0 {
		return "", usageErr(fmt.Errorf("invalid --%s %q: use 7d, 12h, 2w, a date (2026-12-01) or an RFC 3339 time", name, v))
	}
	return tsBefore(d), nil
}

// parseReuseWindow parses a --reuse-within value such as 24h or 7d; "" or
// "0" disables reuse, and so does --no-cache.
func parseReuseWindow(v string, noCache bool) (time.Duration, error) {
	v = strings.TrimSpace(v)
	if v == "" || v == "0" || noCache {
		return 0, nil
	}
	d, err := cliutil.ParseDurationLoose(v)
	if err != nil || d < 0 {
		return 0, usageErr(fmt.Errorf("invalid --reuse-within %q: use a duration such as 6h, 24h or 7d (0 always captures)", v))
	}
	return d, nil
}

// anyAge is the reuse window for --data-source local: any stored capture.
const anyAge = 100 * 365 * 24 * time.Hour

// splitList turns "a,b, c" into [a b c].
func splitList(v string) []string {
	out := make([]string, 0)
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// csvHeaderOnly writes just the header row when --csv is set and there
// are no rows, so "cmd --csv > file.csv" still yields a valid CSV file.
func csvHeaderOnly(cmd *cobra.Command, flags *rootFlags, n int, cols ...string) bool {
	if flags == nil || !flags.csv || n != 0 {
		return false
	}
	writeCSVRow(cmd.OutOrStdout(), cols)
	return true
}

// emitResult writes v as filtered JSON for machines and agents, or rows as a
// table when a person reads a terminal. rows may be nil to always use JSON.
func emitResult(cmd *cobra.Command, flags *rootFlags, v any, rows []map[string]any, empty string, keep ...string) error {
	w := cmd.OutOrStdout()
	if rows != nil && wantsHumanTable(w, flags) {
		if len(rows) == 0 {
			if empty != "" {
				fmt.Fprintln(cmd.ErrOrStderr(), empty)
			}
			return nil
		}
		return printAutoTable(w, rows)
	}
	return printJSONFilteredKeep(w, v, flags, keep...)
}

// toRow turns a struct into a table row through its JSON form, keeping keys.
func toRow(v any, keys ...string) map[string]any {
	raw, _ := json.Marshal(v)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	if len(keys) == 0 {
		return m
	}
	out := make(map[string]any, len(keys))
	for _, k := range keys {
		if val, ok := m[k]; ok && val != nil {
			out[k] = val
		} else {
			out[k] = ""
		}
	}
	return out
}

func warnf(w io.Writer, format string, a ...any) {
	fmt.Fprintf(w, "warning: "+format+"\n", a...)
}

// workCtx bounds multi-call work by --timeout only when the user set it: the
// default is a per-request timeout the client already applies.
func workCtx(cmd *cobra.Command, flags *rootFlags) (context.Context, context.CancelFunc) {
	if cmd.Flags().Changed("timeout") || (cmd.Root() != nil && cmd.Root().PersistentFlags().Changed("timeout")) {
		return boundCtx(cmd.Context(), flags)
	}
	return context.WithCancel(cmd.Context())
}

// parseWaitTimeout parses --wait-timeout and caps it under the live matrix.
func parseWaitTimeout(v string) (time.Duration, error) {
	d, err := cliutil.ParseDurationLoose(firstNonEmpty(v, "10m"))
	if err != nil || d <= 0 {
		return 0, usageErr(fmt.Errorf("invalid --wait-timeout %q: use a duration such as 10m", v))
	}
	if cliutil.IsDogfoodEnv() && d > 25*time.Second {
		d = 25 * time.Second
	}
	return d, nil
}

// readURLInputs gathers page URLs from positional args, a --file (one per
// line, # comments allowed) and stdin when an arg is "-". Duplicates (after
// canonicalization) are dropped, order is kept.
func readURLInputs(cmd *cobra.Command, args []string, file string) ([]string, error) {
	raw := make([]string, 0)
	readLines := func(r io.Reader) error {
		sc := bufio.NewScanner(r)
		sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			raw = append(raw, line)
		}
		return sc.Err()
	}
	for _, a := range args {
		if a == "-" {
			if err := readLines(cmd.InOrStdin()); err != nil {
				return nil, fmt.Errorf("reading URLs from stdin: %w", err)
			}
			continue
		}
		raw = append(raw, a)
	}
	if file != "" {
		f, err := os.Open(filepath.Clean(file))
		if err != nil {
			return nil, usageErr(fmt.Errorf("reading --file: %w", err))
		}
		defer f.Close()
		if err := readLines(f); err != nil {
			return nil, fmt.Errorf("reading --file: %w", err)
		}
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(raw))
	for _, r := range raw {
		u, err := validTargetURL(r)
		if err != nil {
			return nil, err
		}
		if !seen[u] {
			seen[u] = true
			out = append(out, u)
		}
	}
	return out, nil
}

// sortedKeys returns a map's keys in order, for stable output.
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// runPool calls fn(i) for every i in [0, n), at most workers at a time, and
// returns when all calls are done.
func runPool(workers, n int, fn func(i int)) {
	next := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < min(workers, n); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				fn(i)
			}
		}()
	}
	for i := 0; i < n; i++ {
		next <- i
	}
	close(next)
	wg.Wait()
}
