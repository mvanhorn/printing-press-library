// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/mastodon/internal/client"
	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/mastodon/internal/config"
)

// instanceClient returns a client pointed at host. An empty host keeps the
// configured base URL (MASTODON_BASE_URL or config file, default mastodon.social).
func instanceClient(flags *rootFlags, host string) (*client.Client, string, error) {
	if strings.TrimSpace(host) == "" {
		c, err := flags.newClient()
		if err != nil {
			return nil, "", err
		}
		return c, hostOf(c.RequestBaseURL()), nil
	}
	base, err := normalizeInstance(host)
	if err != nil {
		return nil, "", err
	}
	cfg, err := config.Load(flags.configPath)
	if err != nil {
		return nil, "", configErr(err)
	}
	cfg.BaseURL = base
	flags.applyTLSFlags(cfg)
	c := client.New(cfg, flags.timeout, flags.rateLimit)
	if tlsErr := c.TLSConfigError(); tlsErr != nil {
		return nil, "", configErr(tlsErr)
	}
	if flags.timeoutExplicit {
		c.SetTimeoutExplicit(true)
	}
	c.DryRun = flags.dryRun
	c.NoCache = flags.noCache
	if err := bindPlatformClient(c, flags); err != nil {
		return nil, "", err
	}
	if err := ApplyClientHooks(c); err != nil {
		return nil, "", err
	}
	// The host came from user or remote input: resolve it and refuse private
	// addresses at dial time, which also covers DNS rebinding and redirects.
	if err := c.RequirePublicDial(); err != nil {
		return nil, "", configErr(err)
	}
	return c, hostOf(base), nil
}

// normalizeInstance turns "fosstodon.org" or "https://fosstodon.org/" into
// "https://fosstodon.org". Only https origins are accepted.
func normalizeInstance(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", usageErr(fmt.Errorf("empty instance"))
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return "", usageErr(fmt.Errorf("invalid instance %q: use a hostname like fosstodon.org", raw))
	}
	if u.Scheme != "https" {
		return "", usageErr(fmt.Errorf("instance %q must use https", raw))
	}
	if blockedInstanceHost(u.Hostname()) {
		return "", usageErr(fmt.Errorf("instance %q points at a local or private address; use a public Mastodon host", raw))
	}
	return "https://" + strings.ToLower(u.Host), nil
}

// blockedInstanceHost rejects loopback, private and link-local literals plus
// localhost so status URLs from untrusted content cannot probe internal hosts.
func blockedInstanceHost(host string) bool {
	h := strings.ToLower(strings.TrimSuffix(host, "."))
	if h == "localhost" || strings.HasSuffix(h, ".localhost") {
		return true
	}
	ip := net.ParseIP(h)
	if ip == nil {
		return false
	}
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified()
}

func hostOf(base string) string {
	u, err := url.Parse(base)
	if err != nil || u.Host == "" {
		return base
	}
	return u.Host
}

// instanceList resolves repeated --instance flags; empty means the configured instance.
func instanceList(flags *rootFlags, hosts []string) []string {
	if len(hosts) > 0 {
		return hosts
	}
	return []string{""}
}

func getJSON(ctx context.Context, c *client.Client, path string, params map[string]string, out any) error {
	raw, err := c.Get(ctx, path, params)
	if err != nil {
		return err
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("decoding %s: %w", path, err)
	}
	return nil
}

var (
	htmlBreakRe = regexp.MustCompile(`(?i)<br\s*/?>|</p>\s*<p[^>]*>`)
	htmlTagRe   = regexp.MustCompile(`<[^>]+>`)
	spaceRe     = regexp.MustCompile(`[ \t]+`)
)

// stripHTML converts Mastodon status HTML into readable plain text.
func stripHTML(s string) string {
	s = htmlBreakRe.ReplaceAllString(s, "\n")
	s = htmlTagRe.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	// Drop control characters (e.g. decoded ESC) so remote posts cannot inject
	// terminal escape sequences into human output.
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, s)
	s = spaceRe.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

var statusURLIDRe = regexp.MustCompile(`/(?:@[^/]+|users/[^/]+/statuses|notice|statuses)/(\d+)`)

