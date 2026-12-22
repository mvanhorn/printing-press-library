// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live
// pp:client-call

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/piloterr/internal/client"
	"github.com/mvanhorn/printing-press-library/library/developer-tools/piloterr/internal/store"
)

// enrichSources lists every source enrich can call, in merge priority order.
var enrichSources = []struct {
	Name  string
	Path  string
	Param func(domain string) map[string]string
}{
	{"company", "/v2/company", func(d string) map[string]string { return map[string]string{"query": d} }},
	{"linkedin", "/v2/linkedin/company/info", func(d string) map[string]string { return map[string]string{"domain": d} }},
	{"crunchbase", "/v2/crunchbase/company/info", func(d string) map[string]string { return map[string]string{"domain": d} }},
	{"trustpilot", "/v2/trustpilot/company/info", func(d string) map[string]string { return map[string]string{"query": d} }},
	{"technology", "/v2/website/technology", func(d string) map[string]string { return map[string]string{"query": "https://" + d, "mode": "simple"} }},
	{"whois", "/v2/domain/whois", func(d string) map[string]string { return map[string]string{"query": d} }},
}

const defaultEnrichSources = "company,linkedin,crunchbase,trustpilot,technology,whois"

// normalizeDomain turns "https://www.Guideflow.com/pricing" into "guideflow.com".
func normalizeDomain(raw string) (string, error) {
	s := strings.TrimSpace(strings.ToLower(raw))
	if s == "" {
		return "", fmt.Errorf("empty domain")
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Hostname() == "" {
		return "", fmt.Errorf("%q is not a domain", raw)
	}
	host := strings.TrimPrefix(u.Hostname(), "www.")
	if !strings.Contains(host, ".") || strings.ContainsAny(host, " _") {
		return "", fmt.Errorf("%q is not a domain (expected something like guideflow.com)", raw)
	}
	return host, nil
}

func parseEnrichSources(v string) ([]string, error) {
	out := make([]string, 0)
	seen := map[string]bool{}
	for _, s := range splitList(strings.ToLower(v)) {
		known := false
		for _, src := range enrichSources {
			if src.Name == s {
				known = true
			}
		}
		if !known {
			return nil, usageErr(fmt.Errorf("unknown source %q in --sources: use %s", s, defaultEnrichSources))
		}
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		return nil, usageErr(fmt.Errorf("--sources is empty: use some of %s", defaultEnrichSources))
	}
	return out, nil
}

type enrichSourceResult struct {
	OK       bool           `json:"ok"`
	Credits  int            `json:"credits"`
	CacheHit bool           `json:"cache_hit"`
	Error    string         `json:"error,omitempty"`
	Data     map[string]any `json:"data,omitempty"`
}

type enrichProfile struct {
	Domain              string                        `json:"domain"`
	Name                string                        `json:"name,omitempty"`
	Description         string                        `json:"description,omitempty"`
	Founded             string                        `json:"founded,omitempty"`
	Industry            string                        `json:"industry,omitempty"`
	Employees           string                        `json:"employees,omitempty"`
	City                string                        `json:"city,omitempty"`
	Country             string                        `json:"country,omitempty"`
	Phone               string                        `json:"phone,omitempty"`
	LinkedInURL         string                        `json:"linkedin_url,omitempty"`
	LinkedInFollowers   int                           `json:"linkedin_followers,omitempty"`
	CrunchbasePermalink string                        `json:"crunchbase_permalink,omitempty"`
	FundingTotalUSD     float64                       `json:"funding_total_usd,omitempty"`
	FundingRounds       int                           `json:"funding_rounds,omitempty"`
	TrustScore          float64                       `json:"trust_score,omitempty"`
	TrustpilotStars     float64                       `json:"trustpilot_stars,omitempty"`
	Technologies        []string                      `json:"technologies,omitempty"`
	CMS                 string                        `json:"cms,omitempty"`
	Registrar           string                        `json:"registrar,omitempty"`
	DomainCreated       string                        `json:"domain_created,omitempty"`
	DomainExpires       string                        `json:"domain_expires,omitempty"`
	Credits             int                           `json:"credits"`
	Sources             map[string]enrichSourceResult `json:"sources"`
	FetchFailures       []fetchFailure                `json:"fetch_failures,omitempty"`
	UpdatedAt           string                        `json:"updated_at"`
}

func setIfEmpty(dst *string, vals ...string) {
	if strings.TrimSpace(*dst) == "" {
		*dst = firstNonEmpty(vals...)
	}
}

func stringList(v any) []string {
	out := make([]string, 0)
	if arr, ok := v.([]any); ok {
		for _, x := range arr {
			switch e := x.(type) {
			case string:
				if strings.TrimSpace(e) != "" {
					out = append(out, e)
				}
			case map[string]any:
				// expert-mode technology entries are objects with a name.
				if s, ok := e["name"].(string); ok && strings.TrimSpace(s) != "" {
					out = append(out, s)
				}
			}
		}
	}
	return out
}

// mergeProfile fills the profile from each source in priority order; the
// first source that has a value wins.
func mergeProfile(p *enrichProfile, order []string) {
	techSeen := map[string]bool{}
	addTech := func(list []string) {
		for _, t := range list {
			if k := strings.ToLower(t); !techSeen[k] {
				techSeen[k] = true
				p.Technologies = append(p.Technologies, t)
			}
		}
	}
	for _, name := range order {
		src, ok := p.Sources[name]
		if !ok || !src.OK || src.Data == nil {
			continue
		}
		d := src.Data
		switch name {
		case "company":
			setIfEmpty(&p.Name, stringAt(d, "name"))
			setIfEmpty(&p.Description, stringAt(d, "description"))
			setIfEmpty(&p.Founded, stringAt(d, "founded"))
			if inds := stringList(d["industries"]); len(inds) > 0 {
				setIfEmpty(&p.Industry, inds[0])
			}
			setIfEmpty(&p.Employees, stringAt(d, "staff_range"))
			setIfEmpty(&p.City, stringAt(d, "location/city"))
			setIfEmpty(&p.Country, stringAt(d, "location/country"))
			setIfEmpty(&p.Phone, stringAt(d, "phone_number"))
			setIfEmpty(&p.LinkedInURL, stringAt(d, "social_networks/linkedin"))
			addTech(stringList(d["technologies"]))
		case "linkedin":
			setIfEmpty(&p.Name, stringAt(d, "company_name"))
			setIfEmpty(&p.Description, stringAt(d, "description"), stringAt(d, "tagline"))
			setIfEmpty(&p.Founded, stringAt(d, "founded"))
			setIfEmpty(&p.Industry, stringAt(d, "industry"))
			setIfEmpty(&p.Employees, stringAt(d, "staff_range"), stringAt(d, "staff_count"))
			setIfEmpty(&p.City, stringAt(d, "headquarter/city"))
			setIfEmpty(&p.Country, stringAt(d, "headquarter/country"))
			setIfEmpty(&p.LinkedInURL, stringAt(d, "company_url"))
			if f, ok := numberAt(d, "follower_count"); ok && p.LinkedInFollowers == 0 {
				p.LinkedInFollowers = int(f)
			}
		case "crunchbase":
			setIfEmpty(&p.Name, stringAt(d, "name"))
			setIfEmpty(&p.Description, stringAt(d, "description"), stringAt(d, "headline"))
			setIfEmpty(&p.Founded, stringAt(d, "founded"))
			setIfEmpty(&p.Employees, stringAt(d, "employee_count"))
			setIfEmpty(&p.Phone, stringAt(d, "phone_number"))
			setIfEmpty(&p.CrunchbasePermalink, stringAt(d, "permalink"))
			if v, ok := numberAt(d, "funding_rounds_headline/funding_total/value_usd"); ok && p.FundingTotalUSD == 0 {
				p.FundingTotalUSD = v
			} else if v, ok := numberAt(d, "company_financials_highlights/funding_total/value_usd"); ok && p.FundingTotalUSD == 0 {
				p.FundingTotalUSD = v
			}
			if v, ok := numberAt(d, "funding_rounds_headline/num_funding_rounds"); ok && p.FundingRounds == 0 {
				p.FundingRounds = int(v)
			}
		case "trustpilot":
			setIfEmpty(&p.Name, stringAt(d, "display_name"))
			if v, ok := numberAt(d, "trust_score"); ok {
				p.TrustScore = v
			}
			if v, ok := numberAt(d, "stars"); ok {
				p.TrustpilotStars = v
			}
			setIfEmpty(&p.Phone, stringAt(d, "contact_info/phone"))
			setIfEmpty(&p.City, stringAt(d, "contact_info/city"))
			setIfEmpty(&p.Country, stringAt(d, "contact_info/country"))
		case "technology":
			setIfEmpty(&p.CMS, stringAt(d, "cms"))
			addTech(stringList(d["technologies"]))
		case "whois":
			setIfEmpty(&p.Registrar, stringAt(d, "registrar/name"))
			setIfEmpty(&p.DomainCreated, stringAt(d, "domain/created_date"))
			setIfEmpty(&p.DomainExpires, stringAt(d, "domain/expiration_date"))
		}
	}
}

// enrichDomain calls each requested source (three at a time) and merges.
func enrichDomain(ctx context.Context, c *client.Client, domain string, sources []string, maxAge time.Duration, raw bool) (enrichProfile, error) {
	p := enrichProfile{Domain: domain, Sources: map[string]enrichSourceResult{}, Technologies: make([]string, 0)}
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 3)
	var fatal error
	for _, name := range sources {
		var path string
		var params map[string]string
		for _, s := range enrichSources {
			if s.Name == name {
				path, params = s.Path, s.Param(domain)
			}
		}
		wg.Add(1)
		go func(name, path string, params map[string]string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			call, err := callPiloterr(ctx, c, path, params, maxAge, "enrich")
			r := enrichSourceResult{Credits: call.Credits, CacheHit: call.CacheHit}
			if err != nil {
				r.Error = apiErrorText(err)
			} else if m, perr := decodeObject(call.Data); perr != nil {
				r.Error = perr.Error()
			} else {
				r.OK, r.Data = true, m
			}
			mu.Lock()
			defer mu.Unlock()
			p.Sources[name] = r
			p.Credits += call.Credits
			if err != nil && isFatalAPIError(err) && fatal == nil {
				fatal = err
			}
		}(name, path, params)
	}
	wg.Wait()
	mergeProfile(&p, sources)
	for _, name := range sources {
		if r := p.Sources[name]; !r.OK {
			p.FetchFailures = append(p.FetchFailures, fetchFailure{Input: name, Error: r.Error})
		}
	}
	if !raw {
		for k, r := range p.Sources {
			r.Data = nil
			p.Sources[k] = r
		}
	}
	p.UpdatedAt = nowTS()
	return p, fatal
}

