// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source local

package cli

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/piloterr/internal/store"
)

type historyFilter struct {
	Since   string
	Path    string
	Command string
	Errors  bool
	Limit   int
}

const requestColumns = `id, at, path, params_json, status, credits, cache_hit, command, bytes, error`

func scanRequest(r interface{ Scan(...any) error }) (requestRow, error) {
	var row requestRow
	var params string
	var cache int
	if err := r.Scan(&row.ID, &row.At, &row.Path, &params, &row.Status, &row.Credits, &cache, &row.Command, &row.Bytes, &row.Error); err != nil {
		return row, err
	}
	row.CacheHit = cache == 1
	if params != "" {
		_ = json.Unmarshal([]byte(params), &row.Params)
	}
	return row, nil
}

func listRequests(ctx context.Context, db *store.Store, f historyFilter) ([]requestRow, error) {
	out := make([]requestRow, 0)
	if db == nil {
		return out, nil
	}
	q := `SELECT ` + requestColumns + ` FROM piloterr_requests WHERE at >= ?`
	args := []any{f.Since}
	if f.Path != "" {
		q += ` AND path = ?`
		args = append(args, f.Path)
	}
	if f.Command != "" {
		q += ` AND command = ?`
		args = append(args, f.Command)
	}
	if f.Errors {
		q += ` AND cache_hit = 0 AND (error <> '' OR status < 200 OR status > 299)`
	}
	q += ` ORDER BY at DESC, id DESC LIMIT ?`
	args = append(args, f.Limit)
	rows, err := db.DB().QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	// Drain before any other statement runs on the connection.
	for rows.Next() {
		r, err := scanRequest(rows)
		if err != nil {
			_ = rows.Close()
			return nil, err
		}
		out = append(out, r)
	}
	err = rows.Err()
	if cerr := rows.Close(); err == nil {
		err = cerr
	}
	return out, err
}

type daySpend struct {
	Day     string `json:"day"`
	Calls   int    `json:"calls"`
	Credits int    `json:"credits"`
}

type spendView struct {
	Since      string     `json:"since,omitempty"`
	Calls      int        `json:"calls"`
	CacheHits  int        `json:"cache_hits"`
	Errors     int        `json:"errors"`
	Credits    int        `json:"credits"`
	Note       string     `json:"note"`
	ByEndpoint []spendRow `json:"by_endpoint"`
	ByDay      []daySpend `json:"by_day"`
}

func spendByDay(ctx context.Context, db *store.Store, since, path string) ([]daySpend, error) {
	out := make([]daySpend, 0)
	if db == nil {
		return out, nil
	}
	q := `SELECT substr(at, 1, 10) AS day, COUNT(*), SUM(credits) FROM piloterr_requests WHERE at >= ?`
	args := []any{since}
	if path != "" {
		q += ` AND path = ?`
		args = append(args, path)
	}
	q += ` GROUP BY day ORDER BY day DESC`
	rows, err := db.DB().QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var d daySpend
		var credits sql.NullInt64
		if err := rows.Scan(&d.Day, &d.Calls, &credits); err != nil {
			_ = rows.Close()
			return nil, err
		}
		d.Credits = int(credits.Int64)
		out = append(out, d)
	}
	err = rows.Err()
	if cerr := rows.Close(); err == nil {
		err = cerr
	}
	return out, err
}

func resolvePathFilter(root *cobra.Command, v string) (string, error) {
	if strings.TrimSpace(v) == "" {
		return "", nil
	}
	ep, ok := findEndpoint(root, v)
	if !ok {
		return "", usageErr(fmt.Errorf("--endpoint %q matches no Piloterr endpoint; use a command such as 'google search' or a path such as /v2/google/search", v))
	}
	return ep.Path, nil
}

