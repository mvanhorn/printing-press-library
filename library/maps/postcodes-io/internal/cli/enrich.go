// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"sync"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/maps/postcodes-io/internal/client"
)

const enrichDefaultFields = "latitude,longitude,admin_district,region"

func newNovelEnrichCmd(flags *rootFlags) *cobra.Command {
	var flagColumn string
	var flagFields string
	var flagPostcodes string
	var flagLatCol string
	var flagLonCol string

	cmd := &cobra.Command{
		Use:   "enrich [file.csv]",
		Short: "Add latitude, longitude, district, region or any postcode field as new columns to every row of a CSV",
		Long: strings.Trim(`
Add geography columns to every row of a CSV (or "-" for stdin). Postcodes are
looked up in bulk (100 per request) and results are appended in the original
row order, plus a pp_status column (ok, terminated, not_found, invalid). With --lat-col and
--lon-col the rows are reverse geocoded instead and the fields of the nearest
postcode within 2km are appended.

Default output is CSV; --json/--agent emit one JSON object per row.

Use this command to add geography columns to every row of a CSV. Do NOT use it
to count rows per area; use 'rollup' instead. Do NOT use it for a single ad-hoc
batch printed as JSON; use 'postcodes bulk' instead.`, "\n"),
		Example: strings.Trim(`
  postcodes-io-pp-cli enrich --postcodes "SW1A 2AA,EH1 2NG" --fields latitude,longitude,parliamentary_constituency_2024 --agent
  postcodes-io-pp-cli enrich customers.csv --column postcode --fields latitude,longitude,admin_district,region
  postcodes-io-pp-cli enrich stops.csv --lat-col lat --lon-col lon --fields postcode,admin_district`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "--postcodes=SW1A2AA,EH12NG",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "enrich")
			}
			if len(args) == 0 && flagPostcodes == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("pass a CSV file argument (or - for stdin) or --postcodes"))
			}
			if len(args) > 0 && flagPostcodes != "" {
				return usageErr(fmt.Errorf("pass either a CSV file or --postcodes, not both"))
			}
			if (flagLatCol == "") != (flagLonCol == "") {
				return usageErr(fmt.Errorf("--lat-col and --lon-col must be used together"))
			}
			fields := splitList(flagFields)
			if len(fields) == 0 {
				return usageErr(fmt.Errorf("--fields must name at least one result field"))
			}

			var header []string
			var rows [][]string
			if flagPostcodes != "" {
				header = []string{"postcode"}
				for _, p := range splitList(flagPostcodes) {
					rows = append(rows, []string{p})
				}
				flagColumn = "postcode"
			} else {
				table, err := readCSVTable(args[0])
				if err != nil {
					return err
				}
				if len(table) == 0 {
					return usageErr(fmt.Errorf("%s is empty", args[0]))
				}
				header, rows = table[0], table[1:]
				for i, row := range rows {
					if len(row) > len(header) {
						return usageErr(fmt.Errorf("%s row %d has %d cells but the header has %d; fix the CSV so every row fits the header", args[0], i+2, len(row), len(header)))
					}
				}
			}

			if columnIndex(header, "pp_status") >= 0 {
				return usageErr(fmt.Errorf("input already has a pp_status column; enrich appends its own pp_status, so rename or drop that column first"))
			}
			for _, f := range fields {
				if columnIndex(header, f) >= 0 || strings.EqualFold(f, "pp_status") {
					return usageErr(fmt.Errorf("field %q collides with an existing column; rename the column or drop it from --fields", f))
				}
			}

			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			records := make([]map[string]any, len(rows))
			statuses := make([]string, len(rows))

			if flagLatCol != "" {
				latIdx, lonIdx := columnIndex(header, flagLatCol), columnIndex(header, flagLonCol)
				if latIdx < 0 || lonIdx < 0 {
					return usageErr(fmt.Errorf("columns %q/%q not found in header %v", flagLatCol, flagLonCol, header))
				}
				if err := enrichReverse(cmd, c, rows, latIdx, lonIdx, records, statuses); err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
			} else {
				colIdx := columnIndex(header, flagColumn)
				if colIdx < 0 {
					return usageErr(fmt.Errorf("column %q not found in header %v; pass --column", flagColumn, header))
				}
				var queries []string
				for i, row := range rows {
					val := ""
					if colIdx < len(row) {
						val = strings.TrimSpace(row[colIdx])
					}
					if val == "" || !isWellFormedPostcode(val) {
						statuses[i] = "invalid"
						continue
					}
					queries = append(queries, val)
				}
				found, err := bulkLookup(ctx, c, queries)
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				var misses []int
				for i, row := range rows {
					if statuses[i] != "" {
						continue
					}
					rec := found[strings.TrimSpace(row[colIdx])]
					if rec == nil {
						statuses[i] = "not_found"
						misses = append(misses, i)
						continue
					}
					records[i], statuses[i] = rec, "ok"
				}
				// Distinguish retired postcodes from never-existed ones.
				termCache, err := lookupTerminated(ctx, c, misses, rows, colIdx)
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				for _, i := range misses {
					if termCache[compactPostcode(rows[i][colIdx])] {
						statuses[i] = "terminated"
					}
				}
			}

			outHeader := append(append([]string{}, header...), fields...)
			outHeader = append(outHeader, "pp_status")
			if flags.asJSON || flags.selectFields != "" || flags.compact {
				out := make([]map[string]any, 0, len(rows))
				for i, row := range rows {
					obj := map[string]any{}
					for j, h := range header {
						if j < len(row) {
							obj[h] = row[j]
						} else {
							obj[h] = ""
						}
					}
					for _, f := range fields {
						if records[i] == nil {
							obj[f] = nil
						} else {
							obj[f] = fieldValue(records[i], f)
						}
					}
					obj["pp_status"] = statuses[i]
					out = append(out, obj)
				}
				return printJSONFilteredKeep(cmd.OutOrStdout(), out, flags, outHeader...)
			}
			w := csv.NewWriter(cmd.OutOrStdout())
			if err := w.Write(outHeader); err != nil {
				return err
			}
			for i, row := range rows {
				line := make([]string, 0, len(outHeader))
				line = append(line, row...)
				for len(line) < len(header) {
					line = append(line, "")
				}
				for _, f := range fields {
					if records[i] == nil {
						line = append(line, "")
					} else {
						line = append(line, fieldString(records[i], f))
					}
				}
				line = append(line, statuses[i])
				if err := w.Write(line); err != nil {
					return err
				}
			}
			w.Flush()
			return w.Error()
		},
	}
	cmd.Flags().StringVar(&flagColumn, "column", "postcode", "CSV header of the column holding postcodes")
	cmd.Flags().StringVar(&flagFields, "fields", enrichDefaultFields, "Comma-separated postcode result fields to append (dotted paths like codes.admin_district work)")
	cmd.Flags().StringVar(&flagPostcodes, "postcodes", "", "Comma-separated postcodes to enrich instead of reading a CSV file")
	cmd.Flags().StringVar(&flagLatCol, "lat-col", "", "CSV header of a latitude column; reverse geocodes rows instead of reading postcodes")
	cmd.Flags().StringVar(&flagLonCol, "lon-col", "", "CSV header of a longitude column (use with --lat-col)")
	return cmd
}

