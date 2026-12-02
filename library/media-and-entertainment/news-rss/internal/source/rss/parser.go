// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package rss

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"strings"
	"syscall"
	"time"
)

const (
	// MaxFeedBodyBytes caps feed reads at 4 MiB so full-text Substack/Axios/OpenAI feeds (330KB-1.1MB) parse intact without unbounded memory use.
	MaxFeedBodyBytes = 4 * 1024 * 1024
	// maxOPMLDepth bounds nested OPML outline recursion against XML nesting DoS.
	maxOPMLDepth = 32
)

// ErrUnsafeXML is returned when an XML document contains DOCTYPE or ENTITY declarations (XXE defense).
var ErrUnsafeXML = errors.New("rejected XML containing DOCTYPE or ENTITY declaration")

// ErrUnsafeURL is returned when a URL violates the public HTTPS SSRF guard.
var ErrUnsafeURL = errors.New("rejected non-public or non-HTTPS URL")

var extraBlockedPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),          // RFC 1122 "this network"
	netip.MustParsePrefix("100.64.0.0/10"),      // RFC 6598 CGNAT / Tailscale / Alibaba IMDS
	netip.MustParsePrefix("192.0.0.0/24"),       // IETF protocol assignments
	netip.MustParsePrefix("192.0.2.0/24"),       // TEST-NET-1
	netip.MustParsePrefix("198.18.0.0/15"),      // Benchmarking
	netip.MustParsePrefix("198.51.100.0/24"),    // TEST-NET-2
	netip.MustParsePrefix("203.0.113.0/24"),     // TEST-NET-3
	netip.MustParsePrefix("240.0.0.0/4"),        // Reserved / future use
	netip.MustParsePrefix("255.255.255.255/32"), // Broadcast
	netip.MustParsePrefix("64:ff9b::/96"),       // NAT64 well-known
	netip.MustParsePrefix("64:ff9b:1::/48"),     // NAT64 local-use
	netip.MustParsePrefix("::/96"),              // IPv4-compatible IPv6
	netip.MustParsePrefix("100::/64"),           // Discard-only
	netip.MustParsePrefix("2001:db8::/32"),      // Documentation
}

// ValidatePublicHTTPSURL enforces HTTPS and rejects embedded credentials, loopback, link-local,
// CGNAT, reserved, and private network hosts.
func ValidatePublicHTTPSURL(raw string, allowLocalhost bool) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) && ue.Err != nil {
			return fmt.Errorf("%w: invalid URL (%v)", ErrUnsafeURL, ue.Err)
		}
		return fmt.Errorf("%w: invalid URL", ErrUnsafeURL)
	}
	if u.User != nil {
		return fmt.Errorf("%w: embedded URL credentials are not allowed", ErrUnsafeURL)
	}
	scheme := strings.ToLower(u.Scheme)
	if allowLocalhost && (scheme == "http" || scheme == "https") {
		return nil
	}
	if scheme != "https" {
		return fmt.Errorf("%w: scheme %q must be https", ErrUnsafeURL, u.Scheme)
	}
	host := strings.TrimRight(strings.ToLower(strings.TrimSpace(u.Hostname())), ".")
	if host == "" || host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return fmt.Errorf("%w: host %q is not public", ErrUnsafeURL, host)
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		if addr.Zone() != "" || isBlockedAddr(addr) {
			return fmt.Errorf("%w: IP %s is not public", ErrUnsafeURL, addr.String())
		}
	}
	return nil
}

func isPrivateOrSpecialIP(ip net.IP) bool {
	addr, ok := netip.AddrFromSlice(ip)
	if !ok {
		return true
	}
	return isBlockedAddr(addr)
}

func isBlockedAddr(addr netip.Addr) bool {
	if !addr.IsValid() || addr.Zone() != "" {
		return true
	}
	addr = addr.Unmap()
	if !addr.IsGlobalUnicast() || addr.IsPrivate() || addr.IsLoopback() || addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() || addr.IsMulticast() || addr.IsUnspecified() {
		return true
	}
	for _, pfx := range extraBlockedPrefixes {
		if pfx.Contains(addr) {
			return true
		}
	}
	return false
}

