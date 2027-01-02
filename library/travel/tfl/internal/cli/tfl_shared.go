// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/travel/tfl/internal/client"
)

// defaultRailModes is the set of TfL rail-like modes the status commands cover
// when --modes is not given.
const defaultRailModes = "tube,dlr,overground,elizabeth-line,tram"

// goodServiceSeverity is TfL's statusSeverity code for "Good Service".
const goodServiceSeverity = 10

// serviceClosedSeverity is TfL's code for "Service Closed" (normal overnight
// closure). It is reported but not counted as a disruption episode.
const serviceClosedSeverity = 20

// severityRank maps a TfL statusSeverity code (see /Line/Meta/Severity) onto
// a "lower is worse" scale where 10 means fine. Codes 0-9 already follow that
// order; codes above 10 do not (11 Part Closed, 16 Not Running, 18 No Issues,
// 19 Information, 20 Service Closed), so they are remapped here.
func severityRank(code int) int {
	switch {
	case code >= 0 && code <= 10:
		return code
	case code == 18 || code == 19:
		return goodServiceSeverity
	case code == 16:
		return 2
	case code == serviceClosedSeverity:
		return 4
	case code == 11:
		return 5
	default: // 12 Exit Only, 13 No Step Free Access, 14, 15 Diverted, 17 Issues Reported
		return 9
	}
}

// isDisruptedSeverity reports whether a severity code means anything other
// than normal service.
func isDisruptedSeverity(code int) bool {
	return severityRank(code) < goodServiceSeverity
}

// snapshotTimeLayout is a fixed-width UTC layout so stored timestamps sort
// correctly as strings (RFC3339Nano drops trailing zeros).
const snapshotTimeLayout = "2006-01-02T15:04:05.000000000Z"

type tflLineStatusRaw struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	ModeName     string `json:"modeName"`
	LineStatuses []struct {
		StatusSeverity            int    `json:"statusSeverity"`
		StatusSeverityDescription string `json:"statusSeverityDescription"`
		Reason                    string `json:"reason"`
	} `json:"lineStatuses"`
}

// lineStatus is the compact, agent-shaped view of one line's current status.
type lineStatus struct {
	LineID   string `json:"line_id"`
	Name     string `json:"name"`
	Mode     string `json:"mode"`
	Severity int    `json:"severity"`
	Status   string `json:"status"`
	Reason   string `json:"reason,omitempty"`
}

// normalizeModes trims, lowercases and de-duplicates a comma-separated mode list.
func normalizeModes(raw string) string {
	if strings.TrimSpace(raw) == "" {
		raw = defaultRailModes
	}
	seen := map[string]bool{}
	out := make([]string, 0)
	for _, m := range strings.Split(raw, ",") {
		m = strings.ToLower(strings.TrimSpace(m))
		if m == "" || seen[m] {
			continue
		}
		seen[m] = true
		out = append(out, m)
	}
	return strings.Join(out, ",")
}

// parseLineStatuses collapses TfL's nested lineStatuses into one row per line,
// keeping the worst (lowest severity code) status when a line reports several.
func parseLineStatuses(data json.RawMessage) ([]lineStatus, error) {
	var raw []tflLineStatusRaw
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("parsing line status: %w", err)
	}
	out := make([]lineStatus, 0, len(raw))
	for _, l := range raw {
		row := lineStatus{LineID: l.ID, Name: l.Name, Mode: l.ModeName, Severity: goodServiceSeverity, Status: "Good Service"}
		for i, s := range l.LineStatuses {
			if i == 0 || severityRank(s.StatusSeverity) < severityRank(row.Severity) {
				row.Severity = s.StatusSeverity
				row.Status = s.StatusSeverityDescription
				row.Reason = cleanReason(s.Reason)
			}
		}
		out = append(out, row)
	}
	return out, nil
}

var spaceRun = regexp.MustCompile(`\s+`)

func cleanReason(s string) string {
	return strings.TrimSpace(spaceRun.ReplaceAllString(s, " "))
}

// fetchLineStatusByMode calls /Line/Mode/{modes}/Status.
func fetchLineStatusByMode(ctx context.Context, c *client.Client, modes string) ([]lineStatus, error) {
	data, err := c.GetNoCache(ctx, "/Line/Mode/"+url.PathEscape(modes)+"/Status", nil)
	if err != nil {
		return nil, err
	}
	return parseLineStatuses(data)
}

// fetchLineStatusByIDs calls /Line/{ids}/Status.
func fetchLineStatusByIDs(ctx context.Context, c *client.Client, ids []string) ([]lineStatus, error) {
	if len(ids) == 0 {
		return []lineStatus{}, nil
	}
	data, err := c.GetNoCache(ctx, "/Line/"+url.PathEscape(strings.Join(ids, ","))+"/Status", nil)
	if err != nil {
		return nil, err
	}
	return parseLineStatuses(data)
}

// stopMatch is one StopPoint/Search hit.
type stopMatch struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Modes []string `json:"modes"`
	Lat   float64  `json:"lat"`
	Lon   float64  `json:"lon"`
}

var naptanLike = regexp.MustCompile(`^(?i)(940G|910G|490|HUB|9400|BikePoints_)[A-Z0-9_]+$`)