// enrichReverse fills records by bulk reverse geocoding lat/lon columns
// through POST /postcodes {"geolocations": [...]}, 100 per request.
func enrichReverse(cmd *cobra.Command, c *client.Client, rows [][]string, latIdx, lonIdx int, records []map[string]any, statuses []string) error {
	type geo struct {
		row int
		lat float64
		lon float64
	}
	var geos []geo
	for i, row := range rows {
		if latIdx >= len(row) || lonIdx >= len(row) {
			statuses[i] = "invalid"
			continue
		}
		lat, errLat := strconv.ParseFloat(strings.TrimSpace(row[latIdx]), 64)
		lon, errLon := strconv.ParseFloat(strings.TrimSpace(row[lonIdx]), 64)
		if errLat != nil || errLon != nil || !validLatLon(lat, lon) {
			statuses[i] = "invalid"
			continue
		}
		geos = append(geos, geo{row: i, lat: lat, lon: lon})
	}
	for start := 0; start < len(geos); start += pcioBulkLimit {
		end := start + pcioBulkLimit
		if end > len(geos) {
			end = len(geos)
		}
		chunk := geos[start:end]
		body := make([]map[string]any, len(chunk))
		for i, g := range chunk {
			body[i] = map[string]any{"latitude": g.lat, "longitude": g.lon, "limit": 1, "radius": 2000}
		}
		data, _, err := c.PostQueryWithParams(cmd.Context(), "/postcodes", nil, map[string]any{"geolocations": body})
		if err != nil {
			return fmt.Errorf("bulk reverse geocode rows %d-%d: %w", start+1, end, err)
		}
		var env struct {
			Result []struct {
				Result []map[string]any `json:"result"`
			} `json:"result"`
		}
		if err := json.Unmarshal(data, &env); err != nil {
			return fmt.Errorf("decoding bulk reverse response: %w", err)
		}
		for i, g := range chunk {
			if i < len(env.Result) && len(env.Result[i].Result) > 0 {
				records[g.row], statuses[g.row] = env.Result[i].Result[0], "ok"
			} else {
				statuses[g.row] = "not_found"
			}
		}
	}
	return nil
}

// lookupTerminated checks each unique missed postcode against
// /terminated_postcodes with at most 4 requests in flight.
func lookupTerminated(ctx context.Context, c *client.Client, misses []int, rows [][]string, colIdx int) (map[string]bool, error) {
	var keys []string
	seen := map[string]bool{}
	for _, i := range misses {
		key := compactPostcode(rows[i][colIdx])
		if !seen[key] {
			seen[key] = true
			keys = append(keys, key)
		}
	}
	out := make(map[string]bool, len(keys))
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var mu sync.Mutex
	var firstErr error
	var wg sync.WaitGroup
	sem := make(chan struct{}, 4)
	for _, key := range keys {
		if ctx.Err() != nil {
			break
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(key string) {
			defer wg.Done()
			defer func() { <-sem }()
			_, notFound, err := getResult(ctx, c, "/terminated_postcodes/"+url.PathEscape(key), nil)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				if firstErr == nil {
					firstErr = err
					cancel()
				}
				return
			}
			out[key] = !notFound
		}(key)
	}
	wg.Wait()
	return out, firstErr
}
