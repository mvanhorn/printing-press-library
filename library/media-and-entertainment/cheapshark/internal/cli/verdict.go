// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command: judge one deal against its all-time low.
// pp:data-source live

package cli

import (
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/cheapshark/internal/client"
)

type verdictCheaper struct {
	Store       string  `json:"store"`
	StoreID     string  `json:"storeID"`
	Price       float64 `json:"price"`
	RetailPrice float64 `json:"retailPrice"`
	DealID      string  `json:"dealID"`
	Link        string  `json:"link"`
}

type verdictView struct {
	Verdict          string           `json:"verdict"`
	Reason           string           `json:"reason"`
	Title            string           `json:"title"`
	GameID           string           `json:"gameID"`
	Store            string           `json:"store"`
	StoreID          string           `json:"storeID"`
	SalePrice        float64          `json:"salePrice"`
	RetailPrice      float64          `json:"retailPrice"`
	CheapestEver     float64          `json:"cheapestEver"`
	CheapestEverDate string           `json:"cheapestEverDate,omitempty"`
	PctAboveLow      *float64         `json:"pctAboveLow"`
	PreviouslyFree   bool             `json:"previouslyFree"`
	WithinPct        float64          `json:"withinPct"`
	CheaperStores    []verdictCheaper `json:"cheaperStores"`
	DealID           string           `json:"dealID"`
	Link             string           `json:"link"`
	Currency         string           `json:"currency"`
}

type csDealDetail struct {
	GameInfo struct {
		StoreID     string `json:"storeID"`
		GameID      string `json:"gameID"`
		Name        string `json:"name"`
		SalePrice   string `json:"salePrice"`
		RetailPrice string `json:"retailPrice"`
	} `json:"gameInfo"`
	CheaperStores []struct {
		DealID      string `json:"dealID"`
		StoreID     string `json:"storeID"`
		SalePrice   string `json:"salePrice"`
		RetailPrice string `json:"retailPrice"`
	} `json:"cheaperStores"`
	CheapestPrice struct {
		Price string `json:"price"`
		Date  int64  `json:"date"`
	} `json:"cheapestPrice"`
}

// dealIDFromInput accepts a raw dealID (encoded or decoded) or a CheapShark
// redirect URL containing ?dealID=.
func dealIDFromInput(in string) string {
	in = strings.TrimSpace(in)
	if strings.Contains(in, "://") {
		if u, err := url.Parse(in); err == nil {
			// Read RawQuery by hand: url.Query() turns a raw '+' into a space.
			for _, kv := range strings.Split(u.RawQuery, "&") {
				if v, ok := strings.CutPrefix(kv, "dealID="); ok && v != "" {
					return client.UnescapeDealID(v)
				}
			}
		}
	}
	return client.UnescapeDealID(in)
}

func classifyVerdict(sale, low float64, cheaper int, within float64) (string, string) {
	switch {
	case math.IsNaN(sale):
		return "NO_HISTORY", "CheapShark returned no usable sale price for this deal"
	case cheaper > 0:
		return "CHEAPER_ELSEWHERE", fmt.Sprintf("%d other store(s) sell this game for less right now", cheaper)
	case math.IsNaN(low):
		return "NO_HISTORY", "CheapShark has no all-time-low price recorded for this game"
	case low <= 0:
		if sale <= 0 {
			return "AT_LOW", "the game is free at this store"
		}
		return "ABOVE_LOW", "the game has been free before"
	case sale <= low:
		return "AT_LOW", "this price matches or beats the all-time low"
	case pctAbove(sale, low) <= within:
		return "NEAR_LOW", fmt.Sprintf("within %.0f%% of the all-time low", within)
	default:
		return "ABOVE_LOW", fmt.Sprintf("%.0f%% above the all-time low", pctAbove(sale, low))
	}
}

