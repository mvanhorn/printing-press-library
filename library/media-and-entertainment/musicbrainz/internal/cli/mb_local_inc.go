// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"strings"
)

// mbIncludeKeys maps a MusicBrainz ?inc= value to the top-level response keys
// that are present only when the object was fetched with that include. Any key
// in the list satisfies the include (the key differs per entity type).
var mbIncludeKeys = map[string][]string{
	"aliases":        {"aliases"},
	"tags":           {"tags"},
	"genres":         {"genres"},
	"ratings":        {"rating"},
	"annotation":     {"annotation"},
	"releases":       {"releases"},
	"recordings":     {"recordings", "media"},
	"release-groups": {"release-groups", "release-group"},
	"works":          {"works"},
	"labels":         {"label-info", "labels"},
	"artist-credits": {"artist-credit"},
	"isrcs":          {"isrcs"},
	"media":          {"media"},
}

// localMissingIncludes returns the includes in inc (plus-separated) that a
// saved object cannot prove it carries. Relationship includes (*-rels) count
// as covered only when the saved relations list has an entry of that target
// type: an empty or absent list is indistinguishable from "never fetched".
// Unknown includes are reported missing so local reads fail closed.
func localMissingIncludes(item json.RawMessage, inc string) []string {
	inc = strings.TrimSpace(inc)
	if inc == "" {
		return nil
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(item, &obj); err != nil {
		return strings.Split(inc, "+")
	}
	var relTargets map[string]bool
	var missing []string
	for _, part := range strings.FieldsFunc(inc, func(r rune) bool { return r == '+' || r == ' ' || r == ',' }) {
		part = strings.ToLower(strings.TrimSpace(part))
		if part == "" {
			continue
		}
		if target, ok := strings.CutSuffix(part, "-rels"); ok {
			if relTargets == nil {
				relTargets = map[string]bool{}
				var rels []struct {
					TargetType string `json:"target-type"`
				}
				_ = json.Unmarshal(obj["relations"], &rels)
				for _, r := range rels {
					relTargets[strings.ReplaceAll(r.TargetType, "_", "-")] = true
				}
			}
			if !relTargets[target] {
				missing = append(missing, part)
			}
			continue
		}
		covered := false
		for _, key := range mbIncludeKeys[part] {
			if _, ok := obj[key]; ok {
				covered = true
				break
			}
		}
		if !covered {
			missing = append(missing, part)
		}
	}
	return missing
}