// RejectUnsafeXML scans the XML preamble for DOCTYPE or ENTITY declarations before decoding.
func RejectUnsafeXML(data []byte) error {
	upper := bytes.ToUpper(data)
	if bytes.Contains(upper, []byte("<!DOCTYPE")) || bytes.Contains(upper, []byte("<!ENTITY")) {
		return ErrUnsafeXML
	}
	return nil
}

// rssXML models RSS 2.0 and RSS 1.0/RDF feeds including Google News <source url=""> and <content:encoded>.
type rssXML struct {
	Channel struct {
		Title string       `xml:"title"`
		Link  string       `xml:"link"`
		Items []rssItemXML `xml:"item"`
	} `xml:"channel"`
	Items []rssItemXML `xml:"item"`
}

type rssItemXML struct {
	Title          string       `xml:"title"`
	Link           string       `xml:"link"`
	GUID           string       `xml:"guid"`
	PubDate        string       `xml:"pubDate"`
	DCDate         string       `xml:"date"`
	Description    string       `xml:"description"`
	ContentEncoded string       `xml:"encoded"`
	Source         rssSourceXML `xml:"source"`
	Creator        string       `xml:"creator"`
}

type rssSourceXML struct {
	URL  string `xml:"url,attr"`
	Name string `xml:",chardata"`
}

// atomXML models Atom 1.0 feeds (The Register, Simon Willison, SEC EDGAR 8-K, etc.).
type atomXML struct {
	Title   string         `xml:"title"`
	Links   []atomLinkXML  `xml:"link"`
	Entries []atomEntryXML `xml:"entry"`
}

type atomLinkXML struct {
	Href string `xml:"href,attr"`
	Rel  string `xml:"rel,attr"`
	Type string `xml:"type,attr"`
}

type atomEntryXML struct {
	ID        string        `xml:"id"`
	Title     string        `xml:"title"`
	Links     []atomLinkXML `xml:"link"`
	Updated   string        `xml:"updated"`
	Published string        `xml:"published"`
	Summary   string        `xml:"summary"`
	Content   string        `xml:"content"`
	Author    struct {
		Name string `xml:"name"`
	} `xml:"author"`
}

// ParseFeedXML parses RSS 2.0, RSS 1.0/RDF, or Atom 1.0 XML bytes safely into normalized Articles and Clusters.
func ParseFeedXML(data []byte, source, feedID, pack, topic, feedURL string) (string, []Article, []Cluster, error) {
	if len(data) > MaxFeedBodyBytes {
		return "", nil, nil, fmt.Errorf("feed body exceeds %d bytes", MaxFeedBodyBytes)
	}
	if err := RejectUnsafeXML(data); err != nil {
		return "", nil, nil, err
	}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return "", make([]Article, 0), make([]Cluster, 0), nil
	}

	rootName, err := detectXMLRoot(trimmed)
	if err != nil {
		return "", nil, nil, fmt.Errorf("parsing XML root: %w", err)
	}

	switch strings.ToLower(rootName) {
	case "feed":
		return parseAtomBytes(trimmed, source, feedID, pack, topic, feedURL)
	case "rss", "rdf":
		return parseRSSBytes(trimmed, source, feedID, pack, topic, feedURL)
	default:
		title, arts, clus, rerr := parseRSSBytes(trimmed, source, feedID, pack, topic, feedURL)
		if rerr == nil && (len(arts) > 0 || title != "") {
			return title, arts, clus, nil
		}
		return "", nil, nil, fmt.Errorf("unsupported feed root element <%s>", rootName)
	}
}

func detectXMLRoot(data []byte) (string, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = false
	for {
		tok, err := dec.Token()
		if err != nil {
			return "", err
		}
		if se, ok := tok.(xml.StartElement); ok {
			return se.Name.Local, nil
		}
	}
}

