// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"strconv"
	"strings"
	"sync"

	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/bluesky/internal/client"
)

// Shared helpers for the hand-written Bluesky commands: bsky.app URL to
// AT-URI normalization, minimal view structs, and paged XRPC readers.

// Record collection NSIDs, composed from their lexicon namespaces.
const (
	nsBskyFeed     = "app.bsky.feed"
	nsBskyGraph    = "app.bsky.graph"
	collectionPost = nsBskyFeed + ".post"
	collectionPack = nsBskyGraph + ".starterpack"
)

const (
	xrpcBase       = "/xrpc/"
	bskyWebBase    = "https://bsky.app"
	maxProfileBulk = 25
)

// bskyProfile is the subset of app.bsky.actor.defs#profileView(Detailed)
// the hand-written commands read.
type bskyProfile struct {
	DID            string `json:"did"`
	Handle         string `json:"handle"`
	DisplayName    string `json:"displayName,omitempty"`
	FollowersCount int    `json:"followersCount,omitempty"`
	FollowsCount   int    `json:"followsCount,omitempty"`
	PostsCount     int    `json:"postsCount,omitempty"`
	CreatedAt      string `json:"createdAt,omitempty"`
}

type bskyFacet struct {
	Features []struct {
		Type string `json:"$type"`
		URI  string `json:"uri,omitempty"`
		Tag  string `json:"tag,omitempty"`
		DID  string `json:"did,omitempty"`
	} `json:"features"`
}

type bskyPostRecord struct {
	Text      string          `json:"text"`
	CreatedAt string          `json:"createdAt"`
	Langs     []string        `json:"langs,omitempty"`
	Facets    []bskyFacet     `json:"facets,omitempty"`
	Reply     json.RawMessage `json:"reply,omitempty"`
}

// bskyExternal is the link card of an app.bsky.embed.external view.
type bskyExternal struct {
	URI string `json:"uri"`
}

type bskyPost struct {
	URI    string         `json:"uri"`
	CID    string         `json:"cid"`
	Author bskyProfile    `json:"author"`
	Record bskyPostRecord `json:"record"`
	Embed  *struct {
		Type     string        `json:"$type"`
		External *bskyExternal `json:"external,omitempty"`
		Media    *struct {
			External *bskyExternal `json:"external,omitempty"`
		} `json:"media,omitempty"`
	} `json:"embed,omitempty"`
	ReplyCount  int    `json:"replyCount"`
	RepostCount int    `json:"repostCount"`
	LikeCount   int    `json:"likeCount"`
	QuoteCount  int    `json:"quoteCount"`
	IndexedAt   string `json:"indexedAt"`
}

// atURIParts splits at://<authority>/<collection>/<rkey>.
func atURIParts(u string) (authority, collection, rkey string, ok bool) {
	rest, found := strings.CutPrefix(u, "at://")
	if !found {
		return "", "", "", false
	}
	parts := strings.Split(rest, "/")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return "", "", "", false
	}
	return parts[0], parts[1], parts[2], true
}

// normalizeRecordURI accepts an AT-URI or a bsky.app web URL and returns the
// AT-URI for the given collection. kind is the bsky.app path segment
// ("post", "lists", "feed") or "starter-pack".
func normalizeRecordURI(input, collection, kind string) (string, error) {
	in := strings.TrimSpace(input)
	if in == "" {
		return "", fmt.Errorf("empty URI")
	}
	if strings.HasPrefix(in, "at://") {
		_, coll, _, ok := atURIParts(in)
		if !ok {
			return "", fmt.Errorf("malformed AT-URI %q (want at://<handle-or-did>/%s/<rkey>)", in, collection)
		}
		if coll != collection {
			return "", fmt.Errorf("AT-URI %q is a %s record, want %s", in, coll, collection)
		}
		return in, nil
	}
	u, err := url.Parse(in)
	if err != nil || u.Host == "" {
		return "", fmt.Errorf("%q is not an AT-URI or a bsky.app URL", in)
	}
	host := strings.TrimPrefix(strings.ToLower(u.Host), "www.")
	if host != "bsky.app" {
		return "", fmt.Errorf("unsupported host %q: pass an AT-URI or a bsky.app URL", u.Host)
	}
	segs := strings.Split(strings.Trim(u.Path, "/"), "/")
	switch kind {
	case "starter-pack":
		// /starter-pack/<handle-or-did>/<rkey>
		if len(segs) == 3 && (segs[0] == "starter-pack" || segs[0] == "start") {
			return "at://" + segs[1] + "/" + collection + "/" + segs[2], nil
		}
	default:
		// /profile/<handle-or-did>/<kind>/<rkey>
		if len(segs) == 4 && segs[0] == "profile" && segs[2] == kind {
			return "at://" + segs[1] + "/" + collection + "/" + segs[3], nil
		}
	}
	return "", fmt.Errorf("could not read a %s from URL %q", kind, in)
}

