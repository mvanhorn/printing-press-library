// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/maps/nominatim/internal/client"
	"github.com/mvanhorn/printing-press-library/library/maps/nominatim/internal/cliutil"
)

// publicBatchCap is the most rows one batch run may send to the public OSMF
// server. The usage policy forbids bulk or systematic geocoding there; larger
// jobs belong on a self-hosted instance (NOMINATIM_BASE_URL).
const publicBatchCap = 200

type batchRow struct {
	Row           int     `json:"row"`
	Input         string  `json:"input"`
	Status        string  `json:"status"`
	Lat           string  `json:"lat,omitempty"`
	Lon           string  `json:"lon,omitempty"`
	DisplayName   string  `json:"display_name,omitempty"`
	OSM           string  `json:"osm,omitempty"`
	Category      string  `json:"category,omitempty"`
	Type          string  `json:"type,omitempty"`
	PlaceRank     int     `json:"place_rank,omitempty"`
	Importance    float64 `json:"importance,omitempty"`
	LowConfidence bool    `json:"low_confidence"`
	Reason        string  `json:"reason,omitempty"`
	Error         string  `json:"error,omitempty"`
}

type batchView struct {
	BaseURL   string     `json:"base_url"`
	Total     int        `json:"total"`
	Matched   int        `json:"matched"`
	NoMatch   int        `json:"no_match"`
	Failed    int        `json:"failed"`
	NotRun    int        `json:"not_run"`
	LowConf   int        `json:"low_confidence"`
	Truncated bool       `json:"truncated"`
	Note      string     `json:"note,omitempty"`
	Rows      []batchRow `json:"rows"`
}

// confidenceReason explains why a top match deserves a human look, or returns "".
// Two signals: the runner-up is nearly as important (ambiguous name), or the
// match is coarser than a street (place_rank < 26 means city/region level).
func confidenceReason(places []geoPlace) string {
	top := places[0]
	var reasons []string
	if len(places) > 1 && top.Importance-places[1].Importance < 0.05 {
		reasons = append(reasons, fmt.Sprintf("runner-up %s is nearly as likely", places[1].osmKey()))
	}
	if top.PlaceRank > 0 && top.PlaceRank < 26 {
		reasons = append(reasons, fmt.Sprintf("matched at place_rank %d (coarser than street level)", top.PlaceRank))
	}
	return strings.Join(reasons, "; ")
}

func readBatchInputs(ctx context.Context, addresses, file string, stdin io.Reader) ([]string, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	var lines []string
	if addresses != "" {
		for _, a := range strings.Split(addresses, "|") {
			if a = strings.TrimSpace(a); a != "" {
				lines = append(lines, a)
			}
		}
	}
	if file != "" {
		var r io.Reader
		if file == "-" {
			r = stdin
		} else {
			f, err := os.Open(file) // #nosec G304 -- operator-supplied --file path on the local CLI; batch drops mcp:read-flags so MCP callers cannot reach it
			if err != nil {
				return nil, fmt.Errorf("opening %s: %w", file, err)
			}
			defer f.Close()
			r = f
		}
		fileLines, err := scanBatchLinesContext(ctx, r)
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return nil, err
			}
			return nil, fmt.Errorf("reading %s: %w", file, err)
		}
		lines = append(lines, fileLines...)
	}
	return lines, nil
}

func batchGeoJSON(rows []batchRow) map[string]any {
	features := []map[string]any{}
	for _, r := range rows {
		if r.Status != "matched" {
			continue
		}
		var lat, lon float64
		if _, err := fmt.Sscanf(r.Lat+" "+r.Lon, "%g %g", &lat, &lon); err != nil {
			continue
		}
		features = append(features, map[string]any{
			"type":     "Feature",
			"geometry": map[string]any{"type": "Point", "coordinates": []float64{lon, lat}},
			"properties": map[string]any{
				"row": r.Row, "input": r.Input, "display_name": r.DisplayName, "osm": r.OSM,
				"importance": r.Importance, "place_rank": r.PlaceRank, "low_confidence": r.LowConfidence,
			},
		})
	}
	return map[string]any{"type": "FeatureCollection", "features": features}
}

