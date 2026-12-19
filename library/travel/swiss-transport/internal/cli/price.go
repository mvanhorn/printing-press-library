// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/travel/swiss-transport/internal/cliutil"
)

type fareAmounts struct {
	Full     *float64 `json:"full"`
	HalfFare *float64 `json:"halfFare"`
}

type fareResponse struct {
	Currency string                 `json:"currency"`
	Product  string                 `json:"product"`
	Fares    map[string]fareAmounts `json:"fares"`
}

type pricedConnection struct {
	connectionRow
	Currency   string                 `json:"currency,omitempty"`
	Product    string                 `json:"product,omitempty"`
	Fares      map[string]fareAmounts `json:"fares,omitempty"`
	Price      *float64               `json:"price"`
	PriceBasis string                 `json:"price_basis"`
	PriceError string                 `json:"price_error,omitempty"`
}

type fetchFailure struct {
	Index int    `json:"index"`
	Error string `json:"error"`
}

type priceView struct {
	From          string             `json:"from"`
	To            string             `json:"to"`
	Connections   []pricedConnection `json:"connections"`
	FetchFailures []fetchFailure     `json:"fetch_failures,omitempty"`
	Note          string             `json:"note,omitempty"`
}

func newNovelPriceCmd(flags *rootFlags) *cobra.Command {
	var count int
	var via string
	var class string
	var halfFare bool
	var date string
	var at string

	cmd := &cobra.Command{
		Use:   "price <from> <to>",
		Short: "Get the next connections between two stations with the full and half-fare ticket price in both classes, in one call.",
		Long: strings.Trim(`
Plan and price in one step: fetches the next connections, sends each one to the
national fare service (POST /v1/fare) and returns the route with the price of a
point-to-point ticket (Streckenbillett) for one adult, full and half-fare, in
1st and 2nd class. --class and --half-fare pick which amount goes in "price".

The fare service has a limited quota: when it is spent the connection is still
returned, with price_error set, and the failure is listed in fetch_failures.
Saver tickets, regional passes and children's fares are not covered.

Use this command to get route plus ticket price in one step.
Do NOT use this command to price a connection object you already have; use 'fare' instead.`, "\n"),
		Example: strings.Trim(`
  swiss-transport-pp-cli price Bern Basel --count 2
  swiss-transport-pp-cli price Zürich Lugano --class 1 --half-fare --agent`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "from=Bern;to=Basel;--count=1",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "price")
			}
			from, to, err := twoStationArgs(args)
			if err != nil {
				_ = cmd.Usage()
				return err
			}
			if count < 1 || count > 6 {
				return usageErr(fmt.Errorf("--count must be between 1 and 6 (each connection costs one fare-service call), got %d", count))
			}
			classKey := ""
			switch class {
			case "1", "1st", "first":
				classKey = "1st"
			case "2", "2nd", "second":
				classKey = "2nd"
			default:
				return usageErr(fmt.Errorf("--class must be 1 or 2, got %q", class))
			}
			if cliutil.IsDogfoodEnv() && count > 1 {
				count = 1
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			// Real-time data: never answer from the 5-minute response cache.
			c.NoCache = true
			conns, raws, err := fetchConnections(ctx, c, connectionQuery{
				From: from, To: to, Via: via, Date: date, Time: at, Limit: count,
			})
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			if len(conns) == 0 {
				return noConnectionsErr(from, to)
			}
			if len(conns) > count {
				conns = conns[:count]
				raws = raws[:count]
			}
			basis := classKey + " class, "
			if halfFare {
				basis += "half-fare"
			} else {
				basis += "full fare"
			}
			view := priceView{From: from, To: to, Connections: make([]pricedConnection, 0, len(conns))}
			for i, conn := range conns {
				row := pricedConnection{connectionRow: newConnectionRow(conn), PriceBasis: basis}
				data, _, perr := c.PostQueryWithParams(ctx, "/v1/fare", nil, raws[i])
				if perr != nil {
					row.PriceError = perr.Error()
					view.FetchFailures = append(view.FetchFailures, fetchFailure{Index: i, Error: perr.Error()})
					view.Connections = append(view.Connections, row)
					continue
				}
				var fr fareResponse
				if jerr := json.Unmarshal(data, &fr); jerr != nil {
					row.PriceError = "unreadable fare response: " + jerr.Error()
					view.FetchFailures = append(view.FetchFailures, fetchFailure{Index: i, Error: row.PriceError})
					view.Connections = append(view.Connections, row)
					continue
				}
				row.Currency = fr.Currency
				row.Product = fr.Product
				row.Fares = fr.Fares
				if amt, ok := fr.Fares[classKey]; ok {
					if halfFare {
						row.Price = amt.HalfFare
					} else {
						row.Price = amt.Full
					}
				}
				view.Connections = append(view.Connections, row)
			}
			if len(conns) > 0 {
				view.From = conns[0].From.Station.Name
				view.To = conns[0].To.Station.Name
			}
			if len(view.FetchFailures) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d of %d fare lookups failed; those connections carry price_error and no price\n", len(view.FetchFailures), len(conns))
				view.Note = "the fare service answers 503 when its quota is spent, 400 for unpriceable connections, 404 when it has no price; retry later"
			}
			human := make([]map[string]any, 0, len(view.Connections))
			for _, r := range view.Connections {
				m := rowToMap(r.connectionRow)
				if r.Price != nil {
					m["price"] = fmt.Sprintf("%s %.2f", r.Currency, *r.Price)
				} else {
					m["price"] = "n/a"
				}
				human = append(human, m)
			}
			return emitView(cmd, flags, view, human)
		},
	}
	cmd.Flags().IntVar(&count, "count", 2, "How many connections to price (1-6; each one is a fare-service call)")
	cmd.Flags().StringVar(&via, "via", "", "Up to two stations to pass through, separated by ; (station names may contain commas)")
	cmd.Flags().StringVar(&class, "class", "2", "Class for the headline price: 1 or 2")
	cmd.Flags().BoolVar(&halfFare, "half-fare", false, "Use the half-fare travelcard (Halbtax) price as the headline price")
	cmd.Flags().StringVar(&date, "date", "", "Travel date, YYYY-MM-DD (default today)")
	cmd.Flags().StringVar(&at, "at", "", "Earliest departure time, hh:mm (default now)")
	return cmd
}