// looksLikeStopID reports whether s is already a TfL stop identifier.
func looksLikeStopID(s string) bool {
	return naptanLike.MatchString(strings.TrimSpace(s))
}

// searchStops resolves a free-text stop name via /StopPoint/Search/{query}.
func searchStops(ctx context.Context, c *client.Client, query, modes string) ([]stopMatch, error) {
	if q := strings.TrimSpace(query); q == "." || q == ".." {
		return []stopMatch{}, nil
	}
	params := map[string]string{}
	if modes != "" {
		params["modes"] = modes
	}
	data, err := c.Get(ctx, "/StopPoint/Search/"+url.PathEscape(query), params)
	if err != nil {
		return nil, err
	}
	var resp struct {
		Matches []stopMatch `json:"matches"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("parsing stop search: %w", err)
	}
	if resp.Matches == nil {
		resp.Matches = []stopMatch{}
	}
	return resp.Matches, nil
}

// expandHub returns the child station ids of a HUB stop point that carry
// arrivals (metro and rail stations). Non-hub ids are returned unchanged.
func expandHub(ctx context.Context, c *client.Client, id string) ([]string, error) {
	if !strings.HasPrefix(strings.ToUpper(id), "HUB") {
		return []string{id}, nil
	}
	data, err := c.Get(ctx, "/StopPoint/"+url.PathEscape(id), nil)
	if err != nil {
		return nil, err
	}
	var hub struct {
		Children []struct {
			NaptanID string `json:"naptanId"`
			StopType string `json:"stopType"`
		} `json:"children"`
	}
	if err := json.Unmarshal(data, &hub); err != nil {
		return nil, fmt.Errorf("parsing hub %s: %w", id, err)
	}
	out := make([]string, 0)
	for _, ch := range hub.Children {
		switch ch.StopType {
		case "NaptanMetroStation", "NaptanRailStation":
			out = append(out, ch.NaptanID)
		}
	}
	sort.Strings(out)
	return out, nil
}

// bikePoint is the flattened view of a Santander Cycles dock.
type bikePoint struct {
	ID            string  `json:"id"`
	Name          string  `json:"name"`
	Lat           float64 `json:"lat"`
	Lon           float64 `json:"lon"`
	Bikes         int     `json:"bikes"`
	StandardBikes int     `json:"standard_bikes"`
	EBikes        int     `json:"ebikes"`
	EmptyDocks    int     `json:"empty_docks"`
	Docks         int     `json:"docks"`
	DistanceM     int     `json:"distance_m"`
}

// parseBikePoints flattens BikePoint additionalProperties into counts.
func parseBikePoints(data json.RawMessage) ([]bikePoint, error) {
	var raw []struct {
		ID         string  `json:"id"`
		CommonName string  `json:"commonName"`
		Lat        float64 `json:"lat"`
		Lon        float64 `json:"lon"`
		Props      []struct {
			Key   string `json:"key"`
			Value string `json:"value"`
		} `json:"additionalProperties"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("parsing bike points: %w", err)
	}
	out := make([]bikePoint, 0, len(raw))
	for _, r := range raw {
		bp := bikePoint{ID: r.ID, Name: r.CommonName, Lat: r.Lat, Lon: r.Lon}
		usable := true
		for _, p := range r.Props {
			switch p.Key {
			case "Installed":
				if !strings.EqualFold(strings.TrimSpace(p.Value), "true") {
					usable = false
				}
			case "Locked":
				if strings.EqualFold(strings.TrimSpace(p.Value), "true") {
					usable = false
				}
			}
			n, err := strconv.Atoi(strings.TrimSpace(p.Value))
			if err != nil {
				continue
			}
			switch p.Key {
			case "NbBikes":
				bp.Bikes = n
			case "NbStandardBikes":
				bp.StandardBikes = n
			case "NbEBikes":
				bp.EBikes = n
			case "NbEmptyDocks":
				bp.EmptyDocks = n
			case "NbDocks":
				bp.Docks = n
			}
		}
		if !usable {
			continue
		}
		out = append(out, bp)
	}
	return out, nil
}

// haversineMeters returns the great-circle distance between two points.
func haversineMeters(lat1, lon1, lat2, lon2 float64) float64 {
	const r = 6371000.0
	toRad := func(d float64) float64 { return d * math.Pi / 180 }
	dLat := toRad(lat2 - lat1)
	dLon := toRad(lon2 - lon1)
	a := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Cos(toRad(lat1))*math.Cos(toRad(lat2))*math.Sin(dLon/2)*math.Sin(dLon/2)
	return 2 * r * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
}

var latLonPattern = regexp.MustCompile(`^\s*(-?\d+(?:\.\d+)?)\s*,\s*(-?\d+(?:\.\d+)?)\s*$`)

// parseLatLon parses "lat,lon" and rejects values outside valid ranges.
func parseLatLon(s string) (float64, float64, bool) {
	m := latLonPattern.FindStringSubmatch(s)
	if m == nil {
		return 0, 0, false
	}
	lat, err1 := strconv.ParseFloat(m[1], 64)
	lon, err2 := strconv.ParseFloat(m[2], 64)
	if err1 != nil || err2 != nil || lat < -90 || lat > 90 || lon < -180 || lon > 180 {
		return 0, 0, false
	}
	return lat, lon, true
}
