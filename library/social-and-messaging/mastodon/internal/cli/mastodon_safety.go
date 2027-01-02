// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"unicode"

	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/mastodon/internal/config"
)

// defaultInstanceHost is the instance whose store keeps the historical data.db name.
const defaultInstanceHost = "mastodon.social"

// storeConfigPath mirrors --config so store path resolution sees the same
// base_url as the API client. Set in the root PersistentPreRunE.
var storeConfigPath string

// storeInstanceOverride, when set, is the host a command queried instead of
// the configured instance (timelines public --instance). Store reads and
// write-through then use that instance's store so ids from two servers never
// mix. Reset in the root PersistentPreRunE.
var storeInstanceOverride string

// storeInstanceHost is the lowercased host of the instance whose store is in
// use: the per-command override, then MASTODON_BASE_URL, then config base_url,
// or "" when it cannot be resolved.
func storeInstanceHost() string {
	if h := strings.ToLower(strings.TrimSpace(storeInstanceOverride)); h != "" {
		return h
	}
	cfg, err := config.Load(storeConfigPath)
	if err != nil || cfg == nil {
		return ""
	}
	u, err := url.Parse(strings.TrimSpace(cfg.BaseURL))
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Host)
}

// storeInstanceLabel names the instance whose local store is in use.
func storeInstanceLabel() string {
	if h := storeInstanceHost(); h != "" {
		return h
	}
	return defaultInstanceHost
}

// storeFileForInstance returns the per-instance SQLite file name, or "" for
// the default instance (which keeps data.db). Mastodon ids are only unique
// within one server, so two instances must never share a store.
func storeFileForInstance(host string) string {
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "" || host == defaultInstanceHost {
		return ""
	}
	safe := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '.' || r == '-' {
			return r
		}
		return '_'
	}, host)
	return "data-" + safe + ".db"
}

// lastStatusID returns the id of the last item on a timeline page; it is the
// max_id for the next (older) page.
func lastStatusID(items []json.RawMessage) string {
	if len(items) == 0 {
		return ""
	}
	var s struct {
		ID string `json:"id"`
	}
	if json.Unmarshal(items[len(items)-1], &s) != nil {
		return ""
	}
	return s.ID
}

// linkTrendKey normalizes a trending link for cross-instance matching. Only
// the scheme and host are case-insensitive; the escaped path (so %2F stays
// distinct from /) and the raw query keep their bytes and order. Default
// ports, the fragment and a trailing slash are dropped.
func linkTrendKey(raw string) string {
	s := strings.TrimSpace(raw)
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return strings.TrimRight(s, "/")
	}
	scheme := strings.ToLower(u.Scheme)
	host := strings.ToLower(u.Hostname())
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	if port := u.Port(); port != "" && !(scheme == "https" && port == "443") && !(scheme == "http" && port == "80") {
		host += ":" + port
	}
	key := scheme + "://" + host + strings.TrimRight(u.EscapedPath(), "/")
	if u.RawQuery != "" {
		key += "?" + u.RawQuery
	}
	return key
}

// termSafe removes control characters (C0 except newline and tab, DEL, C1)
// so text from remote instances cannot drive the terminal.
func termSafe(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, s)
}

// termControlCode reports whether a \uXXXX escape names a control character
// that termSafe would drop.
func termControlCode(hex string) bool {
	n, err := strconv.ParseUint(hex, 16, 32)
	if err != nil {
		return false
	}
	return unicode.IsControl(rune(n)) && n != '\n' && n != '\t'
}

// termSafeJSON drops control characters from every JSON string value without
// re-encoding, so key order and numbers are untouched. Escaped backslashes
// are respected: a literal "\\u001b" in the text is kept.
func termSafeJSON(data json.RawMessage) json.RawMessage {
	if len(data) == 0 {
		return data
	}
	if !json.Valid(data) {
		return json.RawMessage(termSafe(string(data)))
	}
	out := make([]byte, 0, len(data))
	inString := false
	for i := 0; i < len(data); i++ {
		b := data[i]
		if !inString {
			if b == '"' {
				inString = true
			}
			out = append(out, b)
			continue
		}
		switch {
		case b == '"':
			inString = false
			out = append(out, b)
		case b == '\\' && i+1 < len(data):
			next := data[i+1]
			switch {
			case next == 'u' && i+5 < len(data) && termControlCode(string(data[i+2:i+6])):
				i += 5
			case next == 'b' || next == 'f' || next == 'r':
				i++
			default:
				out = append(out, b, next)
				i++
			}
		case b == 0xC2 && i+1 < len(data) && data[i+1] >= 0x80 && data[i+1] <= 0x9F:
			i++ // raw UTF-8 C1 control
		case b < 0x20 || b == 0x7F:
			// raw control byte (invalid inside JSON strings, but drop it anyway)
		default:
			out = append(out, b)
		}
	}
	return out
}

// timelineDefaultMaxPages bounds an unbounded (--max-pages 0) timeline sync.
// A public timeline goes back years; 25 pages of 40 is 1000 posts, well under
// the 300 requests per 5 minutes rate limit. An explicit --max-pages wins.
const timelineDefaultMaxPages = 25

func effectiveSyncMaxPages(resource string, maxPages int) int {
	if resource == "timelines" && maxPages == 0 {
		return timelineDefaultMaxPages
	}
	return maxPages
}
