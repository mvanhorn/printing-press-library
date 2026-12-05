// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

// Small parsing and output helpers shared by the HuntAPI novel commands.

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/spf13/cobra"
)

// parseSinceFlag accepts "7d", "12h", "2w", "30m", a Go duration, an RFC 3339
// timestamp or a YYYY-MM-DD date, and returns the start of the window.
// An empty value returns the zero time (no lower bound).
func parseSinceFlag(v string) (time.Time, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return time.Time{}, nil
	}
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return t, nil
	}
	if t, err := time.Parse("2006-01-02", v); err == nil {
		return t, nil
	}
	d, err := parseLooseDuration(v)
	if err != nil {
		return time.Time{}, usageErr(fmt.Errorf("invalid --since %q: use 7d, 12h, 2w, a date (2026-12-01) or an RFC 3339 time", v))
	}
	return time.Now().Add(-d), nil
}

// parseLooseDuration extends time.ParseDuration with d (days) and w (weeks).
func parseLooseDuration(v string) (time.Duration, error) {
	v = strings.TrimSpace(strings.ToLower(v))
	if v == "" {
		return 0, fmt.Errorf("empty duration")
	}
	unit := v[len(v)-1]
	if unit == 'd' || unit == 'w' {
		n, err := strconv.ParseFloat(v[:len(v)-1], 64)
		if err != nil || n < 0 {
			return 0, fmt.Errorf("invalid duration %q", v)
		}
		mult := 24 * time.Hour
		if unit == 'w' {
			mult = 7 * 24 * time.Hour
		}
		return time.Duration(n * float64(mult)), nil
	}
	d, err := time.ParseDuration(v)
	if err != nil || d < 0 {
		return 0, fmt.Errorf("invalid duration %q", v)
	}
	return d, nil
}

// parseSecondsFlag accepts plain seconds ("1800") or a duration ("30m", "1h").
func parseSecondsFlag(name, v string) (float64, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0, nil
	}
	if n, err := strconv.ParseFloat(v, 64); err == nil && n >= 0 {
		return n, nil
	}
	d, err := parseLooseDuration(v)
	if err != nil {
		return 0, usageErr(fmt.Errorf("invalid --%s %q: use seconds (1800) or a duration (30m, 1h)", name, v))
	}
	return d.Seconds(), nil
}

// parseSizeFlag accepts bytes ("1048576") or a size with a unit: 500MB, 1.5GB, 800k.
func parseSizeFlag(name, v string) (int64, error) {
	v = strings.TrimSpace(strings.ToUpper(v))
	if v == "" {
		return 0, nil
	}
	mult := 1.0
	for _, u := range []struct {
		suffix string
		m      float64
	}{{"TB", 1 << 40}, {"GB", 1 << 30}, {"MB", 1 << 20}, {"KB", 1 << 10}, {"T", 1 << 40}, {"G", 1 << 30}, {"M", 1 << 20}, {"K", 1 << 10}, {"B", 1}} {
		if strings.HasSuffix(v, u.suffix) {
			mult = u.m
			v = strings.TrimSpace(strings.TrimSuffix(v, u.suffix))
			break
		}
	}
	n, err := strconv.ParseFloat(v, 64)
	if err != nil || n < 0 {
		return 0, usageErr(fmt.Errorf("invalid --%s: use bytes or a size such as 500MB or 1.5GB", name))
	}
	return int64(math.Round(n * mult)), nil
}

// parseCreditsFlag parses a non-negative credit cap. Empty means "not set".
func parseCreditsFlag(v string) (int64, bool, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0, false, nil
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n < 0 {
		return 0, false, usageErr(fmt.Errorf("invalid --max-credits %q: use a whole number of credits", v))
	}
	return n, true, nil
}

// humanBytes renders a byte count as 12.3 MB.
func humanBytes(n int64) string {
	if n <= 0 {
		return ""
	}
	f := float64(n)
	for _, u := range []string{"B", "KB", "MB", "GB"} {
		if f < 1024 || u == "GB" {
			if u == "B" {
				return fmt.Sprintf("%d B", n)
			}
			return fmt.Sprintf("%.1f %s", f, u)
		}
		f /= 1024
	}
	return ""
}

// emitResult writes v as filtered JSON for machines and agents, or rows as a
// table when a person reads a terminal. rows may be nil to always use JSON.
func emitResult(cmd *cobra.Command, flags *rootFlags, v any, rows []map[string]any, empty string) error {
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
	return printJSONFiltered(w, v, flags)
}

// toRow turns a struct into a table row through its JSON form, keeping only keys.
func toRow(v any, keys ...string) map[string]any {
	raw, _ := json.Marshal(v)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	if len(keys) == 0 {
		return m
	}
	out := make(map[string]any, len(keys))
	for _, k := range keys {
		if val, ok := m[k]; ok {
			out[k] = val
		} else {
			out[k] = ""
		}
	}
	return out
}

// looksLikeURL reports an http(s) URL given where a file name was expected.
func looksLikeURL(v string) bool {
	v = strings.ToLower(strings.TrimSpace(v))
	return strings.HasPrefix(v, "http://") || strings.HasPrefix(v, "https://")
}

// isVerifySynthetic reports the mock verifier's placeholder POST response.
func isVerifySynthetic(data json.RawMessage) bool {
	var m map[string]any
	if json.Unmarshal(data, &m) != nil {
		return false
	}
	b, _ := m["__pp_verify_synthetic__"].(bool)
	return b
}

func warnf(w io.Writer, format string, a ...any) {
	fmt.Fprintf(w, "warning: "+format+"\n", a...)
}

// jobCtx marks the context so the recording hook skips requests the novel
// commands record themselves, and bounds long job work (waiting, batches) by --timeout only when the
// user set it explicitly: the 60s default is a per-request timeout, already
// applied by the generated client, and must not cut a multi-minute wait.
func jobCtx(cmd *cobra.Command, flags *rootFlags) (context.Context, context.CancelFunc) {
	base := withNoRecord(cmd.Context())
	if cmd.Flags().Changed("timeout") || (cmd.Root() != nil && cmd.Root().PersistentFlags().Changed("timeout")) {
		return boundCtx(base, flags)
	}
	return context.WithCancel(base)
}

// syncWriter serializes writes from worker goroutines to one stream.
type syncWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (s *syncWriter) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.w.Write(p)
}
