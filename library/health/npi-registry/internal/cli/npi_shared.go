// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/health/npi-registry/internal/client"
	"github.com/mvanhorn/printing-press-library/library/health/npi-registry/internal/npi"
	"github.com/mvanhorn/printing-press-library/library/health/npi-registry/internal/store"
)

const npiAPIPath = "/api/"

// npiSnapshot is a cached registry record.
type npiSnapshot struct {
	Provider  npi.Provider
	Raw       json.RawMessage
	FetchedAt time.Time
}

// fetchNPI looks one NPI up live, bypassing the HTTP response cache so a
// fresh check never reuses an old body. It returns (nil, nil, nil) when the
// registry has no record for the number.
func fetchNPI(ctx context.Context, c *client.Client, number string) (*npi.Provider, json.RawMessage, error) {
	data, err := c.GetNoCache(ctx, npiAPIPath, map[string]string{"version": "2.1", "number": number})
	if err != nil {
		return nil, nil, err
	}
	var env struct {
		Results []json.RawMessage `json:"results"`
	}
	if err := json.Unmarshal(data, &env); err != nil {
		return nil, nil, fmt.Errorf("parsing registry response for %s: %w", number, err)
	}
	if len(env.Results) == 0 {
		return nil, nil, nil
	}
	var p npi.Provider
	if err := json.Unmarshal(env.Results[0], &p); err != nil {
		return nil, nil, fmt.Errorf("parsing record %s: %w", number, err)
	}
	return &p, env.Results[0], nil
}

// searchNPI runs one registry search page and returns the parsed providers.
func searchNPI(ctx context.Context, c *client.Client, params map[string]string) ([]npi.Provider, error) {
	q := map[string]string{"version": "2.1"}
	for k, v := range params {
		if strings.TrimSpace(v) != "" {
			q[k] = v
		}
	}
	data, err := c.Get(ctx, npiAPIPath, q)
	if err != nil {
		return nil, err
	}
	return npi.ParseResults(data)
}

// openSnapshotStore opens the local store, creating it when write is true.
// It returns (nil, nil) when write is false and no database exists yet.
func openSnapshotStore(ctx context.Context, dbPath string, write bool) (*store.Store, error) {
	if dbPath == "" {
		dbPath = defaultDBPath("npi-registry-pp-cli")
	}
	// NPI_REGISTRY_NO_LOCAL_DATA=1: never create a store; read one only if
	// it already exists, and saveSnapshot writes nothing.
	if localDataDisabled() {
		write = false
	}
	if !write {
		if _, err := os.Stat(dbPath); errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
	}
	return store.OpenWithContext(ctx, dbPath)
}

// closeSnapshotStore closes db when one was opened; openSnapshotStore returns
// nil when local data is disabled or a read-only open finds no database.
func closeSnapshotStore(db *store.Store) {
	if db != nil {
		_ = db.Close()
	}
}

func saveSnapshot(ctx context.Context, db *store.Store, number string, raw json.RawMessage) error {
	if db == nil || len(raw) == 0 || localDataDisabled() {
		return nil
	}
	_, err := db.DB().ExecContext(ctx,
		`INSERT INTO npi_snapshots(npi, data, fetched_at) VALUES(?, ?, ?)
		 ON CONFLICT(npi) DO UPDATE SET data = excluded.data, fetched_at = excluded.fetched_at`,
		number, string(raw), time.Now().Unix())
	if err != nil {
		return fmt.Errorf("caching NPI %s: %w", number, err)
	}
	return nil
}

func loadSnapshot(ctx context.Context, db *store.Store, number string) (*npiSnapshot, error) {
	if db == nil {
		return nil, nil
	}
	var data string
	var fetched int64
	err := db.DB().QueryRowContext(ctx, `SELECT data, fetched_at FROM npi_snapshots WHERE npi = ?`, number).Scan(&data, &fetched)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var p npi.Provider
	if err := json.Unmarshal([]byte(data), &p); err != nil {
		return nil, fmt.Errorf("decoding cached NPI %s: %w", number, err)
	}
	return &npiSnapshot{Provider: p, Raw: json.RawMessage(data), FetchedAt: time.Unix(fetched, 0)}, nil
}

