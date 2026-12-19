// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

// fxAliases maps common codes and nicknames to the Treasury
// country_currency_desc label.
var fxAliases = map[string]string{
	"cad": "Canada-Dollar", "eur": "Euro Zone-Euro", "euro": "Euro Zone-Euro",
	"jpy": "Japan-Yen", "yen": "Japan-Yen", "gbp": "United Kingdom-Pound",
	"pound": "United Kingdom-Pound", "sterling": "United Kingdom-Pound",
	"mxn": "Mexico-Peso", "cny": "China-Renminbi", "rmb": "China-Renminbi",
	"yuan": "China-Renminbi", "inr": "India-Rupee", "chf": "Switzerland-Franc",
	"aud": "Australia-Dollar", "krw": "Korea-Won", "brl": "Brazil-Real",
	"sek": "Sweden-Krona", "nok": "Norway-Krone", "dkk": "Denmark-Krone",
	"nzd": "New Zealand-Dollar", "sgd": "Singapore-Dollar", "hkd": "Hong Kong-Dollar",
	"zar": "South Africa-Rand", "ils": "Israel-Shekel", "try": "Turkey-New Lira",
	"pln": "Poland-Zloty",
}

type fxRateMatch struct {
	CountryCurrency string   `json:"country_currency"`
	ExchangeRate    float64  `json:"exchange_rate"`
	RecordDate      string   `json:"record_date"`
	EffectiveDate   string   `json:"effective_date"`
	Amount          *float64 `json:"amount,omitempty"`
	AmountUSD       *float64 `json:"amount_usd,omitempty"`
}

type fxRateView struct {
	Query   string        `json:"query"`
	AsOf    string        `json:"as_of"`
	Matches []fxRateMatch `json:"matches"`
	Note    string        `json:"note,omitempty"`
}

func fxMatches(desc, country, currency, query string) bool {
	q := strings.ToLower(strings.TrimSpace(query))
	if alias, ok := fxAliases[q]; ok {
		return strings.EqualFold(desc, alias)
	}
	return strings.Contains(strings.ToLower(desc), q) ||
		strings.EqualFold(country, q) || strings.EqualFold(currency, q)
}

func newNovelFxRateCmd(flags *rootFlags) *cobra.Command {
	var flagAsOf string
	var flagAmount float64

	cmd := &cobra.Command{
		Use:   "rate [country-or-currency]",
		Short: "Treasury reporting exchange rate in effect for a currency on a date, with optional conversion to dollars",
		Long: strings.Trim(`
Treasury Reporting Rates of Exchange are published quarterly in foreign units
per U.S. dollar. This command picks the latest published rate on or before
--as-of for every currency matching the query (country, currency, the full
"Country-Currency" label, or a code like CAD, EUR, JPY), and converts --amount
from that currency to dollars (amount / rate).
`, "\n"),
		Example: strings.Trim(`
  us-treasury-fiscaldata-pp-cli fx rate canada
  us-treasury-fiscaldata-pp-cli fx rate eur --as-of 2026-06-30 --amount 1000 --agent`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "country-or-currency=canada;--as-of=2026-06-30;--amount=1000"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "fx rate")
			}
			if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("a country or currency argument is required (e.g. canada, euro, JPY)"))
			}
			query := strings.TrimSpace(strings.Join(args, " "))
			asOf, err := resolveDateFlag("as-of", flagAsOf)
			if err != nil {
				return usageErr(err)
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			// ~170 currencies per quarter; 1000 rows covers several quarters so
			// currencies missing from the newest quarter still resolve.
			rows, err := fetchFiscalRows(ctx, c, pathRatesOfExchange, map[string]string{
				"fields":     "record_date,country,currency,country_currency_desc,exchange_rate,effective_date",
				"filter":     "record_date:lte:" + asOf,
				"sort":       "-record_date,-effective_date",
				"page[size]": "1000",
			})
			if err != nil {
				return classifyAPIErrorOnly(err)
			}
			view := fxRateView{Query: query, AsOf: asOf, Matches: []fxRateMatch{}}
			seen := map[string]bool{}
			for _, r := range rows {
				desc := r["country_currency_desc"]
				if seen[desc] || !fxMatches(desc, r["country"], r["currency"], query) {
					continue
				}
				// Amended rates share a record_date with a later effective_date;
				// skip any not yet in effect on the as-of date.
				if eff := r["effective_date"]; isoDate.MatchString(eff) && eff > asOf {
					continue
				}
				rate, ok := parseAmount(r["exchange_rate"])
				if !ok {
					continue
				}
				seen[desc] = true
				m := fxRateMatch{CountryCurrency: desc, ExchangeRate: rate, RecordDate: r["record_date"], EffectiveDate: r["effective_date"]}
				if cmd.Flags().Changed("amount") && rate != 0 {
					amt := flagAmount
					usd := round2(flagAmount / rate)
					m.Amount, m.AmountUSD = &amt, &usd
				}
				view.Matches = append(view.Matches, m)
			}
			// Prefer an exact country (or full label) match over substring hits,
			// so "niger" returns Niger rather than Niger and Nigeria.
			if len(view.Matches) > 1 {
				exact := make([]fxRateMatch, 0, 1)
				for _, m := range view.Matches {
					country := m.CountryCurrency
					if i := strings.LastIndex(country, "-"); i >= 0 {
						country = country[:i]
					}
					if strings.EqualFold(country, query) || strings.EqualFold(m.CountryCurrency, query) {
						exact = append(exact, m)
					}
				}
				if len(exact) > 0 {
					view.Matches = exact
				}
			}
			if len(view.Matches) == 0 {
				return notFoundErr(fmt.Errorf("no Treasury reporting rate matches %q on or before %s; try a country name (e.g. canada) or a code (e.g. CAD)", query, asOf))
			}
			if len(view.Matches) > 1 {
				view.Note = fmt.Sprintf("%d currencies match %q; narrow the query to pick one", len(view.Matches), query)
			}
			return printJSONFilteredKeep(cmd.OutOrStdout(), view, flags, "query", "as_of", "matches", "note")
		},
	}
	cmd.Flags().StringVar(&flagAsOf, "as-of", "", "Date YYYY-MM-DD the rate must be in effect on (default today)")
	cmd.Flags().Float64Var(&flagAmount, "amount", 0, "Foreign-currency amount to convert to U.S. dollars")
	return cmd
}
