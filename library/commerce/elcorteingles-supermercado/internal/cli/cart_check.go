// Copyright 2026 André Lamelas and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/commerce/elcorteingles-supermercado/internal/client"
)

type stockInfo struct {
	Available bool    `json:"available"`
	Units     float64 `json:"units"`
}

// eciStock returns home-delivery availability per sales reference.
func eciStock(ctx context.Context, c *client.Client, refs []string) (map[string]stockInfo, error) {
	out := map[string]stockInfo{}
	if len(refs) == 0 {
		return out, nil
	}
	q := make([]string, 0, len(refs))
	for _, r := range refs {
		q = append(q, strings.TrimSpace(r)+"___")
	}
	data, err := c.GetNoCache(ctx, eciAPI+"/status_flow/", map[string]string{"status_flow_query": strings.Join(q, ",")})
	if err != nil {
		return nil, err
	}
	return parseStock(data)
}

func parseStock(data json.RawMessage) (map[string]stockInfo, error) {
	var raw struct {
		Availability struct {
			Offers []struct {
				SalesRef     string `json:"sales_reference"`
				Availability struct {
					Centers []struct {
						AvailableUnits  float64 `json:"available_units"`
						ShippingMethods struct {
							Home struct {
								IsAvailable bool `json:"is_available"`
							} `json:"home_delivery"`
						} `json:"shipping_methods"`
					} `json:"centers"`
				} `json:"availability"`
			} `json:"offers"`
		} `json:"availability"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("parsing stock: %w", err)
	}
	out := map[string]stockInfo{}
	for _, o := range raw.Availability.Offers {
		s := stockInfo{}
		for _, c := range o.Availability.Centers {
			s.Units += c.AvailableUnits
			s.Available = s.Available || c.ShippingMethods.Home.IsAvailable && c.AvailableUnits > 0
		}
		out[strings.TrimSpace(o.SalesRef)] = s
	}
	return out, nil
}

type checkLine struct {
	cartLine
	Status string   `json:"status"` // ok | warn
	Issues []string `json:"issues"`
	Stock  float64  `json:"stock_units"`
}

type cartCheck struct {
	Ready             bool        `json:"ready"`
	Lines             []checkLine `json:"lines"`
	Total             float64     `json:"total"`
	FreeShippingFrom  float64     `json:"free_shipping_from,omitempty"`
	MissingForFreeShp float64     `json:"missing_for_free_shipping"`
	FirstSlot         string      `json:"first_slot,omitempty"`
	SlotOrderBy       string      `json:"slot_order_by,omitempty"`
	DeliveryCenter    string      `json:"delivery_center,omitempty"`
	Warnings          []string    `json:"warnings"`
}

func eciFirstSlot(ctx context.Context, c *client.Client) (slot, limit, center string, freeFrom float64, err error) {
	data, err := c.GetNoCache(ctx, eciAPI+"/get-first-delivery-slot/", nil)
	if err != nil {
		return "", "", "", 0, err
	}
	var raw struct {
		Delivery struct {
			Center struct {
				Name     string  `json:"name"`
				FreeFrom float64 `json:"min_amount_free_shipping"`
			} `json:"center"`
			First struct {
				Start string `json:"start_date"`
				End   string `json:"end_date"`
				Limit string `json:"limit_date"`
			} `json:"firstDeliverySlot"`
		} `json:"delivery"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return "", "", "", 0, err
	}
	f := raw.Delivery.First
	if f.Start != "" {
		slot = f.Start + " - " + strings.TrimSpace(strings.TrimPrefix(f.End, strings.Split(f.Start, " ")[0]))
	}
	return slot, f.Limit, raw.Delivery.Center.Name, raw.Delivery.Center.FreeFrom, nil
}