func parseRSSBytes(data []byte, source, feedID, pack, topic, feedURL string) (string, []Article, []Cluster, error) {
	var doc rssXML
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = false
	if err := dec.Decode(&doc); err != nil {
		return "", nil, nil, fmt.Errorf("decoding RSS XML: %w", err)
	}
	feedTitle := StripControlChars(strings.TrimSpace(html.UnescapeString(doc.Channel.Title)))
	feedDomain := NormalizeDomain(feedURL)
	if feedDomain == "" {
		feedDomain = NormalizeDomain(doc.Channel.Link)
	}

	rawItems := doc.Channel.Items
	if len(rawItems) == 0 && len(doc.Items) > 0 {
		rawItems = doc.Items
	}

	articles := make([]Article, 0, len(rawItems))
	clusters := make([]Cluster, 0)
	isGoogle := strings.HasPrefix(source, "google")
	isBing := strings.HasPrefix(source, "bing")

	for _, item := range rawItems {
		rawTitle := StripControlChars(strings.TrimSpace(html.UnescapeString(item.Title)))
		link := StripControlChars(strings.TrimSpace(item.Link))
		if rawTitle == "" && link == "" {
			continue
		}

		publisher := StripControlChars(strings.TrimSpace(html.UnescapeString(item.Source.Name)))
		canonicalURL := link
		if isBing {
			canonicalURL = UnwrapBingURL(link)
		}
		pubDomain := ""
		if item.Source.URL != "" {
			pubDomain = NormalizeDomain(item.Source.URL)
		}
		if pubDomain == "" && canonicalURL != "" && !strings.Contains(canonicalURL, "news.google.com") {
			pubDomain = NormalizeDomain(canonicalURL)
		}
		if pubDomain == "" {
			pubDomain = feedDomain
		}
		if publisher == "" {
			if feedTitle != "" && !isGoogle && !isBing {
				publisher = feedTitle
			} else if pubDomain != "" {
				publisher = pubDomain
			}
		}

		cleanTitle := CleanHeadline(rawTitle, publisher)
		rawDate := item.PubDate
		if rawDate == "" {
			rawDate = item.DCDate
		}
		ts, precision := ParseFeedDate(rawDate)
		pubAt := ""
		pubDate := ""
		if !ts.IsZero() {
			pubAt = ts.Format(time.RFC3339)
			pubDate = ts.Format("2006-01-02")
		}

		summary := ""
		content := strings.TrimSpace(item.ContentEncoded)
		var outlets []ClusterOutlet
		clusterCount := 1

		if isGoogle {
			outlets = ParseGoogleClusterHTML(item.Description)
			if len(outlets) > 0 {
				clusterCount = len(outlets)
			}
		} else {
			if content == "" && len(item.Description) > 400 && strings.Contains(item.Description, "<") {
				content = strings.TrimSpace(item.Description)
			}
			summary = truncateSummary(HTMLToText(item.Description), 400)
		}

		artID := ArticleID(canonicalURL, cleanTitle, pubDate)
		art := Article{
			ID:              artID,
			Title:           rawTitle,
			CleanTitle:      cleanTitle,
			URL:             link,
			CanonicalURL:    canonicalURL,
			Publisher:       publisher,
			PublisherDomain: pubDomain,
			Source:          source,
			FeedID:          feedID,
			Pack:            pack,
			Topic:           topic,
			PublishedAt:     pubAt,
			PublishedDate:   pubDate,
			DatePrecision:   precision,
			Summary:         summary,
			Content:         content,
			ClusterCount:    clusterCount,
			ClusterOutlets:  outlets,
			IsSyndicator:    IsSyndicationDomain(pubDomain),
		}
		articles = append(articles, art)

		if len(outlets) > 0 {
			cTopic := topic
			if cTopic == "" {
				cTopic = "TOP"
			}
			clusters = append(clusters, Cluster{
				ID:            ArticleID("", cleanTitle, pubDate),
				Headline:      rawTitle,
				CleanHeadline: cleanTitle,
				Topic:         cTopic,
				OutletCount:   len(outlets),
				Outlets:       outlets,
				LeadURL:       link,
				PublishedAt:   pubAt,
				PublishedDate: pubDate,
				Source:        source,
			})
		}
	}
	return feedTitle, articles, clusters, nil
}

