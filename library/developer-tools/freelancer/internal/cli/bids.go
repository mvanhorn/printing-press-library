// Copyright 2026 fellowship-dev and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written commands: fresh, find, project, bids. Preserved across reprints.

package cli

import (
	"fmt"
	"sort"
	"strconv"
	"time"

	"github.com/spf13/cobra"
)

type flBid struct {
	ID            int64    `json:"id"`
	BidderID      int64    `json:"bidder_id"`
	Amount        float64  `json:"amount"`
	Period        int      `json:"period"`
	TimeSubmitted int64    `json:"time_submitted"`
	Retracted     bool     `json:"retracted"`
	Sealed        bool     `json:"sealed"`
	Highlighted   bool     `json:"highlighted"`
	Sponsored     *float64 `json:"sponsored"`
	Reputation    *struct {
		EntireHistory struct {
			Overall float64 `json:"overall"`
			Reviews int     `json:"reviews"`
		} `json:"entire_history"`
	} `json:"reputation"`
}

type flBidUser struct {
	Username string `json:"username"`
	Location struct {
		Country struct {
			Name string `json:"name"`
		} `json:"country"`
	} `json:"location"`
}

type bidView struct {
	BidID               int64    `json:"bid_id"`
	BidderID            int64    `json:"bidder_id"`
	Bidder              string   `json:"bidder,omitempty"`
	BidderCountry       string   `json:"bidder_country,omitempty"`
	Amount              *float64 `json:"amount"`
	AmountUSD           *float64 `json:"amount_usd"`
	AmountSealed        bool     `json:"amount_sealed"`
	ShareOfAverage      *float64 `json:"share_of_average"`
	Days                int      `json:"days"`
	MinutesAfterPosting int      `json:"minutes_after_posting"`
	BidderReviews       *int     `json:"bidder_reviews"`
	BidderRating        *float64 `json:"bidder_rating"`
	Sponsored           bool     `json:"sponsored"`
	Highlighted         bool     `json:"highlighted"`
	Retracted           bool     `json:"retracted"`
}

func median(sorted []float64) float64 {
	n := len(sorted)
	if n == 0 {
		return 0
	}
	if n%2 == 1 {
		return sorted[n/2]
	}
	return (sorted[n/2-1] + sorted[n/2]) / 2
}

