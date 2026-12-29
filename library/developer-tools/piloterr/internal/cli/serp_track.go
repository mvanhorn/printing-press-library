// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live
// pp:client-call

package cli

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/piloterr/internal/store"
)

type trackedResult struct {
	Position         int    `json:"position"`
	Title            string `json:"title"`
	URL              string `json:"url"`
	Domain           string `json:"domain"`
	PreviousPosition int    `json:"previous_position,omitempty"`
	Change           int    `json:"change"`
	Status           string `json:"status"` // new, up, down, same (first snapshot: new)
	Match            bool   `json:"match,omitempty"`
}

type droppedResult struct {
	URL              string `json:"url"`
	Title            string `json:"title"`
	Domain           string `json:"domain"`
	PreviousPosition int    `json:"previous_position"`
	Match            bool   `json:"match,omitempty"`
}

type serpTrackView struct {
	Query              string          `json:"query"`
	GL                 string          `json:"gl,omitempty"`
	HL                 string          `json:"hl,omitempty"`
	Location           string          `json:"location,omitempty"`
	TakenAt            string          `json:"taken_at"`
	PreviousAt         string          `json:"previous_at,omitempty"`
	FirstSnapshot      bool            `json:"first_snapshot"`
	Credits            int             `json:"credits"`
	Domain             string          `json:"domain,omitempty"`
	DomainRank         int             `json:"domain_rank,omitempty"`
	DomainPreviousRank int             `json:"domain_previous_rank,omitempty"`
	Results            []trackedResult `json:"results"`
	Dropped            []droppedResult `json:"dropped"`
	Saved              bool            `json:"saved"`
}

func serpSnapshotKey(query, gl, hl, location string, num int) string {
	norm := func(s string) string { return strings.Join(strings.Fields(strings.ToLower(s)), " ") }
	key := norm(query) + "|" + norm(gl) + "|" + norm(hl) + "|" + norm(location)
	if num > 0 {
		key += "|" + strconv.Itoa(num)
	}
	return key
}

// resultKey folds http/https, www., trailing slashes and fragments, so the
// same page ranking under a slightly different URL is not counted as new.
func resultKey(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return strings.ToLower(strings.TrimSpace(raw))
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	p := strings.TrimSuffix(u.EscapedPath(), "/")
	out := host + p
	if u.RawQuery != "" {
		out += "?" + u.RawQuery
	}
	return out
}

// domainMatches reports whether host is domain or one of its subdomains.
func domainMatches(host, domain string) bool {
	host = strings.TrimPrefix(strings.ToLower(host), "www.")
	domain = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(domain)), "www.")
	if domain == "" || host == "" {
		return false
	}
	return host == domain || strings.HasSuffix(host, "."+domain)
}

// diffSerp compares the current ranking with the previous one.
func diffSerp(cur, prev []serpResult, domain string) ([]trackedResult, []droppedResult) {
	prevPos := map[string]serpResult{}
	for _, p := range prev {
		k := resultKey(p.URL)
		if _, seen := prevPos[k]; !seen {
			prevPos[k] = p
		}
	}
	results := make([]trackedResult, 0, len(cur))
	seen := map[string]bool{}
	for _, c := range cur {
		k := resultKey(c.URL)
		t := trackedResult{Position: c.Position, Title: c.Title, URL: c.URL, Domain: c.Domain, Status: "new", Match: domainMatches(c.Domain, domain)}
		if p, ok := prevPos[k]; ok && !seen[k] {
			t.PreviousPosition = p.Position
			t.Change = p.Position - c.Position
			switch {
			case t.Change > 0:
				t.Status = "up"
			case t.Change < 0:
				t.Status = "down"
			default:
				t.Status = "same"
			}
		}
		seen[k] = true
		results = append(results, t)
	}
	dropped := make([]droppedResult, 0)
	for _, p := range prev {
		k := resultKey(p.URL)
		if !seen[k] {
			seen[k] = true
			dropped = append(dropped, droppedResult{URL: p.URL, Title: p.Title, Domain: p.Domain, PreviousPosition: p.Position, Match: domainMatches(p.Domain, domain)})
		}
	}
	return results, dropped
}

func bestRank(results []serpResult, domain string) int {
	best := 0
	for _, r := range results {
		if domainMatches(r.Domain, domain) && (best == 0 || r.Position < best) {
			best = r.Position
		}
	}
	return best
}

func latestSerpSnapshot(ctx context.Context, db *store.Store, key string) ([]serpResult, string, bool, error) {
	if db == nil {
		return nil, "", false, nil
	}
	var raw, at string
	err := db.DB().QueryRowContext(ctx, `SELECT results_json, taken_at FROM piloterr_serp_snapshots
		WHERE snapshot_key = ? ORDER BY taken_at DESC LIMIT 1`, key).Scan(&raw, &at)
	if err == sql.ErrNoRows {
		return nil, "", false, nil
	}
	if err != nil {
		return nil, "", false, err
	}
	out := make([]serpResult, 0)
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil, "", false, fmt.Errorf("reading stored snapshot: %w", err)
	}
	return out, at, true, nil
}

