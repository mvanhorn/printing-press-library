// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written helpers shared by the OSRM novel commands (closest, assign,
// tour, detour, directions).

package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/maps/osrm/internal/client"
	"github.com/mvanhorn/printing-press-library/library/maps/osrm/internal/cliutil"
)

// osrmCoord is one parsed lon,lat input point. Input keeps the text the user
// typed so output rows can be matched back to the command line.
type osrmCoord struct {
	Lon   float64
	Lat   float64
	Input string
}

// parseOSRMCoord parses "lon,lat" (OSRM order, longitude first).
func parseOSRMCoord(s string) (osrmCoord, error) {
	raw := strings.TrimSpace(s)
	parts := strings.Split(raw, ",")
	if len(parts) != 2 {
		return osrmCoord{}, fmt.Errorf("invalid coordinate %q: want lon,lat (e.g. 13.388860,52.517037)", s)
	}
	lon, err := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	if err != nil {
		return osrmCoord{}, fmt.Errorf("invalid longitude in %q: %v", s, err)
	}
	lat, err := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	if err != nil {
		return osrmCoord{}, fmt.Errorf("invalid latitude in %q: %v", s, err)
	}
	if math.IsNaN(lon) || math.IsInf(lon, 0) || lon < -180 || lon > 180 {
		return osrmCoord{}, fmt.Errorf("longitude %v in %q is out of range [-180,180]", lon, s)
	}
	if math.IsNaN(lat) || math.IsInf(lat, 0) || lat < -90 || lat > 90 {
		return osrmCoord{}, fmt.Errorf("latitude %v in %q is out of range [-90,90] (OSRM takes lon,lat; did you paste lat,lon?)", lat, s)
	}
	return osrmCoord{Lon: lon, Lat: lat, Input: raw}, nil
}

// parseOSRMCoords parses positional args or semicolon-separated lists.
func parseOSRMCoords(values []string) ([]osrmCoord, error) {
	out := make([]osrmCoord, 0, len(values))
	for _, v := range values {
		for _, part := range strings.Split(v, ";") {
			if strings.TrimSpace(part) == "" {
				continue
			}
			c, err := parseOSRMCoord(part)
			if err != nil {
				return nil, err
			}
			out = append(out, c)
		}
	}
	return out, nil
}

// String renders the coordinate in OSRM wire form.
func (c osrmCoord) String() string {
	return strconv.FormatFloat(c.Lon, 'f', -1, 64) + "," + strconv.FormatFloat(c.Lat, 'f', -1, 64)
}

func osrmCoordList(coords []osrmCoord) string {
	parts := make([]string, len(coords))
	for i, c := range coords {
		parts[i] = c.String()
	}
	return strings.Join(parts, ";")
}

func osrmIndexList(from, to int) string {
	parts := make([]string, 0, to-from)
	for i := from; i < to; i++ {
		parts = append(parts, strconv.Itoa(i))
	}
	return strings.Join(parts, ";")
}

// osrmCall runs one GET against /{service}/v1/{profile}/{coords} through the
// generated client (rate limiter, User-Agent, base URL config) and decodes the
// response. A non-"Ok" OSRM code becomes an error with the server message.
func osrmCall(cmd *cobra.Command, flags *rootFlags, service, profile string, coords []osrmCoord, params map[string]string, out any) error {
	c, err := flags.newClient()
	if err != nil {
		return err
	}
	if strings.TrimSpace(profile) == "" {
		profile = "driving"
	}
	path := "/" + service + "/v1/{profile}/{coordinates}"
	path = replacePathParam(path, "profile", profile)
	path = replacePathParam(path, "coordinates", osrmCoordList(coords))
	data, err := c.Get(cmd.Context(), path, params)
	if err != nil {
		// OSRM answers NoRoute, InvalidQuery, TooBig and friends with HTTP 400
		// and a JSON {code,message} body; surface those cleanly.
		var apiE *client.APIError
		if errors.As(err, &apiE) && apiE.StatusCode >= 400 && apiE.StatusCode < 500 {
			if code, msg, ok := osrmStatus([]byte(apiE.RawBody)); ok && code != "Ok" {
				return osrmCodeErr(service, code, msg)
			}
		}
		return classifyAPIError(cmd.OutOrStdout(), err, flags)
	}
	code, msg, ok := osrmStatus(data)
	if !ok {
		return apiErr(fmt.Errorf("decoding OSRM %s response: no status code in body", service))
	}
	if code != "Ok" {
		return osrmCodeErr(service, code, msg)
	}
	if err := json.Unmarshal(data, out); err != nil {
		return apiErr(fmt.Errorf("decoding OSRM %s response: %w", service, err))
	}
	return nil
}