// pp:data-source live
func newNovelBidsCmd(flags *rootFlags) *cobra.Command {
	var limit int
	cmd := &cobra.Command{
		Use:   "bids <project_id>",
		Short: "The bids on a posting: amounts, minutes after posting, share of the average, bidder reviews",
		Long: `Read the bids placed on a project, earliest first. Each bid carries its amount
(also in USD), how many minutes after the posting it arrived, its share of the
average bid, and the bidder's review count and rating. A summary gives the
count, average, median, lowest and highest amount and when the first bid came.
A bidder can seal a bid: the API then gives no amount, and the bid is left out
of the median, lowest and highest. Two calls: the project, then its bids.`,
		Example:     "  freelancer-pp-cli bids 40883553 --json\n  freelancer-pp-cli bids 40883553 --limit 20 --json",
		Args:        cobra.MaximumNArgs(1),
		Annotations: map[string]string{"pp:data-source": "live", "pp:method": "GET", "pp:path": projectBidsPath, "pp:happy-args": "project_id=40883604", "mcp:read-only": "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if flags.dryRun {
				return writeDryRun(cmd.OutOrStdout(), flags, "GET "+projectBidsPath)
			}
			if err := validProjectID(args); err != nil {
				return usageErr(err)
			}
			if limit <= 0 {
				return usageErr(fmt.Errorf("--limit must be 1 or more"))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			p, err := fetchProject(ctx, c, args[0])
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			bids := []flBid{}
			users := map[string]flBidUser{}
			const pageSize = 100
			for offset := 0; len(bids) < limit; offset += pageSize {
				raw, err := c.GetNoCache(ctx, replacePathParam(projectBidsPath, "project_id", args[0]), map[string]string{
					"limit":                strconv.Itoa(pageSize),
					"offset":               strconv.Itoa(offset),
					"reputation":           "true",
					"user_details":         "true",
					"user_country_details": "true",
					"compact":              "true",
				})
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				var result struct {
					Bids  []flBid              `json:"bids"`
					Users map[string]flBidUser `json:"users"`
				}
				if err := decodeResult(raw, &result); err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				bids = append(bids, result.Bids...)
				for id, u := range result.Users {
					users[id] = u
				}
				if len(result.Bids) < pageSize {
					break
				}
			}
			sort.SliceStable(bids, func(i, j int) bool { return bids[i].TimeSubmitted < bids[j].TimeSubmitted })
			if len(bids) > limit {
				bids = bids[:limit]
			}
			amounts := []float64{}
			var sum float64
			sealed := 0
			for _, b := range bids {
				if b.Sealed {
					sealed++
				}
				if !b.Retracted && !b.Sealed && b.Amount > 0 {
					amounts = append(amounts, b.Amount)
					sum += b.Amount
				}
			}
			sort.Float64s(amounts)
			var avg float64
			if len(amounts) > 0 {
				avg = sum / float64(len(amounts))
			}
			// Prefer the API's own average over the one from the bids read,
			// which may be a subset.
			if p.BidStats.BidAvg != nil && *p.BidStats.BidAvg > 0 {
				avg = *p.BidStats.BidAvg
			}
			views := make([]bidView, 0, len(bids))
			for _, b := range bids {
				amount := b.Amount
				v := bidView{
					BidID:               b.ID,
					BidderID:            b.BidderID,
					AmountSealed:        b.Sealed,
					Days:                b.Period,
					MinutesAfterPosting: int((b.TimeSubmitted - p.TimeSubmitted) / 60),
					Sponsored:           b.Sponsored != nil && *b.Sponsored > 0,
					Highlighted:         b.Highlighted,
					Retracted:           b.Retracted,
				}
				if !b.Sealed {
					rounded := round2(amount)
					v.Amount = &rounded
					v.AmountUSD = toUSD(&amount, p.Currency)
				}
				if avg > 0 && b.Amount > 0 && !b.Sealed {
					share := round2(b.Amount / avg)
					v.ShareOfAverage = &share
				}
				if b.Reputation != nil {
					reviews := b.Reputation.EntireHistory.Reviews
					rating := round2(b.Reputation.EntireHistory.Overall)
					v.BidderReviews = &reviews
					v.BidderRating = &rating
				}
				if u, ok := users[strconv.FormatInt(b.BidderID, 10)]; ok {
					v.Bidder = u.Username
					v.BidderCountry = u.Location.Country.Name
				}
				views = append(views, v)
			}
			summary := map[string]any{
				"bids_read":            len(bids),
				"sealed_bids":          sealed,
				"bid_count_reported":   p.BidStats.BidCount,
				"average":              round2(avg),
				"median":               round2(median(amounts)),
				"currency":             p.Currency.Code,
				"project_age_minutes":  int(time.Since(time.Unix(p.TimeSubmitted, 0)).Minutes()),
				"first_bid_minutes":    nil,
				"bids_in_first_10_min": 0,
				"lowest":               nil,
				"highest":              nil,
			}
			if len(amounts) > 0 {
				summary["lowest"] = round2(amounts[0])
				summary["highest"] = round2(amounts[len(amounts)-1])
			}
			if len(views) > 0 {
				summary["first_bid_minutes"] = views[0].MinutesAfterPosting
				early := 0
				for _, v := range views {
					if v.MinutesAfterPosting <= 10 {
						early++
					}
				}
				summary["bids_in_first_10_min"] = early
			}
			return emitJSON(cmd, flags, map[string]any{
				"project_id": p.ID,
				"title":      p.Title,
				"posted_at":  time.Unix(p.TimeSubmitted, 0).UTC().Format(time.RFC3339),
				"summary":    summary,
				"bids":       views,
			})
		},
	}
	cmd.Flags().IntVar(&limit, "limit", 500, "Most bids to read")
	return cmd
}
