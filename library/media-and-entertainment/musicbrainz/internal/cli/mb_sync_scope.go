// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"fmt"
	"strings"
)

// MusicBrainz list endpoints only answer a Lucene search (query=) or a browse
// scoped to one linked entity (artist=<mbid>, release=<mbid>, ...). An
// unscoped GET /artist returns HTTP 400, so sync syncs only genre by default
// and refuses scoped resources that carry no scope.

// mbUnscopedSyncResources are the resources MusicBrainz serves without a scope.
var mbUnscopedSyncResources = map[string]bool{"genre": true}

// mbSyncPagingKeys never count as a scope.
var mbSyncPagingKeys = map[string]bool{"limit": true, "offset": true, "fmt": true, "inc": true, "type": true, "status": true, "release-group-status": true}

func mbDefaultSyncResources() []string { return []string{"genre"} }

func mbHasScope(m map[string]string) bool {
	for k, v := range m {
		if !mbSyncPagingKeys[strings.ToLower(k)] && strings.TrimSpace(v) != "" {
			return true
		}
	}
	return false
}

// mbCheckSyncScope returns a usage error naming the first selected resource
// that needs a search query or linked-entity filter and has none.
func mbCheckSyncScope(resources []string, p *syncUserParams) error {
	for _, r := range resources {
		if mbUnscopedSyncResources[r] {
			continue
		}
		if p != nil && (mbHasScope(p.flatGlobal) || mbHasScope(p.trueGlobal) || mbHasScope(p.perResource[r])) {
			continue
		}
		return fmt.Errorf("MusicBrainz cannot list %q without a scope: pass a search query (--resource-param %s:query=<lucene query>) or a linked-entity MBID (--resource-param %s:<linked-entity>=<mbid>, for example release-group:artist=<artist-mbid>)", r, r, r)
	}
	return nil
}
