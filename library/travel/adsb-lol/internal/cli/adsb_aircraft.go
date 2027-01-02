// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written helpers shared by the adsb.lol novel commands.

package cli

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// adsbAircraft is the subset of a readsb/v2 aircraft record the novel commands use.
type adsbAircraft struct {
	Hex       string   `json:"hex"`
	Flight    string   `json:"flight,omitempty"`
	Reg       string   `json:"r,omitempty"`
	Type      string   `json:"t,omitempty"`
	Desc      string   `json:"desc,omitempty"`
	AltBaro   any      `json:"alt_baro,omitempty"`
	GS        *float64 `json:"gs,omitempty"`
	Track     *float64 `json:"track,omitempty"`
	Squawk    string   `json:"squawk,omitempty"`
	Emergency string   `json:"emergency,omitempty"`
	Lat       *float64 `json:"lat,omitempty"`
	Lon       *float64 `json:"lon,omitempty"`
	DBFlags   int      `json:"dbFlags,omitempty"`
	Seen      *float64 `json:"seen,omitempty"`
	Dst       *float64 `json:"dst,omitempty"`
	Dir       *float64 `json:"dir,omitempty"`
}

type adsbV2Response struct {
	AC    []adsbAircraft `json:"ac"`
	Total int            `json:"total"`
	Now   int64          `json:"now"`
	Msg   string         `json:"msg"`
}

func parseAdsbV2(data json.RawMessage) (adsbV2Response, error) {
	var out adsbV2Response
	if err := json.Unmarshal(data, &out); err != nil {
		return out, fmt.Errorf("decoding adsb.lol response: %w", err)
	}
	if out.AC == nil {
		out.AC = []adsbAircraft{}
	}
	for i := range out.AC {
		a := &out.AC[i]
		a.Hex = cleanRemote(a.Hex)
		a.Flight = cleanRemote(a.Flight)
		a.Reg = cleanRemote(a.Reg)
		a.Type = cleanRemote(a.Type)
		a.Desc = cleanRemote(a.Desc)
		a.Squawk = cleanRemote(a.Squawk)
		a.Emergency = cleanRemote(a.Emergency)
		if s, ok := a.AltBaro.(string); ok {
			a.AltBaro = cleanRemote(s)
		}
	}
	return out, nil
}

// cleanRemote trims padding and drops control characters (including ESC) from
// strings that come from the network, so they cannot inject terminal escapes.
func cleanRemote(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == unicode.ReplacementChar {
			return -1
		}
		return r
	}, s)
	return strings.TrimSpace(s)
}

// dbFlag bits documented by adsb.lol: 1 military, 2 interesting, 4 PIA, 8 LADD.
func decodeDBFlags(flags int) []string {
	out := make([]string, 0, 4)
	if flags&1 != 0 {
		out = append(out, "military")
	}
	if flags&2 != 0 {
		out = append(out, "interesting")
	}
	if flags&4 != 0 {
		out = append(out, "pia")
	}
	if flags&8 != 0 {
		out = append(out, "ladd")
	}
	return out
}

// squawkMeaning maps the three emergency transponder codes to their meaning.
func squawkMeaning(code string) string {
	switch code {
	case "7500":
		return "unlawful interference (hijack)"
	case "7600":
		return "radio failure"
	case "7700":
		return "general emergency"
	}
	return ""
}

// haversineNM returns the great-circle distance in nautical miles.
func haversineNM(lat1, lon1, lat2, lon2 float64) float64 {
	const earthRadiusNM = 3440.065
	rad := math.Pi / 180
	dLat := (lat2 - lat1) * rad
	dLon := (lon2 - lon1) * rad
	a := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Cos(lat1*rad)*math.Cos(lat2*rad)*math.Sin(dLon/2)*math.Sin(dLon/2)
	return 2 * earthRadiusNM * math.Asin(math.Min(1, math.Sqrt(a)))
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }

// tableTime renders an RFC3339 timestamp for human tables, keeping the time of
// day (the generic table formatter trims ISO timestamps to the date).
func tableTime(s string) string {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return s
	}
	return t.UTC().Format("2006-01-02 15:04Z")
}

// altitudeFeet returns the barometric altitude and whether the aircraft reports
// being on the ground ("ground" in readsb output).
func altitudeFeet(v any) (float64, bool, bool) {
	switch t := v.(type) {
	case float64:
		return t, false, true
	case string:
		if strings.EqualFold(t, "ground") {
			return 0, true, true
		}
		if f, err := strconv.ParseFloat(t, 64); err == nil {
			return f, false, true
		}
	}
	return 0, false, false
}

func validLatLon(lat, lon float64) error {
	if math.IsNaN(lat) || lat < -90 || lat > 90 {
		return fmt.Errorf("--lat must be between -90 and 90, got %v", lat)
	}
	if math.IsNaN(lon) || lon < -180 || lon > 180 {
		return fmt.Errorf("--lon must be between -180 and 180, got %v", lon)
	}
	return nil
}

func validRadius(r int) error {
	if r < 1 || r > 250 {
		return fmt.Errorf("--radius must be between 1 and 250 nm, got %d", r)
	}
	return nil
}

func isHexID(s string) bool {
	if len(s) != 6 {
		return false
	}
	for _, r := range strings.ToLower(s) {
		if !strings.ContainsRune("0123456789abcdef", r) {
			return false
		}
	}
	return true
}

// pointPath formats a /v2/point style path with float coordinates so negative
// longitudes and latitudes are passed through intact.
func pointPath(prefix string, lat, lon float64, radius int) string {
	return fmt.Sprintf("/v2/%s/%s/%s/%d", prefix,
		strconv.FormatFloat(lat, 'f', -1, 64), strconv.FormatFloat(lon, 'f', -1, 64), radius)
}
