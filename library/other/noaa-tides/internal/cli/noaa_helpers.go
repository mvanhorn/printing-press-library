// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-authored: shared NOAA CO-OPS helpers for the novel commands.

package cli

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/other/noaa-tides/internal/client"
	"github.com/mvanhorn/printing-press-library/library/other/noaa-tides/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/other/noaa-tides/internal/store"
)

const (
	noaaApplication  = "noaa-tides-pp-cli"
	noaaStationsPath = "/mdapi/prod/webapi/stations.json"
	noaaTimeLayout   = "2006-01-02 15:04"
	// stationCatalogMaxAge is how long a fully fetched station catalog for
	// one station type is reused before it is fetched again.
	stationCatalogMaxAge = 7 * 24 * time.Hour
)

// noaaParams returns datagetter params with the application id and JSON format.
func noaaParams(product, station string) map[string]string {
	return map[string]string{
		"product":     product,
		"station":     station,
		"application": noaaApplication,
		"format":      "json",
	}
}

// noaaRow is one datagetter row (water level, prediction, met reading).
type noaaRow struct {
	T    string `json:"t"`
	V    string `json:"v"`
	Type string `json:"type,omitempty"`
	S    string `json:"s,omitempty"`
	D    string `json:"d,omitempty"`
	Dr   string `json:"dr,omitempty"`
	G    string `json:"g,omitempty"`
}

// fetchRows calls the datagetter and decodes the "data" or "predictions" rows.
func fetchRows(ctx context.Context, c *client.Client, params map[string]string) ([]noaaRow, json.RawMessage, error) {
	raw, err := c.Get(ctx, client.DatagetterPath, params)
	if err != nil {
		return nil, nil, err
	}
	var env struct {
		Metadata    json.RawMessage `json:"metadata"`
		Data        []noaaRow       `json:"data"`
		Predictions []noaaRow       `json:"predictions"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, nil, fmt.Errorf("decoding NOAA %s response: %w", params["product"], err)
	}
	if env.Predictions != nil {
		return env.Predictions, env.Metadata, nil
	}
	return env.Data, env.Metadata, nil
}

// currentRow is one currents_predictions row.
type currentRow struct {
	Time          string          `json:"Time"`
	Velocity      json.RawMessage `json:"Velocity_Major"`
	Type          string          `json:"Type,omitempty"`
	MeanFloodDir  json.RawMessage `json:"meanFloodDir,omitempty"`
	MeanEbbDir    json.RawMessage `json:"meanEbbDir,omitempty"`
	Bin           json.RawMessage `json:"Bin,omitempty"`
	Depth         json.RawMessage `json:"Depth,omitempty"`
	velocityValue float64
}

func fetchCurrentRows(ctx context.Context, c *client.Client, params map[string]string) ([]currentRow, string, error) {
	raw, err := c.Get(ctx, client.DatagetterPath, params)
	if err != nil {
		return nil, "", err
	}
	var env struct {
		CP struct {
			Units string       `json:"units"`
			Rows  []currentRow `json:"cp"`
		} `json:"current_predictions"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, "", fmt.Errorf("decoding NOAA current predictions: %w", err)
	}
	out := env.CP.Rows[:0]
	for _, r := range env.CP.Rows {
		v, ok := rawNumber(r.Velocity)
		if !ok {
			if !strings.EqualFold(r.Type, "slack") {
				continue
			}
			v = 0
		}
		r.velocityValue = v
		out = append(out, r)
	}
	return out, env.CP.Units, nil
}