func buildCheck(cart cartView, stock map[string]stockInfo) cartCheck {
	ck := cartCheck{Ready: len(cart.Lines) > 0, Lines: make([]checkLine, 0, len(cart.Lines)), Total: cart.Total, Warnings: make([]string, 0)}
	if len(cart.Lines) == 0 {
		ck.Warnings = append(ck.Warnings, "cart is empty")
	}
	for _, l := range cart.Lines {
		cl := checkLine{cartLine: l, Status: "ok", Issues: make([]string, 0)}
		if s, ok := stock[l.SalesRef]; ok {
			cl.Stock = s.Units
			if !s.Available {
				cl.Issues = append(cl.Issues, "out of stock for home delivery")
			} else if s.Units < l.Qty {
				cl.Issues = append(cl.Issues, fmt.Sprintf("only %g in stock", s.Units))
			}
		} else {
			cl.Issues = append(cl.Issues, "stock unknown")
		}
		if l.SalePrice > 0 && l.SalePrice < l.Price {
			cl.Issues = append(cl.Issues, fmt.Sprintf("on promotion (was %s)", eur(l.Price)))
		}
		for _, is := range cl.Issues {
			if !strings.HasPrefix(is, "on promotion") {
				cl.Status = "warn"
				ck.Ready = false
			}
		}
		ck.Lines = append(ck.Lines, cl)
	}
	return ck
}

func newNovelCartCheckCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "check",
		Short: "One readiness report before checkout: stock at your store, promotions, free-shipping gap and earliest delivery slot",
		Long: "Use this command for a pre-checkout readiness report (stock per line, promotions, free-shipping threshold, earliest slot). " +
			"Do NOT use it to just list cart lines and totals; use 'cart show' instead. Checkout itself is done by you in the browser.",
		Example:     "  elcorteingles-supermercado-pp-cli cart check --agent",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "cart check")
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			cart, err := eciGetCart(cmd.Context(), c)
			if err != nil {
				return eciErr(err)
			}
			refs := make([]string, 0, len(cart.Lines))
			for _, l := range cart.Lines {
				refs = append(refs, l.SalesRef)
			}
			stock, serr := eciStock(cmd.Context(), c, refs)
			ck := buildCheck(cart, stock)
			if serr != nil {
				ck.Ready = false
				ck.Warnings = append(ck.Warnings, "stock check failed: "+serr.Error())
			}
			slot, limit, center, freeFrom, slErr := eciFirstSlot(cmd.Context(), c)
			if slErr != nil {
				ck.Warnings = append(ck.Warnings, "slot check failed: "+slErr.Error())
			}
			ck.FirstSlot, ck.SlotOrderBy, ck.DeliveryCenter, ck.FreeShippingFrom = slot, limit, center, freeFrom
			if freeFrom > 0 && cart.Total < freeFrom {
				ck.MissingForFreeShp = math.Round((freeFrom-cart.Total)*100) / 100
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), ck, flags)
			}
			w := cmd.OutOrStdout()
			for _, l := range ck.Lines {
				mark := "✓"
				if l.Status != "ok" {
					mark = "!"
				}
				fmt.Fprintf(w, "%s %g × %s  %s  %s\n", mark, l.Qty, trunc(l.Description, 50), eur(l.Total), strings.Join(l.Issues, "; "))
			}
			fmt.Fprintf(w, "Total: %s", eur(ck.Total))
			if ck.MissingForFreeShp > 0 {
				fmt.Fprintf(w, " (%s more for free shipping)", eur(ck.MissingForFreeShp))
			}
			fmt.Fprintln(w)
			if ck.FirstSlot != "" {
				fmt.Fprintf(w, "Earliest slot: %s at %s (order by %s)\n", ck.FirstSlot, ck.DeliveryCenter, ck.SlotOrderBy)
			}
			for _, wn := range ck.Warnings {
				fmt.Fprintln(w, "warning:", wn)
			}
			fmt.Fprintf(w, "Ready: %v\n", ck.Ready)
			return nil
		},
	}
	return cmd
}
