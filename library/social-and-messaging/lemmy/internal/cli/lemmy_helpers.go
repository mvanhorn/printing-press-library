// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/lemmy/internal/client"
	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/lemmy/internal/config"
)

// lemmyGet issues a GET against the configured instance and decodes the JSON
// object body into a generic map.
func lemmyGet(ctx context.Context, c *client.Client, path string, params map[string]string) (map[string]any, error) {
	data, err := c.Get(ctx, path, params)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("decoding %s response: %w", path, err)
	}
	return out, nil
}

// clientForInstance builds a client for another Lemmy instance, reusing the
// caller's config, TLS and timeout settings but pointing at host's API root.
func clientForInstance(flags *rootFlags, host string) (*client.Client, string, error) {
	base, err := instanceAPIBase(host)
	if err != nil {
		return nil, "", err
	}
	cfg, err := config.Load(flags.configPath)
	if err != nil {
		return nil, "", configErr(err)
	}
	flags.applyTLSFlags(cfg)
	cfg.BaseURL = base
	// Never forward the configured instance's credentials or custom headers
	// to a caller-supplied host.
	cfg.AuthHeaderVal = ""
	cfg.Headers = nil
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
	return c, base, nil
}

// instanceAPIBase turns "lemmy.ml", "https://lemmy.ml" or
// "https://lemmy.ml/api/v3" into "https://lemmy.ml/api/v3".
func instanceAPIBase(host string) (string, error) {
	h := strings.TrimSpace(host)
	if h == "" {
		return "", fmt.Errorf("empty instance host")
	}
	if !strings.Contains(h, "://") {
		h = "https://" + h
	}
	u, err := url.Parse(h)
	if err != nil || u.Host == "" {
		return "", fmt.Errorf("invalid instance %q: want a host such as lemmy.ml", host)
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return "", fmt.Errorf("invalid instance %q: only http and https are supported", host)
	}
	path := strings.TrimRight(u.Path, "/")
	if !strings.HasSuffix(path, "/api/v3") {
		path = "/api/v3"
	}
	return u.Scheme + "://" + u.Host + path, nil
}

// jmap walks nested objects; it returns nil when any segment is missing.
func jmap(m map[string]any, keys ...string) map[string]any {
	cur := m
	for _, k := range keys {
		next, ok := cur[k].(map[string]any)
		if !ok {
			return nil
		}
		cur = next
	}
	return cur
}

// jstr returns the string at a slash-separated path such as "post/name", or "".
func jstr(m map[string]any, path string) string {
	parts := strings.Split(path, "/")
	obj := jmap(m, parts[:len(parts)-1]...)
	if obj == nil {
		return ""
	}
	switch v := obj[parts[len(parts)-1]].(type) {
	case string:
		return v
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(v)
	}
	return ""
}

// jnum returns the number at a slash-separated path, or 0.
func jnum(m map[string]any, path string) int64 {
	parts := strings.Split(path, "/")
	obj := jmap(m, parts[:len(parts)-1]...)
	if obj == nil {
		return 0
	}
	if v, ok := obj[parts[len(parts)-1]].(float64); ok {
		return int64(v)
	}
	return 0
}

// jbool returns the bool at a slash-separated path, or false.
func jbool(m map[string]any, path string) bool {
	parts := strings.Split(path, "/")
	obj := jmap(m, parts[:len(parts)-1]...)
	if obj == nil {
		return false
	}
	v, _ := obj[parts[len(parts)-1]].(bool)
	return v
}

// jarr returns the array of objects stored under key.
func jarr(m map[string]any, key string) []map[string]any {
	raw, _ := m[key].([]any)
	out := make([]map[string]any, 0, len(raw))
	for _, item := range raw {
		if obj, ok := item.(map[string]any); ok {
			out = append(out, obj)
		}
	}
	return out
}

// qualifiedName renders a community or person as name@host using its
// ActivityPub actor id, so remote and local entities are unambiguous.
func qualifiedName(obj map[string]any) string {
	if obj == nil {
		return ""
	}
	name, _ := obj["name"].(string)
	actor, _ := obj["actor_id"].(string)
	if u, err := url.Parse(actor); err == nil && u.Host != "" && name != "" {
		return name + "@" + u.Host
	}
	return name
}

// parseLemmyTime parses Lemmy's RFC3339 timestamps (with or without zone).
func parseLemmyTime(s string) (time.Time, bool) {
	if s == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05.999999999"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}

// parseWindow parses durations such as 30m, 24h, 7d or 2w.
func parseWindow(s string) (time.Duration, error) {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" {
		return 0, nil
	}
	mult := time.Duration(0)
	switch {
	case strings.HasSuffix(s, "d"):
		mult = 24 * time.Hour
	case strings.HasSuffix(s, "w"):
		mult = 7 * 24 * time.Hour
	}
	if mult > 0 {
		n, err := strconv.Atoi(strings.TrimRight(s, "dw"))
		if err != nil || n <= 0 {
			return 0, fmt.Errorf("invalid window %q: use forms like 24h, 7d or 2w", s)
		}
		return time.Duration(n) * mult, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("invalid window %q: use forms like 24h, 7d or 2w", s)
	}
	return d, nil
}

// countEntry is a name with a count, used for sorted rollups.
type countEntry struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// sortedCounts turns a map into entries sorted by count desc, then name.
func sortedCounts(m map[string]int) []countEntry {
	out := make([]countEntry, 0, len(m))
	for k, v := range m {
		out = append(out, countEntry{Name: k, Count: v})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// truncateText shortens s to n runes for human output.
func truncateText(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

// apiErrorCode returns Lemmy's error code (e.g. "couldnt_find_community") for
// a 4xx response, or "" for transport errors and 5xx/429 responses that should
// propagate as failures.
func apiErrorCode(err error) string {
	var apiErr *client.APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode < 400 || apiErr.StatusCode >= 500 || apiErr.StatusCode == 429 {
		return ""
	}
	body := apiErr.RawBody
	if body == "" {
		body = apiErr.Body
	}
	var payload struct {
		Error string `json:"error"`
	}
	if json.Unmarshal([]byte(body), &payload) == nil && payload.Error != "" {
		return payload.Error
	}
	return fmt.Sprintf("http_%d", apiErr.StatusCode)
}