func rawNumber(raw json.RawMessage) (float64, bool) {
	s := strings.Trim(strings.TrimSpace(string(raw)), `"`)
	if s == "" || s == "null" {
		return 0, false
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(f) {
		return 0, false
	}
	return f, true
}

func parseValue(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(f) {
		return 0, false
	}
	return f, true
}

func parseNoaaTime(s string) (time.Time, error) {
	return time.Parse(noaaTimeLayout, strings.TrimSpace(s))
}

// resolveStartDate turns --begin / --date style input (today, tomorrow,
// yyyyMMdd, yyyy-mm-dd, MM/dd/yyyy) into a calendar day.
func resolveStartDate(value string, now time.Time) (time.Time, error) {
	v := strings.ToLower(strings.TrimSpace(value))
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	switch v {
	case "", "today":
		return today, nil
	case "tomorrow":
		return today.AddDate(0, 0, 1), nil
	case "yesterday":
		return today.AddDate(0, 0, -1), nil
	}
	for _, layout := range []string{"2006-01-02", "20060102", "01/02/2006"} {
		if t, err := time.Parse(layout, strings.TrimSpace(value)); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("invalid date %q: use today, tomorrow, YYYY-MM-DD, YYYYMMDD or MM/DD/YYYY", value)
}

// dayRange formats a begin/end pair covering whole days [start, start+days).
func dayRange(start time.Time, days int) (string, string) {
	end := start.AddDate(0, 0, days).Add(-time.Minute)
	return client.FormatDatagetterDate(start), client.FormatDatagetterDate(end)
}

// --- station catalog (local store, per-type completeness) ---

type catalogStation struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	State       string  `json:"state,omitempty"`
	Lat         float64 `json:"lat"`
	Lng         float64 `json:"lng"`
	Type        string  `json:"station_type"`
	DistanceKm  float64 `json:"distance_km,omitempty"`
	DistanceMi  float64 `json:"distance_mi,omitempty"`
	ReferenceID string  `json:"reference_id,omitempty"`
}

var validStationTypes = map[string]bool{
	"waterlevels": true, "tidepredictions": true, "currentpredictions": true, "currents": true,
	"met": true, "historicwl": true, "waterlevelsandmet": true, "airgap": true, "datums": true,
	"harcon": true, "highlowtidepredictions": true, "cond": true, "watertemp": true,
	"physocean": true, "visibility": true, "1minute": true, "lake": true, "bridges": true,
}

const catalogSchema = `
CREATE TABLE IF NOT EXISTS noaa_station_catalog (
  station_type TEXT NOT NULL,
  id TEXT NOT NULL,
  name TEXT NOT NULL,
  state TEXT,
  lat REAL,
  lng REAL,
  reference_id TEXT,
  PRIMARY KEY (station_type, id)
);
CREATE TABLE IF NOT EXISTS noaa_station_catalog_state (
  station_type TEXT PRIMARY KEY,
  row_count INTEGER NOT NULL,
  synced_at TEXT NOT NULL
);`

// loadStationCatalog returns every station of a type. It reads the local
// catalog only when a complete fetch of that type is recorded and fresh;
// otherwise it fetches the full list from the Metadata API and stores it.
// The second return reports where the rows came from ("local" or "live").
func loadStationCatalog(ctx context.Context, flags *rootFlags, stationType string, refresh bool) ([]catalogStation, string, error) {
	if err := checkStationType(stationType); err != nil {
		return nil, "", err
	}
	bypassCache := refresh || (flags != nil && (flags.noCache || flags.dataSource == "live"))
	dbPath := defaultDBPath("noaa-tides-pp-cli")
	var db *store.Store
	if catalogStoreEnabled(flags) {
		// The catalog is a cache: if the store cannot be opened, fall back
		// to a live fetch instead of failing the command.
		if opened, openErr := store.OpenWithContext(ctx, dbPath); openErr == nil {
			defer opened.Close()
			if _, err := opened.DB().ExecContext(ctx, catalogSchema); err == nil {
				db = opened
			}
		}
	}
	if db != nil && !bypassCache {
		if rows, ok := readCatalog(ctx, db.DB(), stationType); ok {
			return rows, "local", nil
		}
	}
	c, err := flags.newClient()
	if err != nil {
		return nil, "", err
	}
	fetch := c.Get
	if bypassCache {
		fetch = c.GetNoCache
	}
	raw, err := fetch(ctx, noaaStationsPath, map[string]string{"type": stationType})
	if err != nil {
		return nil, "", err
	}
	var env struct {
		Stations []struct {
			ID          string          `json:"id"`
			Name        string          `json:"name"`
			State       string          `json:"state"`
			Lat         json.RawMessage `json:"lat"`
			Lng         json.RawMessage `json:"lng"`
			ReferenceID string          `json:"reference_id"`
		} `json:"stations"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, "", fmt.Errorf("decoding NOAA station list: %w", err)
	}
	rows := make([]catalogStation, 0, len(env.Stations))
	seen := make(map[string]bool, len(env.Stations))
	for _, s := range env.Stations {
		// Current stations are listed once per depth bin with the same id.
		if seen[s.ID] {
			continue
		}
		seen[s.ID] = true
		lat, okLat := rawNumber(s.Lat)
		lng, okLng := rawNumber(s.Lng)
		if s.ID == "" || !okLat || !okLng {
			continue
		}
		rows = append(rows, catalogStation{ID: s.ID, Name: s.Name, State: s.State, Lat: lat, Lng: lng, Type: stationType, ReferenceID: s.ReferenceID})
	}
	if db != nil && len(rows) > 0 {
		writeCatalog(ctx, db.DB(), stationType, rows)
	}
	return rows, "live", nil
}

func readCatalog(ctx context.Context, db *sql.DB, stationType string) ([]catalogStation, bool) {
	var count int
	var syncedAt string
	err := db.QueryRowContext(ctx, `SELECT row_count, synced_at FROM noaa_station_catalog_state WHERE station_type = ?`, stationType).Scan(&count, &syncedAt)
	if err != nil || count == 0 {
		return nil, false
	}
	ts, err := time.Parse(time.RFC3339, syncedAt)
	if err != nil || time.Since(ts) > stationCatalogMaxAge {
		return nil, false
	}
	rs, err := db.QueryContext(ctx, `SELECT id, name, COALESCE(state,''), lat, lng, COALESCE(reference_id,'') FROM noaa_station_catalog WHERE station_type = ?`, stationType)
	if err != nil {
		return nil, false
	}
	defer rs.Close()
	var rows []catalogStation
	for rs.Next() {
		var s catalogStation
		if err := rs.Scan(&s.ID, &s.Name, &s.State, &s.Lat, &s.Lng, &s.ReferenceID); err != nil {
			return nil, false
		}
		s.Type = stationType
		rows = append(rows, s)
	}
	if rs.Err() != nil || len(rows) != count {
		return nil, false
	}
	return rows, true
}

func writeCatalog(ctx context.Context, db *sql.DB, stationType string, rows []catalogStation) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM noaa_station_catalog WHERE station_type = ?`, stationType); err != nil {
		return
	}
	stmt, err := tx.PrepareContext(ctx, `INSERT OR REPLACE INTO noaa_station_catalog (station_type, id, name, state, lat, lng, reference_id) VALUES (?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return
	}
	defer stmt.Close()
	for _, s := range rows {
		if _, err := stmt.ExecContext(ctx, stationType, s.ID, s.Name, s.State, s.Lat, s.Lng, s.ReferenceID); err != nil {
			return
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO noaa_station_catalog_state (station_type, row_count, synced_at) VALUES (?, ?, ?)`, stationType, len(rows), time.Now().UTC().Format(time.RFC3339)); err != nil {
		return
	}
	_ = tx.Commit()
}

// haversineKm is the great-circle distance in kilometers.
func haversineKm(lat1, lon1, lat2, lon2 float64) float64 {
	const r = 6371.0
	toRad := func(d float64) float64 { return d * math.Pi / 180 }
	dLat := toRad(lat2 - lat1)
	dLon := toRad(lon2 - lon1)
	a := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Cos(toRad(lat1))*math.Cos(toRad(lat2))*math.Sin(dLon/2)*math.Sin(dLon/2)
	return 2 * r * math.Asin(math.Min(1, math.Sqrt(a)))
}

// nearestStations sorts stations by distance and returns the closest n.
func nearestStations(rows []catalogStation, lat, lon float64, n int) []catalogStation {
	out := make([]catalogStation, len(rows))
	copy(out, rows)
	for i := range out {
		km := haversineKm(lat, lon, out[i].Lat, out[i].Lng)
		out[i].DistanceKm = round2(km)
		out[i].DistanceMi = round2(km * 0.621371)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].DistanceKm < out[j].DistanceKm })
	if n > 0 && len(out) > n {
		out = out[:n]
	}
	return out
}

