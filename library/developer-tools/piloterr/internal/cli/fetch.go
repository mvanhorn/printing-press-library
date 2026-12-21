// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live
// pp:client-call

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/piloterr/internal/client"
	"github.com/mvanhorn/printing-press-library/library/developer-tools/piloterr/internal/cliutil"
)

// The fetch ladder, cheapest first: crawler 100 credits, rendering 200, webunlocker 300.
var fetchRungs = []struct {
	Name string
	Path string
}{
	{"crawler", "/v2/website/crawler"},
	{"rendering", "/v2/website/rendering"},
	{"webunlocker", "/v2/website/webunlocker"},
}

func rungIndex(name string) int {
	for i, r := range fetchRungs {
		if r.Name == name {
			return i
		}
	}
	return -1
}

type fetchOptions struct {
	Start    string // auto, crawler, rendering or webunlocker
	MaxRung  string
	MinBytes int
	MaxAge   time.Duration
	Probe    bool
	Command  string
}

type rungAttempt struct {
	Rung     string `json:"rung"`
	Credits  int    `json:"credits"`
	CacheHit bool   `json:"cache_hit"`
	Bytes    int    `json:"bytes"`
	Verdict  string `json:"verdict"`
	Error    string `json:"error,omitempty"`
}

type antibotVerdict struct {
	Vendor     string `json:"vendor,omitempty"`
	Confidence string `json:"confidence,omitempty"`
	Status     int    `json:"status,omitempty"`
	FinalURL   string `json:"final_url,omitempty"`
	Credits    int    `json:"credits"`
	CacheHit   bool   `json:"cache_hit"`
	Error      string `json:"error,omitempty"`
}

type fetchResult struct {
	URL      string          `json:"url"`
	OK       bool            `json:"ok"`
	Rung     string          `json:"rung,omitempty"`
	Verdict  string          `json:"verdict"`
	Title    string          `json:"title,omitempty"`
	Bytes    int             `json:"bytes"`
	Credits  int             `json:"credits"`
	CacheHit bool            `json:"cache_hit"`
	Antibot  *antibotVerdict `json:"antibot,omitempty"`
	Attempts []rungAttempt   `json:"attempts"`
	HTML     string          `json:"html,omitempty"`
	Error    string          `json:"error,omitempty"`
	fatal    error
}

// normalizeFetchURL adds https:// to a bare host and rejects non-http URLs.
func normalizeFetchURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("empty URL")
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (!strings.Contains(u.Host, ".") && u.Hostname() != "localhost") {
		return "", fmt.Errorf("%q is not a page URL", raw)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", fmt.Errorf("%q: only http and https URLs can be fetched", raw)
	}
	return u.String(), nil
}

var (
	tagRe         = regexp.MustCompile(`(?s)<script\b.*?</script>|<style\b.*?</style>|<[^>]+>`)
	spaceRe       = regexp.MustCompile(`\s+`)
	titleRe       = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	scriptTagRe   = regexp.MustCompile(`(?i)<script\b`)
	appShellRe    = regexp.MustCompile(`(?i)<div[^>]+id=["']?(?:root|app|__next|__nuxt|main-app)["']?[^>]*>\s*</div>|enable javascript|requires javascript|<noscript`)
	strongBlockRe = regexp.MustCompile(`(?i)cf-browser-verification|challenge-platform|<title>\s*just a moment|attention required! \| cloudflare|px-captcha|_incapsula_resource|geo\.captcha-delivery\.com|pardon our interruption`)
	weakBlockRe   = regexp.MustCompile(`(?i)captcha|access denied|are you a robot|verify you are (a )?human|unusual traffic|request blocked|enable javascript and cookies|403 forbidden`)
)

// visibleText strips scripts, styles and tags.
func visibleText(html string) string {
	return strings.TrimSpace(spaceRe.ReplaceAllString(tagRe.ReplaceAllString(html, " "), " "))
}

func htmlTitle(html string) string {
	if m := titleRe.FindStringSubmatch(html); len(m) == 2 {
		return strings.TrimSpace(spaceRe.ReplaceAllString(m[1], " "))
	}
	return ""
}

// assessHTML classifies a rung's answer: ok, empty, too-short, challenge or
// js-shell (a page that needs a browser to show its content).
func assessHTML(html string, minBytes int) string {
	if strings.TrimSpace(html) == "" {
		return "empty"
	}
	head := html
	if len(head) > 64<<10 {
		head = head[:64<<10]
	}
	text := visibleText(html)
	if strongBlockRe.MatchString(head) && len(text) < 4000 {
		return "challenge"
	}
	if weakBlockRe.MatchString(text) && len(text) < 800 {
		return "challenge"
	}
	if len(html) < minBytes {
		return "too-short"
	}
	// A JavaScript shell: almost no text plus scripts, or an app mount point
	// / "enable JavaScript" notice with little text. A small static page
	// (example.com) is not one.
	if scriptTagRe.MatchString(html) && (len(text) < 40 || (len(text) < 200 && appShellRe.MatchString(head))) {
		return "js-shell"
	}
	return "ok"
}

