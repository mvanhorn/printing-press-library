// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written (PATCH nhl-stats-sort-spec): builds the stats REST sort array.

package cli

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

var statsSortFieldRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*$`)

type statsSortKey struct {
	Property  string `json:"property"`
	Direction string `json:"direction"`
}

// buildStatsSortParam turns repeatable field[:ASC|DESC] specs into the
// api.nhle.com/stats/rest sort format: a JSON array of {property, direction}.
// The direction defaults to DESC because stat tables are usually read top-down.
func buildStatsSortParam(specs []string) (string, error) {
	keys := make([]statsSortKey, 0, len(specs))
	for _, raw := range specs {
		spec := strings.TrimSpace(raw)
		if spec == "" {
			continue
		}
		field, dir, hasDir := strings.Cut(spec, ":")
		field = strings.TrimSpace(field)
		dir = strings.ToUpper(strings.TrimSpace(dir))
		if !hasDir || dir == "" {
			dir = "DESC"
		}
		if !statsSortFieldRe.MatchString(field) {
			return "", fmt.Errorf("invalid --sort field %q: use a stat name such as points or goals", field)
		}
		if dir != "ASC" && dir != "DESC" {
			return "", fmt.Errorf("invalid --sort direction %q for %s: must be ASC or DESC", dir, field)
		}
		keys = append(keys, statsSortKey{Property: field, Direction: dir})
	}
	if len(keys) == 0 {
		return "", fmt.Errorf("--sort needs at least one field")
	}
	b, err := json.Marshal(keys)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// nhlFlatLocalResources are synced stats REST collections stored without a
// parent scope (PATCH nhl-stats-local-reads).
var nhlFlatLocalResources = map[string]bool{
	"stats":          true,
	"stats-team":     true,
	"stats-season":   true,
	"stats-glossary": true,
	"stats-summary":  true,
}
