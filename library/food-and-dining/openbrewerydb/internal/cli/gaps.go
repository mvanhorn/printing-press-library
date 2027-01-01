// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source local

package cli

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

var usPostalRe = regexp.MustCompile(`^\d{5}([-_]\d{4})?$`)

var gapFields = []string{"coords", "phone", "website", "postal"}

// gapReasons returns which quality checks a brewery fails.
func gapReasons(b brewery) []string {
	var out []string
	if !b.hasCoords() {
		out = append(out, "coords")
	}
	if strings.TrimSpace(strOrEmpty(b.Phone)) == "" {
		out = append(out, "phone")
	}
	if strings.TrimSpace(strOrEmpty(b.WebsiteURL)) == "" {
		out = append(out, "website")
	}
	pc := strings.TrimSpace(b.PostalCode)
	if pc == "" || (b.Country == "United States" && !usPostalRe.MatchString(pc)) {
		out = append(out, "postal")
	}
	return out
}

type gapGroup struct {
	Group   string         `json:"group"`
	Total   int            `json:"total"`
	Missing map[string]int `json:"missing"`
}

type gapExample struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	City    string   `json:"city"`
	State   string   `json:"state_province"`
	Country string   `json:"country"`
	Gaps    []string `json:"gaps"`
	group   string
}

type gapsView struct {
	Total    int            `json:"total_breweries"`
	Missing  map[string]int `json:"missing"`
	Field    string         `json:"field"`
	GroupBy  string         `json:"group_by"`
	Groups   []gapGroup     `json:"groups"`
	Examples []gapExample   `json:"examples"`
	Partial  bool           `json:"partial_mirror"`
	Note     string         `json:"note,omitempty"`
}