func newNovelBatchCmd(flags *rootFlags) *cobra.Command {
	var flagAddresses, flagFile, flagCountry string
	var flagMax int
	var flagGeoJSON bool

	cmd := &cobra.Command{
		Use:   "batch",
		Short: "Geocode a short list of addresses serially at 1 request/second",
		Long: strings.Trim(`
Use this command to geocode a small list of addresses with resume and per-row
match confidence. Do NOT use it for a single address; use 'geocode' instead.

Rows come from --addresses (pipe-separated) and/or --file (one address per
line, '-' for stdin, '#' comments skipped). Each row is one /search request,
sent serially and never faster than 1 request/second on the public server.
Responses are cached for 24 hours, so re-running after an interruption only
spends requests on rows not done yet.

The public server allows small jobs only: runs against nominatim.openstreetmap.org
stop after 200 rows. For bigger files, run your own Nominatim and set
NOMINATIM_BASE_URL. Rows get low_confidence=true when the runner-up is nearly
as likely or the match is coarser than street level.

--timeout applies to each request, not the whole run. If any row errors or
the run is interrupted, every unfinished row is listed (status error or
not_run) and the command exits 5 with the count of rows that did not complete.
`, "\n"),
		Example: strings.Trim(`
  nominatim-pp-cli batch --addresses "Eiffel Tower|Louvre Museum" --agent
  nominatim-pp-cli batch --file addresses.txt --country us --max 100
  cat addresses.txt | nominatim-pp-cli batch --file - --geojson > points.geojson
`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "--addresses=Eiffel Tower|Louvre Museum"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "batch")
			}
			if flagAddresses == "" && flagFile == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("--addresses or --file is required"))
			}
			if flagMax < 1 {
				return usageErr(fmt.Errorf("--max must be at least 1"))
			}
			inputs, err := readBatchInputs(cmd.Context(), flagAddresses, flagFile, cmd.InOrStdin())
			if err != nil {
				if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
					return err
				}
				return usageErr(err)
			}
			if len(inputs) == 0 {
				return usageErr(fmt.Errorf("no addresses found in the input"))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			limit := flagMax
			view := batchView{BaseURL: c.BaseURL, Rows: []batchRow{}}
			if client.IsPublicNominatim(c.BaseURL) && limit > publicBatchCap {
				limit = publicBatchCap
				view.Note = fmt.Sprintf("the public server allows at most %d rows per run; set NOMINATIM_BASE_URL to a self-hosted instance for larger jobs", publicBatchCap)
			}
			if cliutil.IsDogfoodEnv() && limit > 2 {
				limit = 2
			}
			if len(inputs) > limit {
				view.Truncated = true
				if view.Note == "" {
					view.Note = fmt.Sprintf("stopped after %d of %d rows; raise --max to continue (cached rows cost no requests)", limit, len(inputs))
				}
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: geocoding %d of %d rows\n", limit, len(inputs))
				inputs = inputs[:limit]
			}
			// --timeout bounds each request, not the whole run: at 1 req/s a
			// long list would otherwise hit the deadline part way through.
			runBatchRows(cmd.Context(), &view, inputs, func(parent context.Context, in string) ([]geoPlace, error) {
				ctx, cancel := boundCtx(parent, flags)
				defer cancel()
				return searchPlaces(ctx, c, in, 2, map[string]string{"countrycodes": flagCountry})
			})
			var printErr error
			if flagGeoJSON {
				printErr = printJSONFiltered(cmd.OutOrStdout(), batchGeoJSON(view.Rows), flags)
			} else {
				printErr = printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			if printErr != nil {
				return printErr
			}
			outcome := batchOutcomeErr(view)
			if outcome != nil {
				// A partial batch still has a report worth delivering.
				if derr := deliverBeforeFailure(flags); derr != nil {
					return derr
				}
			}
			return outcome
		},
	}
	cmd.Flags().StringVar(&flagAddresses, "addresses", "", "Pipe-separated addresses, e.g. \"Eiffel Tower|Louvre Museum\"")
	cmd.Flags().StringVar(&flagFile, "file", "", "File with one address per line ('-' reads stdin)")
	cmd.Flags().StringVar(&flagCountry, "country", "", "Restrict matches to ISO 3166-1 alpha-2 country codes, e.g. us or us,ca")
	cmd.Flags().IntVar(&flagMax, "max", 50, "Maximum rows to geocode this run (the public server caps runs at 200)")
	cmd.Flags().BoolVar(&flagGeoJSON, "geojson", false, "Print matched rows as a GeoJSON FeatureCollection instead of the row report")
	return cmd
}

// runBatchRows geocodes inputs one at a time. fetch gets the run's parent
// context and applies its own per-request timeout. When the parent context
// ends (Ctrl-C, MCP call cancelled), the remaining inputs are recorded as
// not_run rows instead of being dropped, so the output never looks complete
// when it is not.
func runBatchRows(parent context.Context, view *batchView, inputs []string, fetch func(context.Context, string) ([]geoPlace, error)) {
	for i, in := range inputs {
		row := batchRow{Row: i + 1, Input: in}
		if parent.Err() != nil {
			row.Status, row.Error = "not_run", "stopped before this row: "+parent.Err().Error()
			view.NotRun++
			view.Rows = append(view.Rows, row)
			continue
		}
		places, err := fetch(parent, in)
		switch {
		case err != nil:
			row.Status, row.Error = "error", err.Error()
			view.Failed++
		case len(places) == 0:
			row.Status = "no_match"
			view.NoMatch++
		default:
			top := places[0]
			row.Status = "matched"
			row.Lat, row.Lon, row.DisplayName = top.Lat, top.Lon, top.DisplayName
			row.OSM, row.Category, row.Type = top.osmKey(), top.Category, top.Type
			row.PlaceRank, row.Importance = top.PlaceRank, roundTo(top.Importance, 4)
			if reason := confidenceReason(places); reason != "" {
				row.LowConfidence, row.Reason = true, reason
				view.LowConf++
			}
			view.Matched++
		}
		view.Rows = append(view.Rows, row)
	}
	view.Total = len(view.Rows)
}

// batchOutcomeErr returns a non-zero exit (code 5) when any row errored or
// never ran, with the counts in the message. Rows printed above still carry
// the per-row detail.
func batchOutcomeErr(view batchView) error {
	if view.Failed == 0 && view.NotRun == 0 {
		return nil
	}
	done := view.Total - view.Failed - view.NotRun
	return apiErr(fmt.Errorf("batch incomplete: %d of %d rows did not complete (%d failed, %d not run); %d completed", view.Failed+view.NotRun, view.Total, view.Failed, view.NotRun, done))
}