func normalizePostURI(input string) (string, error) {
	return normalizeRecordURI(input, collectionPost, "post")
}

func normalizeStarterPackURI(input string) (string, error) {
	return normalizeRecordURI(input, collectionPack, "starter-pack")
}

// normalizeActor accepts a handle, @handle, DID, or bsky.app profile URL.
func normalizeActor(input string) (string, error) {
	in := strings.TrimSpace(input)
	in = strings.TrimPrefix(in, "@")
	if in == "" {
		return "", fmt.Errorf("empty actor")
	}
	if strings.HasPrefix(in, "http://") || strings.HasPrefix(in, "https://") {
		u, err := url.Parse(in)
		if err != nil {
			return "", fmt.Errorf("bad profile URL %q", input)
		}
		// Accept the bare host and its www. alias.
		if host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www."); host != "bsky.app" {
			return "", fmt.Errorf("only bsky.app profile URLs are supported, got %q", input)
		}
		segs := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(segs) >= 2 && segs[0] == "profile" {
			return segs[1], nil
		}
		return "", fmt.Errorf("could not read an actor from URL %q", input)
	}
	if strings.HasPrefix(in, "did:") || strings.Contains(in, ".") {
		return in, nil
	}
	return "", fmt.Errorf("%q is not a handle (e.g. bsky.app) or DID", input)
}

// postPermalink builds the bsky.app URL for a post AT-URI.
func postPermalink(uri, handle string) string {
	authority, _, rkey, ok := atURIParts(uri)
	if !ok {
		return ""
	}
	who := handle
	if who == "" || strings.HasSuffix(who, ".invalid") {
		who = authority
	}
	return bskyWebBase + "/profile/" + who + "/post/" + rkey
}

// sqlQuerier is the part of *sql.Tx the stateful commands use. They run
// their read and write in one transaction; the store opens with
// _txlock=immediate, so concurrent runs of the same command serialize.
type sqlQuerier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	PrepareContext(ctx context.Context, query string) (*sql.Stmt, error)
}

func xrpcGet(ctx context.Context, c *client.Client, method string, params map[string]string) (json.RawMessage, error) {
	return c.Get(ctx, xrpcBase+method, params)
}

// xrpcGetNoCache skips the response cache; stateful commands use it so a
// saved snapshot never records a cached list under a fresh timestamp.
func xrpcGetNoCache(ctx context.Context, c *client.Client, method string, params map[string]string) (json.RawMessage, error) {
	return c.GetNoCache(ctx, xrpcBase+method, params)
}

