// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written shared helpers for the CityBikes novel commands.

package cli

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/travel/citybikes/internal/client"
	"github.com/mvanhorn/printing-press-library/library/travel/citybikes/internal/store"

	"github.com/spf13/cobra"
)

// snapshotRetention bounds the local station_snapshots table.
const snapshotRetention = 90 * 24 * time.Hour

var networkIDPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

// validNetworkID rejects ids that could change the request path.
func validNetworkID(id string) error {
	if !networkIDPattern.MatchString(id) {
		return fmt.Errorf("invalid network id %q: use letters, digits, '.', '_' or '-' (find ids with 'networks find --city <name>')", id)
	}
	return nil
}

// flexString accepts a JSON string or number (some feeds use numeric ids).
type flexString string

func (f *flexString) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err == nil {
		*f = flexString(s)
		return nil
	}
	var n json.Number
	if err := json.Unmarshal(b, &n); err == nil {
		*f = flexString(n.String())
		return nil
	}
	return fmt.Errorf("id is neither a string nor a number: %s", string(b))
}

// cbLocation is a network's centroid and place labels.
type cbLocation struct {
	City      string  `json:"city"`
	Country   string  `json:"country"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

// cbNetwork is one bike-share system from /v2/networks.
type cbNetwork struct {
	ID       flexString `json:"id"`
	Name     string     `json:"name"`
	Href     string     `json:"href,omitempty"`
	Company  []string   `json:"company,omitempty"`
	Location cbLocation `json:"location"`
	GBFSHref string     `json:"gbfs_href,omitempty"`
	EBikes   bool       `json:"ebikes,omitempty"`
	Scooters bool       `json:"scooters,omitempty"`
}

// UnmarshalJSON tolerates company being a string or a list.
func (n *cbNetwork) UnmarshalJSON(b []byte) error {
	type alias cbNetwork
	var raw struct {
		alias
		Company json.RawMessage `json:"company"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	*n = cbNetwork(raw.alias)
	n.Company = nil
	if len(raw.Company) > 0 && string(raw.Company) != "null" {
		var list []string
		if json.Unmarshal(raw.Company, &list) == nil {
			n.Company = list
		} else {
			var one string
			if json.Unmarshal(raw.Company, &one) == nil && one != "" {
				n.Company = []string{one}
			}
		}
	}
	return nil
}

// cbStation is one docking station with live availability.
type cbStation struct {
	ID         flexString     `json:"id"`
	Name       string         `json:"name"`
	Latitude   float64        `json:"latitude"`
	Longitude  float64        `json:"longitude"`
	Timestamp  string         `json:"timestamp"`
	FreeBikes  int            `json:"free_bikes"`
	EmptySlots *int           `json:"empty_slots"`
	Extra      map[string]any `json:"extra,omitempty"`
}

// cbVehicle is a free-floating bike or scooter.
type cbVehicle struct {
	ID        flexString `json:"id"`
	Latitude  float64    `json:"latitude"`
	Longitude float64    `json:"longitude"`
	Timestamp string     `json:"timestamp"`
	Kind      string     `json:"kind"`
}

// cbNetworkDetail is /v2/networks/{id}.
type cbNetworkDetail struct {
	cbNetwork
	Stations []cbStation `json:"stations"`
	Vehicles []cbVehicle `json:"vehicles"`
}

func (d *cbNetworkDetail) UnmarshalJSON(b []byte) error {
	if err := json.Unmarshal(b, &d.cbNetwork); err != nil {
		return err
	}
	var rest struct {
		Stations []cbStation `json:"stations"`
		Vehicles []cbVehicle `json:"vehicles"`
	}
	if err := json.Unmarshal(b, &rest); err != nil {
		return err
	}
	d.Stations = rest.Stations
	d.Vehicles = rest.Vehicles
	return nil
}

func (s cbStation) docks() int {
	if s.EmptySlots == nil {
		return 0
	}
	return *s.EmptySlots
}

func (s cbStation) ebikes() int {
	if s.Extra == nil {
		return 0
	}
	if v, ok := s.Extra["ebikes"].(float64); ok {
		return int(v)
	}
	return 0
}

