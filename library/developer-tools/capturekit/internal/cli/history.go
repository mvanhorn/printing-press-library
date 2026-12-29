// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source local

package cli

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/capturekit/internal/store"
)

type historyRow struct {
	At     string `json:"at"`
	Kind   string `json:"kind"` // capture, content, analyze, change:visual, change:content, website
	URL    string `json:"url"`
	Host   string `json:"host"`
	Detail string `json:"detail"`
	Ref    int64  `json:"ref"`
}

type staleRow struct {
	URL       string `json:"url"`
	Host      string `json:"host"`
	LastSeen  string `json:"last_seen"`
	Captures  int    `json:"captures"`
	Documents int    `json:"documents"`
}

// historyTarget decides whether the argument names one page or a whole host.
// An argument that is not an http(s) URL or a dotted host name (a typo, a
// stray word) returns empty values, which the command reports as a usage error.
func historyTarget(arg string) (pageURL, host string) {
	a := strings.TrimSpace(arg)
	if a == "" {
		return "", ""
	}
	if _, err := validTargetURL(a); err != nil {
		return "", ""
	}
	c := storeURL(a)
	if strings.Contains(a, "://") || strings.Contains(strings.TrimSuffix(a, "/"), "/") {
		return c, ""
	}
	return "", hostOf(c)
}

// historyTimeline unions captures, documents, changes and crawler calls.
func historyTimeline(ctx context.Context, db *store.Store, pageURL, host, since, kind, grep string, limit int) ([]historyRow, error) {
	where := func(urlCol, hostCol string, textCols ...string) (string, []any) {
		conds, args := []string{"at >= ?"}, []any{since}
		if pageURL != "" {
			conds, args = append(conds, urlCol+" = ?"), append(args, pageURL)
		}
		if host != "" {
			conds, args = append(conds, "("+hostCol+" = ? OR "+hostCol+" LIKE ?)"), append(args, host, "%."+host)
		}
		if grep != "" {
			ors := []string{urlCol + " LIKE ?"}
			args = append(args, "%"+grep+"%")
			for _, c := range textCols {
				ors = append(ors, c+" LIKE ?")
				args = append(args, "%"+grep+"%")
			}
			conds = append(conds, "("+strings.Join(ors, " OR ")+")")
		}
		return strings.Join(conds, " AND "), args
	}
	parts, args := []string{}, []any{}
	want := func(k string) bool {
		return kind == "" || kind == k || (kind == "change" && strings.HasPrefix(k, "change"))
	}
	if want("capture") {
		w, a := where("url", "host", "device", "format")
		parts = append(parts, `SELECT at, 'capture', url, host,
			format || CASE WHEN device <> '' THEN ' ' || device ELSE '' END || ' ' || bytes || ' bytes'
			|| CASE WHEN width > 0 THEN ' ' || width || 'x' || height ELSE '' END || ' sha ' || substr(sha256, 1, 12), id
			FROM ck_captures WHERE `+w)
		args = append(args, a...)
	}
	for _, k := range []string{"content", "analyze"} {
		if want(k) {
			w, a := where("url", "host", "title", "summary")
			parts = append(parts, `SELECT at, kind, url, host, COALESCE(NULLIF(title, ''), substr(summary, 1, 120)), id
				FROM ck_documents WHERE kind = '`+k+`' AND `+w)
			args = append(args, a...)
		}
	}
	if want("change:visual") || want("change:content") {
		w, a := where("url", "host", "detail_json")
		parts = append(parts, `SELECT at, 'change:' || kind, url, host,
			CASE WHEN kind = 'visual' THEN printf('%.2f%% of pixels changed', score * 100) ELSE printf('%d metadata or link changes', CAST(score AS INTEGER)) END, id
			FROM ck_changes WHERE `+w)
		args = append(args, a...)
	}
	if want("website") {
		w, a := where("target_url", "host")
		parts = append(parts, `SELECT at, 'website', target_url, host,
			CASE WHEN error <> '' THEN 'error: ' || error ELSE bytes || ' bytes' END, id
			FROM ck_requests WHERE path = '/v1/website/crawler' AND reused = 0 AND `+w)
		args = append(args, a...)
	}
	out := make([]historyRow, 0)
	if len(parts) == 0 {
		return out, nil
	}
	q := strings.Join(parts, " UNION ALL ") + ` ORDER BY 1 DESC LIMIT ?`
	args = append(args, limit)
	rows, err := db.DB().QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var r historyRow
		var detail sql.NullString
		if err := rows.Scan(&r.At, &r.Kind, &r.URL, &r.Host, &detail, &r.Ref); err != nil {
			_ = rows.Close()
			return nil, err
		}
		r.Detail = detail.String
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	return out, rows.Close()
}

