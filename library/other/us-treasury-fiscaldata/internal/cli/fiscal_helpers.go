// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/other/us-treasury-fiscaldata/internal/client"
)

// Fiscal Data table paths used by the hand-written answer commands.
const (
	pathDebtToPenny     = "/services/api/fiscal_service/v2/accounting/od/debt_to_penny"
	pathRatesOfExchange = "/services/api/fiscal_service/v1/accounting/od/rates_of_exchange"
	pathDTSCashBalance  = "/services/api/fiscal_service/v1/accounting/dts/operating_cash_balance"
	pathDTSDebtLimit    = "/services/api/fiscal_service/v1/accounting/dts/debt_subject_to_limit"
	pathMTSTable1       = "/services/api/fiscal_service/v1/accounting/mts/mts_table_1"
	pathMetadata        = "/services/dtg/metadata/"
)

var isoDate = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// fiscalEnvelope is the response shape every Fiscal Data table shares.
type fiscalEnvelope struct {
	Data []map[string]any `json:"data"`
	Meta struct {
		TotalCount int `json:"total-count"`
	} `json:"meta"`
}

// fetchFiscalRows runs one table query and returns its rows with every
// value rendered as a string (the API itself sends strings, but numbers
// are tolerated so a future API change does not break parsing).
func fetchFiscalRows(ctx context.Context, c *client.Client, path string, params map[string]string) ([]map[string]string, error) {
	raw, err := c.Get(ctx, path, params)
	if err != nil {
		return nil, err
	}
	var env fiscalEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, fmt.Errorf("parsing %s response: %w", path, err)
	}
	rows := make([]map[string]string, 0, len(env.Data))
	for _, r := range env.Data {
		row := make(map[string]string, len(r))
		for k, v := range r {
			switch t := v.(type) {
			case nil:
				row[k] = ""
			case string:
				row[k] = t
			default:
				row[k] = fmt.Sprint(t)
			}
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// parseAmount converts a Fiscal Data numeric string. The API uses the
// literal string "null" for missing values; ok is false for those.
func parseAmount(s string) (float64, bool) {
	s = strings.TrimSpace(strings.ReplaceAll(s, ",", ""))
	if s == "" || strings.EqualFold(s, "null") {
		return 0, false
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	return f, true
}

func round2(f float64) float64 { return math.Round(f*100) / 100 }

// resolveDateFlag validates a YYYY-MM-DD flag, defaulting to today.
func resolveDateFlag(name, value string) (string, error) {
	if strings.TrimSpace(value) == "" {
		return time.Now().Format("2006-01-02"), nil
	}
	if !isoDate.MatchString(value) {
		return "", fmt.Errorf("--%s must be a date in YYYY-MM-DD form, got %q", name, value)
	}
	if _, err := time.Parse("2006-01-02", value); err != nil {
		return "", fmt.Errorf("--%s is not a valid date: %q", name, value)
	}
	return value, nil
}
