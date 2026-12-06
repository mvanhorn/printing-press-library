// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/health/npi-registry/internal/client"
	"github.com/mvanhorn/printing-press-library/library/health/npi-registry/internal/store"
)

// resolveProviderGet reads one NPI record. The registry addresses a record
// with a query parameter (/api/?number=<npi>), so the generic single-record
// local reader, which keys on the last path segment, would look up "api".
// Local reads and the auto network fallback resolve the record by NPI.
func resolveProviderGet(ctx context.Context, c *client.Client, flags *rootFlags, path string, params map[string]string, hintWriter io.Writer) (json.RawMessage, DataProvenance, error) {
	number := strings.TrimSpace(params["number"])
	switch flags.dataSource {
	case "local":
		data, prov, err := localProviderByNPI(ctx, number, "user_requested")
		return data, attachFreshness(prov, flags), err
	case "live":
		return resolveReadWithStrategyAndResponsePath(ctx, c, flags, "live", "providers", false, path, params, nil, "results", hintWriter)
	}
	data, prov, err := resolveReadWithStrategyAndResponsePath(ctx, c, flags, "live", "providers", false, path, params, nil, "results", hintWriter)
	if err == nil {
		if prov.Source == "live" {
			writeThroughCache(ctx, "providers", data)
		}
		return data, prov, nil
	}
	if !isNetworkError(err) {
		return nil, DataProvenance{}, err
	}
	fallback, fallbackProv, fallbackErr := localProviderByNPI(ctx, number, networkFallbackReason)
	if fallbackErr != nil {
		return nil, DataProvenance{}, localFallbackError(err, fallbackErr)
	}
	return fallback, attachFreshness(fallbackProv, flags), nil
}

// localProviderByNPI returns the newest saved copy of one NPI record, as a
// one-element array matching the live "results" shape. It checks both the
// providers table (written by live reads) and the snapshot cache (written by
// roster check, providers summary/licenses/diff). It never calls the network.
func localProviderByNPI(ctx context.Context, number, reason string) (json.RawMessage, DataProvenance, error) {
	if number == "" {
		return nil, DataProvenance{}, fmt.Errorf("an NPI number is required")
	}
	db, err := openStoreForRead(ctx, "npi-registry-pp-cli")
	if err != nil {
		return nil, DataProvenance{}, fmt.Errorf("opening local database: %w", err)
	}
	if db == nil {
		return nil, DataProvenance{}, fmt.Errorf("no local data. Look the NPI up live first (providers get %s), or run roster check / providers summary", number)
	}
	defer db.Close()

	raw, when, err := newestLocalProvider(ctx, db, number)
	if err != nil {
		return nil, DataProvenance{}, fmt.Errorf("querying local store: %w", err)
	}
	if raw == nil {
		return nil, DataProvenance{}, fmt.Errorf("NPI %s not found in the local store. Look it up live first (providers get %s)", number, number)
	}
	prov := DataProvenance{Source: "local", Reason: reason, ResourceType: "providers"}
	if !when.IsZero() {
		prov.SyncedAt = &when
	}
	out, err := json.Marshal([]json.RawMessage{raw})
	if err != nil {
		return nil, DataProvenance{}, err
	}
	return out, prov, nil
}

func newestLocalProvider(ctx context.Context, db *store.Store, number string) (json.RawMessage, time.Time, error) {
	var best json.RawMessage
	var bestAt time.Time

	var data, syncedAt string
	err := db.DB().QueryRowContext(ctx,
		`SELECT data, synced_at FROM providers WHERE CAST(number AS TEXT) = ? ORDER BY synced_at DESC LIMIT 1`,
		number).Scan(&data, &syncedAt)
	switch {
	case err == nil:
		best = json.RawMessage(data)
		bestAt, _ = time.Parse(time.RFC3339, syncedAt)
	case errors.Is(err, sql.ErrNoRows), isMissingTable(err):
	default:
		return nil, time.Time{}, err
	}

	snap, err := loadSnapshot(ctx, db, number)
	switch {
	case err == nil && snap != nil:
		if best == nil || snap.FetchedAt.After(bestAt) {
			best, bestAt = snap.Raw, snap.FetchedAt
		}
	case err != nil && !isMissingTable(err):
		return nil, time.Time{}, err
	}
	return best, bestAt, nil
}

// isMissingTable reports a read-only open of a store that predates a table.
func isMissingTable(err error) bool {
	return err != nil && strings.Contains(err.Error(), "no such table")
}
