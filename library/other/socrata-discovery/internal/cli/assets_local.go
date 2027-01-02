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

	"github.com/mvanhorn/printing-press-library/library/other/socrata-discovery/internal/store"
)

// lookupStoredAssets reads synced assets by their 4x4 ids. The generic local
// resolver keys a non-list read on the last path segment, which for the
// catalog's single /v1 endpoint is "v1", so `assets get` looks ids up here.
func lookupStoredAssets(db *store.Store, ids []string) ([]json.RawMessage, []string, error) {
	storedType, err := resolveStoredResourceType(db, "assets", "/v1")
	if err != nil {
		return nil, nil, err
	}
	var found []json.RawMessage
	var missing []string
	for _, id := range ids {
		raw, err := db.Get(storedType, id)
		if errors.Is(err, sql.ErrNoRows) {
			missing = append(missing, id)
			continue
		}
		if err != nil {
			return nil, nil, err
		}
		found = append(found, raw)
	}
	return found, missing, nil
}

// readStoredAssets opens the local store and returns the requested assets as
// a JSON array with local provenance.
func readStoredAssets(ctx context.Context, flags *rootFlags, ids []string, reason string, warn io.Writer) (json.RawMessage, DataProvenance, error) {
	db, err := openStoreForRead(ctx, "socrata-discovery-pp-cli")
	if err != nil {
		return nil, DataProvenance{}, err
	}
	if db == nil {
		return nil, DataProvenance{}, notFoundErr(fmt.Errorf("no local data; run 'socrata-discovery-pp-cli sync' first"))
	}
	defer db.Close()
	found, missing, err := lookupStoredAssets(db, ids)
	if err != nil {
		return nil, DataProvenance{}, err
	}
	if len(found) == 0 {
		return nil, DataProvenance{}, notFoundErr(fmt.Errorf("no synced asset matches %s", strings.Join(ids, ", ")))
	}
	if len(missing) > 0 && warn != nil {
		fmt.Fprintf(warn, "warning: not in the local store: %s\n", strings.Join(missing, ", "))
	}
	data, err := json.Marshal(found)
	if err != nil {
		return nil, DataProvenance{}, err
	}
	return data, attachFreshness(localProvenance(db, "assets", reason), flags), nil
}