func newNovelVerdictCmd(flags *rootFlags) *cobra.Command {
	var within float64
	cmd := &cobra.Command{
		Use:   "verdict [dealID-or-redirect-url]",
		Short: "Judge one deal: at its all-time low, near it, cheaper elsewhere, or above the low.",
		Long: strings.Trim(`
Look up one deal and label it AT_LOW, NEAR_LOW (within --within percent of the
all-time low), CHEAPER_ELSEWHERE, ABOVE_LOW, or NO_HISTORY, with the numbers
behind the label. Accepts a dealID exactly as CheapShark returns it (URL-encoded
or decoded) or a https://www.cheapshark.com/redirect?dealID=... link.

Use this command to judge one specific deal by its dealID or CheapShark redirect link.
Do NOT use this command to look up a game by title; use 'price' instead.`, "\n"),
		Example: strings.Trim(`
  cheapshark-pp-cli verdict 'rwQ2JCEr5NOySyBsAj6fyPuZg4qMlh9w67U%2BmM6b2VE%3D'
  cheapshark-pp-cli verdict 'https://www.cheapshark.com/redirect?dealID=rwQ2JCEr5NOySyBsAj6fyPuZg4qMlh9w67U%2BmM6b2VE%3D' --within 15 --agent`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "deal=rwQ2JCEr5NOySyBsAj6fyPuZg4qMlh9w67U%2BmM6b2VE%3D"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "verdict")
			}
			if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("a dealID or CheapShark redirect URL argument is required"))
			}
			if within < 0 {
				return usageErr(fmt.Errorf("--within must be >= 0"))
			}
			dealID := dealIDFromInput(args[0])
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			data, err := c.Get(ctx, "/deals", map[string]string{"id": dealID})
			if isNotFound(err) {
				return notFoundErr(fmt.Errorf("no deal found for dealID %q", args[0]))
			}
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			trimmed := strings.TrimSpace(string(data))
			if trimmed == "[]" || trimmed == "" || trimmed == "null" {
				return notFoundErr(fmt.Errorf("no deal found for dealID %q", args[0]))
			}
			var d csDealDetail
			if err := json.Unmarshal(data, &d); err != nil {
				return fmt.Errorf("parsing deal: %w", err)
			}
			stores, err := loadStoreDirectory(ctx, c)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			sale := parsePrice(d.GameInfo.SalePrice)
			low := parsePrice(d.CheapestPrice.Price)
			view := verdictView{
				Title:         d.GameInfo.Name,
				GameID:        d.GameInfo.GameID,
				Store:         stores.name(d.GameInfo.StoreID),
				StoreID:       d.GameInfo.StoreID,
				SalePrice:     round2(sale),
				RetailPrice:   round2(parsePrice(d.GameInfo.RetailPrice)),
				CheapestEver:  round2(low),
				WithinPct:     within,
				CheaperStores: []verdictCheaper{},
				DealID:        url.QueryEscape(dealID),
				Link:          dealLink(dealID),
				Currency:      "USD",
			}
			if d.CheapestPrice.Date > 0 {
				view.CheapestEverDate = time.Unix(d.CheapestPrice.Date, 0).UTC().Format("2006-01-02")
			}
			view.PctAboveLow, view.PreviouslyFree = pctAboveLow(sale, low)
			for _, cs := range d.CheaperStores {
				view.CheaperStores = append(view.CheaperStores, verdictCheaper{
					Store: stores.name(cs.StoreID), StoreID: cs.StoreID,
					Price: round2(parsePrice(cs.SalePrice)), RetailPrice: round2(parsePrice(cs.RetailPrice)),
					DealID: cs.DealID, Link: dealLink(cs.DealID),
				})
			}
			view.Verdict, view.Reason = classifyVerdict(sale, low, len(view.CheaperStores), within)
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				out := cmd.OutOrStdout()
				fmt.Fprintf(out, "%s: %s\n", view.Verdict, view.Reason)
				fmt.Fprintf(out, "%s at %s: $%.2f (retail $%.2f)\n", termSafe(view.Title), termSafe(view.Store), view.SalePrice, view.RetailPrice)
				if view.CheapestEver > 0 || view.CheapestEverDate != "" {
					fmt.Fprintf(out, "All-time low: $%.2f %s\n", view.CheapestEver, view.CheapestEverDate)
				}
				for _, cs := range view.CheaperStores {
					fmt.Fprintf(out, "  cheaper: %s $%.2f %s\n", termSafe(cs.Store), cs.Price, termSafe(cs.Link))
				}
				fmt.Fprintf(out, "Link: %s\n", termSafe(view.Link))
				return nil
			}
			return printJSONFiltered(cmd.OutOrStdout(), view, flags)
		},
	}
	cmd.Flags().Float64Var(&within, "within", 10, "Percent above the all-time low that still counts as NEAR_LOW")
	return cmd
}
