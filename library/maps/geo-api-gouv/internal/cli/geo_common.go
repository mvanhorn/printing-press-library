// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"regexp"
	"strings"
	"unicode"

	"github.com/spf13/cobra"
	"golang.org/x/text/unicode/norm"

	"github.com/mvanhorn/printing-press-library/library/maps/geo-api-gouv/internal/store"
)

const geoCLIName = "geo-api-gouv-pp-cli"

// geoPoint is a GeoJSON Point as returned by API Géo (coordinates are lon, lat).
type geoPoint struct {
	Type        string    `json:"type"`
	Coordinates []float64 `json:"coordinates"`
}

// geoCommune is the subset of commune fields the novel commands read.
type geoCommune struct {
	Nom             string    `json:"nom"`
	Code            string    `json:"code"`
	CodesPostaux    []string  `json:"codesPostaux,omitempty"`
	Siren           string    `json:"siren,omitempty"`
	CodeEpci        string    `json:"codeEpci,omitempty"`
	CodeDepartement string    `json:"codeDepartement,omitempty"`
	CodeRegion      string    `json:"codeRegion,omitempty"`
	Population      int64     `json:"population"`
	Surface         float64   `json:"surface,omitempty"`
	Centre          *geoPoint `json:"centre,omitempty"`
}

// densityPerKm2 converts API Géo surface (hectares) into inhabitants per km².
func densityPerKm2(population int64, surfaceHa float64) float64 {
	return math.Round(rawDensityPerKm2(population, surfaceHa)*10) / 10
}

// rawDensityPerKm2 is the unrounded density; sort on it, round for display.
func rawDensityPerKm2(population int64, surfaceHa float64) float64 {
	if surfaceHa <= 0 {
		return 0
	}
	return float64(population) / (surfaceHa / 100)
}

// normalizeGeoName folds accents, case, punctuation and the common
// "St"/"Ste" abbreviations so "St Étienne" and "saint-etienne" compare equal.
func normalizeGeoName(s string) string {
	decomposed := norm.NFD.String(strings.ToLower(strings.TrimSpace(s)))
	var b strings.Builder
	for _, r := range decomposed {
		switch {
		case unicode.Is(unicode.Mn, r):
			continue
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		default:
			b.WriteRune(' ')
		}
	}
	words := strings.Fields(b.String())
	for i, w := range words {
		switch w {
		case "st":
			words[i] = "saint"
		case "ste":
			words[i] = "sainte"
		}
	}
	return strings.Join(words, " ")
}

// expandSaintAbbrev rewrites whole-word "St"/"Ste" abbreviations (with an
// optional trailing ".") to the full words the API Géo name index uses
// ("St Etienne" -> "Saint Etienne"). Word boundaries are Unicode-aware, so
// "Stéphane" or "Éste" are left alone.
func expandSaintAbbrev(s string) string {
	rs := []rune(s)
	isLetter := func(i int) bool { return i >= 0 && i < len(rs) && unicode.IsLetter(rs[i]) }
	var b strings.Builder
	for i := 0; i < len(rs); {
		if isLetter(i) && !isLetter(i-1) {
			j := i
			for isLetter(j) {
				j++
			}
			word := strings.ToLower(string(rs[i:j]))
			if word == "st" || word == "ste" {
				if word == "ste" {
					b.WriteString("Sainte")
				} else {
					b.WriteString("Saint")
				}
				if j < len(rs) && rs[j] == '.' {
					j++
					if isLetter(j) {
						b.WriteByte(' ')
					}
				}
				i = j
				continue
			}
			b.WriteString(string(rs[i:j]))
			i = j
			continue
		}
		b.WriteRune(rs[i])
		i++
	}
	return b.String()
}

var territoryCodeRe = regexp.MustCompile(`^([0-9]{2,3}|2[AB])$`)

// normalizeTerritoryCode trims, uppercases and zero-pads a département or
// région code ("2a" -> "2A", "1" -> "01"). Empty input stays empty.
func normalizeTerritoryCode(flag, code string) (string, error) {
	code = strings.ToUpper(strings.TrimSpace(code))
	if code == "" {
		return "", nil
	}
	if len(code) == 1 && code[0] >= '0' && code[0] <= '9' {
		code = "0" + code
	}
	if !territoryCodeRe.MatchString(code) {
		return "", usageErr(fmt.Errorf("invalid --%s %q: expected a code like 35, 2A or 974", flag, code))
	}
	return code, nil
}

// normalizeScopeFlags normalizes --dept and --region in place.
func normalizeScopeFlags(dept, region *string) error {
	var err error
	if dept != nil {
		if *dept, err = normalizeTerritoryCode("dept", *dept); err != nil {
			return err
		}
	}
	if region != nil {
		if *region, err = normalizeTerritoryCode("region", *region); err != nil {
			return err
		}
	}
	return nil
}

