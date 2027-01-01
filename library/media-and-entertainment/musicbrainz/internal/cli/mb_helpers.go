// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/musicbrainz/internal/client"

	"github.com/spf13/cobra"
)

// Shared helpers for the hand-written MusicBrainz compound commands
// (discography, tracklist, credits, match, resolve, members, versions, xref,
// cover). Every call goes through the generated client so the User-Agent,
// Accept header, 1 req/s limiter and 503 retry policy apply uniformly.

var mbidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// isMBID reports whether s is a MusicBrainz identifier (a UUID).
func isMBID(s string) bool { return mbidPattern.MatchString(strings.TrimSpace(s)) }

// mbObject is a decoded MusicBrainz JSON object.
type mbObject = map[string]any

// mbGetObject performs a GET through the generated client and decodes the
// response as a JSON object.
func mbGetObject(ctx context.Context, c *client.Client, path string, params map[string]string) (mbObject, error) {
	data, err := c.Get(ctx, path, params)
	if err != nil {
		return nil, err
	}
	var obj mbObject
	if err := json.Unmarshal(data, &obj); err != nil {
		return nil, fmt.Errorf("decoding %s response: %w", path, err)
	}
	if obj == nil {
		obj = mbObject{}
	}
	return obj, nil
}

// isNotFound reports whether err is an upstream 404 (or 400 for malformed IDs,
// which MusicBrainz returns for invalid identifiers).
func isNotFound(err error) bool {
	var apiErr *client.APIError
	if errors.As(err, &apiErr) {
		return apiErr.StatusCode == http.StatusNotFound || apiErr.StatusCode == http.StatusBadRequest
	}
	return false
}

func str(m mbObject, key string) string {
	if m == nil {
		return ""
	}
	switch v := m[key].(type) {
	case string:
		return v
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(v)
	}
	return ""
}

func obj(m mbObject, key string) mbObject {
	if m == nil {
		return nil
	}
	if v, ok := m[key].(map[string]any); ok {
		return v
	}
	return nil
}

func objs(m mbObject, key string) []mbObject {
	if m == nil {
		return nil
	}
	raw, ok := m[key].([]any)
	if !ok {
		return nil
	}
	out := make([]mbObject, 0, len(raw))
	for _, r := range raw {
		if o, ok := r.(map[string]any); ok {
			out = append(out, o)
		}
	}
	return out
}

