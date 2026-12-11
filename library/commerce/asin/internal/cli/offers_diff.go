// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live
// pp:client-call

package cli

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type offerChange struct {
	Seller    string   `json:"seller"`
	SellerID  string   `json:"seller_id,omitempty"`
	Used      bool     `json:"used"`
	Change    string   `json:"change"`
	OldPrice  *float64 `json:"old_price,omitempty"`
	NewPrice  *float64 `json:"new_price,omitempty"`
	FBA       bool     `json:"fulfilled_by_amazon"`
	Amazon    bool     `json:"amazon"`
	DeltaPct  *float64 `json:"delta_pct,omitempty"`
	FBAChange string   `json:"fba_change,omitempty"`
}

type priceDelta struct {
	Old    *float64 `json:"old"`
	New    *float64 `json:"new"`
	Change *float64 `json:"change"`
}

type offersDiffView struct {
	ASIN             string        `json:"asin"`
	Marketplace      string        `json:"marketplace"`
	Currency         string        `json:"currency"`
	FetchedAt        *string       `json:"fetched_at"`
	PreviousAt       *string       `json:"previous_fetched_at"`
	Charged          bool          `json:"charged"`
	OffersNow        int           `json:"offers_now"`
	OffersBefore     int           `json:"offers_before"`
	AmazonSellsNow   bool          `json:"amazon_sells_now"`
	AmazonSoldBefore *bool         `json:"amazon_sold_before"`
	AmazonPrice      priceDelta    `json:"amazon_price"`
	LowestNewPrice   priceDelta    `json:"lowest_new_price"`
	LowestUsedPrice  priceDelta    `json:"lowest_used_price"`
	Changes          []offerChange `json:"changes"`
	Summary          string        `json:"summary"`
	Note             string        `json:"note,omitempty"`
}

func offerKey(o offerRecord) string {
	id := strings.TrimSpace(o.Seller)
	if o.SellerID != nil && *o.SellerID != "" {
		id = *o.SellerID
	}
	if o.Used {
		return id + "|used"
	}
	return id + "|new"
}

func deltaOf(old, cur *float64) priceDelta {
	d := priceDelta{Old: old, New: cur}
	if old != nil && cur != nil {
		d.Change = f64(round2(*cur - *old))
	}
	return d
}

func hasAmazon(o offersDoc) bool {
	for _, x := range o.Offers {
		if x.Amazon {
			return true
		}
	}
	return o.AmazonPrice != nil
}

