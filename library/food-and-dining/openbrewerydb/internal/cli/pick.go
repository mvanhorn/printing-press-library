// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source auto

package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

type pickFilter struct {
	City, State, Country, Postal, Type string
	IncludeClosed                      bool
}

func (f pickFilter) params() map[string]string {
	p := map[string]string{}
	set := func(k, v string) {
		if v != "" {
			p[k] = strings.ReplaceAll(strings.TrimSpace(v), " ", "_")
		}
	}
	set("by_city", f.City)
	set("by_state", f.State)
	set("by_country", f.Country)
	set("by_postal", f.Postal)
	set("by_type", f.Type)
	return p
}

func normPlace(s string) string {
	return strings.ToLower(strings.TrimSpace(strings.ReplaceAll(s, "_", " ")))
}

func (f pickFilter) match(b brewery) bool {
	if f.City != "" && normPlace(b.City) != normPlace(f.City) {
		return false
	}
	if f.State != "" && normPlace(b.StateProvince) != normPlace(f.State) {
		return false
	}
	if f.Country != "" && normPlace(b.Country) != normPlace(f.Country) {
		return false
	}
	if f.Postal != "" && !strings.HasPrefix(strings.ReplaceAll(b.PostalCode, "_", "-"), strings.ReplaceAll(f.Postal, "_", "-")) {
		return false
	}
	if f.Type != "" && b.BreweryType != f.Type {
		return false
	}
	if !f.IncludeClosed && !b.isOpen() {
		return false
	}
	return true
}

type pickView struct {
	Count     int          `json:"count"`
	Results   []breweryHit `json:"results"`
	APITotal  int          `json:"api_total,omitempty"`
	Matching  int          `json:"matching_in_sample"`
	Source    string       `json:"source"`
	PagesRead int          `json:"pages_read,omitempty"`
	Partial   bool         `json:"partial_mirror,omitempty"`
	Note      string       `json:"note,omitempty"`
}

func pickLive(ctx context.Context, flags *rootFlags, f pickFilter, count int) (pickView, error) {
	view := pickView{Source: "live"}
	c, err := flags.newClient()
	if err != nil {
		return view, err
	}
	metaRaw, err := c.Get(ctx, "/breweries/meta", f.params())
	if err != nil {
		return view, fmt.Errorf("fetching meta: %w", err)
	}
	var meta struct {
		Total json.Number `json:"total"`
	}
	if err := json.Unmarshal(metaRaw, &meta); err != nil {
		return view, fmt.Errorf("parsing meta: %w", err)
	}
	total, _ := strconv.Atoi(meta.Total.String())
	view.APITotal = total
	if total == 0 {
		return view, nil
	}
	const perPage = 50
	pages := (total + perPage - 1) / perPage
	order := rand.Perm(pages) // #nosec G404 -- page order for a casual random brewery pick; not security-sensitive
	seen := map[string]bool{}
	var pool []brewery
	maxPages := 4
	for i := 0; i < len(order) && i < maxPages && len(pool) < count*3; i++ {
		params := f.params()
		params["per_page"] = strconv.Itoa(perPage)
		params["page"] = strconv.Itoa(order[i] + 1)
		data, err := c.Get(ctx, "/breweries", params)
		if err != nil {
			return view, fmt.Errorf("fetching breweries page %d: %w", order[i]+1, err)
		}
		rows, err := decodeBreweries(data)
		if err != nil {
			return view, err
		}
		view.PagesRead++
		for _, b := range rows {
			if !seen[b.ID] && f.match(b) {
				seen[b.ID] = true
				pool = append(pool, b)
			}
		}
	}
	view.Matching = len(pool)
	view.Results = sample(pool, count)
	return view, nil
}

func sample(pool []brewery, n int) []breweryHit {
	rand.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] }) // #nosec G404 -- shuffling brewery suggestions; not security-sensitive
	if len(pool) > n {
		pool = pool[:n]
	}
	out := make([]breweryHit, 0, len(pool))
	for _, b := range pool {
		out = append(out, b.hit())
	}
	return out
}

func pickLocal(ctxRows []brewery, f pickFilter, count int) pickView {
	var pool []brewery
	for _, b := range ctxRows {
		if f.match(b) {
			pool = append(pool, b)
		}
	}
	return pickView{Source: "local", Matching: len(pool), Results: sample(pool, count)}
}