// resolveDID returns the DID for a handle or DID.
func resolveDID(ctx context.Context, c *client.Client, actor string) (string, error) {
	if strings.HasPrefix(actor, "did:") {
		return actor, nil
	}
	raw, err := xrpcGet(ctx, c, "com.atproto.identity.resolveHandle", map[string]string{"handle": actor})
	if err != nil {
		return "", fmt.Errorf("resolving handle %s: %w", actor, err)
	}
	var out struct {
		DID string `json:"did"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || out.DID == "" {
		return "", fmt.Errorf("resolving handle %s: no DID in response", actor)
	}
	return out.DID, nil
}

// pageActorList pages a cursor-based XRPC method whose response holds an
// array of profile views under field. It returns the profiles, the number of
// pages fetched, and whether the list ended (empty cursor) before maxPages.
// noCache bypasses the response cache for callers that persist the result.
func pageActorList(ctx context.Context, c *client.Client, method string, params map[string]string, field string, maxPages int, noCache bool) ([]bskyProfile, int, bool, error) {
	get := xrpcGet
	if noCache {
		get = xrpcGetNoCache
	}
	out := make([]bskyProfile, 0)
	cursor := ""
	pages := 0
	for pages < maxPages {
		p := map[string]string{"limit": "100"}
		for k, v := range params {
			p[k] = v
		}
		if cursor != "" {
			p["cursor"] = cursor
		}
		raw, err := get(ctx, c, method, p)
		if err != nil {
			return out, pages, false, err
		}
		pages++
		var env map[string]json.RawMessage
		if err := json.Unmarshal(raw, &env); err != nil {
			return out, pages, false, fmt.Errorf("decoding %s: %w", method, err)
		}
		var batch []bskyProfile
		if v, ok := env[field]; ok {
			if err := json.Unmarshal(v, &batch); err != nil {
				return out, pages, false, fmt.Errorf("decoding %s.%s: %w", method, field, err)
			}
		}
		out = append(out, batch...)
		cursor = ""
		if v, ok := env["cursor"]; ok {
			_ = json.Unmarshal(v, &cursor)
		}
		if cursor == "" {
			return out, pages, true, nil
		}
	}
	return out, pages, false, nil
}

// fetchProfiles hydrates DIDs or handles in batches of 25 via getProfiles,
// running up to four batches at once. Profiles from batches that succeeded
// are returned alongside the first batch error.
func fetchProfiles(ctx context.Context, c *client.Client, actors []string) (map[string]bskyProfile, error) {
	type result struct {
		batch    int
		profiles []bskyProfile
		err      error
	}
	batches := make([][]string, 0)
	for start := 0; start < len(actors); start += maxProfileBulk {
		batches = append(batches, actors[start:min(start+maxProfileBulk, len(actors))])
	}
	results := make(chan result, len(batches))
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for i, b := range batches {
		wg.Add(1)
		go func(i int, b []string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			vals := url.Values{}
			for _, a := range b {
				vals.Add("actors", a)
			}
			raw, err := c.GetWithHeadersValues(ctx, xrpcBase+"app.bsky.actor.getProfiles", vals, nil)
			if err != nil && ctx.Err() == nil {
				// One retry: a transient failure would otherwise drop up to
				// 25 accounts from the result.
				raw, err = c.GetWithHeadersValues(ctx, xrpcBase+"app.bsky.actor.getProfiles", vals, nil)
			}
			if err != nil {
				results <- result{batch: i, err: fmt.Errorf("getProfiles batch %d: %w", i+1, err)}
				return
			}
			var env struct {
				Profiles []bskyProfile `json:"profiles"`
			}
			if err := json.Unmarshal(raw, &env); err != nil {
				results <- result{batch: i, err: fmt.Errorf("decoding getProfiles batch %d: %w", i+1, err)}
				return
			}
			results <- result{batch: i, profiles: env.Profiles}
		}(i, b)
	}
	wg.Wait()
	close(results)
	out := make(map[string]bskyProfile, len(actors))
	var firstErr error
	firstBatch := len(batches)
	for r := range results {
		if r.err != nil {
			if r.batch < firstBatch {
				firstBatch, firstErr = r.batch, r.err
			}
			continue
		}
		for _, p := range r.profiles {
			out[p.DID] = p
		}
	}
	return out, firstErr
}

func capPages(n int) int {
	if n < 1 {
		return 1
	}
	return n
}

func itoa(n int) string { return strconv.Itoa(n) }

type (
	contextLike = context.Context
	clientLike  = *client.Client
)

// canonicalRecordURI rewrites a handle-authority AT-URI to its DID form.
// Some AppView methods (getPosts, getQuotes) only accept DID authorities.
func canonicalRecordURI(ctx context.Context, c *client.Client, uri string) (string, error) {
	authority, collection, rkey, ok := atURIParts(uri)
	if !ok {
		return "", fmt.Errorf("malformed AT-URI %q", uri)
	}
	did, err := resolveDID(ctx, c, authority)
	if err != nil {
		return "", err
	}
	return "at://" + did + "/" + collection + "/" + rkey, nil
}

// terminalLines escapes remote multi-line text for a terminal while keeping
// its line breaks: each line is escaped on its own and rejoined with sep.
func terminalLines(w io.Writer, s, sep string) string {
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lines[i] = terminalText(w, line)
	}
	return strings.Join(lines, sep)
}