// decodeHTMLBody reads the crawler/rendering/webunlocker answer, which is
// the page HTML as a JSON string (or, rarely, an object with the HTML in a field).
func decodeHTMLBody(data json.RawMessage) string {
	var s string
	if json.Unmarshal(data, &s) == nil {
		return s
	}
	var m map[string]any
	if json.Unmarshal(data, &m) == nil {
		for _, k := range []string{"html", "content", "page_source", "body", "data"} {
			if v := jsonString(m, k); v != "" {
				return v
			}
		}
	}
	return string(data)
}

// fetchPage runs one URL through the ladder. A failed page is reported in
// the result, not as an error. A fatal API error (bad key, rate limit, no
// credits) is kept in res.fatal so callers stop early.
func fetchPage(ctx context.Context, c *client.Client, target string, o fetchOptions) fetchResult {
	res := fetchResult{URL: target, Attempts: make([]rungAttempt, 0, 3)}
	start := 0
	if o.Start != "" && o.Start != "auto" {
		start = rungIndex(o.Start)
	}
	maxRung := len(fetchRungs) - 1
	if o.MaxRung != "" {
		maxRung = rungIndex(o.MaxRung)
	}
	if o.Probe && (o.Start == "" || o.Start == "auto") {
		v := &antibotVerdict{}
		call, err := callPiloterr(ctx, c, "/v2/website/antibot", map[string]string{"query": target}, o.MaxAge, o.Command)
		v.Credits, v.CacheHit = call.Credits, call.CacheHit
		res.Credits += call.Credits
		res.Antibot = v
		if err != nil {
			v.Error = apiErrorText(err)
			if isFatalAPIError(err) {
				res.fatal, res.Error, res.Verdict = err, v.Error, "error"
				return res
			}
		} else if m, perr := decodeObject(call.Data); perr == nil {
			v.Vendor = jsonString(m, "vendor")
			v.Confidence = jsonString(m, "confidence")
			v.FinalURL = jsonString(m, "final_url")
			if s, ok := jsonFloat(m, "status"); ok {
				v.Status = int(s)
			}
			vendor := strings.ToLower(v.Vendor)
			if vendor != "" && vendor != "none" && vendor != "unknown" && strings.ToLower(v.Confidence) != "low" {
				start = rungIndex("webunlocker")
			}
		}
	}
	if start > maxRung {
		start = maxRung
	}
	for i := start; i <= maxRung; i++ {
		rung := fetchRungs[i]
		call, err := callPiloterr(ctx, c, rung.Path, map[string]string{"query": target}, o.MaxAge, o.Command)
		att := rungAttempt{Rung: rung.Name, Credits: call.Credits, CacheHit: call.CacheHit}
		res.Credits += call.Credits
		if err != nil {
			att.Verdict, att.Error = "error", apiErrorText(err)
			res.Attempts = append(res.Attempts, att)
			if isFatalAPIError(err) {
				res.fatal, res.Error, res.Verdict = err, att.Error, "error"
				return res
			}
			continue
		}
		html := decodeHTMLBody(call.Data)
		att.Bytes = len(html)
		att.Verdict = assessHTML(html, o.MinBytes)
		res.Attempts = append(res.Attempts, att)
		if att.Verdict == "ok" {
			res.OK, res.Rung, res.Verdict, res.HTML = true, rung.Name, "ok", html
			res.Bytes, res.Title, res.CacheHit = len(html), htmlTitle(html), call.CacheHit
			return res
		}
		// Rendering does not get past a bot wall; go straight to WebUnlocker.
		if att.Verdict == "challenge" && rung.Name == "crawler" && maxRung >= rungIndex("webunlocker") {
			i = rungIndex("webunlocker") - 1
		}
	}
	if n := len(res.Attempts); n > 0 {
		last := res.Attempts[n-1]
		res.Verdict = last.Verdict
		res.Error = firstNonEmpty(last.Error, fmt.Sprintf("last rung (%s) returned %s content", last.Rung, last.Verdict))
	}
	if res.Verdict == "" {
		res.Verdict = "error"
	}
	return res
}

// validateFetchFlags checks the ladder flags.
func validateFetchFlags(start, maxRung string, minBytes int) error {
	if start != "" && start != "auto" && rungIndex(start) < 0 {
		return usageErr(fmt.Errorf("invalid --start %q: use auto, crawler, rendering or webunlocker", start))
	}
	if maxRung != "" && rungIndex(maxRung) < 0 {
		return usageErr(fmt.Errorf("invalid --max-rung %q: use crawler, rendering or webunlocker", maxRung))
	}
	if start != "" && start != "auto" && maxRung != "" && rungIndex(start) > rungIndex(maxRung) {
		return usageErr(fmt.Errorf("--start %s is above --max-rung %s", start, maxRung))
	}
	if minBytes < 0 {
		return usageErr(fmt.Errorf("--min-bytes must be 0 or more"))
	}
	return nil
}