func newNovelHistoryCmd(flags *rootFlags) *cobra.Command {
	var flagSince, flagEndpoint, flagCommand string
	var flagCredits, flagErrors bool
	var flagLimit int

	cmd := &cobra.Command{
		Use:   "history",
		Short: "List what this CLI already fetched and what it cost, and replay any stored JSON answer offline.",
		Long: `List the Piloterr calls this CLI made, newest first, from the local request
log: endpoint, parameters, HTTP status, credits, whether the answer was reused
from the store, and the command that made it. Every typed command and every
workflow writes to this log. --credits sums the spend per endpoint and per
day instead. 'history show <id>' prints a stored answer again without calling
the API. Credits are the published per-call price of each successful call.

Use this command to list or replay requests this CLI already made and what
they cost. Do NOT use this command to estimate the cost of future calls; use
'cost' instead.`,
		Example: strings.Trim(`
  piloterr-pp-cli history --since 7d --credits --agent
  piloterr-pp-cli history --endpoint 'google search' --limit 10
  piloterr-pp-cli history --errors --since 24h --json
  piloterr-pp-cli history show latest`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "local",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "history")
			}
			if len(args) > 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("unexpected argument %q; use 'history show <id>' to replay one answer", args[0]))
			}
			since, err := parseSinceFlag(flagSince)
			if err != nil {
				return err
			}
			path, err := resolvePathFilter(cmd.Root(), flagEndpoint)
			if err != nil {
				return err
			}
			if flagLimit <= 0 {
				return usageErr(fmt.Errorf("--limit must be 1 or more"))
			}
			ctx := cmd.Context()
			db := piloterrStoreIfPresent(ctx)
			if db == nil && !localDataDisabled() {
				fmt.Fprintf(cmd.ErrOrStderr(), "no local history yet at %s; every Piloterr call this CLI makes is logged there\n", piloterrDBPath())
			}
			if flagCredits {
				byEndpoint, err := spendByPath(ctx, db, since, path)
				if err != nil {
					return err
				}
				byDay, err := spendByDay(ctx, db, since, path)
				if err != nil {
					return err
				}
				v := spendView{Since: since, ByEndpoint: byEndpoint, ByDay: byDay,
					Note: "credits use the published per-call price of each successful call; reused answers cost 0"}
				for _, r := range byEndpoint {
					v.Calls += r.Calls
					v.CacheHits += r.CacheHits
					v.Errors += r.Errors
					v.Credits += r.Credits
				}
				rows := make([]map[string]any, 0, len(byEndpoint))
				for _, r := range byEndpoint {
					rows = append(rows, toRow(r))
				}
				if wantsHumanTable(cmd.OutOrStdout(), flags) && len(rows) > 0 {
					fmt.Fprintf(cmd.ErrOrStderr(), "%d credits over %d calls (%d reused, %d errors)\n", v.Credits, v.Calls, v.CacheHits, v.Errors)
				}
				return emitResult(cmd, flags, v, rows, "no calls logged in this window")
			}
			list, err := listRequests(ctx, db, historyFilter{Since: since, Path: path, Command: flagCommand, Errors: flagErrors, Limit: flagLimit})
			if err != nil {
				return err
			}
			rows := make([]map[string]any, 0, len(list))
			for _, r := range list {
				q := ""
				if r.Params != nil {
					q = firstNonEmpty(r.Params["query"], r.Params["url"], r.Params["domain"], r.Params["keyword"])
				}
				rows = append(rows, map[string]any{"id": r.ID, "at": r.At[:min(19, len(r.At))], "path": r.Path, "query": truncate(q, 40),
					"status": r.Status, "credits": r.Credits, "cache_hit": r.CacheHit, "command": r.Command})
			}
			return emitResult(cmd, flags, list, rows, "no calls logged in this window")
		},
	}
	cmd.Flags().StringVar(&flagSince, "since", "", "Only calls since 7d, 12h, 2w, a date or an RFC 3339 time")
	cmd.Flags().StringVar(&flagEndpoint, "endpoint", "", "Only one endpoint: a command ('google search') or a path (/v2/google/search)")
	cmd.Flags().StringVar(&flagCommand, "command", "", "Only calls made by one workflow: fetch, enrich, serp pages, serp track, price track, batch, request, wait, cost")
	cmd.Flags().BoolVar(&flagCredits, "credits", false, "Sum credits per endpoint and per day instead of listing calls")
	cmd.Flags().BoolVar(&flagErrors, "errors", false, "Only failed calls")
	cmd.Flags().IntVar(&flagLimit, "limit", 50, "Most calls to list")
	cmd.AddCommand(newHistoryShowCmd(flags))
	return cmd
}