// listSnapshots returns cached snapshots fetched before cutoff (zero cutoff
// means all), oldest first. Rows are drained before returning.
func listSnapshots(ctx context.Context, db *store.Store, cutoff time.Time, only []string) ([]npiSnapshot, error) {
	out := make([]npiSnapshot, 0)
	if db == nil {
		return out, nil
	}
	query := `SELECT npi, data, fetched_at FROM npi_snapshots`
	var args []any
	var where []string
	if !cutoff.IsZero() {
		where = append(where, "fetched_at <= ?")
		args = append(args, cutoff.Unix())
	}
	if len(only) > 0 {
		marks := make([]string, len(only))
		for i, n := range only {
			marks[i] = "?"
			args = append(args, n)
		}
		where = append(where, "npi IN ("+strings.Join(marks, ",")+")")
	}
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}
	query += " ORDER BY fetched_at ASC, npi ASC"
	rows, err := db.DB().QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var number, data string
		var fetched int64
		if err := rows.Scan(&number, &data, &fetched); err != nil {
			return nil, err
		}
		var p npi.Provider
		if err := json.Unmarshal([]byte(data), &p); err != nil {
			return nil, fmt.Errorf("decoding cached NPI %s: %w", number, err)
		}
		out = append(out, npiSnapshot{Provider: p, Raw: json.RawMessage(data), FetchedAt: time.Unix(fetched, 0)})
	}
	return out, rows.Err()
}

// splitNPIArgs accepts positional NPIs and comma/space separated lists.
func splitNPIArgs(args []string, csv string) []string {
	out := make([]string, 0, len(args))
	seen := map[string]bool{}
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	for _, a := range args {
		for _, f := range strings.FieldsFunc(a, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' || r == '\t' }) {
			add(f)
		}
	}
	for _, f := range strings.FieldsFunc(csv, func(r rune) bool { return r == ',' || r == ' ' }) {
		add(f)
	}
	return out
}

// npiLookup is one resolved NPI. Attempted reports whether a live request
// was made (successful or not), so callers can bound network use.
type npiLookup struct {
	NPI       string
	Provider  *npi.Provider
	Source    string // cache | live | none
	Err       error
	Invalid   string
	Attempted bool
	FetchedAt time.Time
}

// lookupNPIs resolves each NPI from cache (when ttl > 0 and the snapshot is
// fresher than ttl) or live, caching live results. ttl 0 always looks up
// live. fromCacheOnly returns any snapshot regardless of age and never makes
// a request. Invalid check digits are not sent to the registry.

func lookupNPIs(ctx context.Context, c *client.Client, db *store.Store, numbers []string, ttl time.Duration, fromCacheOnly bool) []npiLookup {
	out := make([]npiLookup, 0, len(numbers))
	for _, n := range numbers {
		l := npiLookup{NPI: n, Source: "none"}
		if ok, why := npi.ValidCheckDigit(n); !ok {
			l.Invalid = why
			out = append(out, l)
			continue
		}
		if snap, err := loadSnapshot(ctx, db, n); err == nil && snap != nil && (fromCacheOnly || (ttl > 0 && time.Since(snap.FetchedAt) <= ttl)) {
			p := snap.Provider
			l.Provider, l.Source, l.FetchedAt = &p, "cache", snap.FetchedAt
			out = append(out, l)
			continue
		}
		if fromCacheOnly {
			out = append(out, l)
			continue
		}
		l.Attempted = true
		p, raw, err := fetchNPI(ctx, c, n)
		if err != nil {
			l.Err = err
			out = append(out, l)
			continue
		}
		l.Source = "live"
		if p != nil {
			l.Provider = p
			if err := saveSnapshot(ctx, db, n, raw); err != nil {
				l.Err = err
			}
		}
		out = append(out, l)
	}
	return out
}

// registryMaxSkip is the largest skip the NPI Registry honors; larger values
// are silently clamped and return the same page again, so a search can reach
// at most registryMaxSkip+limit distinct results.
const registryMaxSkip = 1000

// requireValidNPIs rejects the first NPI with a bad check digit before any
// network call is made.
func requireValidNPIs(numbers []string) error {
	for _, n := range numbers {
		if ok, why := npi.ValidCheckDigit(n); !ok {
			return usageErr(fmt.Errorf("invalid NPI %s: %s", n, why))
		}
	}
	return nil
}

func itoa(n int) string { return strconv.Itoa(n) }