// haversineKm returns the great-circle distance between two lat/lon points.
func haversineKm(lat1, lon1, lat2, lon2 float64) float64 {
	const earthRadiusKm = 6371.0
	toRad := func(d float64) float64 { return d * math.Pi / 180 }
	dLat := toRad(lat2 - lat1)
	dLon := toRad(lon2 - lon1)
	a := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Cos(toRad(lat1))*math.Cos(toRad(lat2))*math.Sin(dLon/2)*math.Sin(dLon/2)
	return earthRadiusKm * 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
}

// openGeoStore resolves the --db path and opens the local mirror. It returns
// (nil, nil) after printing a sync hint when no mirror exists yet, so callers
// can emit an empty result with exit 0.
func openGeoStore(ctx context.Context, cmd *cobra.Command, dbPath, resources string) (*store.Store, error) {
	if dbPath == "" {
		dbPath = defaultDBPath(geoCLIName)
	}
	if _, statErr := os.Stat(dbPath); os.IsNotExist(statErr) {
		fmt.Fprintf(cmd.ErrOrStderr(), "no local mirror at %s\nrun: %s sync --resources %s --db %s\n", dbPath, geoCLIName, resources, dbPath)
		return nil, nil
	}
	// The novel commands only read; a read-only handle never runs migrations
	// or journal writes that could race a concurrent reader or sync.
	db, err := store.OpenReadOnlyContext(ctx, dbPath)
	if err != nil {
		return nil, fmt.Errorf("opening database: %w", err)
	}
	return db, nil
}

// loadLocalCommunes reads synced communes, optionally scoped by département,
// région or EPCI code. Rows are drained before returning.
func loadLocalCommunes(ctx context.Context, db *store.Store, dept, region, epci string) ([]geoCommune, error) {
	query := `SELECT data FROM resources WHERE resource_type = 'communes'`
	args := make([]any, 0, 3)
	if dept != "" {
		query += ` AND json_extract(data, '$.codeDepartement') = ?`
		args = append(args, dept)
	}
	if region != "" {
		query += ` AND json_extract(data, '$.codeRegion') = ?`
		args = append(args, region)
	}
	if epci != "" {
		query += ` AND json_extract(data, '$.codeEpci') = ?`
		args = append(args, epci)
	}
	rows, err := db.DB().QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query communes: %w", err)
	}
	out := make([]geoCommune, 0)
	for rows.Next() {
		var raw sql.NullString
		if err := rows.Scan(&raw); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("scan commune: %w", err)
		}
		var c geoCommune
		if err := json.Unmarshal([]byte(raw.String), &c); err != nil {
			continue
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, fmt.Errorf("iterate communes: %w", err)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("close rows: %w", err)
	}
	return out, nil
}

// maxStdinBytes caps batch input; larger input is rejected, never truncated.
const maxStdinBytes = 8 << 20

// readStdinLines returns trimmed non-empty lines from the command's stdin.
// Input over maxStdinBytes is a usage error so no row is silently dropped.
func readStdinLines(cmd *cobra.Command) ([]string, error) {
	data, err := io.ReadAll(io.LimitReader(cmd.InOrStdin(), maxStdinBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxStdinBytes {
		return nil, usageErr(fmt.Errorf("stdin exceeds %d MiB; split the batch into smaller runs", maxStdinBytes>>20))
	}
	lines := make([]string, 0)
	for _, l := range strings.Split(string(data), "\n") {
		l = strings.TrimSpace(strings.TrimSuffix(l, "\r"))
		if l != "" && !strings.HasPrefix(l, "#") {
			lines = append(lines, l)
		}
	}
	return lines, nil
}

// geoMirrorComplete reports whether resourceType finished an unscoped full
// sync (sync_state.last_attempt_complete = 1, empty scope, rows counted).
// Rows written through from live reads or an interrupted sync do not count,
// so callers must not treat a missing row as proof of absence.
func geoMirrorComplete(ctx context.Context, db *store.Store, resourceType string) (bool, error) {
	var complete, count int
	var scope sql.NullString
	err := db.DB().QueryRowContext(ctx,
		`SELECT last_attempt_complete, COALESCE(total_count, 0), scope_key FROM sync_state WHERE resource_type = ?`,
		resourceType).Scan(&complete, &count, &scope)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("reading sync state for %s: %w", resourceType, err)
	}
	return complete == 1 && count > 0 && scope.String == "", nil
}

// warnIfMirrorIncomplete prints a stderr warning when a local command is about
// to answer from a partial communes mirror.
func warnIfMirrorIncomplete(ctx context.Context, cmd *cobra.Command, db *store.Store, resourceType string) {
	if ok, err := geoMirrorComplete(ctx, db, resourceType); err == nil && !ok {
		fmt.Fprintf(cmd.ErrOrStderr(), "warning: local %s mirror is incomplete (no finished full sync); results may be missing rows. Run '%s sync --resources %s'.\n", resourceType, geoCLIName, resourceType)
	}
}
