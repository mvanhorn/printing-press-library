// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written: output helpers shared by generated endpoints and the
// portfolio commands (envelope unwrapping, threshold exits, version order).

package cli

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
)

// unwrapResultEnvelope returns the "result" payload of an endoflife.date
// response envelope ({schema_version, total, result, ...}) so human, CSV and
// plain output render the records as rows. Anything that is not such an
// envelope is returned unchanged; --json output keeps the original response.
func unwrapResultEnvelope(data json.RawMessage) json.RawMessage {
	trimmed := strings.TrimSpace(string(data))
	if !strings.HasPrefix(trimmed, "{") {
		return data
	}
	var env map[string]json.RawMessage
	if json.Unmarshal(data, &env) != nil {
		return data
	}
	result, hasResult := env["result"]
	_, hasSchema := env["schema_version"]
	if !hasResult || !hasSchema || len(result) == 0 {
		return data
	}
	return result
}

// envelopeKeys are the top-level fields of an endoflife.date response.
var envelopeKeys = map[string]bool{"schema_version": true, "generated_at": true, "last_modified": true, "total": true, "result": true}

// envelopeFormatData prepares CSV/plain output for an envelope response so
// --select behaves the same as it does for --json. Field paths rooted in the
// envelope (result.name, total) are applied to the original response first
// and the filtered result is then unwrapped into rows; row paths (name) are
// applied to the unwrapped rows downstream. The returned flags are a copy,
// never the caller's shared flags.
func envelopeFormatData(data json.RawMessage, flags *rootFlags) (json.RawMessage, *rootFlags) {
	rows := unwrapResultEnvelope(data)
	if string(rows) == string(data) || flags.selectFields == "" {
		return rows, flags
	}
	envelopeRooted := false
	for _, field := range strings.Split(flags.selectFields, ",") {
		root, _, _ := strings.Cut(strings.TrimSpace(field), ".")
		if envelopeKeys[root] {
			envelopeRooted = true
			break
		}
	}
	if !envelopeRooted {
		return rows, flags
	}
	filtered, err := filterFieldsChecked(data, flags.selectFields)
	if err != nil {
		// Let the shared output path report the selection error exactly as
		// --json does.
		return data, flags
	}
	cp := *flags
	cp.selectFields = ""
	// The explicit selection already ran; --compact must not drop the
	// columns the user asked for.
	cp.compact = false
	return unwrapFilteredResult(filtered), &cp
}

// unwrapFilteredResult unwraps "result" from a --select-filtered envelope,
// which no longer carries schema_version. A filtered object holding other
// envelope fields (total) besides result stays as-is.
func unwrapFilteredResult(data json.RawMessage) json.RawMessage {
	var env map[string]json.RawMessage
	if json.Unmarshal(data, &env) != nil {
		return data
	}
	if result, ok := env["result"]; ok && len(env) == 1 && len(result) > 0 {
		return result
	}
	return data
}

// thresholdMet marks a command that completed its report but exits non-zero
// because a CI threshold was met (stack check --fail-on). Execute still
// delivers --deliver output for it; real failures skip delivery.
type thresholdMet struct {
	reason string
}

func (t *thresholdMet) Error() string { return t.reason }

func isThresholdExit(err error) bool {
	var t *thresholdMet
	return errors.As(err, &t)
}

// compareVersions orders two dotted versions segment by segment. Missing
// trailing segments count as 0 (3.12 == 3.12.0). It returns ok=false when the
// versions differ at a segment that is not purely numeric in both (1.1.1w vs
// 1.1.1x, 8u392 vs 8u402), so callers can report a mismatch instead of
// guessing an order.
func compareVersions(a, b string) (int, bool) {
	split := func(s string) []string {
		return strings.FieldsFunc(strings.TrimPrefix(strings.ToLower(s), "v"), func(r rune) bool {
			return r == '.' || r == '-' || r == '+' || r == '_'
		})
	}
	as, bs := split(a), split(b)
	n := len(as)
	if len(bs) > n {
		n = len(bs)
	}
	for i := 0; i < n; i++ {
		x, y := "0", "0"
		if i < len(as) {
			x = as[i]
		}
		if i < len(bs) {
			y = bs[i]
		}
		if x == y {
			continue
		}
		xi, xerr := strconv.Atoi(x)
		yi, yerr := strconv.Atoi(y)
		if xerr != nil || yerr != nil {
			return 0, false
		}
		if xi < yi {
			return -1, true
		}
		if xi > yi {
			return 1, true
		}
	}
	return 0, true
}