func insertSerpSnapshot(ctx context.Context, db *store.Store, key, query, gl, hl, location, at string, results []serpResult) error {
	if db == nil {
		return nil
	}
	raw, _ := json.Marshal(results)
	_, err := db.DB().ExecContext(ctx, `INSERT INTO piloterr_serp_snapshots
		(snapshot_key, query, gl, hl, location, taken_at, results_json) VALUES (?,?,?,?,?,?,?)`,
		key, query, gl, hl, location, at, string(raw))
	if err != nil {
		return fmt.Errorf("saving SERP snapshot: %w", err)
	}
	return nil
}

func newNovelSerpTrackCmd(flags *rootFlags) *cobra.Command {
	var flagGl, flagHl, flagLocation, flagDomain string
	var flagNum int

	cmd := &cobra.Command{
		Use:   "track <query>",
		Short: "Record Google rankings for a query and location and see what moved, appeared or dropped since the last check.",
		Long: `Run a Google search (100 credits), store the ranked organic URLs as a dated
snapshot for this query, country, language and location, and compare it with
the previous snapshot: each result is new, up, down or same, and results that
left the page are listed as dropped. --domain marks one site's results and
reports its best rank now and before. The first run records the baseline.

Use this command to record a query's ranked results and compare them with the
previous snapshot. Do NOT use this command to download the ranked pages; use
'serp pages' instead.`,
		Example: strings.Trim(`
  piloterr-pp-cli serp track 'web scraping api' --gl us --hl en --domain piloterr.com --agent
  piloterr-pp-cli serp track 'scraping api' --gl fr --hl fr --location 'Paris, France' --json --select domain_rank,dropped`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "query=web scraping api;--gl=us;--hl=en",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "serp track")
			}
			query := strings.TrimSpace(strings.Join(args, " "))
			if query == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("serp track needs a search query"))
			}
			if flagNum < 0 || flagNum > 100 {
				return usageErr(fmt.Errorf("--num must be between 0 and 100 (0 = API default)"))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := workCtx(cmd, flags)
			defer cancel()
			search, err := callPiloterr(ctx, c, "/v2/google/search", googleSearchParams(query, flagGl, flagHl, flagLocation, flagNum), 0, "serp track")
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			cur, err := parseOrganic(search.Data)
			if err != nil {
				return apiErr(err)
			}
			db := piloterrStore(ctx)
			key := serpSnapshotKey(query, flagGl, flagHl, flagLocation, flagNum)
			prev, prevAt, found, err := latestSerpSnapshot(ctx, db, key)
			if err != nil {
				warnf(cmd.ErrOrStderr(), "%v", err)
			}
			view := serpTrackView{Query: query, GL: flagGl, HL: flagHl, Location: flagLocation, TakenAt: nowTS(), Credits: search.Credits,
				Domain: flagDomain, FirstSnapshot: !found}
			view.PreviousAt = prevAt
			view.Results, view.Dropped = diffSerp(cur, prev, flagDomain)
			if flagDomain != "" {
				view.DomainRank = bestRank(cur, flagDomain)
				view.DomainPreviousRank = bestRank(prev, flagDomain)
			}
			if err := insertSerpSnapshot(ctx, db, key, query, flagGl, flagHl, flagLocation, view.TakenAt, cur); err != nil {
				warnf(cmd.ErrOrStderr(), "%v", err)
			} else {
				view.Saved = db != nil
			}
			rows := make([]map[string]any, 0, len(view.Results))
			for _, r := range view.Results {
				mark := ""
				if r.Match {
					mark = "*"
				}
				rows = append(rows, map[string]any{"pos": r.Position, "status": r.Status, "change": r.Change, "domain": mark + r.Domain,
					"title": truncate(r.Title, 50)})
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				if view.FirstSnapshot {
					fmt.Fprintln(cmd.ErrOrStderr(), "first snapshot for this query: baseline recorded")
				} else if len(view.Dropped) > 0 {
					fmt.Fprintf(cmd.ErrOrStderr(), "%d result(s) dropped since %s\n", len(view.Dropped), view.PreviousAt)
				}
			}
			return emitResult(cmd, flags, view, rows, fmt.Sprintf("no organic results for %q", query))
		},
	}
	cmd.Flags().StringVar(&flagGl, "gl", "", "Google country code, e.g. us, fr")
	cmd.Flags().StringVar(&flagHl, "hl", "", "Google interface language, e.g. en, fr")
	cmd.Flags().StringVar(&flagLocation, "location", "", "Search location, e.g. 'Paris, France'")
	cmd.Flags().StringVar(&flagDomain, "domain", "", "Site to highlight, e.g. piloterr.com (subdomains match)")
	cmd.Flags().IntVar(&flagNum, "num", 0, "Results per page to request (API default when 0)")
	return cmd
}
