// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package rss

import (
	"crypto/sha256"
	"encoding/hex"
	"html"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
)

// EvergreenBlockedDomains are non-news reference domains stripped from news results.
var EvergreenBlockedDomains = map[string]bool{
	"britannica.com":      true,
	"wikipedia.org":       true,
	"en.wikipedia.org":    true,
	"merriam-webster.com": true,
}

// SyndicationDomains are aggregator/clickbait domains demoted below primary publishers
// and excluded from independent corroboration counts.
var SyndicationDomains = map[string]bool{
	"msn.com":           true,
	"247wallst.com":     true,
	"kalkinemedia.com":  true,
	"finance.yahoo.com": true,
	"news.yahoo.com":    true,
	"yahoo.com":         true,
	"aol.com":           true,
	"benzinga.com":      true,
	"insidermonkey.com": true,
	"tipranks.com":      true,
}

// syndicationNames catches syndicator display names when a cluster outlet lacks a publisher domain.
var syndicationNames = map[string]bool{
	"msn":            true,
	"yahoo":          true,
	"yahoo finance":  true,
	"yahoo news":     true,
	"aol":            true,
	"24/7 wall st":   true,
	"24/7 wall st.":  true,
	"kalkine media":  true,
	"benzinga":       true,
	"insider monkey": true,
	"tipranks":       true,
}

// IsEvergreenDomain reports whether domain belongs to the reference blocklist.
func IsEvergreenDomain(domain string) bool {
	d := NormalizeDomain(domain)
	if EvergreenBlockedDomains[d] {
		return true
	}
	for blocked := range EvergreenBlockedDomains {
		if strings.HasSuffix(d, "."+blocked) {
			return true
		}
	}
	return false
}

// IsSyndicationDomain reports whether domain or publisher name is a syndicator/clickbait aggregator.
func IsSyndicationDomain(domainOrName string) bool {
	raw := strings.ToLower(strings.TrimSpace(domainOrName))
	if syndicationNames[raw] {
		return true
	}
	d := NormalizeDomain(domainOrName)
	if SyndicationDomains[d] {
		return true
	}
	for synd := range SyndicationDomains {
		if strings.HasSuffix(d, "."+synd) {
			return true
		}
	}
	return false
}

// NormalizeDomain extracts a clean lowercase hostname without www., m., control chars, or trailing dot.
func NormalizeDomain(raw string) string {
	s := StripControlChars(strings.TrimSpace(strings.ToLower(raw)))
	if s == "" {
		return ""
	}
	if strings.Contains(s, "://") {
		if u, err := url.Parse(s); err == nil && u.Hostname() != "" {
			s = StripControlChars(strings.ToLower(u.Hostname()))
		}
	}
	s = strings.TrimPrefix(s, "www.")
	s = strings.TrimPrefix(s, "m.")
	s = strings.TrimRight(s, ".")
	return s
}

// RedactURL strips embedded credentials, query strings, and fragments from a URL before logging or errors.
func RedactURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "<redacted-url>"
	}
	u.User = nil
	u.RawQuery = ""
	u.Fragment = ""
	return u.String()
}

// UnwrapBingURL extracts the direct canonical publisher URL from Bing News redirect links (?url=...).
func UnwrapBingURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	u, err := url.Parse(trimmed)
	if err != nil {
		return trimmed
	}
	host := strings.TrimRight(strings.ToLower(u.Hostname()), ".")
	if host == "bing.com" || strings.HasSuffix(host, ".bing.com") {
		if target := strings.TrimSpace(u.Query().Get("url")); target != "" {
			if isValidHTTPURL(target) {
				return target
			}
			if decoded, derr := url.QueryUnescape(target); derr == nil && isValidHTTPURL(decoded) {
				return decoded
			}
		}
	}
	return trimmed
}

func isValidHTTPURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return false
	}
	s := strings.ToLower(u.Scheme)
	return s == "http" || s == "https"
}