// diffOffers compares the current answer with a previous snapshot (nil when
// none is stored).
func diffOffers(cur offersDoc, prev *offersDoc) offersDiffView {
	v := offersDiffView{ASIN: cur.ASIN, Marketplace: cur.Marketplace, Currency: cur.Currency, FetchedAt: cur.FetchedAt,
		Charged: cur.Charged, OffersNow: len(cur.Offers), AmazonSellsNow: hasAmazon(cur), Changes: []offerChange{}}
	if prev == nil {
		v.AmazonPrice, v.LowestNewPrice, v.LowestUsedPrice = deltaOf(nil, cur.AmazonPrice), deltaOf(nil, cur.LowestNewPrice), deltaOf(nil, cur.LowestUsedPrice)
		v.Summary = fmt.Sprintf("%d offers now; no earlier snapshot to compare with", v.OffersNow)
		return v
	}
	v.PreviousAt, v.OffersBefore = prev.FetchedAt, len(prev.Offers)
	before := hasAmazon(*prev)
	v.AmazonSoldBefore = &before
	v.AmazonPrice = deltaOf(prev.AmazonPrice, cur.AmazonPrice)
	v.LowestNewPrice = deltaOf(prev.LowestNewPrice, cur.LowestNewPrice)
	v.LowestUsedPrice = deltaOf(prev.LowestUsedPrice, cur.LowestUsedPrice)
	old := map[string]offerRecord{}
	for _, o := range prev.Offers {
		k := offerKey(o)
		if e, ok := old[k]; !ok || o.Price < e.Price {
			old[k] = o
		}
	}
	// Each side keeps a seller's cheapest offer, so duplicates compare alike.
	best := map[string]offerRecord{}
	for _, o := range cur.Offers {
		k := offerKey(o)
		if e, ok := best[k]; !ok || o.Price < e.Price {
			best[k] = o
		}
	}
	seen := map[string]bool{}
	for _, o := range cur.Offers {
		k := offerKey(o)
		if seen[k] {
			continue
		}
		seen[k] = true
		o = best[k]
		ch := offerChange{Seller: o.Seller, Used: o.Used, FBA: o.FulfilledByAmazon, Amazon: o.Amazon, NewPrice: f64(o.Price)}
		if o.SellerID != nil {
			ch.SellerID = *o.SellerID
		}
		e, ok := old[k]
		switch {
		case !ok:
			ch.Change = "new seller"
		case e.Price != o.Price:
			ch.OldPrice = f64(e.Price)
			if e.Price > 0 {
				ch.DeltaPct = f64(round2((o.Price - e.Price) / e.Price * 100))
			}
			if o.Price < e.Price {
				ch.Change = "price down"
			} else {
				ch.Change = "price up"
			}
		default:
			if e.FulfilledByAmazon == o.FulfilledByAmazon {
				continue
			}
			ch.Change = "fulfilment changed"
		}
		if ok && e.FulfilledByAmazon != o.FulfilledByAmazon {
			if o.FulfilledByAmazon {
				ch.FBAChange = "now FBA"
			} else {
				ch.FBAChange = "no longer FBA"
			}
		}
		v.Changes = append(v.Changes, ch)
	}
	for k, e := range old {
		if seen[k] {
			continue
		}
		ch := offerChange{Seller: e.Seller, Used: e.Used, FBA: e.FulfilledByAmazon, Amazon: e.Amazon, OldPrice: f64(e.Price), Change: "seller gone"}
		if e.SellerID != nil {
			ch.SellerID = *e.SellerID
		}
		v.Changes = append(v.Changes, ch)
	}
	order := map[string]int{"new seller": 0, "seller gone": 1, "price down": 2, "price up": 3, "fulfilment changed": 4}
	sort.SliceStable(v.Changes, func(i, j int) bool {
		if order[v.Changes[i].Change] != order[v.Changes[j].Change] {
			return order[v.Changes[i].Change] < order[v.Changes[j].Change]
		}
		return v.Changes[i].Seller < v.Changes[j].Seller
	})
	var parts []string
	if before != v.AmazonSellsNow {
		if v.AmazonSellsNow {
			parts = append(parts, "Amazon now sells it")
		} else {
			parts = append(parts, "Amazon stopped selling it")
		}
	}
	if d := v.LowestNewPrice.Change; d != nil && *d != 0 {
		parts = append(parts, fmt.Sprintf("lowest new price %+.2f", *d))
	}
	counts := map[string]int{}
	for _, c := range v.Changes {
		counts[c.Change]++
	}
	for _, k := range []string{"new seller", "seller gone", "price down", "price up", "fulfilment changed"} {
		if counts[k] > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", counts[k], k))
		}
	}
	if len(parts) == 0 {
		v.Summary = "no change since the previous snapshot"
	} else {
		v.Summary = strings.Join(parts, ", ")
	}
	return v
}