func newNovelGapsCmd(flags *rootFlags) *cobra.Command {
	var field, groupBy, state, country string
	var limit int

	cmd := &cobra.Command{
		Use:   "gaps",
		Short: "Counts and lists breweries missing coordinates, phone or website, or with malformed postal codes",
		Long: strings.Trim(`
Data-quality report over the locally synced dataset. Counts breweries missing
coordinates (null or 0,0), phone, or website, and US breweries whose postal code
is not a 5-digit ZIP or ZIP+4. Results are grouped by state or country, with
example rows to fix upstream. Requires a prior 'sync --resources breweries'.`, "\n"),
		Example: strings.Trim(`
  openbrewerydb-pp-cli gaps
  openbrewerydb-pp-cli gaps --field coords --group-by country --agent
  openbrewerydb-pp-cli gaps --field website --state oregon --limit 5`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "local",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			field = strings.ToLower(strings.TrimSpace(field))
			if field != "" && field != "all" {
				okField := false
				for _, f := range gapFields {
					if f == field {
						okField = true
					}
				}
				if !okField {
					return usageErr(fmt.Errorf("invalid --field %q: must be all, %s", field, strings.Join(gapFields, ", ")))
				}
			}
			if groupBy != "state" && groupBy != "country" {
				return usageErr(fmt.Errorf("invalid --group-by %q: must be state or country", groupBy))
			}
			if limit < 0 {
				return usageErr(fmt.Errorf("--limit must be 0 or more"))
			}
			// Preview only after every input check, so --dry-run rejects what a real run would.
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "gaps")
			}
			rows, db, ok, err := loadLocalBreweries(cmd.Context())
			if err != nil {
				return err
			}
			if field == "" {
				field = "all"
			}
			view := gapsView{Missing: map[string]int{}, Field: field, GroupBy: groupBy, Groups: []gapGroup{}, Examples: []gapExample{}}
			for _, f := range gapFields {
				view.Missing[f] = 0
			}
			if !ok {
				noMirrorHint(cmd.ErrOrStderr())
				view.Note = "no local mirror; run: openbrewerydb-pp-cli sync --resources breweries"
				view.Partial = true
				return emitGaps(cmd, flags, view)
			}
			defer db.Close()
			if !hintIfUnsynced(cmd, db, breweryResource) {
				hintIfStale(cmd, db, breweryResource, flags.maxAge)
			}
			view.Partial = !mirrorComplete(cmd.Context(), db)
			groups := map[string]*gapGroup{}
			var examples []gapExample
			for _, b := range rows {
				if state != "" && normPlace(b.StateProvince) != normPlace(state) {
					continue
				}
				if country != "" && normPlace(b.Country) != normPlace(country) {
					continue
				}
				key := b.StateProvince
				if groupBy == "country" {
					key = b.Country
				}
				if key == "" {
					key = "(unknown)"
				}
				g := groups[key]
				if g == nil {
					g = &gapGroup{Group: key, Missing: map[string]int{}}
					groups[key] = g
				}
				view.Total++
				g.Total++
				// Every check is always counted so no count reads as a false
				// zero; --field narrows only the example rows and the ranking.
				reasons := gapReasons(b)
				var shown []string
				for _, r := range reasons {
					view.Missing[r]++
					g.Missing[r]++
					if field == "all" || field == r {
						shown = append(shown, r)
					}
				}
				if len(shown) > 0 && limit > 0 {
					examples = append(examples, gapExample{ID: b.ID, Name: b.Name, City: b.City, State: b.StateProvince, Country: b.Country, Gaps: shown, group: key})
				}
			}
			for _, g := range groups {
				view.Groups = append(view.Groups, *g)
			}
			sum := func(g gapGroup) int {
				if field != "all" {
					return g.Missing[field]
				}
				n := 0
				for _, v := range g.Missing {
					n += v
				}
				return n
			}
			sort.Slice(view.Groups, func(i, j int) bool {
				si, sj := sum(view.Groups[i]), sum(view.Groups[j])
				if si != sj {
					return si > sj
				}
				return view.Groups[i].Group < view.Groups[j].Group
			})
			// Examples follow group order (most gaps first), then name A-Z.
			rank := map[string]int{}
			for i, g := range view.Groups {
				rank[g.Group] = i
			}
			sort.SliceStable(examples, func(i, j int) bool {
				if rank[examples[i].group] != rank[examples[j].group] {
					return rank[examples[i].group] < rank[examples[j].group]
				}
				return strings.ToLower(examples[i].Name) < strings.ToLower(examples[j].Name)
			})
			if len(examples) > limit {
				examples = examples[:limit]
			}
			view.Examples = append(view.Examples, examples...)
			if view.Total == 0 {
				view.Note = "no synced breweries match these filters"
			} else if view.Partial {
				view.Note = partialMirrorNote
			}
			return emitGaps(cmd, flags, view)
		},
	}
	cmd.Flags().StringVar(&field, "field", "all", "Which check selects example rows and ranks groups: all, coords, phone, website, postal (counts always cover every check)")
	cmd.Flags().StringVar(&groupBy, "group-by", "state", "Group counts by state or country")
	cmd.Flags().StringVar(&state, "state", "", "Only breweries in this state or province, e.g. oregon")
	cmd.Flags().StringVar(&country, "country", "", "Only breweries in this country, e.g. \"United States\"")
	cmd.Flags().IntVar(&limit, "limit", 10, "Maximum example rows to list")
	return cmd
}

func emitGaps(cmd *cobra.Command, flags *rootFlags, view gapsView) error {
	if !wantsHumanTable(cmd.OutOrStdout(), flags) {
		return printJSONFiltered(cmd.OutOrStdout(), view, flags)
	}
	w := cmd.OutOrStdout()
	if view.Note != "" {
		fmt.Fprintln(w, view.Note)
	}
	fmt.Fprintf(w, "%d breweries; missing coords %d, phone %d, website %d, bad postal %d\n", view.Total, view.Missing["coords"], view.Missing["phone"], view.Missing["website"], view.Missing["postal"])
	for i, g := range view.Groups {
		if i >= 15 {
			break
		}
		fmt.Fprintf(w, "  %-30s total %5d  coords %4d  phone %4d  website %4d  postal %4d\n", truncate(g.Group, 30), g.Total, g.Missing["coords"], g.Missing["phone"], g.Missing["website"], g.Missing["postal"])
	}
	for _, e := range view.Examples {
		fmt.Fprintf(w, "  - %s (%s, %s): %s\n", e.Name, e.City, e.State, strings.Join(e.Gaps, ", "))
	}
	return nil
}
