// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Shared helpers for the hand-written Open Brewery DB novel commands
// (near, crawl, pick, changes, gaps, hotspots).

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/food-and-dining/openbrewerydb/internal/store"
)

const breweryResource = "breweries"

// brewery mirrors the Open Brewery DB record. Coordinates are pointers
// because the API returns null for breweries without a geocode.
type brewery struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	BreweryType   string   `json:"brewery_type"`
	Address1      *string  `json:"address_1"`
	City          string   `json:"city"`
	StateProvince string   `json:"state_province"`
	PostalCode    string   `json:"postal_code"`
	Country       string   `json:"country"`
	Latitude      *float64 `json:"latitude"`
	Longitude     *float64 `json:"longitude"`
	Phone         *string  `json:"phone"`
	WebsiteURL    *string  `json:"website_url"`
}

// breweryHit is a brewery plus its straight-line distance from an origin.
type breweryHit struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	BreweryType string   `json:"brewery_type"`
	Street      string   `json:"street,omitempty"`
	City        string   `json:"city"`
	State       string   `json:"state_province"`
	Country     string   `json:"country"`
	Latitude    *float64 `json:"latitude,omitempty"`
	Longitude   *float64 `json:"longitude,omitempty"`
	DistanceKm  *float64 `json:"distance_km,omitempty"`
	DistanceMi  *float64 `json:"distance_mi,omitempty"`
	Phone       string   `json:"phone,omitempty"`
	WebsiteURL  string   `json:"website_url,omitempty"`
}

// validBreweryTypes is the documented by_type enum plus "taproom", which
// appears in live data.
var validBreweryTypes = []string{"micro", "nano", "regional", "brewpub", "large", "planning", "bar", "contract", "proprietor", "closed", "taproom"}

// notOpenTypes are excluded by default from "where can I go" answers.
var notOpenTypes = map[string]bool{"closed": true, "planning": true}

func validateBreweryType(t string) error {
	if t == "" {
		return nil
	}
	for _, v := range validBreweryTypes {
		if v == t {
			return nil
		}
	}
	return usageErr(fmt.Errorf("invalid --type %q: must be one of %s", t, strings.Join(validBreweryTypes, ", ")))
}