// CleanHeadline strips Google News trailing " - Publisher Name" suffix using rune-safe case-insensitive matching.
func CleanHeadline(title, publisher string) string {
	t := StripControlChars(strings.TrimSpace(html.UnescapeString(title)))
	if t == "" {
		return ""
	}
	pub := StripControlChars(strings.TrimSpace(html.UnescapeString(publisher)))
	if pub != "" {
		suffix := " - " + pub
		tr := []rune(t)
		sr := []rune(suffix)
		if len(tr) >= len(sr) && strings.EqualFold(string(tr[len(tr)-len(sr):]), suffix) {
			t = strings.TrimSpace(string(tr[:len(tr)-len(sr)]))
		}
	}
	return t
}

// ArticleID produces a deterministic 16-hex-char ID from canonical URL or normalized title + date.
func ArticleID(canonicalURL, cleanTitle, publishedDate string) string {
	key := strings.TrimSpace(strings.ToLower(canonicalURL))
	if key == "" || strings.Contains(key, "news.google.com/rss/articles/") {
		key = NormalizeTitleKey(cleanTitle) + "|" + publishedDate
	}
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:8])
}

// NormalizeTitleKey reduces a headline to lowercase alphanumeric tokens for cross-source deduplication.
func NormalizeTitleKey(title string) string {
	tokens := TitleTokens(title)
	return strings.Join(tokens, " ")
}

var titleStopwords = map[string]bool{
	"the": true, "a": true, "an": true, "and": true, "or": true, "of": true,
	"to": true, "in": true, "on": true, "for": true, "with": true, "at": true,
	"by": true, "from": true, "is": true, "are": true, "was": true, "as": true,
	"be": true, "that": true, "this": true, "it": true, "its": true, "how": true,
	"why": true, "what": true, "new": true, "says": true, "after": true,
}

// TitleTokens returns meaningful normalized tokens for Jaccard similarity and dedup.
func TitleTokens(title string) []string {
	var b strings.Builder
	for _, r := range strings.ToLower(html.UnescapeString(title)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		} else {
			b.WriteByte(' ')
		}
	}
	raw := strings.Fields(b.String())
	out := make([]string, 0, len(raw))
	for _, tok := range raw {
		if len(tok) < 2 || titleStopwords[tok] {
			continue
		}
		out = append(out, tok)
	}
	return out
}

// JaccardSimilarity computes token-set Jaccard overlap between two titles (0.0 to 1.0).
func JaccardSimilarity(a, b string) float64 {
	ta := TitleTokens(a)
	tb := TitleTokens(b)
	if len(ta) == 0 || len(tb) == 0 {
		return 0
	}
	setA := make(map[string]bool, len(ta))
	for _, t := range ta {
		setA[t] = true
	}
	setB := make(map[string]bool, len(tb))
	for _, t := range tb {
		setB[t] = true
	}
	inter := 0
	for t := range setA {
		if setB[t] {
			inter++
		}
	}
	union := len(setA) + len(setB) - inter
	if union == 0 {
		return 0
	}
	return float64(inter) / float64(union)
}

var rssDateFormats = []string{
	time.RFC1123Z,
	time.RFC1123,
	time.RFC822Z,
	time.RFC822,
	time.RFC3339Nano,
	time.RFC3339,
	"Mon, 2 Jan 2006 15:04:05 MST",
	"Mon, 2 Jan 2006 15:04:05 -0700",
	"2 Jan 2006 15:04:05 MST",
	"2006-01-02T15:04:05-0700",
	"2006-01-02T15:04:05Z",
	"2006-01-02 15:04:05",
	"2006-01-02",
}

// ParseFeedDate parses RSS 2.0 and Atom timestamps cleanly and notes date-only precision
// when Google News rounds older items to 08:00:00 GMT.
func ParseFeedDate(raw string) (time.Time, string) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}, ""
	}
	for _, layout := range rssDateFormats {
		if t, err := time.Parse(layout, s); err == nil {
			utc := t.UTC()
			precision := "timestamp"
			if layout == "2006-01-02" || (utc.Hour() == 8 && utc.Minute() == 0 && utc.Second() == 0 && strings.Contains(s, "GMT")) {
				precision = "date"
			}
			return utc, precision
		}
	}
	return time.Time{}, ""
}