// online is false when the feed marks a station offline, closed, or not
// renting. Stations without such fields count as online.
func (s cbStation) online() bool {
	if s.Extra == nil {
		return true
	}
	if v, ok := s.Extra["online"].(bool); ok && !v {
		return false
	}
	if v, ok := s.Extra["renting"].(float64); ok && v == 0 {
		return false
	}
	if v, ok := s.Extra["status"].(string); ok {
		switch strings.ToUpper(strings.TrimSpace(v)) {
		case "CLOSED", "OFFLINE", "INACTIVE", "MAINTENANCE":
			return false
		}
	}
	return true
}

// lastUpdated returns the station's own update time from extra.last_updated
// (epoch seconds, epoch milliseconds, or a timestamp string), falling back
// to the feed timestamp. The zero time means unknown.
func (s cbStation) lastUpdated() time.Time {
	if s.Extra != nil {
		switch v := s.Extra["last_updated"].(type) {
		case float64:
			if v > 1e12 {
				return time.UnixMilli(int64(v)).UTC()
			}
			if v > 0 {
				return time.Unix(int64(v), 0).UTC()
			}
		case string:
			if n, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil && n > 0 {
				if n > 1e12 {
					return time.UnixMilli(int64(n)).UTC()
				}
				return time.Unix(int64(n), 0).UTC()
			}
			if ts := normalizeCBTimestamp(v); ts != "" {
				if t, err := time.Parse(time.RFC3339, ts); err == nil {
					return t
				}
			}
		}
	}
	if ts := normalizeCBTimestamp(s.Timestamp); ts != "" {
		if t, err := time.Parse(time.RFC3339, ts); err == nil {
			return t
		}
	}
	return time.Time{}
}

// haversineMeters returns the great-circle distance between two points.
func haversineMeters(lat1, lng1, lat2, lng2 float64) float64 {
	const r = 6371000.0
	toRad := func(d float64) float64 { return d * math.Pi / 180 }
	dLat := toRad(lat2 - lat1)
	dLng := toRad(lng2 - lng1)
	a := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Cos(toRad(lat1))*math.Cos(toRad(lat2))*math.Sin(dLng/2)*math.Sin(dLng/2)
	if a > 1 {
		a = 1
	}
	return 2 * r * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
}

func validLatLng(lat, lng float64) error {
	if math.IsNaN(lat) || math.IsInf(lat, 0) || lat < -90 || lat > 90 {
		return fmt.Errorf("--lat must be between -90 and 90, got %g", lat)
	}
	if math.IsNaN(lng) || math.IsInf(lng, 0) || lng < -180 || lng > 180 {
		return fmt.Errorf("--lng must be between -180 and 180, got %g", lng)
	}
	return nil
}

// loadNetworkCatalog returns the network list. The catalog changes rarely
// and the API allows about 300 requests per hour, so --data-source auto
// reads the synced local store only when a complete networks sync has been
// recorded (printing a stderr hint when the sync is older than --max-age)
// and otherwise makes one live /v2/networks call. --data-source live always
// calls the API; local never does. The returned string is "local" or "live".
func loadNetworkCatalog(ctx context.Context, cmd *cobra.Command, flags *rootFlags) ([]cbNetwork, string, error) {
	if flags.dataSource != "live" {
		nets, err := loadNetworksFromStore(ctx, cmd, flags)
		if err != nil {
			return nil, "local", fmt.Errorf("reading local network catalog: %w", err)
		}
		if len(nets) > 0 {
			return nets, "local", nil
		}
		if flags.dataSource == "local" {
			return nil, "local", notFoundErr(fmt.Errorf("no complete synced network catalog in the local store; run 'citybikes-pp-cli sync --resources networks'"))
		}
	}
	c, err := flags.newClient()
	if err != nil {
		return nil, "live", err
	}
	nets, err := fetchNetworkCatalog(ctx, c)
	return nets, "live", err
}

func fetchNetworkCatalog(ctx context.Context, c *client.Client) ([]cbNetwork, error) {
	data, err := c.Get(ctx, "/v2/networks", nil)
	if err != nil {
		return nil, err
	}
	var env struct {
		Networks []cbNetwork `json:"networks"`
	}
	if err := json.Unmarshal(data, &env); err == nil && env.Networks != nil {
		return env.Networks, nil
	}
	var bare []cbNetwork
	if err := json.Unmarshal(data, &bare); err != nil {
		return nil, fmt.Errorf("parsing /v2/networks: %w", err)
	}
	return bare, nil
}