type replayView struct {
	Found   bool              `json:"found"`
	ID      int64             `json:"id,omitempty"`
	At      string            `json:"at,omitempty"`
	Path    string            `json:"path,omitempty"`
	Params  map[string]string `json:"params,omitempty"`
	Credits int               `json:"credits"`
	Body    json.RawMessage   `json:"body,omitempty"`
	Note    string            `json:"note,omitempty"`
}

func newHistoryShowCmd(flags *rootFlags) *cobra.Command {
	var flagBodyOnly bool
	cmd := &cobra.Command{
		Use:   "show <id|latest>",
		Short: "Print a stored Piloterr answer again, without calling the API",
		Long: `Print the answer stored for one logged call (an id from 'history', or
"latest" for the newest stored answer), offline and for free. Only successful
JSON answers are stored; errors and binary answers (screenshots) are not.`,
		Example: strings.Trim(`
  piloterr-pp-cli history show latest
  piloterr-pp-cli history show 42 --body-only | jq '.organic_results[0]'`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "local",
			"pp:happy-args":  "id=latest",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "history show")
			}
			if len(args) != 1 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("history show takes one id from 'history', or latest"))
			}
			ref := strings.ToLower(strings.TrimSpace(args[0]))
			var id int64
			if ref != "latest" {
				n, err := strconv.ParseInt(ref, 10, 64)
				if err != nil || n <= 0 {
					return usageErr(fmt.Errorf("invalid id %q: use a number from 'history' or latest", args[0]))
				}
				id = n
			}
			ctx := cmd.Context()
			db := piloterrStoreIfPresent(ctx)
			view := replayView{}
			if db != nil {
				q := `SELECT id, at, path, params_json, credits, body FROM piloterr_requests WHERE `
				var row *sql.Row
				if id == 0 {
					row = db.DB().QueryRowContext(ctx, q+`body <> '' ORDER BY at DESC, id DESC LIMIT 1`)
				} else {
					row = db.DB().QueryRowContext(ctx, q+`id = ?`, id)
				}
				var params, body string
				err := row.Scan(&view.ID, &view.At, &view.Path, &params, &view.Credits, &body)
				switch {
				case err == sql.ErrNoRows:
				case err != nil:
					return err
				default:
					view.Found = true
					_ = json.Unmarshal([]byte(params), &view.Params)
					if body != "" {
						view.Body = json.RawMessage(body)
					} else {
						view.Note = "this call has no stored answer (errors, reused answers and binary answers are not stored)"
					}
				}
			}
			if !view.Found {
				if id != 0 {
					return notFoundErr(fmt.Errorf("no logged call with id %d; run 'piloterr-pp-cli history' to list ids", id))
				}
				view.Note = "no stored answers yet; run any Piloterr command first"
			}
			if flagBodyOnly {
				if view.Body == nil {
					return notFoundErr(fmt.Errorf("%s", firstNonEmpty(view.Note, "no stored answer")))
				}
				return printJSONFiltered(cmd.OutOrStdout(), view.Body, flags)
			}
			return printJSONFiltered(cmd.OutOrStdout(), view, flags)
		},
	}
	cmd.Flags().BoolVar(&flagBodyOnly, "body-only", false, "Print only the stored answer")
	return cmd
}
