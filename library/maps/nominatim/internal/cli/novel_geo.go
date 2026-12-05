// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/maps/nominatim/internal/client"
)

// geoPlace is the subset of a Nominatim jsonv2 result the novel commands use.
type geoPlace struct {
	PlaceID     int64             `json:"place_id"`
	OSMType     string            `json:"osm_type"`
	OSMID       int64             `json:"osm_id"`
	Lat         string            `json:"lat"`
	Lon         string            `json:"lon"`
	Category    string            `json:"category"`
	Type        string            `json:"type"`
	PlaceRank   int               `json:"place_rank"`
	Importance  float64           `json:"importance"`
	Name        string            `json:"name"`
	DisplayName string            `json:"display_name"`
	Address     map[string]string `json:"address,omitempty"`
	BoundingBox []string          `json:"boundingbox,omitempty"`
}

func (p geoPlace) latLon() (float64, float64, error) {
	lat, err := strconv.ParseFloat(p.Lat, 64)
	if err != nil {
		return 0, 0, fmt.Errorf("parsing lat %q: %w", p.Lat, err)
	}
	lon, err := strconv.ParseFloat(p.Lon, 64)
	if err != nil {
		return 0, 0, fmt.Errorf("parsing lon %q: %w", p.Lon, err)
	}
	return lat, lon, nil
}

// osmKey is the stable cross-server identity of an OSM object, e.g. "W5013364".
// place_id is local to one Nominatim instance and must not be compared across servers.
func (p geoPlace) osmKey() string {
	if p.OSMType == "" {
		return ""
	}
	return strings.ToUpper(p.OSMType[:1]) + strconv.FormatInt(p.OSMID, 10)
}

// searchPlaces runs one /search request (cache-first, rate limited by the client).
func searchPlaces(ctx context.Context, c *client.Client, query string, limit int, extra map[string]string) ([]geoPlace, error) {
	params := map[string]string{
		"q":              query,
		"format":         "jsonv2",
		"limit":          strconv.Itoa(limit),
		"addressdetails": "1",
	}
	for k, v := range extra {
		if v != "" {
			params[k] = v
		}
	}
	raw, err := c.Get(ctx, "/search", params)
	if err != nil {
		return nil, err
	}
	var places []geoPlace
	if err := json.Unmarshal(raw, &places); err != nil {
		return nil, fmt.Errorf("decoding /search response: %w", err)
	}
	return places, nil
}

// reversePlace runs one /reverse request at the given zoom.
func reversePlace(ctx context.Context, c *client.Client, lat, lon float64, zoom int) (*geoPlace, error) {
	params := map[string]string{
		"lat":            strconv.FormatFloat(lat, 'f', -1, 64),
		"lon":            strconv.FormatFloat(lon, 'f', -1, 64),
		"format":         "jsonv2",
		"zoom":           strconv.Itoa(zoom),
		"addressdetails": "1",
	}
	raw, err := c.Get(ctx, "/reverse", params)
	if err != nil {
		return nil, err
	}
	var probe map[string]any
	if err := json.Unmarshal(raw, &probe); err == nil {
		if msg, ok := probe["error"]; ok {
			return nil, notFoundErr(fmt.Errorf("no place found at %s,%s: %v", params["lat"], params["lon"], msg))
		}
	}
	var p geoPlace
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, fmt.Errorf("decoding /reverse response: %w", err)
	}
	return &p, nil
}

var (
	decimalPairRe = regexp.MustCompile(`^\s*([+-]?\d+(?:\.\d+)?)\s*[,;\s]\s*([+-]?\d+(?:\.\d+)?)\s*$`)
	dmsPartRe     = regexp.MustCompile(`(\d+(?:\.\d+)?)\s*°\s*(?:(\d+(?:\.\d+)?)\s*['′]\s*)?(?:(\d+(?:\.\d+)?)\s*(?:"|″|'')\s*)?([NSEWnsew])`)
)

