// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"io"
	"sort"
)

// printNovelJSON prints a hand-built Lemmy view through the shared output
// pipeline while keeping every field the view carries under --agent/--compact.
// The views are already curated, and the generic frequency-based compaction
// otherwise drops sparse keys (a per-row "error" on one unreachable instance)
// and names it treats as verbose ("comments" counts, comment trees).
func printNovelJSON(w io.Writer, v any, flags *rootFlags) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	var decoded any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return err
	}
	seen := map[string]bool{}
	collectJSONKeys(decoded, seen)
	keep := make([]string, 0, len(seen))
	for k := range seen {
		keep = append(keep, k)
	}
	sort.Strings(keep)
	if len(keep) == 0 {
		return printJSONFiltered(w, v, flags)
	}
	return printJSONFilteredKeep(w, v, flags, keep...)
}

func collectJSONKeys(v any, seen map[string]bool) {
	switch t := v.(type) {
	case map[string]any:
		for k, child := range t {
			seen[k] = true
			collectJSONKeys(child, seen)
		}
	case []any:
		for _, child := range t {
			collectJSONKeys(child, seen)
		}
	}
}
