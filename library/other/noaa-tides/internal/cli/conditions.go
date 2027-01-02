// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-authored novel command: one-call snapshot of the latest station readings.
// pp:data-source live

package cli

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/other/noaa-tides/internal/client"
)

type conditionsReading struct {
	T     string `json:"t"`
	Value string `json:"value"`
	Gust  string `json:"gust,omitempty"`
	Dir   string `json:"direction,omitempty"`
	DirTo string `json:"direction_compass,omitempty"`
}

type conditionsResult struct {
	Station     string                       `json:"station"`
	Name        string                       `json:"name,omitempty"`
	Datum       string                       `json:"datum"`
	Units       string                       `json:"units"`
	TimeZone    string                       `json:"time_zone"`
	Readings    map[string]conditionsReading `json:"readings"`
	Predicted   *conditionsReading           `json:"predicted_water_level,omitempty"`
	Residual    *float64                     `json:"residual,omitempty"`
	Unavailable map[string]string            `json:"unavailable,omitempty"`
	Failed      map[string]string            `json:"failed,omitempty"`
}

var conditionsProducts = []string{"water_level", "wind", "air_temperature", "water_temperature", "air_pressure"}

func newNovelConditionsCmd(flags *rootFlags) *cobra.Command {
	var datum, units, timeZone string

	cmd := &cobra.Command{
		Use:   "conditions <station>",
		Short: "Latest water level, prediction, residual, wind, air and water temperature, and pressure at a station in one object.",
		Long: strings.Trim(`
Fetch the latest water level, wind, air temperature, water temperature and
barometric pressure for a station in parallel, plus the tide prediction at the
water level's timestamp and the residual (observed - predicted). Products the
station does not measure are listed under "unavailable" instead of failing.

Use this command for the latest readings at one station now. Do NOT use it for
residuals over a time range; use 'surge' instead.`, "\n"),
		Example: strings.Trim(`
  noaa-tides-pp-cli conditions 9414290 --agent
  noaa-tides-pp-cli conditions 8518750 --units metric`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":       "true",
			"pp:data-source":      "live",
			"pp:happy-args":       "station=9414290",
			"pp:typed-exit-codes": "0,3",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("<station> is required (e.g. 9414290)")))
			}
			if err := checkStationID(args[0]); err != nil {
				return dryRunValidationErr(cmd, flags, err)
			}
			if err := checkDatum(datum); err != nil {
				return dryRunValidationErr(cmd, flags, err)
			}
			if err := checkUnits(units); err != nil {
				return dryRunValidationErr(cmd, flags, err)
			}
			if err := checkTimeZone(timeZone); err != nil {
				return dryRunValidationErr(cmd, flags, err)
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "conditions")
			}
			station := args[0]
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			res := conditionsResult{Station: station, Datum: datum, Units: units, TimeZone: timeZone,
				Readings: map[string]conditionsReading{}, Unavailable: map[string]string{}, Failed: map[string]string{}}
			type outcome struct {
				product string
				rows    []noaaRow
				name    string
				err     error
			}
			results := make([]outcome, len(conditionsProducts))
			var wg sync.WaitGroup
			for i, product := range conditionsProducts {
				wg.Add(1)
				go func(i int, product string) {
					defer wg.Done()
					p := noaaParams(product, station)
					p["date"] = "latest"
					p["units"], p["time_zone"] = units, timeZone
					if product == "water_level" {
						p["datum"] = datum
					}
					rows, meta, err := fetchRows(ctx, c, p)
					name := ""
					if len(meta) > 0 {
						var m struct {
							Name string `json:"name"`
						}
						if jsonUnmarshalQuiet(meta, &m) {
							name = m.Name
						}
					}
					results[i] = outcome{product: product, rows: rows, name: name, err: err}
				}(i, product)
			}
			wg.Wait()
			var waterLevelTime string
			var hardErr error
			for _, o := range results {
				if o.err != nil && !isNoaaNoData(o.err) {
					// Timeouts, network errors, 5xx and 429 are real failures,
					// not "this station has no such sensor". Record them so
					// partial output still shows what failed, then exit
					// non-zero after printing.
					if hardErr == nil {
						hardErr = o.err
					}
					res.Failed[o.product] = o.err.Error()
					continue
				}
				if o.err != nil || len(o.rows) == 0 {
					reason := "no data"
					if o.err != nil {
						reason = o.err.Error()
					}
					res.Unavailable[o.product] = reason
					continue
				}
				if res.Name == "" {
					res.Name = o.name
				}
				r := o.rows[len(o.rows)-1]
				reading := conditionsReading{T: r.T, Value: r.V}
				if o.product == "wind" {
					reading = conditionsReading{T: r.T, Value: r.S, Gust: r.G, Dir: r.D, DirTo: r.Dr}
				}
				if o.product == "water_level" {
					waterLevelTime = r.T
				}
				res.Readings[o.product] = reading
			}
			if hardErr != nil && len(res.Readings) == 0 {
				return classifyAPIError(cmd.OutOrStdout(), hardErr, flags)
			}
			if len(res.Readings) == 0 {
				return classifyAPIError(cmd.OutOrStdout(), notFoundErr(fmt.Errorf("station %s returned no latest readings for any product", station)), flags)
			}
			if waterLevelTime != "" {
				if t, err := parseNoaaTime(waterLevelTime); err == nil {
					p := noaaParams("predictions", station)
					p["begin_date"] = t.Add(-6 * time.Minute).Format("20060102 15:04")
					p["end_date"] = t.Add(6 * time.Minute).Format("20060102 15:04")
					p["interval"] = "6"
					p["datum"], p["units"], p["time_zone"] = datum, units, timeZone
					if rows, _, err := fetchRows(ctx, c, p); err == nil {
						for _, r := range rows {
							if r.T == waterLevelTime {
								res.Predicted = &conditionsReading{T: r.T, Value: r.V}
								obs, ok1 := parseValue(res.Readings["water_level"].Value)
								pred, ok2 := parseValue(r.V)
								if ok1 && ok2 {
									d := round3(obs - pred)
									res.Residual = &d
								}
							}
						}
					} else if isNoaaNoData(err) {
						res.Unavailable["predictions"] = err.Error()
					} else {
						res.Failed["predictions"] = err.Error()
						if hardErr == nil {
							hardErr = err
						}
					}
				}
			}
			if len(res.Unavailable) == 0 {
				res.Unavailable = nil
			}
			if len(res.Failed) == 0 {
				res.Failed = nil
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				w := cmd.OutOrStdout()
				fmt.Fprintf(w, "%s %s\n", sanitizeTerminal(station), sanitizeTerminal(res.Name))
				for _, product := range conditionsProducts {
					if r, ok := res.Readings[product]; ok {
						extra := ""
						if product == "wind" {
							extra = fmt.Sprintf(" gust %s from %s", sanitizeTerminal(r.Gust), sanitizeTerminal(r.DirTo))
						}
						fmt.Fprintf(w, "  %-18s %-10s at %s%s\n", product, sanitizeTerminal(r.Value), sanitizeTerminal(r.T), extra)
					}
				}
				if res.Residual != nil {
					fmt.Fprintf(w, "  %-18s %+.3f (predicted %s)\n", "residual", *res.Residual, sanitizeTerminal(res.Predicted.Value))
				}
				for _, line := range conditionsStatusLines(res) {
					fmt.Fprintln(w, line)
				}
				return conditionsExit(hardErr)
			}
			if err := flags.printJSON(cmd, res); err != nil {
				return err
			}
			return conditionsExit(hardErr)
		},
	}
	cmd.Flags().StringVar(&datum, "datum", "MLLW", "Vertical datum for water level (MLLW, MHHW, MSL, NAVD, STND)")
	cmd.Flags().StringVar(&units, "units", "english", "english or metric")
	cmd.Flags().StringVar(&timeZone, "time-zone", "lst_ldt", "gmt, lst or lst_ldt")
	return cmd
}