// ApplyGuardrails enforces date window, evergreen blocklist, site filter, cross-source deduplication,
// syndication demotion, and per-publisher domain caps.
func ApplyGuardrails(raw []Article, opts SearchOptions) ([]Article, int) {
	now := opts.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	cutoff := time.Time{}
	if opts.Days > 0 {
		cutoff = now.UTC().AddDate(0, 0, -opts.Days).Truncate(24 * time.Hour)
	}
	siteFilter := NormalizeDomain(opts.Site)
	maxPerDomain := opts.MaxPerDomain
	if maxPerDomain <= 0 {
		maxPerDomain = 3
	}

	// Pass 1: filter evergreen, site, date window, and mark syndicators.
	filtered := make([]Article, 0, len(raw))
	dropped := 0
	for _, a := range raw {
		dom := NormalizeDomain(a.PublisherDomain)
		if dom == "" {
			dom = NormalizeDomain(a.CanonicalURL)
		}
		if dom == "" {
			dom = NormalizeDomain(a.URL)
		}
		a.PublisherDomain = dom
		if a.CleanTitle == "" {
			a.CleanTitle = CleanHeadline(a.Title, a.Publisher)
		}
		if a.CleanTitle == "" {
			dropped++
			continue
		}
		if IsEvergreenDomain(dom) {
			dropped++
			continue
		}
		if siteFilter != "" && dom != siteFilter && !strings.HasSuffix(dom, "."+siteFilter) {
			dropped++
			continue
		}
		if !cutoff.IsZero() && a.PublishedAt != "" {
			if ts, _ := ParseFeedDate(a.PublishedAt); !ts.IsZero() && ts.Before(cutoff) {
				dropped++
				continue
			}
		}
		a.IsSyndicator = IsSyndicationDomain(dom) || IsSyndicationDomain(a.Publisher)
		filtered = append(filtered, a)
	}

	// Pass 2: cross-source deduplication (merge summaries, canonical URLs, and cluster counts).
	deduped := make([]Article, 0, len(filtered))
	byURL := make(map[string]int)
	byTitle := make(map[string]int)
	for _, a := range filtered {
		urlKey := ""
		if a.CanonicalURL != "" && !strings.Contains(a.CanonicalURL, "news.google.com/rss/articles/") {
			urlKey = strings.TrimRight(strings.ToLower(a.CanonicalURL), "/")
		}
		titleKey := NormalizeTitleKey(a.CleanTitle)

		idx := -1
		if urlKey != "" {
			if found, ok := byURL[urlKey]; ok {
				idx = found
			}
		}
		if idx < 0 && titleKey != "" {
			if found, ok := byTitle[titleKey]; ok {
				idx = found
			}
		}
		if idx < 0 {
			for i := range deduped {
				if JaccardSimilarity(deduped[i].CleanTitle, a.CleanTitle) >= 0.72 {
					idx = i
					break
				}
			}
		}
		if idx >= 0 {
			mergeArticle(&deduped[idx], a)
			dropped++
			continue
		}
		pos := len(deduped)
		deduped = append(deduped, a)
		if urlKey != "" {
			byURL[urlKey] = pos
		}
		if titleKey != "" {
			byTitle[titleKey] = pos
		}
	}

	// Pass 3: rank primary publishers ahead of syndicators, prefer higher cluster counts and recency.
	sort.SliceStable(deduped, func(i, j int) bool {
		if deduped[i].IsSyndicator != deduped[j].IsSyndicator {
			return !deduped[i].IsSyndicator
		}
		if deduped[i].ClusterCount != deduped[j].ClusterCount {
			return deduped[i].ClusterCount > deduped[j].ClusterCount
		}
		if deduped[i].PublishedDate != deduped[j].PublishedDate {
			return deduped[i].PublishedDate > deduped[j].PublishedDate
		}
		return deduped[i].PublishedAt > deduped[j].PublishedAt
	})

	// Pass 4: enforce per-publisher domain cap and limit.
	domainCounts := make(map[string]int)
	out := make([]Article, 0, len(deduped))
	for _, a := range deduped {
		if a.IsSyndicator && !opts.IncludeSyndicators && len(out) >= 5 {
			dropped++
			continue
		}
		dom := a.PublisherDomain
		if dom != "" {
			if domainCounts[dom] >= maxPerDomain {
				dropped++
				continue
			}
			domainCounts[dom]++
		}
		out = append(out, a)
		if opts.Limit > 0 && len(out) >= opts.Limit {
			break
		}
	}
	return out, dropped
}

