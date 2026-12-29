// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live
// pp:client-call

package cli

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/piloterr/internal/cliutil"
)

// serpResult is one organic Google result.
type serpResult struct {
	Position int    `json:"position"`
	Title    string `json:"title"`
	URL      string `json:"url"`
	Domain   string `json:"domain"`
	Snippet  string `json:"snippet,omitempty"`
}

// parseOrganic reads organic_results from a /v2/google/search answer,
// numbering results that carry no position in answer order.
func parseOrganic(data json.RawMessage) ([]serpResult, error) {
	m, err := decodeObject(data)
	if err != nil {
		return nil, err
	}
	out := make([]serpResult, 0)
	for i, raw := range jsonSlice(m, "organic_results") {
		r, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		link := jsonString(r, "link")
		if link == "" {
			continue
		}
		s := serpResult{Title: jsonString(r, "title"), URL: link, Domain: jsonString(r, "domain"), Snippet: jsonString(r, "snippet")}
		if p, ok := jsonFloat(r, "position"); ok && p > 0 {
			s.Position = int(p)
		} else {
			s.Position = i + 1
		}
		if s.Domain == "" {
			if u, err := url.Parse(link); err == nil {
				s.Domain = strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
			}
		}
		out = append(out, s)
	}
	return out, nil
}

func googleSearchParams(query, gl, hl, location string, num int) map[string]string {
	p := map[string]string{"query": query}
	if gl != "" {
		p["gl"] = gl
	}
	if hl != "" {
		p["hl"] = hl
	}
	if location != "" {
		p["location"] = location
	}
	if num > 0 {
		p["num"] = strconv.Itoa(num)
	}
	return p
}

type serpPage struct {
	Rank     int    `json:"rank"`
	Title    string `json:"title"`
	URL      string `json:"url"`
	Domain   string `json:"domain"`
	OK       bool   `json:"ok"`
	Rung     string `json:"rung,omitempty"`
	Verdict  string `json:"verdict"`
	Bytes    int    `json:"bytes"`
	Credits  int    `json:"credits"`
	CacheHit bool   `json:"cache_hit"`
	HTML     string `json:"html,omitempty"`
	Error    string `json:"error,omitempty"`
}

type fetchFailure struct {
	URL   string `json:"url,omitempty"`
	Input string `json:"input,omitempty"` // non-URL item: batch input, enrich source, offer list
	Error string `json:"error"`
}

type serpPagesView struct {
	Query          string         `json:"query"`
	GL             string         `json:"gl,omitempty"`
	HL             string         `json:"hl,omitempty"`
	SearchCredits  int            `json:"search_credits"`
	SearchCacheHit bool           `json:"search_cache_hit"`
	Credits        int            `json:"credits"`
	Fetched        int            `json:"fetched"`
	Results        []serpPage     `json:"results"`
	FetchFailures  []fetchFailure `json:"fetch_failures,omitempty"`
}