func parseAtomBytes(data []byte, source, feedID, pack, topic, feedURL string) (string, []Article, []Cluster, error) {
	var doc atomXML
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = false
	if err := dec.Decode(&doc); err != nil {
		return "", nil, nil, fmt.Errorf("decoding Atom XML: %w", err)
	}
	feedTitle := StripControlChars(strings.TrimSpace(html.UnescapeString(doc.Title)))
	feedDomain := NormalizeDomain(feedURL)
	for _, l := range doc.Links {
		if l.Rel == "alternate" && l.Href != "" {
			if d := NormalizeDomain(l.Href); d != "" {
				feedDomain = d
			}
			break
		}
	}

	articles := make([]Article, 0, len(doc.Entries))
	for _, entry := range doc.Entries {
		rawTitle := StripControlChars(strings.TrimSpace(html.UnescapeString(entry.Title)))
		link := ""
		for _, l := range entry.Links {
			if l.Rel == "" || l.Rel == "alternate" {
				link = StripControlChars(strings.TrimSpace(l.Href))
				break
			}
		}
		if link == "" && len(entry.Links) > 0 {
			link = StripControlChars(strings.TrimSpace(entry.Links[0].Href))
		}
		if rawTitle == "" && link == "" {
			continue
		}
		rawDate := entry.Published
		if rawDate == "" {
			rawDate = entry.Updated
		}
		ts, precision := ParseFeedDate(rawDate)
		pubAt := ""
		pubDate := ""
		if !ts.IsZero() {
			pubAt = ts.Format(time.RFC3339)
			pubDate = ts.Format("2006-01-02")
		}
		pubDomain := NormalizeDomain(link)
		if pubDomain == "" {
			pubDomain = feedDomain
		}
		publisher := feedTitle
		if publisher == "" {
			publisher = StripControlChars(strings.TrimSpace(entry.Author.Name))
		}
		if publisher == "" {
			publisher = pubDomain
		}
		content := strings.TrimSpace(entry.Content)
		summary := truncateSummary(HTMLToText(entry.Summary), 400)
		if summary == "" && content != "" {
			summary = truncateSummary(HTMLToText(content), 400)
		}
		art := Article{
			ID:              ArticleID(link, rawTitle, pubDate),
			Title:           rawTitle,
			CleanTitle:      rawTitle,
			URL:             link,
			CanonicalURL:    link,
			Publisher:       publisher,
			PublisherDomain: pubDomain,
			Source:          source,
			FeedID:          feedID,
			Pack:            pack,
			Topic:           topic,
			PublishedAt:     pubAt,
			PublishedDate:   pubDate,
			DatePrecision:   precision,
			Summary:         summary,
			Content:         content,
			ClusterCount:    1,
			IsSyndicator:    IsSyndicationDomain(pubDomain),
		}
		articles = append(articles, art)
	}
	return feedTitle, articles, make([]Cluster, 0), nil
}

var (
	reLIItem  = regexp.MustCompile(`(?is)<li[^>]*>(.*?)</li>`)
	reFontTag = regexp.MustCompile(`(?is)<font[^>]*>(.*?)</font>`)
)

// ParseGoogleClusterHTML extracts multi-outlet cluster entries from Google News Top/Topic <ol><li> descriptions.
func ParseGoogleClusterHTML(desc string) []ClusterOutlet {
	if !strings.Contains(strings.ToLower(desc), "<li") {
		return nil
	}
	items := reLIItem.FindAllStringSubmatch(desc, -1)
	if len(items) == 0 {
		return nil
	}
	seenPubs := make(map[string]bool)
	out := make([]ClusterOutlet, 0, len(items))
	for _, m := range items {
		block := m[1]
		links := ExtractHTMLLinks(block)
		if len(links) == 0 {
			continue
		}
		link := links[0]
		if strings.Contains(strings.ToLower(link.Text), "view full coverage") {
			continue
		}
		pub := ""
		if fm := reFontTag.FindStringSubmatch(block); len(fm) >= 2 {
			pub = strings.TrimSpace(HTMLToText(fm[1]))
		}
		if pub == "" {
			pub = NormalizeDomain(link.URL)
		}
		key := strings.ToLower(pub)
		if key != "" && seenPubs[key] {
			continue
		}
		seenPubs[key] = true
		out = append(out, ClusterOutlet{
			Title:     CleanHeadline(link.Text, pub),
			Publisher: pub,
			URL:       link.URL,
		})
	}
	return out
}

func truncateSummary(s string, maxLen int) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\n", " "))
	runes := []rune(s)
	if maxLen <= 0 || len(runes) <= maxLen {
		return s
	}
	if maxLen <= 3 {
		return string(runes[:maxLen])
	}
	return strings.TrimSpace(string(runes[:maxLen-3])) + "..."
}