func strs(m mbObject, key string) []string {
	out := []string{}
	if m == nil {
		return out
	}
	raw, ok := m[key].([]any)
	if !ok {
		return out
	}
	for _, r := range raw {
		if s, ok := r.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func num(m mbObject, key string) (float64, bool) {
	if m == nil {
		return 0, false
	}
	v, ok := m[key].(float64)
	return v, ok
}

// artistCreditString renders an artist-credit array the way MusicBrainz does
// ("Artist A feat. Artist B").
func artistCreditString(m mbObject) string {
	var b strings.Builder
	for _, credit := range objs(m, "artist-credit") {
		name := str(credit, "name")
		if name == "" {
			name = str(obj(credit, "artist"), "name")
		}
		b.WriteString(name)
		b.WriteString(str(credit, "joinphrase"))
	}
	return strings.TrimSpace(b.String())
}

// formatLength renders a millisecond duration as m:ss.
func formatLength(ms float64) string {
	if ms <= 0 {
		return ""
	}
	total := int(ms/1000 + 0.5)
	return fmt.Sprintf("%d:%02d", total/60, total%60)
}

// parseDuration accepts "6:23", "1:02:03", "383" or "383s" and returns seconds.
// Negative and non-finite values are rejected.
func parseDuration(s string) (float64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, nil
	}
	finite := func(v float64) bool { return v >= 0 && !math.IsInf(v, 0) && !math.IsNaN(v) }
	if strings.Contains(s, ":") {
		parts := strings.Split(s, ":")
		total := 0.0
		for _, p := range parts {
			v, err := strconv.ParseFloat(p, 64)
			if err != nil || !finite(v) {
				return 0, fmt.Errorf("invalid duration %q (use m:ss)", s)
			}
			total = total*60 + v
		}
		return total, nil
	}
	if v, err := strconv.ParseFloat(strings.TrimSuffix(s, "s"), 64); err == nil && finite(v) {
		return v, nil
	}
	return 0, fmt.Errorf("invalid duration %q (use m:ss or seconds)", s)
}

// luceneEscape quotes a value for a fielded Lucene phrase query.
func luceneEscape(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	return strings.ReplaceAll(s, `"`, `\"`)
}

// resolveEntityID turns a name or MBID into an MBID by running a one-result
// search when needed. It returns the MBID and the display name (empty when an
// MBID was supplied directly).
func resolveEntityID(ctx context.Context, c *client.Client, entity, input string) (string, string, error) {
	input = strings.TrimSpace(input)
	if isMBID(input) {
		return strings.ToLower(input), "", nil
	}
	plural := entity + "s"
	if entity == "series" {
		plural = "series"
	}
	res, err := mbGetObject(ctx, c, "/"+entity, map[string]string{"query": `"` + luceneEscape(input) + `"`, "limit": "1"})
	if err != nil {
		return "", "", err
	}
	hits := objs(res, plural)
	if len(hits) == 0 {
		return "", "", notFoundErr(fmt.Errorf("no %s matches %q", entity, input))
	}
	name := str(hits[0], "name")
	if name == "" {
		name = str(hits[0], "title")
	}
	return str(hits[0], "id"), name, nil
}

// splitArtistTitle splits "Artist - Title" input. ok is false when no
// separator is present.
func splitArtistTitle(s string) (artist, title string, ok bool) {
	for _, sep := range []string{" - ", " – ", " — "} {
		if i := strings.Index(s, sep); i > 0 {
			return strings.TrimSpace(s[:i]), strings.TrimSpace(s[i+len(sep):]), true
		}
	}
	return "", "", false
}

// relationRow is one flattened MusicBrainz relationship.
type relationRow struct {
	Level      string   `json:"level"`
	Role       string   `json:"role"`
	Artist     string   `json:"artist,omitempty"`
	ArtistID   string   `json:"artist_id,omitempty"`
	Attributes []string `json:"attributes"`
	Track      string   `json:"track,omitempty"`
	TargetType string   `json:"target_type"`
	Begin      string   `json:"begin,omitempty"`
	End        string   `json:"end,omitempty"`
}

// externalService classifies a URL by host and extracts a stable external ID
// when the service has one.
func externalService(raw string) (service, id string) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", ""
	}
	host := strings.TrimPrefix(strings.ToLower(u.Host), "www.")
	segs := strings.FieldsFunc(u.Path, func(r rune) bool { return r == '/' })
	last := ""
	if len(segs) > 0 {
		last = segs[len(segs)-1]
	}
	switch {
	case strings.HasSuffix(host, "wikidata.org"):
		return "wikidata", last
	case strings.HasSuffix(host, "discogs.com"):
		return "discogs", last
	case host == "open.spotify.com":
		return "spotify", last
	case strings.HasSuffix(host, "allmusic.com"):
		return "allmusic", last
	case strings.HasSuffix(host, "bandcamp.com"):
		return "bandcamp", ""
	case host == "music.apple.com" || host == "itunes.apple.com":
		return "apple_music", strings.TrimPrefix(last, "id")
	case strings.HasSuffix(host, "deezer.com"):
		return "deezer", last
	case strings.HasSuffix(host, "tidal.com"):
		return "tidal", last
	case strings.HasSuffix(host, "youtube.com"), host == "youtu.be":
		return "youtube", youtubeID(host, u, segs, last)
	case strings.HasSuffix(host, "soundcloud.com"):
		return "soundcloud", last
	case strings.HasSuffix(host, "last.fm"):
		return "lastfm", last
	case strings.HasSuffix(host, "genius.com"):
		return "genius", last
	case strings.HasSuffix(host, "imdb.com"):
		return "imdb", last
	case strings.HasSuffix(host, "setlist.fm"):
		return "setlistfm", ""
	case strings.HasSuffix(host, "songkick.com"):
		return "songkick", ""
	case strings.HasSuffix(host, "rateyourmusic.com"):
		return "rateyourmusic", ""
	case strings.HasSuffix(host, "viaf.org"):
		return "viaf", last
	}
	return "", ""
}

func sortStrings(in []string) []string {
	sort.Strings(in)
	return in
}

// emitRows prints envelope as filtered JSON for machine consumers, or rows as
// the generated human table otherwise.
func emitRows(cmd *cobra.Command, flags *rootFlags, envelope any, rows any) error {
	if !wantsHumanTable(cmd.OutOrStdout(), flags) {
		return printJSONFiltered(cmd.OutOrStdout(), envelope, flags)
	}
	data, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	var items []map[string]any
	if err := json.Unmarshal(data, &items); err != nil || len(items) == 0 {
		fmt.Fprintln(cmd.OutOrStdout(), "No results.")
		return nil
	}
	return printAutoTable(cmd.OutOrStdout(), items)
}

// youtubeID extracts the identifier from a YouTube link: the v= parameter for
// watch links, the path segment after /shorts/, /embed/ or /live/, the first
// path segment of a youtu.be short link, and otherwise the last path segment
// (channel and user IDs).
func youtubeID(host string, u *url.URL, segs []string, last string) string {
	if host == "youtu.be" {
		if len(segs) > 0 {
			return segs[0]
		}
		return ""
	}
	if v := u.Query().Get("v"); v != "" {
		return v
	}
	if len(segs) >= 2 {
		switch segs[0] {
		case "shorts", "embed", "live", "v":
			return segs[1]
		}
	}
	if last == "watch" {
		return ""
	}
	return last
}