// isNoaaNoData reports whether err is NOAA saying the station has no data for
// a product (mapped to 404 by the client), as opposed to a transport or server
// failure.
func isNoaaNoData(err error) bool {
	var apiErr *client.APIError
	return errors.As(err, &apiErr) && apiErr.StatusCode == 404
}

// conditionsExit turns a transport or server failure on any requested
// component into a non-zero exit after the partial snapshot was printed.
// "Not offered at this station" is never passed here.
func conditionsExit(hardErr error) error {
	if hardErr == nil {
		return nil
	}
	return classifyAPIErrorOnly(fmt.Errorf("conditions incomplete: %w", hardErr))
}

// conditionsStatusLines explains every requested component that produced no
// reading in human output: "not offered" for NOAA no-data responses and
// "FAILED" for transport or server errors.
func conditionsStatusLines(res conditionsResult) []string {
	var lines []string
	for _, product := range append(append([]string{}, conditionsProducts...), "predictions") {
		if reason, ok := res.Failed[product]; ok {
			lines = append(lines, fmt.Sprintf("  %-18s FAILED: %s", product, sanitizeTerminal(reason)))
		} else if _, ok := res.Unavailable[product]; ok {
			lines = append(lines, fmt.Sprintf("  %-18s not offered at this station right now", product))
		}
	}
	return lines
}