// ParseOPMLFile reads an OPML file using O_NOFOLLOW|O_NONBLOCK (symlink and FIFO safe) and parses all feed outlines.
func ParseOPMLFile(path string) ([]OPMLOutline, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, fmt.Errorf("opening OPML file %q: %w", path, err)
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("stat OPML file %q: %w", path, err)
	}
	if !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("OPML path %q is not a regular file", path)
	}
	data, err := io.ReadAll(io.LimitReader(f, MaxFeedBodyBytes+1))
	if err != nil {
		return nil, fmt.Errorf("reading OPML file: %w", err)
	}
	if len(data) > MaxFeedBodyBytes {
		return nil, fmt.Errorf("OPML file exceeds %d bytes", MaxFeedBodyBytes)
	}
	return ParseOPMLBytes(data)
}

// ParseOPMLBytes parses OPML XML bytes into flat OPMLOutline entries iteratively with a nesting depth cap.
func ParseOPMLBytes(data []byte) ([]OPMLOutline, error) {
	if len(data) > MaxFeedBodyBytes {
		return nil, fmt.Errorf("OPML payload exceeds %d bytes", MaxFeedBodyBytes)
	}
	if err := RejectUnsafeXML(data); err != nil {
		return nil, err
	}
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = false

	out := make([]OPMLOutline, 0)
	catStack := make([]string, 0, maxOPMLDepth)
	outlineDepth := 0

	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("decoding OPML XML: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if !strings.EqualFold(t.Name.Local, "outline") {
				continue
			}
			outlineDepth++
			if outlineDepth > maxOPMLDepth {
				return nil, fmt.Errorf("OPML outline nesting exceeds maximum depth %d", maxOPMLDepth)
			}
			var text, title, xmlURL, cat string
			for _, a := range t.Attr {
				switch strings.ToLower(a.Name.Local) {
				case "text":
					text = strings.TrimSpace(a.Value)
				case "title":
					title = strings.TrimSpace(a.Value)
				case "xmlurl":
					xmlURL = strings.TrimSpace(a.Value)
				case "category":
					cat = strings.TrimSpace(a.Value)
				}
			}
			name := title
			if name == "" {
				name = text
			}
			parentCat := ""
			if len(catStack) > 0 {
				parentCat = catStack[len(catStack)-1]
			}
			if cat == "" {
				cat = parentCat
			}
			if xmlURL != "" {
				if name == "" {
					name = NormalizeDomain(xmlURL)
				}
				out = append(out, OPMLOutline{
					Name:     StripControlChars(name),
					URL:      xmlURL,
					Category: StripControlChars(cat),
				})
			}
			nextCat := cat
			if nextCat == "" && xmlURL == "" {
				nextCat = name
			}
			catStack = append(catStack, nextCat)
		case xml.EndElement:
			if strings.EqualFold(t.Name.Local, "outline") && outlineDepth > 0 {
				outlineDepth--
				if len(catStack) > 0 {
					catStack = catStack[:len(catStack)-1]
				}
			}
		}
	}
	return out, nil
}

// RenderOPML serializes feed outlines into a standard OPML 2.0 XML document.
func RenderOPML(title string, outlines []OPMLOutline) ([]byte, error) {
	if title == "" {
		title = "News RSS Subscriptions"
	}
	var buf bytes.Buffer
	buf.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	buf.WriteString(`<opml version="2.0">` + "\n")
	buf.WriteString("  <head>\n")
	buf.WriteString("    <title>" + html.EscapeString(title) + "</title>\n")
	buf.WriteString("  </head>\n")
	buf.WriteString("  <body>\n")
	for _, o := range outlines {
		if strings.TrimSpace(o.URL) == "" {
			continue
		}
		name := o.Name
		if name == "" {
			name = NormalizeDomain(o.URL)
		}
		buf.WriteString(fmt.Sprintf(
			`    <outline type="rss" text="%s" title="%s" xmlUrl="%s" category="%s" />`+"\n",
			html.EscapeString(name),
			html.EscapeString(name),
			html.EscapeString(o.URL),
			html.EscapeString(o.Category),
		))
	}
	buf.WriteString("  </body>\n")
	buf.WriteString("</opml>\n")
	return buf.Bytes(), nil
}
