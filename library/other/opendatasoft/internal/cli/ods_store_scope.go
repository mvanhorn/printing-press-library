// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/other/opendatasoft/internal/config"
)

// odsDefaultPortal is the portal whose store keeps the plain data.db name.
const odsDefaultPortal = "https://public.opendatasoft.com/api/explore/v2.1"

// storeConfigPath is the --config value of the running command, so the store
// path follows the same portal the client talks to.
var storeConfigPath string

// portalStoreSuffix returns "" for the default portal, otherwise a short hash
// of the configured base URL. Sync state lives inside the store, so the sync
// timestamp is scoped by portal too.
func portalStoreSuffix() string {
	cfg, err := config.Load(storeConfigPath)
	if err != nil || cfg == nil {
		return ""
	}
	return portalStoreSuffixFor(cfg.BaseURL)
}

func portalStoreSuffixFor(baseURL string) string {
	norm := strings.ToLower(strings.TrimRight(strings.TrimSpace(baseURL), "/"))
	if norm == "" || norm == odsDefaultPortal {
		return ""
	}
	sum := sha256.Sum256([]byte(norm))
	return "portal-" + hex.EncodeToString(sum[:])[:12]
}