// hasCompleteNetworkCatalog reports whether sync_state records a completed
// full sync of the networks catalog. Single-network rows written by
// writeThroughCache (e.g. `networks get divvy`) do not populate sync_state,
// so they are never mistaken for the full worldwide catalog.
func hasCompleteNetworkCatalog(ctx context.Context, db *store.Store) (bool, error) {
	var cursor sql.NullString
	var lastSynced sql.NullTime
	var totalCount int
	var complete int
	err := db.DB().QueryRowContext(ctx,
		`SELECT last_cursor, last_synced_at, total_count, last_attempt_complete
		 FROM sync_state WHERE resource_type = ?`,
		"networks",
	).Scan(&cursor, &lastSynced, &totalCount, &complete)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		if strings.Contains(err.Error(), "no such table") || strings.Contains(err.Error(), "no such column") {
			return false, nil
		}
		return false, err
	}
	return complete == 1 && lastSynced.Valid && !lastSynced.Time.IsZero() && cursor.String == "" && totalCount > 0, nil
}

// loadNetworksFromStore returns synced networks when a complete catalog sync
// is present, or nil when the store does not exist yet or only holds partial
// write-through rows. Other store errors are returned.
func loadNetworksFromStore(ctx context.Context, cmd *cobra.Command, flags *rootFlags) ([]cbNetwork, error) {
	db, err := openStoreForRead(ctx, "citybikes-pp-cli")
	if err != nil {
		return nil, err
	}
	if db == nil {
		return nil, nil
	}
	defer db.Close()
	complete, err := hasCompleteNetworkCatalog(ctx, db)
	if err != nil {
		return nil, err
	}
	if !complete {
		return nil, nil
	}
	rows, err := db.List("networks", 0)
	if err != nil {
		if strings.Contains(err.Error(), "no such table") {
			return nil, nil
		}
		return nil, err
	}
	nets := make([]cbNetwork, 0, len(rows))
	for _, r := range rows {
		var n cbNetwork
		if json.Unmarshal(r, &n) == nil && n.ID != "" {
			nets = append(nets, n)
		}
	}
	if len(nets) > 0 && cmd != nil {
		hintIfStale(cmd, db, "networks", flags.maxAge)
	}
	return nets, nil
}

// fetchNetworkDetail calls /v2/networks/{id} once and records a station
// snapshot in the local store so 'history' can build a time series.
func fetchNetworkDetail(ctx context.Context, c *client.Client, id string, warn io.Writer) (*cbNetworkDetail, error) {
	if err := validNetworkID(id); err != nil {
		return nil, usageErr(err)
	}
	// Station counts change by the minute; bypass the response cache.
	data, err := c.GetNoCache(ctx, replacePathParam("/v2/networks/{network_id}", "network_id", id), nil)
	if err != nil {
		return nil, err
	}
	// The API wraps the network in {"network": {...}}; accept an unwrapped
	// body too so a proxy or cache that strips the envelope still parses.
	body := data
	var env map[string]json.RawMessage
	if err := json.Unmarshal(data, &env); err != nil {
		return nil, fmt.Errorf("parsing /v2/networks/%s: %w", id, err)
	}
	if inner, ok := env["network"]; ok && len(inner) > 0 && string(inner) != "null" {
		body = inner
	}
	var d cbNetworkDetail
	if err := json.Unmarshal(body, &d); err != nil {
		return nil, fmt.Errorf("parsing /v2/networks/%s: %w", id, err)
	}
	// Report the id the caller asked for; mirrors and proxies may differ.
	d.ID = flexString(id)
	recordStationSnapshots(ctx, &d, warn)
	return &d, nil
}

