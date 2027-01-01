// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command: compare up to 25 games in one batched lookup.
// pp:data-source live

package cli

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/cheapshark/internal/client"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/cheapshark/internal/cliutil"
)

const maxBatchGames = 25

type compareRow struct {
	Input          string   `json:"input"`
	GameID         string   `json:"gameID"`
	Title          string   `json:"title"`
	CheapestStore  string   `json:"cheapestStore"`
	StoreID        string   `json:"storeID"`
	Price          float64  `json:"price"`
	RetailPrice    float64  `json:"retailPrice"`
	CheapestEver   float64  `json:"cheapestEver"`
	PctAboveLow    *float64 `json:"pctAboveLow"`
	PreviouslyFree bool     `json:"previouslyFree"`
	AtAllTimeLow   bool     `json:"atAllTimeLow"`
	StoreCount     int      `json:"storeCount"`
	DealID         string   `json:"dealID"`
	Link           string   `json:"link"`
}

type compareStoreTotal struct {
	Store      string   `json:"store"`
	StoreID    string   `json:"storeID"`
	Total      float64  `json:"total"`
	GamesCount int      `json:"gamesCount"`
	Missing    []string `json:"missing"`
}

type compareFailure struct {
	Input string `json:"input"`
	Error string `json:"error"`
}

type compareView struct {
	Games         []compareRow        `json:"games"`
	CheapestTotal float64             `json:"cheapestTotal"`
	ByStore       []compareStoreTotal `json:"byStore,omitempty"`
	Failures      []compareFailure    `json:"fetch_failures,omitempty"`
	Currency      string              `json:"currency"`
}

// resolveGameInputs turns numeric gameIDs through unchanged and resolves titles
// with GET /games?title=&limit=. Failures are returned, not dropped.
func resolveGameInputs(ctx context.Context, c *client.Client, inputs []string) (ids []string, byID map[string]string, failures []compareFailure, err error) {
	byID = map[string]string{}
	for _, in := range inputs {
		in = strings.TrimSpace(in)
		if in == "" {
			continue
		}
		if isNumericID(in) {
			if _, dup := byID[in]; !dup {
				ids = append(ids, in)
				byID[in] = in
			}
			continue
		}
		hits, serr := searchGames(ctx, c, in, "", 10)
		if serr != nil {
			if isRateLimited(serr) {
				return nil, nil, nil, serr
			}
			failures = append(failures, compareFailure{Input: in, Error: serr.Error()})
			continue
		}
		best, ok := bestMatch(hits, in)
		if !ok {
			failures = append(failures, compareFailure{Input: in, Error: "no game found"})
			continue
		}
		if _, dup := byID[best.GameID]; !dup {
			ids = append(ids, best.GameID)
			byID[best.GameID] = in
		}
	}
	return ids, byID, failures, nil
}

func isRateLimited(err error) bool {
	var rl *cliutil.RateLimitError
	return errors.As(err, &rl)
}

// buildCompareRow picks the cheapest usable deal. ok is false when no deal
// has a parseable price, so callers report a failure instead of a $0 row.
func buildCompareRow(input, id string, g *csGameDetail, stores *storeDirectory) (row compareRow, ok bool) {
	row = compareRow{Input: input, GameID: id, Title: g.Info.Title, StoreCount: len(g.Deals)}
	low := parsePrice(g.CheapestPriceEver.Price)
	row.CheapestEver = round2(low)
	best := math.Inf(1)
	for _, d := range g.Deals {
		p := parsePrice(d.Price)
		if math.IsNaN(p) || p >= best {
			continue
		}
		best = p
		row.Price = round2(p)
		row.RetailPrice = round2(parsePrice(d.RetailPrice))
		row.StoreID = d.StoreID
		row.CheapestStore = stores.name(d.StoreID)
		row.DealID = d.DealID
		row.Link = dealLink(d.DealID)
	}
	if math.IsInf(best, 1) {
		return row, false
	}
	row.PctAboveLow, row.PreviouslyFree = pctAboveLow(best, low)
	if !math.IsNaN(low) {
		row.AtAllTimeLow = row.Price <= row.CheapestEver
	}
	return row, true
}

// assembleCompare builds rows, totals and (optionally) per-store totals.
// Games rejected here (unknown, no deals, no usable price) go to Failures and
// are left out of every total, including the per-store comparison.
func assembleCompare(ids []string, inputs map[string]string, games map[string]*csGameDetail, stores *storeDirectory, failures []compareFailure, byStore bool) compareView {
	view := compareView{Games: []compareRow{}, Failures: failures, Currency: "USD"}
	titles := map[string]string{}
	accepted := make([]string, 0, len(ids))
	for _, id := range ids {
		g := games[id]
		if g == nil {
			view.Failures = append(view.Failures, compareFailure{Input: inputs[id], Error: "unknown gameID " + id})
			continue
		}
		if len(g.Deals) == 0 {
			view.Failures = append(view.Failures, compareFailure{Input: inputs[id], Error: "no current deals for gameID " + id})
			continue
		}
		row, ok := buildCompareRow(inputs[id], id, g, stores)
		if !ok {
			view.Failures = append(view.Failures, compareFailure{Input: inputs[id], Error: "no usable price for gameID " + id})
			continue
		}
		accepted = append(accepted, id)
		titles[id] = row.Title
		view.Games = append(view.Games, row)
		view.CheapestTotal += row.Price
	}
	view.CheapestTotal = round2(view.CheapestTotal)
	if byStore {
		view.ByStore = storeTotals(games, accepted, titles, stores)
	}
	return view
}