func articlePrimaryOutlet(a Article) (ClusterOutlet, bool) {
	u := a.CanonicalURL
	if u == "" {
		u = a.URL
	}
	dom := NormalizeDomain(a.PublisherDomain)
	if dom == "" && u != "" && !strings.Contains(u, "news.google.com") {
		dom = NormalizeDomain(u)
	}
	pub := strings.TrimSpace(a.Publisher)
	if pub == "" {
		pub = dom
	}
	if pub == "" && dom == "" && u == "" {
		return ClusterOutlet{}, false
	}
	return ClusterOutlet{
		Title:     a.CleanTitle,
		Publisher: pub,
		Domain:    dom,
		URL:       u,
	}, true
}

func outletIdentityKeys(o ClusterOutlet) (domKey, nameKey, stemKey string) {
	dom := NormalizeDomain(o.Domain)
	if dom == "" {
		dom = NormalizeDomain(o.URL)
		if strings.Contains(dom, "news.google.com") {
			dom = ""
		}
	}
	if dom == "" && strings.Contains(o.Publisher, ".") {
		dom = NormalizeDomain(o.Publisher)
	}
	return dom, normalizePublisherKey(o.Publisher), domainRootLabel(dom)
}

func mergeArticleOutlets(dst *Article, src Article) {
	combined := make([]ClusterOutlet, 0, len(dst.ClusterOutlets)+len(src.ClusterOutlets)+2)
	if o, ok := articlePrimaryOutlet(*dst); ok {
		combined = append(combined, o)
	}
	combined = append(combined, dst.ClusterOutlets...)
	if o, ok := articlePrimaryOutlet(src); ok {
		combined = append(combined, o)
	}
	combined = append(combined, src.ClusterOutlets...)

	seenDom := make(map[string]bool)
	seenName := make(map[string]bool)
	deduped := make([]ClusterOutlet, 0, len(combined))
	nonSyndCount := 0
	for _, o := range combined {
		dom, nameKey, stemKey := outletIdentityKeys(o)
		if dom == "" && nameKey == "" {
			continue
		}
		if (dom != "" && seenDom[dom]) || (nameKey != "" && seenName[nameKey]) || (stemKey != "" && seenName[stemKey]) {
			continue
		}
		if dom != "" {
			seenDom[dom] = true
		}
		if nameKey != "" {
			seenName[nameKey] = true
		}
		if stemKey != "" {
			seenName[stemKey] = true
		}
		deduped = append(deduped, o)
		if !IsEvergreenDomain(dom) && !IsSyndicationDomain(dom) && !IsSyndicationDomain(o.Publisher) {
			nonSyndCount++
		}
	}

	if len(dst.ClusterOutlets) > 0 || len(src.ClusterOutlets) > 0 || len(deduped) > 1 {
		dst.ClusterOutlets = deduped
	}
	if src.ClusterCount > dst.ClusterCount {
		dst.ClusterCount = src.ClusterCount
	}
	if nonSyndCount > dst.ClusterCount {
		dst.ClusterCount = nonSyndCount
	}
}