// staleURLs lists URLs whose newest capture or document is older than cutoff.
func staleURLs(ctx context.Context, db *store.Store, host, pageURL, cutoff string, limit int) ([]staleRow, error) {
	q := `SELECT url, MAX(host), MAX(at), SUM(c), SUM(d) FROM (
		SELECT url, host, at, 1 AS c, 0 AS d FROM ck_captures
		UNION ALL SELECT url, host, at, 0, 1 FROM ck_documents)`
	args := []any{}
	switch {
	case pageURL != "":
		q += ` WHERE url = ?`
		args = append(args, pageURL)
	case host != "":
		q += ` WHERE host = ? OR host LIKE ?`
		args = append(args, host, "%."+host)
	}
	q += ` GROUP BY url HAVING MAX(at) < ? ORDER BY MAX(at) ASC LIMIT ?`
	args = append(args, cutoff, limit)
	rows, err := db.DB().QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	out := make([]staleRow, 0)
	for rows.Next() {
		var r staleRow
		if err := rows.Scan(&r.URL, &r.Host, &r.LastSeen, &r.Captures, &r.Documents); err != nil {
			_ = rows.Close()
			return nil, err
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	return out, rows.Close()
}

func newNovelHistoryCmd(flags *rootFlags) *cobra.Command {
	var flagSince, flagKind, flagGrep, flagOlderThan string
	var flagLimit int

	cmd := &cobra.Command{
		Use:   "history [url|host]",
		Short: "List every capture, content or analyze fetch and detected change recorded for a URL or host.",
		Long: `Show the local timeline for one page (a URL with a path) or a whole host
(capturekit.dev, subdomains included), newest first: captures (format,
device, size, hash), content and analyze answers (title or summary),
visual and content changes found by diff and page-diff, and crawler calls.
With no argument, the most recent records across everything. --grep keeps
records whose URL, title or summary contains the text. --older-than lists
the URLs whose newest record is older than the duration: the ones due for a
refresh. No API call, no credit.

Use this command to list everything recorded locally for one URL or host
over time (captures, content and analyze fetches, detected changes). Do NOT
use this command for contact rows from analyses; use 'leads' instead. Do NOT
use it for credit totals; use 'spend' instead.`,
		Example: strings.Trim(`
  capturekit-pp-cli history capturekit.dev --json
  capturekit-pp-cli history https://capturekit.dev/pricing --kind change
  capturekit-pp-cli history --grep pricing --since 7d
  capturekit-pp-cli history capturekit.dev --older-than 7d`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "local",
			"pp:happy-args":  "target=capturekit.dev",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "history")
			}
			if len(args) > 1 {
				return usageErr(fmt.Errorf("history takes at most one URL or host"))
			}
			pageURL, host := "", ""
			if len(args) == 1 {
				pageURL, host = historyTarget(args[0])
				if pageURL == "" && host == "" {
					return usageErr(fmt.Errorf("history: %q is not a URL or host; use a page URL such as https://capturekit.dev/pricing or a host such as capturekit.dev", args[0]))
				}
			}
			since, err := parseSinceFlag("since", flagSince)
			if err != nil {
				return err
			}
			kind := strings.ToLower(strings.TrimSpace(flagKind))
			switch kind {
			case "", "capture", "content", "analyze", "change", "website":
			default:
				return usageErr(fmt.Errorf("--kind must be capture, content, analyze, change or website"))
			}
			if flagLimit < 1 || flagLimit > 10000 {
				return usageErr(fmt.Errorf("--limit must be between 1 and 10000"))
			}
			ctx, cancel := workCtx(cmd, flags)
			defer cancel()
			db := ckStoreIfPresent(ctx)
			if flagOlderThan != "" {
				cutoff, err := parseSinceFlag("older-than", flagOlderThan)
				if err != nil {
					return err
				}
				stale := make([]staleRow, 0)
				if db != nil {
					if stale, err = staleURLs(ctx, db, host, pageURL, cutoff, flagLimit); err != nil {
						return fmt.Errorf("reading local history: %w", err)
					}
				}
				rows := make([]map[string]any, 0, len(stale))
				for _, s := range stale {
					rows = append(rows, toRow(s, "url", "last_seen", "captures", "documents"))
				}
				return emitResult(cmd, flags, stale, rows, "nothing older than "+flagOlderThan)
			}
			timeline := make([]historyRow, 0)
			if db == nil {
				fmt.Fprintf(cmd.ErrOrStderr(), "no local history at %s yet; captures, content and analyze calls are recorded as you run them\n", ckDBPath())
			} else if timeline, err = historyTimeline(ctx, db, pageURL, host, since, kind, strings.TrimSpace(flagGrep), flagLimit); err != nil {
				return fmt.Errorf("reading local history: %w", err)
			}
			rows := make([]map[string]any, 0, len(timeline))
			for _, r := range timeline {
				rows = append(rows, map[string]any{"at": r.At, "kind": r.Kind, "url": truncate(r.URL, 60), "detail": truncate(r.Detail, 70)})
			}
			return emitResult(cmd, flags, timeline, rows, "nothing recorded for this selection")
		},
	}
	cmd.Flags().StringVar(&flagSince, "since", "", "Only records this recent: 7d, 12h, 2w or a date")
	cmd.Flags().StringVar(&flagKind, "kind", "", "Only one kind: capture, content, analyze, change or website")
	cmd.Flags().StringVar(&flagGrep, "grep", "", "Only records whose URL, title or summary contains this text")
	cmd.Flags().StringVar(&flagOlderThan, "older-than", "", "List URLs whose newest record is older than this (e.g. 7d) instead of the timeline")
	cmd.Flags().IntVar(&flagLimit, "limit", 50, "Maximum rows")
	return cmd
}