// parseStatusRef accepts a bare status id or a status URL from any instance.
// It returns the id and, for URLs, the instance host to query.
func parseStatusRef(ref string) (id string, host string, err error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return "", "", usageErr(fmt.Errorf("status id or URL is required"))
	}
	if !strings.Contains(ref, "/") {
		for _, r := range ref {
			if r < '0' || r > '9' {
				return "", "", usageErr(fmt.Errorf("invalid status id %q: expected digits or a status URL", ref))
			}
		}
		return ref, "", nil
	}
	u, perr := url.Parse(ref)
	if perr != nil || u.Host == "" {
		return "", "", usageErr(fmt.Errorf("invalid status URL %q", ref))
	}
	if u.Scheme != "https" {
		return "", "", usageErr(fmt.Errorf("status URL %q must use https", ref))
	}
	m := statusURLIDRe.FindStringSubmatch(u.Path)
	if m == nil {
		return "", "", usageErr(fmt.Errorf("could not find a status id in %q", ref))
	}
	return m[1], u.Host, nil
}

// splitAcct splits "user@domain" (leading @ allowed) into user and domain.
func splitAcct(acct string) (user, domain string) {
	acct = strings.TrimPrefix(strings.TrimSpace(acct), "@")
	if i := strings.Index(acct, "@"); i >= 0 {
		return acct[:i], acct[i+1:]
	}
	return acct, ""
}

// acctDomain returns the home domain of an account's acct field; local
// accounts (no @) belong to fallback.
func acctDomain(acct, fallback string) string {
	if _, d := splitAcct(acct); d != "" {
		return strings.ToLower(d)
	}
	return fallback
}

type countEntry struct {
	Key   string `json:"key"`
	Count int    `json:"count"`
}

func topCounts(m map[string]int, n int) []countEntry {
	out := make([]countEntry, 0, len(m))
	for k, v := range m {
		out = append(out, countEntry{Key: k, Count: v})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Key < out[j].Key
	})
	if n > 0 && len(out) > n {
		out = out[:n]
	}
	return out
}

// emitJSON prints v through the shared output pipeline so --json, --agent,
// --select, --csv and --compact behave like generated commands.
func emitJSON(flags *rootFlags, w interface{ Write([]byte) (int, error) }, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return printOutputWithFlags(w, raw, flags)
}

func atoiSafe(s string) int {
	n := 0
	for _, r := range strings.TrimSpace(s) {
		if r < '0' || r > '9' {
			return n
		}
		n = n*10 + int(r-'0')
	}
	return n
}

type mStatus struct {
	ID              string        `json:"id"`
	URI             string        `json:"uri"`
	URL             string        `json:"url"`
	CreatedAt       string        `json:"created_at"`
	Content         string        `json:"content"`
	SpoilerText     string        `json:"spoiler_text"`
	Language        string        `json:"language"`
	InReplyToID     string        `json:"in_reply_to_id"`
	RepliesCount    int           `json:"replies_count"`
	ReblogsCount    int           `json:"reblogs_count"`
	FavouritesCount int           `json:"favourites_count"`
	Account         mAccount      `json:"account"`
	Reblog          *mStatus      `json:"reblog"`
	Tags            []mTagRef     `json:"tags"`
	Card            *mCard        `json:"card"`
	Mentions        []mMentionRef `json:"mentions"`
}

type mAccount struct {
	ID             string `json:"id"`
	Username       string `json:"username"`
	Acct           string `json:"acct"`
	DisplayName    string `json:"display_name"`
	URL            string `json:"url"`
	FollowersCount int    `json:"followers_count"`
	FollowingCount int    `json:"following_count"`
	StatusesCount  int    `json:"statuses_count"`
	CreatedAt      string `json:"created_at"`
	Bot            bool   `json:"bot"`
}

type mTagRef struct {
	Name string `json:"name"`
}

type mCard struct {
	URL string `json:"url"`
}

type mMentionRef struct {
	Acct string `json:"acct"`
}

type mTagHistory struct {
	Day      string `json:"day"`
	Uses     string `json:"uses"`
	Accounts string `json:"accounts"`
}

type mTag struct {
	ID      string        `json:"id"`
	Name    string        `json:"name"`
	URL     string        `json:"url"`
	History []mTagHistory `json:"history"`
}

