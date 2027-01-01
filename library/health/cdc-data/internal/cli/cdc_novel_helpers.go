// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written shared helpers for the curated CDC novel commands.
// pp:data-source live

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

// Curated dataset IDs, each verified live on data.cdc.gov on 2026-12-05.
const (
	datasetOverdose = "xkb8-kh2a" // VSRR Provisional Drug Overdose Death Counts
	datasetNNDSS    = "x9gk-5huc" // NNDSS Weekly Data
	datasetPlaces   = "swc5-untb" // PLACES: Local Data for Better Health, County Data
	datasetCovid    = "r8kw-7aab" // Provisional COVID-19 Death Counts by Week Ending Date and State
)

// sodaRows runs one SODA 2 query against /resource/{id}.json and decodes the row array.
func sodaRows(ctx context.Context, flags *rootFlags, id string, params map[string]string) ([]map[string]any, error) {
	c, err := flags.newClient()
	if err != nil {
		return nil, err
	}
	raw, err := c.Get(ctx, "/resource/"+id+".json", params)
	if err != nil {
		return nil, err
	}
	var rows []map[string]any
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, fmt.Errorf("decoding rows from %s: %w", id, err)
	}
	return rows, nil
}

// getJSON fetches an arbitrary JSON document from data.cdc.gov.
func getJSON(ctx context.Context, flags *rootFlags, path string, params map[string]string, out any) error {
	c, err := flags.newClient()
	if err != nil {
		return err
	}
	raw, err := c.Get(ctx, path, params)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("decoding %s: %w", path, err)
	}
	return nil
}

// emitNovel renders a hand-built result through the standard output pipeline
// so --json, --agent, --select, --csv and table output behave like generated commands.
func emitNovel(cmd *cobra.Command, flags *rootFlags, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return printOutputWithFlags(cmd.OutOrStdout(), b, flags)
}

// soqlString quotes a value as a SoQL string literal.
func soqlString(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func cellString(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	default:
		return fmt.Sprint(t)
	}
}

// cellFloat parses a SODA cell (numbers arrive as JSON strings).
func cellFloat(v any) (float64, bool) {
	switch t := v.(type) {
	case float64:
		return t, true
	case string:
		if t == "" {
			return 0, false
		}
		f, err := strconv.ParseFloat(t, 64)
		return f, err == nil
	}
	return 0, false
}

// pctChange returns the percent change from prior to current, or nil when undefined.
func pctChange(current, prior float64) *float64 {
	if prior == 0 {
		return nil
	}
	v := roundTo((current-prior)/prior*100, 1)
	return &v
}

func roundTo(v float64, places int) float64 {
	p := 1.0
	for i := 0; i < places; i++ {
		p *= 10
	}
	if v < 0 {
		return float64(int64(v*p-0.5)) / p
	}
	return float64(int64(v*p+0.5)) / p
}

var monthIndex = map[string]int{
	"january": 1, "february": 2, "march": 3, "april": 4, "may": 5, "june": 6,
	"july": 7, "august": 8, "september": 9, "october": 10, "november": 11, "december": 12,
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