func newNovelFetchCmd(flags *rootFlags) *cobra.Command {
	var flagStart, flagMaxRung, flagMaxAge string
	var flagMinBytes int
	var flagProbe, flagHTML, flagNoHTML bool

	cmd := &cobra.Command{
		Use:   "fetch [url...]",
		Short: "Get any page's HTML in one command: crawler first, then headless rendering, then WebUnlocker",
		Long: `Fetch the HTML of one or more URLs through Piloterr's cost ladder: the crawler
(100 credits), then headless rendering (200 credits) when the page comes back empty
or needs JavaScript, then WebUnlocker (300 credits) when a bot wall answers.
A challenge page skips rendering. --probe asks the antibot endpoint first.

Each rung's answer is stored locally, so fetching the same URL again within
--reuse costs nothing. The result records the rung that worked, the
credits spent and every attempt.

Use this command to get the HTML of known URLs. Do NOT use this command when
you start from a search query; use 'serp pages' instead.`,
		Example: strings.Trim(`
  piloterr-pp-cli fetch https://example.com --start auto --agent
  piloterr-pp-cli fetch https://www.piloterr.com --html > page.html
  piloterr-pp-cli fetch https://example.com --max-rung rendering --json --select url,rung,credits`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "url=https://example.com;--max-rung=crawler",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "fetch")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("fetch needs at least one URL"))
			}
			if err := validateFetchFlags(flagStart, flagMaxRung, flagMinBytes); err != nil {
				return err
			}
			if flagHTML && len(args) != 1 {
				return usageErr(fmt.Errorf("--html prints one page; pass a single URL or use --json"))
			}
			maxAge, err := reuseWindow(flagMaxAge, flags.noCache)
			if err != nil {
				return err
			}
			urls := make([]string, 0, len(args))
			for _, a := range args {
				u, err := normalizeFetchURL(a)
				if err != nil {
					return usageErr(err)
				}
				urls = append(urls, u)
			}
			maxRung := flagMaxRung
			if cliutil.IsDogfoodEnv() {
				// Live matrix: one URL, cheapest rung that the flags allow.
				urls = urls[:1]
				maxRung = "crawler"
				if flagStart != "auto" && flagStart != "" {
					maxRung = flagStart
				}
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := workCtx(cmd, flags)
			defer cancel()
			opts := fetchOptions{Start: flagStart, MaxRung: maxRung, MinBytes: flagMinBytes, MaxAge: maxAge, Probe: flagProbe, Command: "fetch"}
			results := make([]fetchResult, 0, len(urls))
			failed := 0
			var fatal error
			for _, u := range urls {
				r := fetchPage(ctx, c, u, opts)
				if !r.OK {
					failed++
				}
				results = append(results, r)
				if r.fatal != nil {
					fatal = r.fatal
					break
				}
			}
			if fatal != nil && len(results) == 1 {
				return classifyAPIError(cmd.OutOrStdout(), fatal, flags)
			}
			if flagHTML {
				if results[0].OK {
					_, err := io.WriteString(cmd.OutOrStdout(), results[0].HTML)
					return err
				}
				return apiErr(fmt.Errorf("%s: %s", results[0].URL, results[0].Error))
			}
			if flagNoHTML {
				for i := range results {
					results[i].HTML = ""
				}
			}
			rows := make([]map[string]any, 0, len(results))
			for _, r := range results {
				rows = append(rows, map[string]any{"url": r.URL, "ok": r.OK, "rung": r.Rung, "verdict": r.Verdict,
					"bytes": r.Bytes, "credits": r.Credits, "cache_hit": r.CacheHit, "title": truncate(r.Title, 60)})
			}
			var out any = results
			if len(results) == 1 {
				out = results[0]
			}
			if err := emitResult(cmd, flags, out, rows, "", "html"); err != nil {
				return err
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) && failed < len(results) {
				fmt.Fprintln(cmd.ErrOrStderr(), "use --html to print the page, or --json for the full record")
			}
			if fatal != nil {
				return classifyAPIErrorOnly(fatal)
			}
			if failed > 0 {
				return apiErr(fmt.Errorf("%d of %d URLs could not be fetched", failed, len(results)))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&flagStart, "start", "auto", "First rung: auto (crawler, escalating), crawler, rendering or webunlocker")
	cmd.Flags().StringVar(&flagMaxRung, "max-rung", "webunlocker", "Highest rung to try: crawler (100 credits), rendering (200) or webunlocker (300)")
	cmd.Flags().IntVar(&flagMinBytes, "min-bytes", 512, "Escalate when a rung returns less HTML than this")
	cmd.Flags().StringVar(&flagMaxAge, "reuse", "24h", "Reuse a stored answer for the same URL and rung this recent (0 always calls the API)")
	cmd.Flags().BoolVar(&flagProbe, "probe", false, "With --start auto, run the antibot check first (100 credits) and go straight to WebUnlocker on a protected site")
	cmd.Flags().BoolVar(&flagHTML, "html", false, "Print only the page HTML (one URL)")
	cmd.Flags().BoolVar(&flagNoHTML, "no-html", false, "Leave the HTML out of JSON output")
	return cmd
}