func mergeArticle(dst *Article, src Article) {
	// Merge contributing outlets before potentially swapping dst's primary publisher.
	mergeArticleOutlets(dst, src)

	if dst.CanonicalURL == "" && src.CanonicalURL != "" {
		dst.CanonicalURL = src.CanonicalURL
	}
	if len(src.Summary) > len(dst.Summary) {
		dst.Summary = src.Summary
	}
	if len(src.Content) > len(dst.Content) {
		dst.Content = src.Content
	}
	if dst.IsSyndicator && !src.IsSyndicator && src.PublisherDomain != "" {
		dst.IsSyndicator = false
		dst.Publisher = src.Publisher
		dst.PublisherDomain = src.PublisherDomain
		if src.CanonicalURL != "" {
			dst.CanonicalURL = src.CanonicalURL
		}
	}
	if dst.Source != src.Source && src.Source != "" && !strings.Contains(dst.Source, src.Source) {
		dst.Source = dst.Source + "+" + src.Source
	}
	for _, q := range src.MatchedQueries {
		if !containsString(dst.MatchedQueries, q) {
			dst.MatchedQueries = append(dst.MatchedQueries, q)
		}
	}
}

func containsString(slice []string, target string) bool {
	for _, s := range slice {
		if s == target {
			return true
		}
	}
	return false
}

var (
	reScriptStyle = regexp.MustCompile(`(?is)<(script|style)[^>]*>.*?</(script|style)\s*>`)
	reBlockTag    = regexp.MustCompile(`(?i)</?(p|div|br|li|tr|h[1-6]|blockquote|pre)[^>]*>`)
	reAnyTag      = regexp.MustCompile(`(?s)<[^>]+>`)
	reMultiSpace  = regexp.MustCompile(`[ \t]+`)
	reMultiNL     = regexp.MustCompile(`\n{3,}`)
	reAnchor      = regexp.MustCompile(`(?is)<a\s+[^>]*href\s*=\s*["']([^"']+)["'][^>]*>(.*?)</a>`)
	reANSI        = regexp.MustCompile(`\x1b(?:\[[0-9;?]*[a-zA-Z]|\][^\x07\x1b]*(?:\x07|\x1b\\))`)
)

// StripControlChars removes ANSI/OSC terminal escape sequences and unsafe control characters.
func StripControlChars(s string) string {
	if s == "" {
		return ""
	}
	s = reANSI.ReplaceAllString(s, "")
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return r
		}
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) {
			return -1
		}
		return r
	}, s)
}

// HTMLToText deterministically converts HTML content into clean, terminal-safe plain text.
func HTMLToText(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	s := reScriptStyle.ReplaceAllString(raw, " ")
	s = reBlockTag.ReplaceAllString(s, "\n")
	s = reAnyTag.ReplaceAllString(s, " ")
	s = html.UnescapeString(s)
	// Strip any tags decoded from double-encoded entities.
	s = reScriptStyle.ReplaceAllString(s, " ")
	s = reAnyTag.ReplaceAllString(s, " ")
	s = StripControlChars(s)
	lines := strings.Split(s, "\n")
	cleaned := make([]string, 0, len(lines))
	for _, line := range lines {
		l := strings.TrimSpace(reMultiSpace.ReplaceAllString(line, " "))
		if l != "" {
			cleaned = append(cleaned, l)
		}
	}
	out := strings.Join(cleaned, "\n\n")
	return strings.TrimSpace(reMultiNL.ReplaceAllString(out, "\n\n"))
}

// ExtractHTMLLinks extracts deduplicated HTTP/HTTPS outbound links and anchor text from HTML.
func ExtractHTMLLinks(raw string) []ExtractedLink {
	if strings.TrimSpace(raw) == "" {
		return make([]ExtractedLink, 0)
	}
	matches := reAnchor.FindAllStringSubmatch(raw, -1)
	seen := make(map[string]bool)
	out := make([]ExtractedLink, 0, len(matches))
	for _, m := range matches {
		if len(m) < 3 {
			continue
		}
		href := StripControlChars(strings.TrimSpace(html.UnescapeString(m[1])))
		if !isValidHTTPURL(href) {
			continue
		}
		if seen[href] {
			continue
		}
		seen[href] = true
		text := strings.TrimSpace(HTMLToText(m[2]))
		out = append(out, ExtractedLink{URL: href, Text: text})
	}
	return out
}