func validLatLon(lat, lon float64) error {
	if lat < -90 || lat > 90 || math.IsNaN(lat) {
		return usageErr(fmt.Errorf("--lat %v out of range (-90..90)", lat))
	}
	if lon < -180 || lon > 180 || math.IsNaN(lon) {
		return usageErr(fmt.Errorf("--lon %v out of range (-180..180)", lon))
	}
	return nil
}

func round2(f float64) float64 { return math.Round(f*100) / 100 }
func round3(f float64) float64 { return math.Round(f*1000) / 1000 }

// crossing returns the time at which a linear segment from (t0,v0) to
// (t1,v1) crosses threshold.
func crossing(t0 time.Time, v0 float64, t1 time.Time, v1, threshold float64) time.Time {
	if v1 == v0 {
		return t0
	}
	frac := (threshold - v0) / (v1 - v0)
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	return t0.Add(time.Duration(frac * float64(t1.Sub(t0))))
}

// sanitizeTerminal escapes control sequences in remote strings before they
// reach a terminal.
func sanitizeTerminal(s string) string { return cliutil.EscapeTerminalControls(s) }

func jsonUnmarshalQuiet(raw []byte, v any) bool { return json.Unmarshal(raw, v) == nil }

// checkStationID rejects IDs that are not NOAA-shaped so they cannot alter
// the request path.
func checkStationID(id string) error {
	if id == "" || len(id) > 32 {
		return usageErr(fmt.Errorf("invalid station id %q", id))
	}
	for _, r := range id {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-') {
			return usageErr(fmt.Errorf("invalid station id %q: use letters, digits, '_' or '-' (e.g. 9414290, SFB1201)", id))
		}
	}
	return nil
}