func saveCompanyProfile(ctx context.Context, db *store.Store, p enrichProfile) error {
	if db == nil {
		return nil
	}
	raw, _ := json.Marshal(p)
	_, err := db.DB().ExecContext(ctx, `INSERT INTO piloterr_companies (domain, profile_json, credits, updated_at)
		VALUES (?,?,?,?) ON CONFLICT(domain) DO UPDATE SET profile_json = excluded.profile_json,
		credits = piloterr_companies.credits + excluded.credits, updated_at = excluded.updated_at`,
		p.Domain, string(raw), p.Credits, p.UpdatedAt)
	if err != nil {
		return fmt.Errorf("saving profile for %s: %w", p.Domain, err)
	}
	return nil
}

func newNovelEnrichCmd(flags *rootFlags) *cobra.Command {
	var flagSources, flagMaxAge string
	var flagRaw bool

	cmd := &cobra.Command{
		Use:   "enrich <domain>",
		Short: "Turn a company domain into one merged profile: company database, LinkedIn, Crunchbase, Trustpilot, tech stack and whois.",
		Long: `Call the company database (100 credits), LinkedIn company by domain (100),
Crunchbase company by domain (200), Trustpilot (100), technology detection (100) and
whois (100) for one domain, three at a time, and merge them into one profile.
All six sources cost 700 credits; --sources picks fewer. Each source reports its
credits and error, a failed source does not fail the profile, and answers
are reused from the local store within --reuse. The merged profile is
saved locally by domain.`,
		Example: strings.Trim(`
  piloterr-pp-cli enrich guideflow.com --sources company,linkedin,trustpilot --agent
  piloterr-pp-cli enrich https://www.piloterr.com --json --select name,employees,technologies,credits
  piloterr-pp-cli enrich piloterr.com --sources crunchbase --raw --json`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "domain=gucci.com;--sources=company",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "enrich")
			}
			if len(args) != 1 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("enrich takes exactly one domain"))
			}
			domain, err := normalizeDomain(args[0])
			if err != nil {
				return usageErr(err)
			}
			sources, err := parseEnrichSources(flagSources)
			if err != nil {
				return err
			}
			maxAge, err := reuseWindow(flagMaxAge, flags.noCache)
			if err != nil {
				return err
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := workCtx(cmd, flags)
			defer cancel()
			p, fatal := enrichDomain(ctx, c, domain, sources, maxAge, flagRaw)
			failed := len(p.FetchFailures)
			if failed == len(sources) {
				if fatal != nil {
					return classifyAPIError(cmd.OutOrStdout(), fatal, flags)
				}
				_ = emitResult(cmd, flags, p, nil, "")
				return apiErr(fmt.Errorf("every source failed for %s", domain))
			}
			if failed > 0 {
				warnf(cmd.ErrOrStderr(), "%d of %d sources failed for %s; profile merged from the remaining %d", failed, len(sources), domain, len(sources)-failed)
			}
			if err := saveCompanyProfile(ctx, piloterrStore(ctx), p); err != nil {
				warnf(cmd.ErrOrStderr(), "%v", err)
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				rows := []map[string]any{}
				add := func(k string, v any) {
					if s := fmt.Sprint(v); s != "" && s != "0" && s != "[]" {
						rows = append(rows, map[string]any{"field": k, "value": truncate(s, 80)})
					}
				}
				add("domain", p.Domain)
				add("name", p.Name)
				add("industry", p.Industry)
				add("employees", p.Employees)
				add("founded", p.Founded)
				add("location", strings.Trim(p.City+", "+p.Country, ", "))
				add("linkedin", p.LinkedInURL)
				add("funding_total_usd", int64(p.FundingTotalUSD))
				add("trust_score", p.TrustScore)
				add("technologies", strings.Join(p.Technologies, ", "))
				add("registrar", p.Registrar)
				add("credits", p.Credits)
				for _, name := range sources {
					r := p.Sources[name]
					status := "ok"
					if !r.OK {
						status = "failed: " + r.Error
					} else if r.CacheHit {
						status = "ok (cached)"
					}
					add("source "+name, status)
				}
				if err := printAutoTable(cmd.OutOrStdout(), rows); err != nil {
					return err
				}
			} else if err := printJSONFiltered(cmd.OutOrStdout(), p, flags); err != nil {
				return err
			}
			if fatal != nil {
				return classifyAPIErrorOnly(fatal)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&flagSources, "sources", defaultEnrichSources, "Sources to call, comma-separated: company, linkedin, crunchbase, trustpilot, technology, whois")
	cmd.Flags().StringVar(&flagMaxAge, "reuse", "7d", "Reuse stored source answers this recent (0 always calls the API)")
	cmd.Flags().BoolVar(&flagRaw, "raw", false, "Include each source's full answer under sources.<name>.data")
	return cmd
}