// recordStationSnapshots appends one row per station that reports a
// timestamp and prunes rows older than snapshotRetention. It runs on its own
// short deadline so a cancelled read still records what it fetched. Failures
// go to warn and never fail the read. CITYBIKES_NO_LOCAL_DATA=1 skips it.
func recordStationSnapshots(parent context.Context, d *cbNetworkDetail, warn io.Writer) {
	if d == nil || len(d.Stations) == 0 || localDataDisabled() {
		return
	}
	if warn == nil {
		warn = io.Discard
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), 5*time.Second)
	defer cancel()
	fail := func(err error) {
		fmt.Fprintf(warn, "warning: could not record station snapshot: %v\n", err)
	}
	db, err := store.OpenWithContext(ctx, defaultDBPath("citybikes-pp-cli"))
	if err != nil {
		fail(err)
		return
	}
	defer db.Close()
	tx, err := db.DB().BeginTx(ctx, nil)
	if err != nil {
		fail(err)
		return
	}
	stmt, err := tx.PrepareContext(ctx, `INSERT OR IGNORE INTO station_snapshots
		(network_id, station_id, station_name, observed_at, free_bikes, empty_slots, ebikes, captured_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		_ = tx.Rollback()
		fail(err)
		return
	}
	defer stmt.Close()
	now := time.Now().UTC()
	captured := now.Format(time.RFC3339)
	for _, s := range d.Stations {
		// A station without its own timestamp has no observation time;
		// using the capture time would invent a sample.
		observed := normalizeCBTimestamp(s.Timestamp)
		if observed == "" {
			continue
		}
		var docks any
		if s.EmptySlots != nil {
			docks = *s.EmptySlots
		}
		if _, err := stmt.ExecContext(ctx, string(d.ID), string(s.ID), s.Name, observed, s.FreeBikes, docks, s.ebikes(), captured); err != nil {
			_ = tx.Rollback()
			fail(err)
			return
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM station_snapshots WHERE observed_at < ?`, now.Add(-snapshotRetention).Format(time.RFC3339)); err != nil {
		_ = tx.Rollback()
		fail(err)
		return
	}
	if err := tx.Commit(); err != nil {
		fail(err)
	}
}

// normalizeCBTimestamp turns CityBikes timestamps such as
// "2026-12-05T10:20:42.456107+00:00Z" into RFC3339 UTC.
func normalizeCBTimestamp(ts string) string {
	ts = strings.TrimSpace(ts)
	if ts == "" {
		return ""
	}
	// The API appends "Z" after an explicit offset ("+00:00Z"); drop it.
	if tzOffsetZ.MatchString(ts) {
		ts = strings.TrimSuffix(ts, "Z")
	}
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05.999999Z07:00", "2006-01-02T15:04:05.999999", "2006-01-02T15:04:05"} {
		if t, err := time.Parse(layout, ts); err == nil {
			return t.UTC().Format(time.RFC3339)
		}
	}
	return ""
}

var tzOffsetZ = regexp.MustCompile(`[+-]\d{2}:\d{2}Z$`)

// networksByDistance returns catalog entries sorted by centroid distance.
func networksByDistance(nets []cbNetwork, lat, lng float64) []cbNetwork {
	out := append([]cbNetwork(nil), nets...)
	sort.SliceStable(out, func(i, j int) bool {
		return haversineMeters(lat, lng, out[i].Location.Latitude, out[i].Location.Longitude) <
			haversineMeters(lat, lng, out[j].Location.Latitude, out[j].Location.Longitude)
	})
	return out
}

// resolveNetworkForPoint returns the explicit network id or the network whose
// centroid is closest to the point, plus other network ids whose centroid is
// within 25 km (several systems can share a city).
func resolveNetworkForPoint(ctx context.Context, cmd *cobra.Command, flags *rootFlags, explicit string, lat, lng float64) (string, float64, []string, error) {
	if explicit != "" {
		if err := validNetworkID(explicit); err != nil {
			return "", 0, nil, usageErr(err)
		}
		return explicit, -1, nil, nil
	}
	nets, _, err := loadNetworkCatalog(ctx, cmd, flags)
	if err != nil {
		return "", 0, nil, err
	}
	if len(nets) == 0 {
		return "", 0, nil, fmt.Errorf("network catalog is empty")
	}
	sorted := networksByDistance(nets, lat, lng)
	best := sorted[0]
	var others []string
	for _, n := range sorted[1:] {
		if haversineMeters(lat, lng, n.Location.Latitude, n.Location.Longitude) > 25000 || len(others) >= 5 {
			break
		}
		others = append(others, string(n.ID))
	}
	return string(best.ID), haversineMeters(lat, lng, best.Location.Latitude, best.Location.Longitude), others, nil
}

func roundMeters(m float64) int { return int(math.Round(m)) }

// formatKM renders meters as kilometres with one decimal.
func formatKM(m int) string { return strconv.FormatFloat(float64(m)/1000, 'f', 1, 64) }

// displayTimestamp returns the RFC3339 UTC form of an API timestamp, or the
// raw value when it cannot be parsed.
func displayTimestamp(ts string) string {
	if n := normalizeCBTimestamp(ts); n != "" {
		return n
	}
	return ts
}
