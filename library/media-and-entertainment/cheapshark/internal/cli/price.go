// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command: one-shot price answer for a single game.
// pp:data-source live

package cli

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"
)

type priceStoreRow struct {
	Store       string  `json:"store"`
	StoreID     string  `json:"storeID"`
	Price       float64 `json:"price"`
	RetailPrice float64 `json:"retailPrice"`
	SavingsPct  float64 `json:"savingsPct"`
	DealID      string  `json:"dealID"`
	Link        string  `json:"link"`
}

type priceView struct {
	GameID           string          `json:"gameID"`
	Title            string          `json:"title"`
	SteamAppID       string          `json:"steamAppID,omitempty"`
	Query            string          `json:"query"`
	CheapestNow      float64         `json:"cheapestNow"`
	CheapestStore    string          `json:"cheapestStore"`
	CheapestEver     float64         `json:"cheapestEver"`
	CheapestEverDate string          `json:"cheapestEverDate,omitempty"`
	PctAboveLow      *float64        `json:"pctAboveLow"`
	PreviouslyFree   bool            `json:"previouslyFree"`
	AtAllTimeLow     bool            `json:"atAllTimeLow"`
	Stores           []priceStoreRow `json:"stores"`
	OtherMatches     []string        `json:"otherMatches,omitempty"`
	Currency         string          `json:"currency"`
}

func newNovelPriceCmd(flags *rootFlags) *cobra.Command {
	var steamAppID string
	cmd := &cobra.Command{
		Use:   "price [title]",
		Short: "See every store's current price for one game, with store names and its all-time low, in one command.",
		Long: strings.Trim(`
Search a game by title (or --steam-app-id), pick the best match, and list every
store's current price with resolved store names, savings, CheapShark redirect
links, and the game's all-time low. Prices are USD.

Use this command to find where ONE game is cheapest, by title or Steam app ID.
Do NOT use this command for several games at once; use 'compare' instead.`, "\n"),
		Example: strings.Trim(`
  cheapshark-pp-cli price "portal 2"
  cheapshark-pp-cli price --steam-app-id 620 --agent
  cheapshark-pp-cli price hades --json --select title,cheapestNow,cheapestStore,cheapestEver`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "title=portal 2"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "price")
			}
			query := strings.TrimSpace(strings.Join(args, " "))
			if query == "" && steamAppID == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("a game title argument or --steam-app-id is required"))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			hits, err := searchGames(ctx, c, query, steamAppID, 20)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			label := query
			if steamAppID != "" {
				label = "steamAppID " + steamAppID
			}
			best, ok := bestMatch(hits, query)
			if !ok {
				return notFoundErr(fmt.Errorf("no game found for %s", label))
			}
			game, err := fetchGame(ctx, c, best.GameID)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			stores, err := loadStoreDirectory(ctx, c)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			view := buildPriceView(best, game, stores, label)
			for _, h := range hits {
				if h.GameID != best.GameID && len(view.OtherMatches) < 5 {
					view.OtherMatches = append(view.OtherMatches, fmt.Sprintf("%s (gameID %s)", h.External, h.GameID))
				}
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				return renderPriceTable(cmd, view)
			}
			return printJSONFiltered(cmd.OutOrStdout(), view, flags)
		},
	}
	cmd.Flags().StringVar(&steamAppID, "steam-app-id", "", "Look the game up by Steam app ID instead of title, e.g. 620")
	return cmd
}

func buildPriceView(hit csGameSearchHit, game *csGameDetail, stores *storeDirectory, query string) priceView {
	view := priceView{GameID: hit.GameID, Title: game.Info.Title, Query: query, Currency: "USD", Stores: []priceStoreRow{}}
	if view.Title == "" {
		view.Title = hit.External
	}
	if game.Info.SteamAppID != nil {
		view.SteamAppID = *game.Info.SteamAppID
	}
	for _, d := range game.Deals {
		if math.IsNaN(parsePrice(d.Price)) {
			continue
		}
		view.Stores = append(view.Stores, priceStoreRow{
			Store:       stores.name(d.StoreID),
			StoreID:     d.StoreID,
			Price:       round2(parsePrice(d.Price)),
			RetailPrice: round2(parsePrice(d.RetailPrice)),
			SavingsPct:  round2(parsePrice(d.Savings)),
			DealID:      d.DealID,
			Link:        dealLink(d.DealID),
		})
	}
	sort.SliceStable(view.Stores, func(i, j int) bool { return view.Stores[i].Price < view.Stores[j].Price })
	low := parsePrice(game.CheapestPriceEver.Price)
	view.CheapestEver = round2(low)
	if game.CheapestPriceEver.Date > 0 {
		view.CheapestEverDate = time.Unix(game.CheapestPriceEver.Date, 0).UTC().Format("2006-01-02")
	}
	if len(view.Stores) > 0 {
		view.CheapestNow = view.Stores[0].Price
		view.CheapestStore = view.Stores[0].Store
		view.PctAboveLow, view.PreviouslyFree = pctAboveLow(view.CheapestNow, low)
		if !math.IsNaN(low) {
			view.AtAllTimeLow = view.CheapestNow <= round2(low)
		}
	}
	return view
}

func renderPriceTable(cmd *cobra.Command, v priceView) error {
	out := cmd.OutOrStdout()
	fmt.Fprintf(out, "%s (gameID %s)\n", termSafe(v.Title), termSafe(v.GameID))
	if len(v.Stores) == 0 {
		fmt.Fprintln(out, "No current deals.")
		return nil
	}
	lowNote := fmt.Sprintf("all-time low $%.2f", v.CheapestEver)
	if v.CheapestEverDate != "" {
		lowNote += " on " + v.CheapestEverDate
	}
	status := fmtPctAboveLow(v.PctAboveLow, v.PreviouslyFree, " above the low")
	if v.AtAllTimeLow {
		status = "at the all-time low"
	}
	fmt.Fprintf(out, "Cheapest now: $%.2f at %s (%s; %s)\n\n", v.CheapestNow, termSafe(v.CheapestStore), lowNote, status)
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "STORE\tPRICE\tRETAIL\tSAVINGS\tLINK")
	for _, s := range v.Stores {
		fmt.Fprintf(tw, "%s\t$%.2f\t$%.2f\t%.0f%%\t%s\n", termSafe(s.Store), s.Price, s.RetailPrice, s.SavingsPct, termSafe(s.Link))
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	if len(v.OtherMatches) > 0 {
		fmt.Fprintf(cmd.ErrOrStderr(), "\nOther matches: %s\n", termSafe(strings.Join(v.OtherMatches, "; ")))
	}
	return nil
}
