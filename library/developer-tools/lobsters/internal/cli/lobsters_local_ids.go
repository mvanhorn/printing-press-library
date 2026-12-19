// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"net/url"
	"strings"
)

// localResourceIDFromPath maps a Lobsters request path to the key a resource
// is stored under. Lobsters routes carry a ".json" suffix (/s/abc123.json) and
// user routes a "~" prefix (/~alice.json); the store keys rows by the bare
// short_id or username. Paginated feed paths (/page/2.json,
// /t/go/page/1.json) name a feed page, not a stored row, so ok is false.
func localResourceIDFromPath(path string) (id string, ok bool) {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) >= 2 && parts[len(parts)-2] == "page" {
		return "", false
	}
	last := parts[len(parts)-1]
	if unescaped, err := url.PathUnescape(last); err == nil {
		last = unescaped
	}
	last = strings.TrimSuffix(last, ".json")
	last = strings.TrimPrefix(last, "~")
	if last == "" {
		return "", false
	}
	return last, true
}

var storyDetailCompactFields = []string{
	"short_id", "short_id_url", "created_at", "title", "url", "score",
	"comment_count", "comments_url", "submitter_user", "tags",
}

// storyCommentCompactFields keeps what an agent needs to read the discussion
// and rebuild the thread: text, author, and the parent/depth links.
var storyCommentCompactFields = []string{
	"short_id", "created_at", "depth", "parent_comment", "commenting_user",
	"score", "comment_plain", "is_deleted", "is_moderated",
}

// compactStoryDetail compacts a single story with its comments for
// --compact/--agent. The generic compactor treats the comments array as the
// payload list and filters each comment by story fields, which dropped the
// comment text and thread links; this keeps both levels explicitly.
func compactStoryDetail(data json.RawMessage) json.RawMessage {
	var story map[string]any
	if err := json.Unmarshal(data, &story); err != nil || story == nil {
		return data
	}
	// Only reshape real story payloads; dry-run previews ({"dry_run": true})
	// and other shapes pass through untouched.
	if _, ok := story["short_id"]; !ok {
		if _, ok := story["comments"]; !ok {
			return data
		}
	}
	out := pickFields(story, storyDetailCompactFields)
	// Keep the post text: the plain form when present, otherwise the HTML.
	if v, ok := story["description_plain"]; ok {
		out["description_plain"] = v
	} else if v, ok := story["description"]; ok {
		out["description"] = v
	}
	if raw, ok := story["comments"].([]any); ok {
		comments := make([]any, 0, len(raw))
		for _, c := range raw {
			if cm, ok := c.(map[string]any); ok {
				comments = append(comments, pickFields(cm, storyCommentCompactFields))
			} else {
				comments = append(comments, c)
			}
		}
		out["comments"] = comments
	}
	b, err := json.Marshal(out)
	if err != nil {
		return data
	}
	return b
}

func pickFields(obj map[string]any, keys []string) map[string]any {
	out := make(map[string]any, len(keys))
	for _, k := range keys {
		if v, ok := obj[k]; ok {
			out[k] = v
		}
	}
	return out
}
