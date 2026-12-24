// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

type nearView struct {
	DatasetID string         `json:"dataset_id"`
	GeoField  string         `json:"geo_field"`
	Center    map[string]any `json:"center"`
	Radius    string         `json:"radius"`
	Where     string         `json:"where"`
	// NearestFirst is false for geo_shape columns: the API's distance()
	// ordering only accepts geo_point fields.
	NearestFirst bool              `json:"nearest_first"`
	TotalCount   int64             `json:"total_count"`
	Records      []json.RawMessage `json:"records"`
}

var radiusRe = regexp.MustCompile(`^\d+(\.\d+)?(m|km|mi|yd|ft)$`)

// pickGeoField returns the dataset's geo_point_2d field, else its first
// geo_shape field. explicit overrides detection but must exist.
func pickGeoField(fields []odsField, explicit string) (string, error) {
	if explicit != "" {
		for _, f := range fields {
			if strings.EqualFold(f.Name, explicit) {
				if !isGeoType(f.Type) {
					return "", fmt.Errorf("field %q has type %s, not geo_point_2d or geo_shape", f.Name, f.Type)
				}
				return f.Name, nil
			}
		}
		return "", fmt.Errorf("field %q not found in dataset schema", explicit)
	}
	for _, t := range []string{"geo_point_2d", "geo_shape"} {
		for _, f := range fields {
			if f.Type == t {
				return f.Name, nil
			}
		}
	}
	return "", fmt.Errorf("dataset has no geo_point_2d or geo_shape field")
}

func newNovelNearCmd(flags *rootFlags) *cobra.Command {
	var lat, lon float64
	var radius, geoField, selectClause, where string
	var limit int

	cmd := &cobra.Command{
		Use:   "near [dataset_id]",
		Short: "Records within a radius of a point, nearest first on point columns, with the geo column detected from the schema",
		Long: "Find the dataset's geo_point_2d (or geo_shape) column, then query records inside the radius with " +
			"within_distance and sort them by distance. Pass --geo-field when a dataset has several geo columns. " +
			"Distance sorting needs a geo_point_2d column; on a geo_shape column the radius filter still applies but " +
			"results come back unordered and the output reports nearest_first=false.",
		Example: strings.Trim(`
  opendatasoft-pp-cli near geonames-all-cities-with-a-population-1000 --lat 48.85 --lon 2.35 --radius 20km --agent
  opendatasoft-pp-cli near geonames-all-cities-with-a-population-1000 --lat 40.71 --lon -74.0 --radius 5km --select name,population`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "dataset_id=geonames-all-cities-with-a-population-1000;--lat=48.85;--lon=2.35;--radius=20km;--limit=5",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "near")
			}
			if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("dataset_id is required"))
			}
			if !cmd.Flags().Changed("lat") || !cmd.Flags().Changed("lon") {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("--lat and --lon are required"))
			}
			if math.IsNaN(lat) || math.IsNaN(lon) || lat < -90 || lat > 90 || lon < -180 || lon > 180 {
				return usageErr(fmt.Errorf("--lat must be within [-90,90] and --lon within [-180,180]"))
			}
			if !radiusRe.MatchString(radius) {
				return usageErr(fmt.Errorf("--radius must look like 500m, 2km, or 1mi (got %q)", radius))
			}
			if limit <= 0 || limit > 100 {
				return usageErr(fmt.Errorf("--limit must be between 1 and 100"))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ds, err := fetchODSDataset(ctx, c, args[0])
			if err != nil {
				return err
			}
			field, err := pickGeoField(ds.Fields, geoField)
			if err != nil {
				return usageErr(fmt.Errorf("%s: %w", ds.DatasetID, err))
			}
			point := fmt.Sprintf("geom'POINT(%s %s)'", strconv.FormatFloat(lon, 'f', -1, 64), strconv.FormatFloat(lat, 'f', -1, 64))
			geoWhere := fmt.Sprintf("within_distance(%s, %s, %s)", odsqlIdent(field), point, radius)
			fullWhere := geoWhere
			if strings.TrimSpace(where) != "" {
				fullWhere = "(" + geoWhere + ") and (" + where + ")"
			}
			params := map[string]string{
				"where": fullWhere,
				"limit": strconv.Itoa(limit),
			}
			orderBy := nearOrderBy(fieldTypeOf(ds.Fields, field), field, point)
			if orderBy != "" {
				params["order_by"] = orderBy
			} else {
				fmt.Fprintf(cmd.ErrOrStderr(), "note: %s is a geo_shape column; the API can filter it by radius but cannot sort it by distance, so results are not nearest-first\n", field)
			}
			if strings.TrimSpace(selectClause) != "" {
				params["select"] = selectClause
			}
			data, err := c.Get(ctx, datasetPath(args[0])+"/records", params)
			if err != nil {
				if odsErr, ok := parseODSError(err); ok && odsErr.ErrorCode == "ODSQLError" {
					return usageErr(fmt.Errorf("%s (validate clauses with 'opendatasoft-pp-cli check %s')", odsErr.Message, args[0]))
				}
				return classifyAPIErrorOnly(err)
			}
			var page struct {
				TotalCount int64             `json:"total_count"`
				Results    []json.RawMessage `json:"results"`
			}
			if err := json.Unmarshal(data, &page); err != nil {
				return fmt.Errorf("decoding records: %w", err)
			}
			view := nearView{
				DatasetID: ds.DatasetID, GeoField: field, Radius: radius, Where: fullWhere,
				Center: map[string]any{"lat": lat, "lon": lon}, TotalCount: page.TotalCount,
				Records: page.Results, NearestFirst: orderBy != "",
			}
			if view.Records == nil {
				view.Records = make([]json.RawMessage, 0)
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			w := cmd.OutOrStdout()
			fmt.Fprintf(w, "%d records within %s of (%v, %v) using %s (showing %d)\n", view.TotalCount, radius, lat, lon, field, len(view.Records))
			if len(view.Records) == 0 {
				return nil
			}
			items := make([]map[string]any, 0, len(view.Records))
			for _, r := range view.Records {
				var m map[string]any
				if json.Unmarshal(r, &m) == nil {
					items = append(items, m)
				}
			}
			return printAutoTable(w, items)
		},
	}
	cmd.Flags().Float64Var(&lat, "lat", 0, "Latitude of the center point, e.g. 48.85")
	cmd.Flags().Float64Var(&lon, "lon", 0, "Longitude of the center point, e.g. 2.35")
	cmd.Flags().StringVar(&radius, "radius", "1km", "Search radius with unit: m, km, mi, yd, or ft")
	cmd.Flags().StringVar(&geoField, "geo-field", "", "Geo column to use when the dataset has several (default: auto-detect)")
	cmd.Flags().StringVar(&selectClause, "select", "", "ODSQL select clause for returned columns, e.g. name,population")
	cmd.Flags().StringVar(&where, "where", "", "Extra ODSQL filter combined with the radius filter")
	cmd.Flags().IntVar(&limit, "limit", 20, "Maximum records to return (1-100)")
	return cmd
}

func fieldTypeOf(fields []odsField, name string) string {
	for _, f := range fields {
		if f.Name == name {
			return f.Type
		}
	}
	return ""
}

// nearOrderBy returns the ODSQL order_by for nearest-first results, or ""
// when the column type cannot be ordered by distance (geo_shape).
func nearOrderBy(fieldType, field, point string) string {
	if fieldType != "geo_point_2d" {
		return ""
	}
	return fmt.Sprintf("distance(%s, %s)", odsqlIdent(field), point)
}
