// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/maps/nominatim/internal/client"
	"github.com/mvanhorn/printing-press-library/library/maps/nominatim/internal/cliutil"
)

type serverDiffHit struct {
	Rank        int     `json:"rank"`
	OSM         string  `json:"osm"`
	DisplayName string  `json:"display_name"`
	Importance  float64 `json:"importance"`
	Lat         string  `json:"lat"`
	Lon         string  `json:"lon"`
}

type serverDiffChange struct {
	OSM              string  `json:"osm"`
	BaseRank         int     `json:"base_rank"`
	AgainstRank      int     `json:"against_rank"`
	ImportanceDelta  float64 `json:"importance_delta"`
	CoordOffsetMeter float64 `json:"coord_offset_meters"`
}

type serverDiffView struct {
	Query            string             `json:"query"`
	BaseURL          string             `json:"base_url"`
	Against          string             `json:"against"`
	TopHitAgrees     bool               `json:"top_hit_agrees"`
	TopOffsetMeters  *float64           `json:"top_offset_meters,omitempty"`
	BaseResults      []serverDiffHit    `json:"base_results"`
	AgainstResults   []serverDiffHit    `json:"against_results"`
	OnlyInBase       []string           `json:"only_in_base"`
	OnlyInAgainst    []string           `json:"only_in_against"`
	SharedComparison []serverDiffChange `json:"shared"`
}

func toDiffHits(places []geoPlace) []serverDiffHit {
	hits := make([]serverDiffHit, 0, len(places))
	for i, p := range places {
		hits = append(hits, serverDiffHit{Rank: i + 1, OSM: p.osmKey(), DisplayName: p.DisplayName, Importance: roundTo(p.Importance, 4), Lat: p.Lat, Lon: p.Lon})
	}
	return hits
}

func newNovelServerDiffCmd(flags *rootFlags) *cobra.Command {
	var flagAgainst string
	var flagLimit int

	cmd := &cobra.Command{
		Use:   "server-diff <query>",
		Short: "Run the same query against two Nominatim servers and see where their answers disagree.",
		Long: strings.Trim(`
Use this command to compare how two Nominatim servers answer the same query.
Do NOT use it for normal lookups; use 'geocode' instead.

Runs one /search against the configured server (NOMINATIM_BASE_URL or the
public server) and one against --against, then matches results by OSM type
and id (place_id differs between servers) and reports top-hit agreement,
rank changes, importance deltas and coordinate offsets. Requests stay serial
and the public server is never queried faster than 1 request/second.

This command is not exposed as an MCP tool. If it is ever run from an MCP
server process, --against must resolve to a public address and the
connection is checked again at dial time.
`, "\n"),
		Example: strings.Trim(`
  NOMINATIM_BASE_URL=http://localhost:8080 nominatim-pp-cli server-diff "Eiffel Tower" --against https://nominatim.openstreetmap.org
  nominatim-pp-cli server-diff "Eiffel Tower" --against https://nominatim.openstreetmap.org --agent
`, "\n"),
		// CLI only: --against picks an arbitrary host, which an MCP caller must
		// not be able to aim at the operator's internal network.
		Annotations: map[string]string{"mcp:hidden": "true", "mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "query=Eiffel Tower;--against=https://nominatim.openstreetmap.org;--limit=3"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "server-diff")
			}
			query := strings.TrimSpace(strings.Join(args, " "))
			if query == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("a query is required"))
			}
			if flagAgainst == "" {
				return usageErr(fmt.Errorf("--against is required (base URL of the second Nominatim server)"))
			}
			u, err := url.Parse(flagAgainst)
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
				return usageErr(fmt.Errorf("--against %q must be an http(s) base URL", flagAgainst))
			}
			if flagLimit < 1 || flagLimit > 40 {
				return usageErr(fmt.Errorf("--limit must be between 1 and 40"))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			mcpChild := cliutil.IsMCPChildEnv()
			if mcpChild {
				if err := client.CheckPublicHost(ctx, u.Hostname()); err != nil {
					return usageErr(fmt.Errorf("--against: %w", err))
				}
			}
			baseURL := c.BaseURL
			basePlaces, err := searchPlaces(ctx, c, query, flagLimit, nil)
			if err != nil {
				return classifyAPIError(cmd.ErrOrStderr(), fmt.Errorf("querying %s: %w", baseURL, err), flags)
			}
			// Same client, same limiter: switching the base URL keeps requests
			// serial and re-applies the 1 req/s ceiling for the public server.
			// Under MCP the against request also gets the dial-time guard; the
			// operator's own base URL (which may be localhost) does not.
			restoreTransport := func() {}
			if mcpChild {
				restoreTransport, err = c.RefusePrivateDestinations()
				if err != nil {
					return err
				}
			}
			c.SetBaseURL(flagAgainst)
			againstPlaces, err := searchPlaces(ctx, c, query, flagLimit, nil)
			c.SetBaseURL(baseURL)
			restoreTransport()
			if err != nil {
				return classifyAPIError(cmd.ErrOrStderr(), fmt.Errorf("querying %s: %w", flagAgainst, err), flags)
			}
			view := serverDiffView{
				Query: query, BaseURL: baseURL, Against: strings.TrimRight(flagAgainst, "/"),
				BaseResults: toDiffHits(basePlaces), AgainstResults: toDiffHits(againstPlaces),
				OnlyInBase: []string{}, OnlyInAgainst: []string{}, SharedComparison: []serverDiffChange{},
			}
			againstByKey := map[string]int{}
			for i, p := range againstPlaces {
				againstByKey[p.osmKey()] = i
			}
			baseKeys := map[string]bool{}
			for i, p := range basePlaces {
				key := p.osmKey()
				baseKeys[key] = true
				j, ok := againstByKey[key]
				if !ok {
					view.OnlyInBase = append(view.OnlyInBase, key)
					continue
				}
				change := serverDiffChange{OSM: key, BaseRank: i + 1, AgainstRank: j + 1, ImportanceDelta: roundTo(againstPlaces[j].Importance-p.Importance, 4)}
				lat1, lon1, err1 := p.latLon()
				lat2, lon2, err2 := againstPlaces[j].latLon()
				if err1 == nil && err2 == nil {
					change.CoordOffsetMeter = roundTo(haversineMeters(lat1, lon1, lat2, lon2), 1)
				}
				view.SharedComparison = append(view.SharedComparison, change)
			}
			for _, p := range againstPlaces {
				if !baseKeys[p.osmKey()] {
					view.OnlyInAgainst = append(view.OnlyInAgainst, p.osmKey())
				}
			}
			if len(basePlaces) > 0 && len(againstPlaces) > 0 {
				view.TopHitAgrees = basePlaces[0].osmKey() == againstPlaces[0].osmKey()
				if view.TopHitAgrees && len(view.SharedComparison) > 0 {
					off := view.SharedComparison[0].CoordOffsetMeter
					view.TopOffsetMeters = &off
				}
			}
			return printJSONFiltered(cmd.OutOrStdout(), view, flags)
		},
	}
	cmd.Flags().StringVar(&flagAgainst, "against", "", "Base URL of the second Nominatim server, e.g. https://nominatim.openstreetmap.org")
	cmd.Flags().IntVar(&flagLimit, "limit", 5, "Results to compare from each server (1-40)")
	return cmd
}
