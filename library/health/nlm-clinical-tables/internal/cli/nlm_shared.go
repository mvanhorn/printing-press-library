// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/health/nlm-clinical-tables/internal/client"
	"github.com/mvanhorn/printing-press-library/library/health/nlm-clinical-tables/internal/nlm"
)

// nlmSearch runs a table search and decodes the named result the client
// produces from the service's positional array.
func nlmSearch(ctx context.Context, c *client.Client, t nlm.Table, params map[string]string) (nlm.Result, error) {
	data, err := c.Get(ctx, t.SearchPath(), params)
	if err != nil {
		return nlm.Result{}, err
	}
	var res nlm.Result
	if err := json.Unmarshal(data, &res); err != nil {
		return nlm.Result{}, fmt.Errorf("decoding %s search response: %w", t.Command, err)
	}
	if res.Items == nil {
		res.Items = make([]nlm.Item, 0)
	}
	return res, nil
}

// nlmExact looks a code up by exact match on the table's code field, trying
// dotted/undotted and upper-case variants. It returns the matched item and
// the variant that matched.
func nlmExact(ctx context.Context, c *client.Client, t nlm.Table, code string) (nlm.Item, string, error) {
	field := nlm.ExactField(t)
	for _, v := range nlm.CodeVariants(t.Command, code) {
		params := map[string]string{
			"terms":   v,
			"sf":      field,
			"q":       nlm.ExactQuery(field, v),
			"maxList": "10",
		}
		res, err := nlmSearch(ctx, c, t, params)
		if err != nil {
			return nil, "", err
		}
		// The service matches case-insensitively, so confirm the hit really
		// is the requested code (UCUM "Mg" is megagram, not "mg").
		for _, it := range res.Items {
			if nlm.SameCode(t, it, field, v) {
				return it, v, nil
			}
		}
	}
	return nil, "", nil
}

// lookupTableArg resolves a table argument or returns a usage error that
// lists valid names.
func lookupTableArg(name string) (nlm.Table, error) {
	t, ok := nlm.Lookup(name)
	if ok {
		return t, nil
	}
	names := make([]string, 0)
	for _, tb := range nlm.Tables() {
		names = append(names, tb.Command)
	}
	return nlm.Table{}, usageErr(fmt.Errorf("unknown table %q; valid tables: %s (run 'tables' for details)", name, strings.Join(names, ", ")))
}

func itoa(n int) string { return strconv.Itoa(n) }

// nlmItemsData returns the items array of a normalized search envelope
// ({table,total,returned,total_capped,items}) so human tables, counts and CSV
// see one row per code. Any other payload is returned unchanged.
func nlmItemsData(data json.RawMessage) json.RawMessage {
	var env struct {
		Table string          `json:"table"`
		Items json.RawMessage `json:"items"`
	}
	if json.Unmarshal(data, &env) != nil || env.Table == "" || len(env.Items) == 0 || env.Items[0] != '[' {
		return data
	}
	return env.Items
}

// nlmHasPrefix compares a code prefix the way the table matches codes:
// case-sensitive for UCUM (mg and Mg are different units), case-insensitive otherwise.
func nlmHasPrefix(t nlm.Table, s, prefix string) bool {
	if t.Command == "ucum" {
		return strings.HasPrefix(s, prefix)
	}
	return strings.HasPrefix(strings.ToUpper(s), strings.ToUpper(prefix))
}

// nlmRowSelect rewrites --select paths for formats that print the unwrapped
// items rows (CSV, plain): "items.code" becomes "code", so the same selectors
// work for JSON (full envelope) and row formats. Envelope-only fields such as
// "total" are left as given. Non-envelope payloads are returned unchanged.
func nlmRowSelect(data json.RawMessage, fields string) string {
	if fields == "" || string(nlmItemsData(data)) == string(data) {
		return fields
	}
	parts := strings.Split(fields, ",")
	for i, f := range parts {
		f = strings.TrimSpace(f)
		if len(f) > len("items.") && strings.EqualFold(f[:len("items.")], "items.") {
			f = f[len("items."):]
		}
		parts[i] = f
	}
	return strings.Join(parts, ",")
}