// noaaRowCompactKeep lists datagetter row keys that --agent/--compact must
// keep: a tide or sensor row means nothing without its time and value, and
// current rows carry speed, direction and bin in their own keys.
var noaaRowCompactKeep = []string{
	"t", "v", "type", "s", "d", "dr", "g", "f", "q", "b",
	"Time", "Velocity_Major", "Type", "Speed", "Direction", "Bin", "Depth", "meanFloodDir", "meanEbbDir",
}

// catalogStoreEnabled reports whether the station catalog may open and write
// the local store. Dry runs, --data-source live, and NOAA_TIDES_NO_LOCAL_DATA=1
// keep it live-only.
func catalogStoreEnabled(flags *rootFlags) bool {
	if flags == nil || flags.dryRun || flags.dataSource == "live" || localDataDisabled() {
		return false
	}
	return true
}

func checkStationType(stationType string) error {
	if !validStationTypes[stationType] {
		return usageErr(fmt.Errorf("invalid --type %q: use tidepredictions, waterlevels, currentpredictions, met, ...", stationType))
	}
	return nil
}

func checkUnits(units string) error {
	switch units {
	case "english", "metric":
		return nil
	default:
		return usageErr(fmt.Errorf("invalid --units %q: must be english or metric", units))
	}
}

func checkTimeZone(tz string) error {
	switch tz {
	case "gmt", "lst", "lst_ldt":
		return nil
	default:
		return usageErr(fmt.Errorf("invalid --time-zone %q: must be gmt, lst, or lst_ldt", tz))
	}
}

func checkDatum(datum string) error {
	switch datum {
	case "MLLW", "MLW", "MTL", "MSL", "MHW", "MHHW", "NAVD", "STND", "IGLD", "LWD", "CRD":
		return nil
	default:
		return usageErr(fmt.Errorf("invalid --datum %q: must be one of MLLW, MLW, MTL, MSL, MHW, MHHW, NAVD, STND, IGLD, LWD, CRD", datum))
	}
}