func newNovelSerpPagesCmd(flags *rootFlags) *cobra.Command {
	var flagGl, flagHl, flagLocation, flagStart, flagMaxRung, flagMaxAge string
	var flagTop, flagMinBytes int
	var flagProbe, flagNoHTML bool

	cmd := &cobra.Command{
		Use:   "pages <query>",
		Short: "Search Google and fetch the top results' pages in one call, each through the escalation ladder.",
		Long: `Run one Google search (100 credits), take the top --top organic results and fetch
each page through the same ladder as 'fetch': crawler, then rendering, then
WebUnlocker only when needed. One record per result carries the rank, URL,
title, rung, credits and HTML. Search answers and pages are reused from the
local store within --reuse.

Use this command to turn a search query into fetched page contents. Do NOT use
this command to compare rankings over time; use 'serp track' instead. For URLs
you already have, use 'fetch'.`,
		Example: strings.Trim(`
  piloterr-pp-cli serp pages 'best electric cars 2024' --top 3 --agent
  piloterr-pp-cli serp pages 'headless browser api' --top 5 --gl us --hl en --no-html --json`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "query=web scraping api;--top=1;--max-rung=crawler",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "serp pages")
			}
			query := strings.TrimSpace(strings.Join(args, " "))
			if query == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("serp pages needs a search query"))
			}
			if flagTop < 1 || flagTop > 20 {
				return usageErr(fmt.Errorf("--top must be between 1 and 20"))
			}
			if err := validateFetchFlags(flagStart, flagMaxRung, flagMinBytes); err != nil {
				return err
			}
			maxAge, err := reuseWindow(flagMaxAge, flags.noCache)
			if err != nil {
				return err
			}
			top, maxRung := flagTop, flagMaxRung
			if cliutil.IsDogfoodEnv() {
				top, maxRung = 1, "crawler"
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := workCtx(cmd, flags)
			defer cancel()
			search, err := callPiloterr(ctx, c, "/v2/google/search", googleSearchParams(query, flagGl, flagHl, flagLocation, 0), maxAge, "serp pages")
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			organic, err := parseOrganic(search.Data)
			if err != nil {
				return apiErr(err)
			}
			view := serpPagesView{Query: query, GL: flagGl, HL: flagHl, SearchCredits: search.Credits, SearchCacheHit: search.CacheHit,
				Credits: search.Credits, Results: make([]serpPage, 0, top)}
			if len(organic) > top {
				organic = organic[:top]
			}
			opts := fetchOptions{Start: flagStart, MaxRung: maxRung, MinBytes: flagMinBytes, MaxAge: maxAge, Probe: flagProbe, Command: "serp pages"}
			var fatal error
			for _, o := range organic {
				r := fetchPage(ctx, c, o.URL, opts)
				p := serpPage{Rank: o.Position, Title: o.Title, URL: o.URL, Domain: o.Domain, OK: r.OK, Rung: r.Rung, Verdict: r.Verdict,
					Bytes: r.Bytes, Credits: r.Credits, CacheHit: r.CacheHit, HTML: r.HTML, Error: r.Error}
				if flagNoHTML {
					p.HTML = ""
				}
				view.Credits += r.Credits
				view.Results = append(view.Results, p)
				if r.OK {
					view.Fetched++
				} else {
					view.FetchFailures = append(view.FetchFailures, fetchFailure{URL: o.URL, Error: firstNonEmpty(r.Error, r.Verdict)})
				}
				if r.fatal != nil {
					fatal = r.fatal
					break
				}
			}
			if n := len(view.FetchFailures); n > 0 {
				warnf(cmd.ErrOrStderr(), "%d of %d pages could not be fetched; %d returned with HTML", n, len(view.Results), view.Fetched)
			}
			rows := make([]map[string]any, 0, len(view.Results))
			for _, p := range view.Results {
				rows = append(rows, map[string]any{"rank": p.Rank, "domain": p.Domain, "ok": p.OK, "rung": p.Rung,
					"bytes": p.Bytes, "credits": p.Credits, "title": truncate(p.Title, 50)})
			}
			if err := emitResult(cmd, flags, view, rows, fmt.Sprintf("no organic results for %q", query), "html"); err != nil {
				return err
			}
			if fatal != nil {
				return classifyAPIErrorOnly(fatal)
			}
			if len(view.Results) > 0 && view.Fetched == 0 {
				return apiErr(fmt.Errorf("none of the %d result pages could be fetched", len(view.Results)))
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&flagTop, "top", 3, "How many organic results to fetch (1-20)")
	cmd.Flags().StringVar(&flagGl, "gl", "", "Google country code, e.g. us, fr")
	cmd.Flags().StringVar(&flagHl, "hl", "", "Google interface language, e.g. en, fr")
	cmd.Flags().StringVar(&flagLocation, "location", "", "Search location, e.g. 'Paris, France'")
	cmd.Flags().BoolVar(&flagNoHTML, "no-html", false, "Leave the HTML out of JSON output")
	cmd.Flags().StringVar(&flagStart, "start", "auto", "First rung: auto (crawler, escalating), crawler, rendering or webunlocker")
	cmd.Flags().StringVar(&flagMaxRung, "max-rung", "webunlocker", "Highest rung to try: crawler (100 credits), rendering (200) or webunlocker (300)")
	cmd.Flags().IntVar(&flagMinBytes, "min-bytes", 512, "Escalate when a rung returns less HTML than this")
	cmd.Flags().StringVar(&flagMaxAge, "reuse", "24h", "Reuse stored search answers and pages this recent (0 always calls the API)")
	cmd.Flags().BoolVar(&flagProbe, "probe", false, "With --start auto, run the antibot check first (100 credits) and go straight to WebUnlocker on a protected site")
	return cmd
}