func storeTotals(games map[string]*csGameDetail, order []string, titles map[string]string, stores *storeDirectory) []compareStoreTotal {
	type acc struct {
		total float64
		have  map[string]bool
	}
	per := map[string]*acc{}
	for _, id := range order {
		g := games[id]
		if g == nil {
			continue
		}
		for _, d := range g.Deals {
			p := parsePrice(d.Price)
			if math.IsNaN(p) {
				continue
			}
			a := per[d.StoreID]
			if a == nil {
				a = &acc{have: map[string]bool{}}
				per[d.StoreID] = a
			}
			if !a.have[id] {
				a.have[id] = true
				a.total += p
			}
		}
	}
	out := make([]compareStoreTotal, 0, len(per))
	for sid, a := range per {
		t := compareStoreTotal{Store: stores.name(sid), StoreID: sid, Total: round2(a.total), GamesCount: len(a.have), Missing: []string{}}
		for _, id := range order {
			if games[id] != nil && !a.have[id] {
				t.Missing = append(t.Missing, titles[id])
			}
		}
		out = append(out, t)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].GamesCount != out[j].GamesCount {
			return out[i].GamesCount > out[j].GamesCount
		}
		if out[i].Total != out[j].Total {
			return out[i].Total < out[j].Total
		}
		return out[i].StoreID < out[j].StoreID
	})
	return out
}

func newNovelCompareCmd(flags *rootFlags) *cobra.Command {
	var byStore bool
	cmd := &cobra.Command{
		Use:   "compare [gameID-or-title...]",
		Short: "Compare up to 25 games at once: cheapest store, price, and how far above the all-time low each one is.",
		Long: strings.Trim(`
Resolve each argument (numeric CheapShark gameID, or a title that is searched
and matched) and look all of them up in one batched request. Each row shows the
cheapest store, its price, the all-time low, and the percent above that low.
--by-store adds what the whole list costs at each single store. Prices are USD.

Use this command for a one-off comparison of up to 25 games.
Do NOT use this command for games you track over time with target prices; use 'watch check' instead.`, "\n"),
		Example: strings.Trim(`
  cheapshark-pp-cli compare 36 612
  cheapshark-pp-cli compare "portal 2" "hades" --by-store
  cheapshark-pp-cli compare 36 612 167613 --agent --select games.title,games.price,games.pctAboveLow`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "game=36"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "compare")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("at least one gameID or title argument is required"))
			}
			if len(args) > maxBatchGames {
				return usageErr(fmt.Errorf("compare takes at most %d games (got %d)", maxBatchGames, len(args)))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ids, inputs, failures, err := resolveGameInputs(ctx, c, args)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			games := map[string]*csGameDetail{}
			stores := &storeDirectory{}
			if len(ids) > 0 {
				if games, err = fetchGames(ctx, c, ids); err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				if stores, err = loadStoreDirectory(ctx, c); err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
			}
			view := assembleCompare(ids, inputs, games, stores, failures, byStore)
			if len(view.Failures) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d of %d inputs could not be resolved; totals cover the remaining %d games\n", len(view.Failures), len(args), len(view.Games))
			}
			if len(view.Games) == 0 {
				if wantsHumanTable(cmd.OutOrStdout(), flags) {
					return notFoundErr(fmt.Errorf("none of the inputs matched a game"))
				}
				_ = printJSONFiltered(cmd.OutOrStdout(), view, flags)
				return notFoundErr(fmt.Errorf("none of the inputs matched a game"))
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				tw := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
				fmt.Fprintln(tw, "GAME\tCHEAPEST\tSTORE\tALL-TIME LOW\tABOVE LOW")
				for _, r := range view.Games {
					above := fmtPctAboveLow(r.PctAboveLow, r.PreviouslyFree, "")
					if r.AtAllTimeLow {
						above = "at low"
					}
					fmt.Fprintf(tw, "%s (%s)\t$%.2f\t%s\t$%.2f\t%s\n", termSafe(r.Title), termSafe(r.GameID), r.Price, termSafe(r.CheapestStore), r.CheapestEver, above)
				}
				fmt.Fprintf(tw, "TOTAL\t$%.2f\t\t\t\n", view.CheapestTotal)
				if err := tw.Flush(); err != nil {
					return err
				}
				if byStore {
					fmt.Fprintln(cmd.OutOrStdout(), "\nSingle-store totals:")
					tw = tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
					for _, s := range view.ByStore {
						fmt.Fprintf(tw, "%s\t$%.2f\t%d/%d games\n", termSafe(s.Store), s.Total, s.GamesCount, len(view.Games))
					}
					return tw.Flush()
				}
				return nil
			}
			return printJSONFiltered(cmd.OutOrStdout(), view, flags)
		},
	}
	cmd.Flags().BoolVar(&byStore, "by-store", false, "Also show what the whole list costs at each single store")
	return cmd
}
