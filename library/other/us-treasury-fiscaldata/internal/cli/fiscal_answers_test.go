// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/other/us-treasury-fiscaldata/internal/cliutil/testenv"
)

// fiscalFixture serves canned Fiscal Data envelopes keyed by endpoint path.
// When a path has a filter-keyed map, the first key found in the request's
// filter parameter selects the rows.
func fiscalFixture(t *testing.T, routes map[string]func(filter string) []map[string]string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h, ok := routes[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"data": h(r.URL.Query().Get("filter"))})
	}))
	t.Cleanup(srv.Close)
	t.Setenv("US_TREASURY_FISCALDATA_BASE_URL", srv.URL)
}

func runFiscal(t *testing.T, args ...string) map[string]any {
	t.Helper()
	cmd := RootCmd()
	cmd.SetArgs(append(args, "--json"))
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("%v: %v\n%s", args, err, errOut.String())
	}
	var got map[string]any
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("%v: decode %q: %v", args, out.String(), err)
	}
	return got
}

func TestDeficitYTDComparesSameMonths(t *testing.T) {
	testenv.Isolate(t)
	row := func(line, desc, level, rcpt, outly string) map[string]string {
		return map[string]string{"line_code_nbr": line, "classification_desc": desc, "sequence_level_nbr": level,
			"current_month_gross_rcpt_amt": rcpt, "current_month_gross_outly_amt": outly}
	}
	fiscalFixture(t, map[string]func(string) []map[string]string{
		pathMTSTable1: func(filter string) []map[string]string {
			if strings.HasPrefix(filter, "record_date:eq:") {
				return []map[string]string{
					row("1", "FY 2025", "1", "null", "null"),
					row("2", "October", "2", "100", "150"),
					row("3", "November", "2", "100", "160"),
					row("4", "December", "2", "100", "170"),
					row("5", "FY 2026", "1", "null", "null"),
					row("6", "October", "2", "120", "150"),
					row("7", "November", "2", "110", "200"),
				}
			}
			return []map[string]string{{"record_date": "2025-11-30", "record_fiscal_year": "2026"}}
		},
	})
	got := runFiscal(t, "deficit", "ytd")
	cur := got["current"].(map[string]any)
	prior := got["prior_same_span"].(map[string]any)
	if cur["deficit"].(float64) != 120 || prior["deficit"].(float64) != 110 || got["deficit_change"].(float64) != 10 {
		t.Fatalf("deficit ytd = %v", got)
	}
	if n := len(prior["months"].([]any)); n != 2 {
		t.Fatalf("prior span months = %d, want 2 (same span as current)", n)
	}
}

func TestDebtLimitHeadroomAndLegacyLabels(t *testing.T) {
	testenv.Isolate(t)
	fiscalFixture(t, map[string]func(string) []map[string]string{
		pathDTSDebtLimit: func(string) []map[string]string {
			r := func(catg, bal string) map[string]string {
				return map[string]string{"record_date": "2019-03-15", "debt_catg": catg, "debt_catg_desc": "null", "close_today_bal": bal}
			}
			return []map[string]string{
				r("Debt Held by the Public", "1000"),
				r("Intragovernmental Holdings", "500"),
				r("Less Debt Not Subject to Limit", "30"),
				r("Plus Other Debt Subject to Limit", "5"),
				r("Statutory Debt Limit", "1500"),
				{"record_date": "2019-03-14", "debt_catg": "Statutory Debt Limit", "close_today_bal": "1"},
			}
		},
	})
	got := runFiscal(t, "debt", "limit", "--on", "2019-03-17")
	if got["debt_subject_to_limit_millions"].(float64) != 1475 || got["headroom_millions"].(float64) != 25 {
		t.Fatalf("debt limit = %v", got)
	}
}

func TestFXRateSkipsAmendmentNotYetEffective(t *testing.T) {
	testenv.Isolate(t)
	fiscalFixture(t, map[string]func(string) []map[string]string{
		pathRatesOfExchange: func(string) []map[string]string {
			return []map[string]string{
				{"record_date": "2026-09-30", "country": "Iraq", "currency": "Dinar", "country_currency_desc": "Iraq-Dinar", "exchange_rate": "1510", "effective_date": "2026-10-15"},
				{"record_date": "2026-09-30", "country": "Iraq", "currency": "Dinar", "country_currency_desc": "Iraq-Dinar", "exchange_rate": "1300", "effective_date": "2026-09-30"},
				{"record_date": "2026-09-30", "country": "Nigeria", "currency": "Naira", "country_currency_desc": "Nigeria-Naira", "exchange_rate": "1500", "effective_date": "2026-09-30"},
				{"record_date": "2026-09-30", "country": "Niger", "currency": "Cfa Franc", "country_currency_desc": "Niger-Cfa Franc", "exchange_rate": "560", "effective_date": "2026-09-30"},
			}
		},
	})
	got := runFiscal(t, "fx", "rate", "iraq", "--as-of", "2026-10-01", "--amount", "2600")
	m := got["matches"].([]any)[0].(map[string]any)
	if m["exchange_rate"].(float64) != 1300 || m["amount_usd"].(float64) != 2 {
		t.Fatalf("fx rate iraq = %v", got)
	}
	got = runFiscal(t, "fx", "rate", "niger", "--as-of", "2026-10-01")
	if ms := got["matches"].([]any); len(ms) != 1 || ms[0].(map[string]any)["country_currency"] != "Niger-Cfa Franc" {
		t.Fatalf("fx rate niger should prefer the exact country: %v", got)
	}
}

func TestDebtChangeSnapsDatesAndComputesChange(t *testing.T) {
	testenv.Isolate(t)
	fiscalFixture(t, map[string]func(string) []map[string]string{
		pathDebtToPenny: func(filter string) []map[string]string {
			if strings.Contains(filter, "2025-01-05") {
				return []map[string]string{{"record_date": "2025-01-03", "tot_pub_debt_out_amt": "1000", "debt_held_public_amt": "800", "intragov_hold_amt": "200"}}
			}
			return []map[string]string{{"record_date": "2025-12-31", "tot_pub_debt_out_amt": "1100", "debt_held_public_amt": "880", "intragov_hold_amt": "220"}}
		},
	})
	got := runFiscal(t, "debt", "change", "--from", "2025-01-05", "--to", "2025-12-31")
	from := got["from"].(map[string]any)
	if from["record_date"] != "2025-01-03" || got["change"].(float64) != 100 || got["change_percent"].(float64) != 10 {
		t.Fatalf("debt change = %v", got)
	}
}

func TestCashBalanceDayOverDayChange(t *testing.T) {
	testenv.Isolate(t)
	fiscalFixture(t, map[string]func(string) []map[string]string{
		pathDTSCashBalance: func(string) []map[string]string {
			return []map[string]string{
				{"record_date": "2025-07-15", "close_today_bal": "null", "open_today_bal": "300"},
				{"record_date": "2025-07-14", "close_today_bal": "null", "open_today_bal": "250"},
				{"record_date": "2025-07-11", "close_today_bal": "null", "open_today_bal": "275"},
			}
		},
	})
	got := runFiscal(t, "cash", "balance", "--days", "2", "--on", "2025-07-15")
	days := got["days"].([]any)
	if len(days) != 2 || days[0].(map[string]any)["change_millions"].(float64) != 50 || days[1].(map[string]any)["change_millions"].(float64) != -25 {
		t.Fatalf("cash balance = %v", got)
	}
}