func newNovelOffersDiffCmd(flags *rootFlags) *cobra.Command {
	var flagMarketplace string
	var flagFetch, flagRefresh bool

	cmd := &cobra.Command{
		Use:   "diff [asin-or-link]",
		Short: "See which sellers appeared or left, whether Amazon itself sells, and how the lowest new and used prices moved since the last look.",
		Long: `Use this command to see what changed in offers since the last snapshot. Do
NOT use it for the current offer list; use 'offers get' instead.

Reads the last-known offers with GET /offers (free; nothing is read from
Amazon), files them locally, and compares them with the previous stored
snapshot that has another fetched_at: sellers added or gone, price moves per
seller, FBA changes, Amazon starting or stopping to sell, and the Amazon,
lowest new and lowest used prices. --fetch reads Amazon now with POST /offers
(1 credit; free when someone read it in the last 3 hours, charged says which).
The first run of an ASIN only stores a snapshot.`,
		Example: strings.Trim(`
  asin-pp-cli offers diff B09DFCB66S --marketplace com
  asin-pp-cli offers diff https://www.amazon.co.uk/dp/B09DFCB66S --agent
  asin-pp-cli offers diff B09DFCB66S --fetch --json --select summary,changes`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "product=B09DFCB66S;--marketplace=com",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && !hasChangedLocalFlags(cmd) && !flags.dryRun {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "offers diff")
			}
			if len(args) != 1 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("offers diff takes one ASIN or Amazon link, such as B09DFCB66S"))
			}
			market, err := normalizeMarketplace(flagMarketplace)
			if err != nil {
				return err
			}
			ref, err := requireASIN(args[0], market)
			if err != nil {
				return err
			}
			if flagRefresh && !flagFetch {
				return usageErr(fmt.Errorf("--refresh goes with --fetch"))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := workContext(cmd, flags)
			defer cancel()
			var raw json.RawMessage
			if flagFetch {
				body := map[string]any{"asin": ref.ASIN, "marketplace": ref.Marketplace}
				if flagRefresh {
					body["refresh"] = true
				}
				raw, _, err = c.Post(ctx, "/offers", body)
			} else {
				raw, err = c.GetNoCache(ctx, "/offers", map[string]string{"asin": ref.ASIN, "marketplace": ref.Marketplace})
			}
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			var cur offersDoc
			if err := json.Unmarshal(raw, &cur); err != nil {
				return apiErr(fmt.Errorf("reading the offers answer: %w", err))
			}
			cur.ASIN = firstNonEmptyStr(cur.ASIN, ref.ASIN)
			cur.Marketplace = firstNonEmptyStr(cur.Marketplace, ref.Marketplace)
			var prev *offersDoc
			db := asStore(ctx)
			if db != nil {
				_ = recordOffers(ctx, db, cur) // the transport usually filed it already
				snaps, err := offerSnapshots(ctx, db, cur.ASIN, cur.Marketplace, 5)
				if err != nil {
					return fmt.Errorf("reading stored offers: %w", err)
				}
				for i := range snaps {
					if cur.FetchedAt == nil || *snaps[i].FetchedAt != *cur.FetchedAt {
						if cur.FetchedAt == nil || *snaps[i].FetchedAt < *cur.FetchedAt {
							prev = &snaps[i]
							break
						}
					}
				}
			}
			v := diffOffers(cur, prev)
			switch {
			case cur.FetchedAt == nil:
				v.Summary = "nobody read this product's offers yet"
				v.Note = "run again with --fetch to read Amazon (1 credit)"
			case db == nil:
				v.Note = "local data is off, so nothing was compared"
			case prev == nil:
				v.Note = "snapshot stored; run again later (or with --fetch) to see what changed"
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) && !flags.csv {
				fmt.Fprintf(cmd.OutOrStdout(), "%s on amazon.%s: %s\n", v.ASIN, v.Marketplace, v.Summary)
				if v.Note != "" {
					fmt.Fprintf(cmd.OutOrStdout(), "note: %s\n", v.Note)
				}
			}
			rows := make([]map[string]any, 0, len(v.Changes))
			for _, ch := range v.Changes {
				rows = append(rows, map[string]any{"change": ch.Change, "seller": ch.Seller, "used": ch.Used, "old_price": nullable(ch.OldPrice),
					"new_price": nullable(ch.NewPrice), "delta_pct": nullable(ch.DeltaPct), "fba": ch.FBA, "amazon": ch.Amazon})
			}
			return emitView(cmd, flags, v, rows, []string{"change", "seller", "used", "old_price", "new_price", "delta_pct", "fba", "amazon"}, "")
		},
	}
	cmd.Flags().StringVar(&flagMarketplace, "marketplace", "com", "Amazon store: com, co.uk, de, fr, it, es, ca, co.jp, com.br, com.mx or in (a link sets it)")
	cmd.Flags().BoolVar(&flagFetch, "fetch", false, "Read the offers on Amazon now (POST /offers, 1 credit unless read in the last 3 hours)")
	cmd.Flags().BoolVar(&flagRefresh, "refresh", false, "With --fetch: read Amazon again unless the last read is under 5 minutes old (1 credit)")
	return cmd
}
