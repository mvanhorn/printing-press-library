// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written: structured filters over the network catalog.
// pp:data-source auto

package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type networkFindRow struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	City      string   `json:"city"`
	Country   string   `json:"country"`
	Company   []string `json:"company,omitempty"`
	GBFSHref  string   `json:"gbfs_href,omitempty"`
	EBikes    bool     `json:"ebikes,omitempty"`
	Latitude  float64  `json:"latitude"`
	Longitude float64  `json:"longitude"`
	DistanceM *int     `json:"distance_m,omitempty"`
}

type networkFindView struct {
	Source   string           `json:"source"`
	Scanned  int              `json:"scanned_networks"`
	Matched  int              `json:"matched"`
	Networks []networkFindRow `json:"networks"`
}

func newNovelNetworksFindCmd(flags *rootFlags) *cobra.Command {
	var city, country, company, name string
	var nearLat, nearLng float64
	var gbfs, ebikes bool
	var limit int

	cmd := &cobra.Command{
		Use:   "find",
		Short: "Find bike-share networks by city, country, operator, GBFS feed, or distance from a point.",
		Long: strings.Trim(`
Filter the CityBikes network catalog on city, country code, operator, name,
GBFS availability and e-bike support, and optionally sort by distance from
--near-lat/--near-lng. With the default --data-source auto the synced catalog
is used when present (run 'sync --resources networks' once; the API allows about
300 requests per hour), otherwise one live call is made.

Use this command for structured filters (city, country, company, proximity, gbfs, ebikes).
Do NOT use it for free-text matching; use 'search --type networks' instead.`, "\n"),
		Example: strings.Trim(`
  citybikes-pp-cli networks find --country ES --agent
  citybikes-pp-cli networks find --city Barcelona
  citybikes-pp-cli networks find --near-lat 38.7223 --near-lng -9.1393 --limit 3
  citybikes-pp-cli networks find --country DE --gbfs`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "auto", "pp:happy-args": "--country=ES;--limit=5"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return usageErr(fmt.Errorf("unexpected argument %q", args[0]))
			}
			nearSet := cmd.Flags().Changed("near-lat") || cmd.Flags().Changed("near-lng")
			if nearSet {
				if !cmd.Flags().Changed("near-lat") || !cmd.Flags().Changed("near-lng") {
					return usageErr(fmt.Errorf("--near-lat and --near-lng must be set together"))
				}
				if err := validLatLng(nearLat, nearLng); err != nil {
					return usageErr(err)
				}
			}
			if limit < 0 {
				return usageErr(fmt.Errorf("--limit must be zero or positive, got %d", limit))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "networks find")
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			nets, source, err := loadNetworkCatalog(ctx, cmd, flags)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			cityQ := strings.ToLower(strings.TrimSpace(city))
			countryQ := strings.ToUpper(strings.TrimSpace(country))
			companyQ := strings.ToLower(strings.TrimSpace(company))
			nameQ := strings.ToLower(strings.TrimSpace(name))
			rows := make([]networkFindRow, 0)
			for _, n := range nets {
				if cityQ != "" && !strings.Contains(strings.ToLower(n.Location.City), cityQ) {
					continue
				}
				if countryQ != "" && strings.ToUpper(n.Location.Country) != countryQ {
					continue
				}
				if nameQ != "" && !strings.Contains(strings.ToLower(n.Name), nameQ) && !strings.Contains(strings.ToLower(string(n.ID)), nameQ) {
					continue
				}
				if companyQ != "" {
					hit := false
					for _, co := range n.Company {
						if strings.Contains(strings.ToLower(co), companyQ) {
							hit = true
							break
						}
					}
					if !hit {
						continue
					}
				}
				if gbfs && n.GBFSHref == "" {
					continue
				}
				if ebikes && !n.EBikes {
					continue
				}
				row := networkFindRow{ID: string(n.ID), Name: n.Name, City: n.Location.City, Country: n.Location.Country, Company: n.Company, GBFSHref: n.GBFSHref, EBikes: n.EBikes, Latitude: n.Location.Latitude, Longitude: n.Location.Longitude}
				if nearSet {
					m := roundMeters(haversineMeters(nearLat, nearLng, n.Location.Latitude, n.Location.Longitude))
					row.DistanceM = &m
				}
				rows = append(rows, row)
			}
			if nearSet {
				sort.SliceStable(rows, func(i, j int) bool { return *rows[i].DistanceM < *rows[j].DistanceM })
			} else {
				sort.SliceStable(rows, func(i, j int) bool {
					if rows[i].Country != rows[j].Country {
						return rows[i].Country < rows[j].Country
					}
					return rows[i].ID < rows[j].ID
				})
			}
			matched := len(rows)
			if limit > 0 && len(rows) > limit {
				rows = rows[:limit]
			}
			view := networkFindView{Source: source, Scanned: len(nets), Matched: matched, Networks: rows}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				table := make([][]string, 0, len(rows))
				for _, r := range rows {
					dist := ""
					if r.DistanceM != nil {
						dist = formatKM(*r.DistanceM)
					}
					table = append(table, []string{r.ID, r.Name, r.City, r.Country, dist})
				}
				fmt.Fprintf(cmd.OutOrStdout(), "%d of %d networks match (%s catalog)\n", matched, len(nets), source)
				return flags.printTable(cmd, []string{"ID", "NAME", "CITY", "COUNTRY", "KM"}, table)
			}
			return flags.printJSON(cmd, view)
		},
	}
	cmd.Flags().StringVar(&city, "city", "", "City name contains this text (case-insensitive), e.g. Barcelona")
	cmd.Flags().StringVar(&country, "country", "", "Two-letter country code, e.g. ES, US, DE")
	cmd.Flags().StringVar(&company, "company", "", "Operator name contains this text, e.g. nextbike, JCDecaux, PBSC")
	cmd.Flags().StringVar(&name, "name", "", "Network name or id contains this text")
	cmd.Flags().Float64Var(&nearLat, "near-lat", 0, "Sort by distance from this latitude (use with --near-lng)")
	cmd.Flags().Float64Var(&nearLng, "near-lng", 0, "Sort by distance from this longitude (use with --near-lat), e.g. -9.1393")
	cmd.Flags().BoolVar(&gbfs, "gbfs", false, "Only networks that publish a GBFS feed")
	cmd.Flags().BoolVar(&ebikes, "ebikes", false, "Only networks flagged as offering e-bikes")
	cmd.Flags().IntVar(&limit, "limit", 50, "Maximum networks to return (0 for all)")
	return cmd
}