// parseCoordinate accepts "45.52,-122.68", "45.52 -122.68" and DMS such as
// 45°31'N 122°40'W. It returns ok=false when the text is not a coordinate,
// so callers can treat it as a place query instead.
func parseCoordinate(s string) (lat, lon float64, ok bool, err error) {
	if m := decimalPairRe.FindStringSubmatch(s); m != nil {
		lat, _ = strconv.ParseFloat(m[1], 64)
		lon, _ = strconv.ParseFloat(m[2], 64)
		if err := validateLatLon(lat, lon); err != nil {
			return 0, 0, true, err
		}
		return lat, lon, true, nil
	}
	parts := dmsPartRe.FindAllStringSubmatch(s, -1)
	if len(parts) == 2 {
		var gotLat, gotLon bool
		for _, m := range parts {
			deg, _ := strconv.ParseFloat(m[1], 64)
			minutes, _ := strconv.ParseFloat(orZero(m[2]), 64)
			seconds, _ := strconv.ParseFloat(orZero(m[3]), 64)
			v := deg + minutes/60 + seconds/3600
			switch strings.ToUpper(m[4]) {
			case "N":
				lat, gotLat = v, true
			case "S":
				lat, gotLat = -v, true
			case "E":
				lon, gotLon = v, true
			case "W":
				lon, gotLon = -v, true
			}
		}
		if gotLat && gotLon {
			if err := validateLatLon(lat, lon); err != nil {
				return 0, 0, true, err
			}
			return lat, lon, true, nil
		}
	}
	return 0, 0, false, nil
}

func orZero(s string) string {
	if s == "" {
		return "0"
	}
	return s
}

func validateLatLon(lat, lon float64) error {
	if math.IsNaN(lat) || math.IsInf(lat, 0) || math.IsNaN(lon) || math.IsInf(lon, 0) {
		return fmt.Errorf("latitude and longitude must be finite numbers")
	}
	if lat < -90 || lat > 90 {
		return fmt.Errorf("latitude %g is out of range (-90 to 90)", lat)
	}
	if lon < -180 || lon > 180 {
		return fmt.Errorf("longitude %g is out of range (-180 to 180)", lon)
	}
	return nil
}

const earthRadiusMeters = 6371008.8

// haversineMeters returns the great-circle distance between two WGS84 points.
func haversineMeters(lat1, lon1, lat2, lon2 float64) float64 {
	rad := math.Pi / 180
	dLat := (lat2 - lat1) * rad
	dLon := (lon2 - lon1) * rad
	a := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Cos(lat1*rad)*math.Cos(lat2*rad)*math.Sin(dLon/2)*math.Sin(dLon/2)
	return 2 * earthRadiusMeters * math.Asin(math.Min(1, math.Sqrt(a)))
}

// initialBearing returns the initial compass bearing in degrees (0-360) from point 1 to point 2.
func initialBearing(lat1, lon1, lat2, lon2 float64) float64 {
	rad := math.Pi / 180
	y := math.Sin((lon2-lon1)*rad) * math.Cos(lat2*rad)
	x := math.Cos(lat1*rad)*math.Sin(lat2*rad) - math.Sin(lat1*rad)*math.Cos(lat2*rad)*math.Cos((lon2-lon1)*rad)
	return math.Mod(math.Atan2(y, x)/rad+360, 360)
}

func compassPoint(bearing float64) string {
	points := []string{"N", "NNE", "NE", "ENE", "E", "ESE", "SE", "SSE", "S", "SSW", "SW", "WSW", "W", "WNW", "NW", "NNW"}
	return points[int(math.Round(bearing/22.5))%16]
}

func roundTo(v float64, places int) float64 {
	p := math.Pow(10, float64(places))
	return math.Round(v*p) / p
}

// placeCoordinateKeys stay in --agent/--compact place output: a geocoding
// result without its coordinates is useless to an agent.
var placeCoordinateKeys = []string{"lat", "lon", "centroid", "boundingbox"}

// deliverBeforeFailure flushes a buffered --deliver report before a command
// returns a non-success exit. Execute only delivers on success, so reports
// that end in a threshold exit (partial batch, stale data) would be lost.
func deliverBeforeFailure(flags *rootFlags) error {
	if flags == nil || flags.deliverBuf == nil {
		return nil
	}
	if err := deliverCapturedOutput(flags); err != nil {
		return err
	}
	flags.deliverBuf = nil
	return nil
}

// LocalDataDisabled reports whether the operator set NOMINATIM_NO_LOCAL_DATA=1.
// The MCP server builds its own client and must honor the same switch.
func LocalDataDisabled() bool { return localDataDisabled() }