// osrmStatus reads the top-level OSRM {code,message} pair from a body.
func osrmStatus(body []byte) (code, message string, ok bool) {
	var status struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(body, &status); err != nil || status.Code == "" {
		return "", "", false
	}
	return status.Code, status.Message, true
}

func osrmCodeErr(service, code, message string) error {
	msg := cleanRemoteText(message)
	if msg == "" {
		msg = "request failed"
	}
	return apiErr(fmt.Errorf("OSRM %s returned %s: %s", service, cleanRemoteText(code), msg))
}

// requireMatrix checks the table response carries the matrix a command ranks
// by. Self-hosted servers that ignore annotations omit distances entirely.
func requireMatrix(t osrmTable, by string, rows int) error {
	m := t.Durations
	if by == "distance" {
		m = t.Distances
	}
	if len(m) != rows {
		return apiErr(fmt.Errorf("OSRM table response has no usable %s matrix (got %d rows, want %d)", by, len(m), rows))
	}
	return nil
}

// signedDuration and signedDistance render a delta with an explicit sign.
func signedDuration(seconds float64) string {
	if seconds < 0 {
		return "-" + humanDuration(-seconds)
	}
	return "+" + humanDuration(seconds)
}

func signedDistance(meters float64) string {
	if meters < 0 {
		return "-" + humanDistance(-meters)
	}
	return "+" + humanDistance(meters)
}

// cleanRemoteText strips control, format and line/paragraph separator
// characters (ANSI escapes, bidi overrides, U+2028/U+2029) from server-supplied strings before they reach a terminal.
func cleanRemoteText(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r == '\x1b' || unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp) {
			continue
		}
		b.WriteRune(r)
	}
	return strings.TrimSpace(b.String())
}

// humanDuration renders seconds as "1h 4m", "12m 30s" or "45s".
func humanDuration(seconds float64) string {
	if seconds < 0 || math.IsNaN(seconds) {
		return "-"
	}
	total := int64(math.Round(seconds))
	h := total / 3600
	m := (total % 3600) / 60
	s := total % 60
	switch {
	case h > 0:
		return fmt.Sprintf("%dh %dm", h, m)
	case m > 0:
		return fmt.Sprintf("%dm %ds", m, s)
	default:
		return fmt.Sprintf("%ds", s)
	}
}

// humanDistance renders meters as "850 m" or "12.4 km".
func humanDistance(meters float64) string {
	if meters < 0 || math.IsNaN(meters) {
		return "-"
	}
	if meters < 1000 {
		return fmt.Sprintf("%.0f m", meters)
	}
	return fmt.Sprintf("%.1f km", meters/1000)
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }

// osrmTable is the subset of the table response the novel commands read.
// Matrix cells are pointers because OSRM returns null for unreachable pairs.
type osrmTable struct {
	Durations    [][]*float64   `json:"durations"`
	Distances    [][]*float64   `json:"distances"`
	Sources      []osrmWaypoint `json:"sources"`
	Destinations []osrmWaypoint `json:"destinations"`
}

type osrmWaypoint struct {
	Name          string    `json:"name"`
	Location      []float64 `json:"location"`
	Distance      float64   `json:"distance"`
	WaypointIndex int       `json:"waypoint_index"`
	TripsIndex    int       `json:"trips_index"`
}

func matrixCell(m [][]*float64, i, j int) (float64, bool) {
	if i < 0 || i >= len(m) || j < 0 || j >= len(m[i]) || m[i][j] == nil {
		return 0, false
	}
	return *m[i][j], true
}

func waypointName(w []osrmWaypoint, i int) string {
	if i < 0 || i >= len(w) {
		return ""
	}
	return cleanRemoteText(w[i].Name)
}

// osrmMissingInput handles a call with too few coordinates. Under mock verify
// (PRINTING_PRESS_VERIFY=1) the harness probes without real values, so it gets
// a dry-run envelope; everywhere else it is a usage error with exit code 2.
func osrmMissingInput(cmd *cobra.Command, flags *rootFlags, action string, err error) error {
	if cliutil.IsVerifyEnv() {
		return writeDryRun(cmd.OutOrStdout(), flags, action)
	}
	_ = cmd.Usage()
	return usageErr(err)
}
