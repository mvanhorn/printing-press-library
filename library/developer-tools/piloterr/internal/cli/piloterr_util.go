// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

// Small parsing and output helpers shared by the Piloterr novel commands.

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/piloterr/internal/cliutil"
)

// parseSinceFlag accepts "7d", "12h", "2w", a Go duration, an RFC 3339 time
// or a YYYY-MM-DD date, and returns the window start as a tsLayout string.
// An empty value returns "" (no lower bound).
func parseSinceFlag(v string) (string, error) {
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
		return "", usageErr(fmt.Errorf("invalid --since %q: use 7d, 12h, 2w, a date (2026-12-01) or an RFC 3339 time", v))
	}
	return tsBefore(d), nil
}

// parseMaxAge parses a reuse window such as 24h or 7d; "" or "0" disables reuse.
func parseMaxAge(v string) (time.Duration, error) {
	v = strings.TrimSpace(v)
	if v == "" || v == "0" {
		return 0, nil
	}
	d, err := cliutil.ParseDurationLoose(v)
	if err != nil || d < 0 {
		return 0, usageErr(fmt.Errorf("invalid --reuse %q: use a duration such as 6h, 24h or 7d (0 disables reuse)", v))
	}
	return d, nil
}

// reuseWindow parses a --reuse value and turns reuse off when --no-cache is
// set, so a fresh read never comes from the CLI's stored answers.
func reuseWindow(v string, noCache bool) (time.Duration, error) {
	d, err := parseMaxAge(v)
	if err != nil || noCache {
		return 0, err
	}
	return d, nil
}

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

// emitResult writes v as filtered JSON for machines and agents, or rows as a
// table when a person reads a terminal. rows may be nil to always use JSON.
// keep names list fields that --agent/--compact must not drop (e.g. html).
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

// resolveEndpointArg resolves a command phrase or API path to a catalog
// entry, or returns a usage error with close matches.
func resolveEndpointArg(root *cobra.Command, target string) (piloterrEndpoint, error) {
	ep, ok := findEndpoint(root, target)
	if ok {
		return ep, nil
	}
	hint := ""
	if s := suggestEndpoints(target, 5); len(s) > 0 {
		hint = "; close matches: " + strings.Join(s, ", ")
	}
	return piloterrEndpoint{}, usageErr(fmt.Errorf("no Piloterr GET endpoint matches %q%s", target, hint))
}

// rejectNonJSONEndpoint refuses paths that need an id or answer in binary.
func rejectNonJSONEndpoint(ep piloterrEndpoint) error {
	if strings.Contains(ep.Path, "{") {
		return usageErr(fmt.Errorf("%s takes an id in the path; use 'piloterr-pp-cli wait <job-id>' for jobs", ep.Path))
	}
	if ep.Path == "/v2/website/screenshot" {
		return usageErr(fmt.Errorf("screenshots are binary; use 'piloterr-pp-cli website screenshot' instead"))
	}
	return nil
}

// missingParamsErr names the required parameters a call is missing.
func missingParamsErr(ep piloterrEndpoint, missing []string) error {
	return usageErr(fmt.Errorf("%s needs --param %s=...", ep.Path, strings.Join(missing, "=... --param ")))
}
