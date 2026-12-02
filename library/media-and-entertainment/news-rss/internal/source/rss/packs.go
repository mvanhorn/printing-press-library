// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package rss

import "strings"

const (
	// DefaultSECUserAgent is a compliant descriptive User-Agent required by SEC EDGAR.
	DefaultSECUserAgent = "news-rss-pp-cli/0.1 (contact@news-rss.local)"

	// MemeorandumFeedURL is the public Memeorandum RSS river.
	MemeorandumFeedURL = "https://www.memeorandum.com/feed.xml"

	// MediagazerFeedURL is the public Mediagazer RSS river.
	MediagazerFeedURL = "https://www.mediagazer.com/feed.xml"
)

// GoogleTopics lists the valid Google News RSS section topics.
var GoogleTopics = []string{
	"WORLD",
	"BUSINESS",
	"TECHNOLOGY",
	"SPORTS",
	"ENTERTAINMENT",
	"SCIENCE",
}

// NormalizeTopic maps topic aliases and lowercase names to canonical Google News topics.
func NormalizeTopic(raw string) (string, bool) {
	t := strings.ToUpper(strings.TrimSpace(raw))
	aliases := map[string]string{
		"TECH":     "TECHNOLOGY",
		"AI":       "TECHNOLOGY",
		"FINANCE":  "BUSINESS",
		"MARKETS":  "BUSINESS",
		"GLOBAL":   "WORLD",
		"NEWS":     "WORLD",
		"MOVIES":   "ENTERTAINMENT",
		"CULTURE":  "ENTERTAINMENT",
		"RESEARCH": "SCIENCE",
	}
	if mapped, ok := aliases[t]; ok {
		t = mapped
	}
	for _, valid := range GoogleTopics {
		if t == valid {
			return valid, true
		}
	}
	return "", false
}

// PackDescriptions documents each bundled curated OPML pack.
var PackDescriptions = map[string]string{
	"mainstream-news":       "Major global and US news desks (BBC, NYT, NPR, Guardian, CNBC, Axios)",
	"tech-ai":               "Tech trade press and AI engineering blogs (NYT Tech, WSJ Tech, FT Tech, TechCrunch, Verge, Ars, Wired, 404 Media, Register, Lobsters, OpenAI, DeepMind, Cloudflare)",
	"newsletters-substacks": "High-signal full-text tech and AI newsletters (Simon Willison, Stratechery, SemiAnalysis, Pragmatic Engineer, One Useful Thing)",
	"security":              "Cybersecurity news and vulnerability desks (BleepingComputer, Krebs on Security)",
	"sports-entertainment":  "Sports and entertainment trade desks (ESPN, Variety, Hollywood Reporter)",
	"filings-releases":      "Corporate press releases and SEC EDGAR 8-K Atom filings",
}