func newNovelPickCmd(flags *rootFlags) *cobra.Command {
	var f pickFilter
	var count int

	cmd := &cobra.Command{
		Use:   "pick",
		Short: "Random breweries that match a city, state, type or country filter, open-only by default.",
		Long: strings.Trim(`
Use this command to get random breweries that match filters (city, state,
country, postal code or type). Closed and planning breweries are excluded
unless --include-closed is set.

Do NOT use it when no filters are needed; 'breweries random' is a single API call.`, "\n"),
		Example: strings.Trim(`
  openbrewerydb-pp-cli pick --city asheville --type micro --count 2
  openbrewerydb-pp-cli pick --state oregon --type brewpub --agent`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "auto",
			"pp:happy-args":  "--city=asheville;--type=micro;--count=2",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := validateBreweryType(f.Type); err != nil {
				return err
			}
			if count < 1 || count > 50 {
				return usageErr(fmt.Errorf("--count must be between 1 and 50"))
			}
			if !f.IncludeClosed && (f.Type == "closed" || f.Type == "planning") {
				f.IncludeClosed = true
			}
			// Preview only after every input check, so --dry-run rejects what a real run would.
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "pick")
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			var view pickView
			var err error
			errPartialMirror := errors.New("partial local mirror")
			runLocal := func(requireComplete bool) error {
				rows, db, ok, lerr := loadLocalBreweries(ctx)
				if lerr != nil {
					return lerr
				}
				if !ok {
					return errNoMirror
				}
				defer db.Close()
				partial := !mirrorComplete(ctx, db)
				if requireComplete && partial {
					return errPartialMirror
				}
				view = pickLocal(rows, f, count)
				view.Partial = partial
				return nil
			}
			switch flags.dataSource {
			case "local":
				err = runLocal(false)
			case "live":
				view, err = pickLive(ctx, flags, f, count)
			default:
				view, err = pickLive(ctx, flags, f, count)
				if err != nil && isNetworkError(err) {
					// Auto fallback only trusts a completed mirror.
					if lerr := runLocal(true); lerr == nil {
						err = nil
					}
				}
			}
			noMirror := false
			if errors.Is(err, errNoMirror) {
				noMirrorHint(cmd.ErrOrStderr())
				view, err, noMirror = pickView{Source: "local"}, nil, true
			}
			if err != nil {
				return err
			}
			if view.Results == nil {
				view.Results = []breweryHit{}
			}
			view.Count = len(view.Results)
			switch {
			case noMirror:
				view.Note = noMirrorNote
			case view.Partial:
				view.Note = partialMirrorNote
			case view.Count == 0 && view.APITotal > 0:
				view.Note = fmt.Sprintf("the API matched %d breweries but none in the sampled pages were open exact matches; try --include-closed or check the exact city/state spelling", view.APITotal)
			case view.Count == 0:
				view.Note = "no open breweries match these filters; check spelling (full state names, underscores for spaces) or add --include-closed"
			case view.Count < count:
				view.Note = fmt.Sprintf("only %d matching open breweries found in the sampled data", view.Count)
			case view.APITotal > 0 && view.Matching != view.APITotal:
				view.Note = fmt.Sprintf("the API reports %d matches; %d were in the sampled pages after open-only and exact-match filters", view.APITotal, view.Matching)
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			w := cmd.OutOrStdout()
			if view.Count == 0 {
				fmt.Fprintln(w, view.Note)
				return nil
			}
			for _, h := range view.Results {
				fmt.Fprintf(w, "%-40s %-10s %s, %s  %s\n", truncate(h.Name, 40), h.BreweryType, h.City, h.State, h.WebsiteURL)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&f.City, "city", "", "City name, e.g. asheville or san_diego")
	cmd.Flags().StringVar(&f.State, "state", "", "Full state or province name, e.g. oregon")
	cmd.Flags().StringVar(&f.Country, "country", "", "Country name, e.g. ireland")
	cmd.Flags().StringVar(&f.Postal, "postal", "", "Postal code prefix, e.g. 28801")
	cmd.Flags().StringVar(&f.Type, "type", "", "Only this brewery type: "+strings.Join(validBreweryTypes, ", "))
	cmd.Flags().BoolVar(&f.IncludeClosed, "include-closed", false, "Allow closed and planning breweries in the pick")
	cmd.Flags().IntVar(&count, "count", 1, "How many breweries to pick (1-50)")
	return cmd
}