var linkNextRe = regexp.MustCompile(`<([^>]+)>\s*;\s*rel="next"`)

// nextLinkURL returns the rel="next" URL from a Mastodon Link header when it
// stays on the same host as base; Mastodon pages favourited_by/reblogged_by by
// an internal record id that only the Link header exposes.
func nextLinkURL(header, base string) string {
	m := linkNextRe.FindStringSubmatch(header)
	if m == nil {
		return ""
	}
	u, err := url.Parse(m[1])
	if err != nil || u.Scheme != "https" || !strings.EqualFold(u.Host, hostOf(base)) {
		return ""
	}
	return u.String()
}

// fetchAccountPages follows Link-header pagination for account lists and
// returns accounts de-duplicated by id. Requests go through the generated
// client's HTTP client (dial and redirect guards) and are paced by its rate.
func fetchAccountPages(ctx context.Context, c *client.Client, path string, pageSize, maxPages int) ([]mAccount, error) {
	hc := c.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: 30 * time.Second}
	}
	base := c.RequestBaseURL()
	var pace time.Duration
	if r := c.RateLimit(); r > 0 {
		pace = time.Duration(float64(time.Second) / r)
	}
	next := strings.TrimRight(base, "/") + path + "?limit=" + strconv.Itoa(pageSize)
	seen := map[string]bool{}
	out := make([]mAccount, 0)
	for p := 0; p < maxPages && next != ""; p++ {
		if p > 0 && pace > 0 {
			select {
			case <-ctx.Done():
				return out, ctx.Err()
			case <-time.After(pace):
			}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, next, nil)
		if err != nil {
			return out, err
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", "mastodon-pp-cli")
		resp, err := hc.Do(req)
		if err != nil {
			return out, err
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
		_ = resp.Body.Close()
		if err != nil {
			return out, err
		}
		if resp.StatusCode != http.StatusOK {
			return out, fmt.Errorf("GET %s returned HTTP %d: %s", path, resp.StatusCode, strings.TrimSpace(string(body[:min(len(body), 200)])))
		}
		var page []mAccount
		if err := json.Unmarshal(body, &page); err != nil {
			return out, fmt.Errorf("decoding %s: %w", path, err)
		}
		added := 0
		for _, a := range page {
			if a.ID == "" || seen[a.ID] {
				continue
			}
			seen[a.ID] = true
			out = append(out, a)
			added++
		}
		if added == 0 || len(page) < pageSize {
			break
		}
		next = nextLinkURL(resp.Header.Get("Link"), base)
	}
	return out, nil
}

// linkDomain returns the host of a status preview card, without www.
func linkDomain(card *mCard) string {
	if card == nil || card.URL == "" {
		return ""
	}
	u, err := url.Parse(card.URL)
	if err != nil || u.Host == "" {
		return ""
	}
	return strings.TrimPrefix(strings.ToLower(u.Host), "www.")
}

// requireInstances validates the --instance list for compare commands and
// drops duplicates.
func requireInstances(hosts []string) ([]string, error) {
	seen := map[string]bool{}
	out := make([]string, 0, len(hosts))
	for _, h := range hosts {
		k := strings.ToLower(strings.TrimSpace(h))
		if k == "" || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, h)
	}
	if len(out) < 2 {
		return nil, usageErr(fmt.Errorf("pass at least two distinct --instance hosts, e.g. --instance mastodon.social --instance fosstodon.org"))
	}
	return out, nil
}

// tagKnown reports whether an instance has ever seen a hashtag. Mastodon
// answers GET /api/v1/tags/{name} for any syntactically valid name, but an
// unknown tag comes back with an empty id.
func tagKnown(ctx context.Context, c *client.Client, name string) (bool, error) {
	var t struct {
		ID string `json:"id"`
	}
	if err := getJSON(ctx, c, "/api/v1/tags/"+url.PathEscape(strings.TrimPrefix(name, "#")), nil, &t); err != nil {
		return false, err
	}
	return t.ID != "", nil
}

func unknownTagErr(name string) error {
	return notFoundErr(fmt.Errorf("hashtag #%s has never been used on this instance", strings.TrimPrefix(name, "#")))
}