// CuratedFeeds returns the live-verified bundled feeds across all 6 curated packs.
func CuratedFeeds() []CuratedFeed {
	return []CuratedFeed{
		// mainstream-news (enabled by default)
		{ID: "pack-bbc-world", Name: "BBC World", URL: "https://feeds.bbci.co.uk/news/world/rss.xml", Pack: "mainstream-news", Category: "news", Enabled: true},
		{ID: "pack-nyt-home", Name: "New York Times Home", URL: "https://rss.nytimes.com/services/xml/rss/nyt/HomePage.xml", Pack: "mainstream-news", Category: "news", Enabled: true},
		{ID: "pack-nyt-business", Name: "New York Times Business", URL: "https://rss.nytimes.com/services/xml/rss/nyt/Business.xml", Pack: "mainstream-news", Category: "business", Enabled: true},
		{ID: "pack-npr-news", Name: "NPR News", URL: "https://feeds.npr.org/1001/rss.xml", Pack: "mainstream-news", Category: "news", Enabled: true},
		{ID: "pack-guardian-world", Name: "The Guardian World", URL: "https://www.theguardian.com/world/rss", Pack: "mainstream-news", Category: "news", Enabled: true},
		{ID: "pack-cnbc-top", Name: "CNBC Top News", URL: "https://www.cnbc.com/id/100003114/device/rss/rss.html", Pack: "mainstream-news", Category: "business", Enabled: true},
		{ID: "pack-axios", Name: "Axios", URL: "https://api.axios.com/feed/", Pack: "mainstream-news", Category: "news", Enabled: true},

		// tech-ai (enabled by default)
		{ID: "pack-nyt-tech", Name: "New York Times Technology", URL: "https://rss.nytimes.com/services/xml/rss/nyt/Technology.xml", Pack: "tech-ai", Category: "tech", Enabled: true},
		{ID: "pack-wsj-tech", Name: "WSJ Tech", URL: "https://feeds.content.dowjones.io/public/rss/RSSWSJD", Pack: "tech-ai", Category: "tech", Enabled: true},
		{ID: "pack-ft-tech", Name: "Financial Times Tech", URL: "https://www.ft.com/technology?format=rss", Pack: "tech-ai", Category: "tech", Enabled: true},
		{ID: "pack-bbc-tech", Name: "BBC Technology", URL: "https://feeds.bbci.co.uk/news/technology/rss.xml", Pack: "tech-ai", Category: "tech", Enabled: true},
		{ID: "pack-guardian-tech", Name: "The Guardian Tech", URL: "https://www.theguardian.com/uk/technology/rss", Pack: "tech-ai", Category: "tech", Enabled: true},
		{ID: "pack-techcrunch", Name: "TechCrunch", URL: "https://techcrunch.com/feed/", Pack: "tech-ai", Category: "tech", Enabled: true},
		{ID: "pack-theverge", Name: "The Verge", URL: "https://www.theverge.com/rss/index.xml", Pack: "tech-ai", Category: "tech", Enabled: true},
		{ID: "pack-arstechnica", Name: "Ars Technica", URL: "https://feeds.arstechnica.com/arstechnica/index", Pack: "tech-ai", Category: "tech", Enabled: true},
		{ID: "pack-wired", Name: "Wired", URL: "https://www.wired.com/feed/rss", Pack: "tech-ai", Category: "tech", Enabled: true},
		{ID: "pack-404media", Name: "404 Media", URL: "https://www.404media.co/rss/", Pack: "tech-ai", Category: "tech", Enabled: true},
		{ID: "pack-theregister", Name: "The Register", URL: "https://www.theregister.com/headlines.atom", Pack: "tech-ai", Category: "tech", Enabled: true},
		{ID: "pack-lobsters", Name: "Lobsters", URL: "https://lobste.rs/rss", Pack: "tech-ai", Category: "engineering", Enabled: true},
		{ID: "pack-openai", Name: "OpenAI News", URL: "https://openai.com/news/rss.xml", Pack: "tech-ai", Category: "ai", Enabled: true},
		{ID: "pack-deepmind", Name: "Google DeepMind Blog", URL: "https://deepmind.google/blog/rss.xml", Pack: "tech-ai", Category: "ai", Enabled: true},
		{ID: "pack-cloudflare", Name: "Cloudflare Blog", URL: "https://blog.cloudflare.com/rss/", Pack: "tech-ai", Category: "engineering", Enabled: true},

		// newsletters-substacks (enabled by default)
		{ID: "pack-simonwillison", Name: "Simon Willison", URL: "https://simonwillison.net/atom/everything/", Pack: "newsletters-substacks", Category: "newsletter", Enabled: true},
		{ID: "pack-stratechery", Name: "Stratechery", URL: "https://stratechery.com/feed/", Pack: "newsletters-substacks", Category: "newsletter", Enabled: true},
		{ID: "pack-semianalysis", Name: "SemiAnalysis", URL: "https://www.semianalysis.com/feed", Pack: "newsletters-substacks", Category: "newsletter", Enabled: true},
		{ID: "pack-pragmatic-engineer", Name: "The Pragmatic Engineer", URL: "https://newsletter.pragmaticengineer.com/feed", Pack: "newsletters-substacks", Category: "newsletter", Enabled: true},
		{ID: "pack-oneusefulthing", Name: "One Useful Thing", URL: "https://www.oneusefulthing.org/feed", Pack: "newsletters-substacks", Category: "newsletter", Enabled: true},

		// security (opt-in pack)
		{ID: "pack-bleepingcomputer", Name: "BleepingComputer", URL: "https://www.bleepingcomputer.com/feed/", Pack: "security", Category: "security", Enabled: false},
		{ID: "pack-krebs", Name: "Krebs on Security", URL: "https://krebsonsecurity.com/feed/", Pack: "security", Category: "security", Enabled: false},

		// sports-entertainment (opt-in pack)
		{ID: "pack-espn", Name: "ESPN Top News", URL: "https://www.espn.com/espn/rss/news", Pack: "sports-entertainment", Category: "sports", Enabled: false},
		{ID: "pack-variety", Name: "Variety", URL: "https://variety.com/feed/", Pack: "sports-entertainment", Category: "entertainment", Enabled: false},
		{ID: "pack-thr", Name: "The Hollywood Reporter", URL: "https://www.hollywoodreporter.com/feed/", Pack: "sports-entertainment", Category: "entertainment", Enabled: false},

		// filings-releases (opt-in pack)
		{ID: "pack-prnewswire", Name: "PR Newswire", URL: "https://www.prnewswire.com/rss/news-releases-list.rss", Pack: "filings-releases", Category: "releases", Enabled: false},
		{ID: "pack-sec-8k", Name: "SEC EDGAR 8-K Filings", URL: "https://www.sec.gov/cgi-bin/browse-edgar?action=getcurrent&type=8-K&company=&dateb=&owner=include&start=0&count=20&output=atom", Pack: "filings-releases", Category: "filings", UserAgent: DefaultSECUserAgent, Enabled: false},
	}
}

// CuratedPackSummaries returns summary counts per bundled pack in stable order.
func CuratedPackSummaries() []PackSummary {
	order := []string{
		"mainstream-news",
		"tech-ai",
		"newsletters-substacks",
		"security",
		"sports-entertainment",
		"filings-releases",
	}
	counts := make(map[string]int)
	defaults := make(map[string]bool)
	for _, f := range CuratedFeeds() {
		counts[f.Pack]++
		if f.Enabled {
			defaults[f.Pack] = true
		}
	}
	out := make([]PackSummary, 0, len(order))
	for _, name := range order {
		out = append(out, PackSummary{
			Name:        name,
			Description: PackDescriptions[name],
			FeedCount:   counts[name],
			DefaultOn:   defaults[name],
		})
	}
	return out
}