func strOrEmpty(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func (b brewery) hasCoords() bool {
	if b.Latitude == nil || b.Longitude == nil {
		return false
	}
	return !(*b.Latitude == 0 && *b.Longitude == 0)
}

func (b brewery) isOpen() bool { return !notOpenTypes[b.BreweryType] }

func (b brewery) hit() breweryHit {
	h := breweryHit{
		ID: b.ID, Name: b.Name, BreweryType: b.BreweryType, Street: strOrEmpty(b.Address1),
		City: b.City, State: b.StateProvince, Country: b.Country,
		Phone: strOrEmpty(b.Phone), WebsiteURL: strOrEmpty(b.WebsiteURL),
	}
	if b.hasCoords() {
		la, lo := *b.Latitude, *b.Longitude
		h.Latitude, h.Longitude = &la, &lo
	}
	return h
}

// hitFrom is hit plus the distance from an origin; callers must only use it
// for breweries with coordinates.
func (b brewery) hitFrom(lat, lng float64) (breweryHit, float64) {
	h := b.hit()
	km := haversineKm(lat, lng, *b.Latitude, *b.Longitude)
	dk, dm := round2(km), round2(km/1.609344)
	h.DistanceKm, h.DistanceMi = &dk, &dm
	return h, km
}

func (h breweryHit) distKm() float64 {
	if h.DistanceKm == nil {
		return 0
	}
	return *h.DistanceKm
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

// haversineKm returns the great-circle distance between two points in km.
func haversineKm(lat1, lng1, lat2, lng2 float64) float64 {
	const r = 6371.0088
	toRad := func(d float64) float64 { return d * math.Pi / 180 }
	dLat := toRad(lat2 - lat1)
	dLng := toRad(lng2 - lng1)
	a := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Cos(toRad(lat1))*math.Cos(toRad(lat2))*math.Sin(dLng/2)*math.Sin(dLng/2)
	return 2 * r * math.Asin(math.Min(1, math.Sqrt(a)))
}

// parseDistanceKm parses "5km", "3mi", "800m" or a bare number (km).
func parseDistanceKm(s string) (float64, error) {
	raw := strings.TrimSpace(strings.ToLower(s))
	if raw == "" {
		return 0, fmt.Errorf("empty distance")
	}
	mult := 1.0
	switch {
	case strings.HasSuffix(raw, "km"):
		raw = strings.TrimSuffix(raw, "km")
	case strings.HasSuffix(raw, "mi"):
		raw, mult = strings.TrimSuffix(raw, "mi"), 1.609344
	case strings.HasSuffix(raw, "m"):
		raw, mult = strings.TrimSuffix(raw, "m"), 0.001
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil || v <= 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("invalid distance %q (use e.g. 5km, 3mi, 800m)", s)
	}
	return v * mult, nil
}

func validateLatLng(lat, lng float64) error {
	if lat < -90 || lat > 90 {
		return usageErr(fmt.Errorf("--lat %v out of range [-90, 90]", lat))
	}
	if lng < -180 || lng > 180 {
		return usageErr(fmt.Errorf("--lng %v out of range [-180, 180]", lng))
	}
	return nil
}

func decodeBreweries(data json.RawMessage) ([]brewery, error) {
	var out []brewery
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("parsing breweries response: %w", err)
	}
	return out, nil
}

// loadLocalBreweries reads every synced brewery from the local store. It
// returns (nil, nil, false, nil) when no local mirror exists yet. The caller
// owns closing the returned store.
func loadLocalBreweries(ctx context.Context) ([]brewery, *store.Store, bool, error) {
	dbPath := defaultDBPath("openbrewerydb-pp-cli")
	if _, err := os.Stat(dbPath); os.IsNotExist(err) {
		return nil, nil, false, nil
	}
	db, err := store.OpenReadOnlyContext(ctx, dbPath)
	if err != nil {
		return nil, nil, false, fmt.Errorf("opening local store: %w", err)
	}
	var out []brewery
	skipped := 0
	err = db.ListScan(breweryResource, func(_ string, data json.RawMessage) bool {
		var b brewery
		if e := json.Unmarshal(data, &b); e != nil {
			skipped++
			return true
		}
		out = append(out, b)
		return true
	})
	if err != nil {
		_ = db.Close()
		return nil, nil, false, fmt.Errorf("reading local breweries: %w", err)
	}
	if skipped > 0 {
		fmt.Fprintf(os.Stderr, "warning: skipped %d malformed brewery rows in the local store; re-run sync to repair\n", skipped)
	}
	return out, db, true, nil
}

// mirrorComplete reports whether the store holds a full copy of the dataset:
// a breweries sync walked every page with no filters (see recordBreweryMirror).
// Live commands also cache individual breweries in the store, and a filtered
// sync also finishes "complete", so neither rows nor sync_state prove coverage.
func mirrorComplete(ctx context.Context, db *store.Store) bool {
	if db == nil {
		return false
	}
	var n int
	err := db.DB().QueryRowContext(ctx, `SELECT row_count FROM brewery_mirror WHERE id = 1`).Scan(&n)
	return err == nil && n > 0
}

// breweryMirrorRunQualifies reports whether a finished sync run covered the
// whole dataset: every page walked starting from the first page (the caller
// folds "no resume cursor" into complete), no --param/--global-param filters,
// and no incremental lower bound.
func breweryMirrorRunQualifies(resource string, complete bool, userParams *syncUserParams, effectiveSince string) bool {
	if resource != breweryResource || !complete || effectiveSince != "" {
		return false
	}
	if userParams != nil && (len(userParams.flatGlobal) > 0 || len(userParams.trueGlobal) > 0 || len(userParams.perResource[resource]) > 0) {
		return false
	}
	return true
}

// recordBreweryMirror marks the store as a full mirror after a qualifying
// sync run. Non-qualifying runs leave an earlier marker in place: they only
// add or refresh rows on top of an already complete copy.
func recordBreweryMirror(db *store.Store, rowCount int) error {
	_, err := db.DB().Exec(
		`INSERT INTO brewery_mirror (id, completed_at, row_count) VALUES (1, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET completed_at = excluded.completed_at, row_count = excluded.row_count`,
		time.Now().UTC().Format(time.RFC3339), rowCount)
	return err
}

// partialMirrorNote marks local answers computed from a store that has not
// completed a full breweries sync.
const partialMirrorNote = "partial data: the local store has no complete, unfiltered 'sync --resources breweries --full'; results cover only breweries cached so far and may miss matches"

// noMirrorHint prints the standard "run sync first" hint to stderr.
func noMirrorHint(errw interface{ Write([]byte) (int, error) }) {
	fmt.Fprintf(errw, "no local mirror at %s\nrun: openbrewerydb-pp-cli sync --resources breweries\n", defaultDBPath("openbrewerydb-pp-cli"))
}

// nearestFirst sorts hits by ascending distance, then name for stability.
func nearestFirst(hits []breweryHit) {
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].distKm() != hits[j].distKm() {
			return hits[i].distKm() < hits[j].distKm()
		}
		return hits[i].Name < hits[j].Name
	})
}

// radiusQuery describes a radius search shared by near and crawl.
type radiusQuery struct {
	Lat, Lng      float64
	RadiusKm      float64
	Type          string
	IncludeClosed bool
	MaxScanPages  int
}

type radiusResult struct {
	Hits         []breweryHit
	Scanned      int
	Source       string
	ScanCapHit   bool
	SkippedNoGeo int
	// Partial is true for local answers from a store without a completed sync.
	Partial bool
}

func (q radiusQuery) keep(b brewery) bool {
	if q.Type != "" && b.BreweryType != q.Type {
		return false
	}
	if !q.IncludeClosed && !b.isOpen() {
		return false
	}
	return true
}

// radiusLive pages the API's by_dist ordering (nearest first) and stops at
// the first row beyond the radius, so the scan is bounded by distance as well
// as by MaxScanPages.
func radiusLive(ctx context.Context, flags *rootFlags, q radiusQuery) (radiusResult, error) {
	res := radiusResult{Source: "live"}
	c, err := flags.newClient()
	if err != nil {
		return res, err
	}
	const perPage = 200
	origin := strconv.FormatFloat(q.Lat, 'f', 6, 64) + "," + strconv.FormatFloat(q.Lng, 'f', 6, 64)
	res.ScanCapHit = true
	for page := 1; page <= q.MaxScanPages; page++ {
		params := map[string]string{"by_dist": origin, "per_page": strconv.Itoa(perPage), "page": strconv.Itoa(page)}
		if q.Type != "" {
			params["by_type"] = q.Type
		}
		data, err := c.Get(ctx, "/breweries", params)
		if err != nil {
			return res, fmt.Errorf("fetching breweries page %d: %w", page, err)
		}
		rows, err := decodeBreweries(data)
		if err != nil {
			return res, err
		}
		beyond := false
		for _, b := range rows {
			res.Scanned++
			if !b.hasCoords() {
				res.SkippedNoGeo++
				continue
			}
			h, km := b.hitFrom(q.Lat, q.Lng)
			if km > q.RadiusKm {
				beyond = true
				continue
			}
			if q.keep(b) {
				res.Hits = append(res.Hits, h)
			}
		}
		if beyond || len(rows) < perPage {
			res.ScanCapHit = false
			break
		}
	}
	nearestFirst(res.Hits)
	return res, nil
}

// radiusLocal computes the same answer from the synced store.
func radiusLocal(ctx context.Context, q radiusQuery) (radiusResult, bool, error) {
	res := radiusResult{Source: "local"}
	rows, db, ok, err := loadLocalBreweries(ctx)
	if err != nil || !ok {
		return res, ok, err
	}
	defer db.Close()
	res.Partial = !mirrorComplete(ctx, db)
	for _, b := range rows {
		res.Scanned++
		if !b.hasCoords() {
			res.SkippedNoGeo++
			continue
		}
		h, km := b.hitFrom(q.Lat, q.Lng)
		if km <= q.RadiusKm && q.keep(b) {
			res.Hits = append(res.Hits, h)
		}
	}
	nearestFirst(res.Hits)
	return res, true, nil
}

// runRadius dispatches on --data-source: live, local, or auto (live with a
// local fallback when the network is unreachable).
func runRadius(ctx context.Context, flags *rootFlags, q radiusQuery) (radiusResult, error) {
	switch flags.dataSource {
	case "local":
		res, ok, err := radiusLocal(ctx, q)
		if err != nil {
			return res, err
		}
		if !ok {
			return res, errNoMirror
		}
		return res, nil
	case "live":
		return radiusLive(ctx, flags, q)
	default:
		res, err := radiusLive(ctx, flags, q)
		if err != nil && isNetworkError(err) {
			// Fall back only to a completed mirror: a partial cache would
			// present a tiny sample as the full answer.
			if lres, ok, lerr := radiusLocal(ctx, q); lerr == nil && ok && !lres.Partial {
				return lres, nil
			}
		}
		return res, err
	}
}

var errNoMirror = fmt.Errorf("no local mirror; run: openbrewerydb-pp-cli sync --resources breweries")

// noMirrorNote is the JSON note for local reads with no synced store.
const noMirrorNote = "no local mirror; run: openbrewerydb-pp-cli sync --resources breweries"
