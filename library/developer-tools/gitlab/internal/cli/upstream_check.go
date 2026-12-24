// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"bufio"
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/gitlab/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/developer-tools/gitlab/internal/store"

	"github.com/spf13/cobra"
)

type upstreamRow struct {
	Project     string `json:"project"`
	LatestTag   string `json:"latest_tag,omitempty"`
	TagDate     string `json:"tag_date,omitempty"`
	PreviousTag string `json:"previous_tag,omitempty"`
	Status      string `json:"status"`
	Error       string `json:"error,omitempty"`
}

type upstreamView struct {
	Checked       int                `json:"checked"`
	NewCount      int                `json:"new_releases"`
	Mode          string             `json:"mode"`
	Since         string             `json:"since,omitempty"`
	Projects      []upstreamRow      `json:"projects"`
	FetchFailures []briefFetchFailed `json:"fetch_failures,omitempty"`
}

const upstreamSeenDDL = `CREATE TABLE IF NOT EXISTS upstream_seen (
	base_url TEXT NOT NULL,
	project TEXT NOT NULL,
	tag TEXT NOT NULL,
	tag_date TEXT,
	checked_at TEXT NOT NULL,
	PRIMARY KEY (base_url, project)
)`

func readUpstreamFile(path string) ([]string, error) {
	f, err := os.Open(filepath.Clean(path)) // #nosec G304 -- path is the user's own --file argument, read-only
	if err != nil {
		return nil, err
	}
	defer f.Close()
	out := make([]string, 0)
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		out = append(out, strings.Fields(line)[0])
	}
	return out, sc.Err()
}

func loadUpstreamSeen(ctx context.Context, db *sql.DB, baseURL string) (map[string]string, error) {
	rows, err := db.QueryContext(ctx, `SELECT project, tag FROM upstream_seen WHERE base_url = ?`, baseURL)
	if err != nil {
		return nil, err
	}
	seen := map[string]string{}
	for rows.Next() {
		var p, t sql.NullString
		if err := rows.Scan(&p, &t); err != nil {
			_ = rows.Close()
			return nil, err
		}
		seen[p.String] = t.String
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	return seen, rows.Close()
}

func newNovelUpstreamCheckCmd(flags *rootFlags) *cobra.Command {
	var file, since, dbPath string
	var noSave bool
	cmd := &cobra.Command{
		Use:   "check [project...]",
		Short: "Sweep GitLab projects and report which ones published a new tag since the last check",
		Long: "Use this command to sweep many projects for new releases. Do NOT use this command for the contents of a release; use 'releases diff' instead.\n\n" +
			"Without --since, each project's latest tag is compared with the tag recorded on the previous run (stored in the local database); the first run records a baseline.\n" +
			"With --since 7d, projects whose latest tag is newer than the window are reported as new, and nothing is compared with stored state.",
		Example: "  gitlab-pp-cli upstream check gitlab-org/gitlab-runner inkscape/inkscape fdroid/fdroidclient\n  gitlab-pp-cli upstream check --file upstreams.txt --since 7d --agent",
		Annotations: map[string]string{
			"mcp:read-only":   "true",
			"pp:data-source":  "live",
			"pp:happy-args":   "project=gitlab-org/gitlab-runner;--since=365d",
			"mcp:write-flags": "db",
			"mcp:read-flags":  "file",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "upstream check")
			}
			projects := append(make([]string, 0, len(args)), args...)
			if file != "" {
				more, err := readUpstreamFile(file)
				if err != nil {
					return usageErr(fmt.Errorf("reading --file: %w", err))
				}
				projects = append(projects, more...)
			}
			if len(projects) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("pass one or more projects (for example gitlab-org/gitlab-runner) or --file"))
			}
			var window time.Duration
			if since != "" {
				d, err := cliutil.ParseDurationLoose(since)
				if err != nil || d <= 0 {
					return usageErr(fmt.Errorf("--since must be a duration such as 7d or 48h, got %q", since))
				}
				window = d
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			baseURL := c.BaseURL

			var db *store.Store
			seen := map[string]string{}
			if window == 0 {
				if dbPath == "" {
					dbPath = defaultDBPath("gitlab-pp-cli")
				}
				if err := os.MkdirAll(filepath.Dir(dbPath), 0o750); err != nil {
					return fmt.Errorf("creating database directory: %w", err)
				}
				db, err = store.OpenWithContext(ctx, dbPath)
				if err != nil {
					return fmt.Errorf("opening database: %w", err)
				}
				defer db.Close()
				if _, err := db.DB().ExecContext(ctx, upstreamSeenDDL); err != nil {
					return fmt.Errorf("preparing upstream_seen table: %w", err)
				}
				if seen, err = loadUpstreamSeen(ctx, db.DB(), baseURL); err != nil {
					return fmt.Errorf("reading upstream_seen: %w", err)
				}
			}

			rows := make([]upstreamRow, len(projects))
			var wg sync.WaitGroup
			sem := make(chan struct{}, 6)
			for i, p := range projects {
				wg.Add(1)
				go func(i int, p string) {
					defer wg.Done()
					sem <- struct{}{}
					defer func() { <-sem }()
					row := upstreamRow{Project: p}
					tag, err := latestPublishedTag(ctx, c, p)
					switch {
					case err != nil:
						row.Status = "error"
						row.Error = classifyAPIErrorOnly(err).Error()
					case tag == nil:
						row.Status = "no-tags"
					default:
						row.LatestTag, row.TagDate = tag.Name, tag.date()
					}
					rows[i] = row
				}(i, p)
			}
			wg.Wait()

			now := time.Now().UTC()
			view := upstreamView{Checked: len(rows), Projects: make([]upstreamRow, 0, len(rows)), FetchFailures: make([]briefFetchFailed, 0)}
			if window > 0 {
				view.Mode, view.Since = "window", since
			} else {
				view.Mode = "since-last-check"
			}
			for _, r := range rows {
				if r.Status == "error" {
					view.FetchFailures = append(view.FetchFailures, briefFetchFailed{Part: r.Project, Error: r.Error})
					view.Projects = append(view.Projects, r)
					continue
				}
				if r.Status == "no-tags" {
					view.Projects = append(view.Projects, r)
					continue
				}
				if window > 0 {
					if t, ok := parseGLTime(r.TagDate); ok && now.Sub(t) <= window {
						r.Status = "new"
					} else {
						r.Status = "unchanged"
					}
				} else {
					prev, ok := seen[r.Project]
					switch {
					case !ok:
						r.Status = "baseline"
					case prev != r.LatestTag:
						r.Status, r.PreviousTag = "new", prev
					default:
						r.Status = "unchanged"
					}
				}
				if r.Status == "new" {
					view.NewCount++
				}
				view.Projects = append(view.Projects, r)
			}
			if db != nil && !noSave {
				for _, r := range view.Projects {
					if r.LatestTag == "" {
						continue
					}
					if _, err := db.DB().ExecContext(ctx, `INSERT INTO upstream_seen (base_url, project, tag, tag_date, checked_at) VALUES (?, ?, ?, ?, ?)
						ON CONFLICT(base_url, project) DO UPDATE SET tag = excluded.tag, tag_date = excluded.tag_date, checked_at = excluded.checked_at`,
						baseURL, r.Project, r.LatestTag, r.TagDate, now.Format(time.RFC3339)); err != nil {
						return fmt.Errorf("saving upstream_seen: %w", err)
					}
				}
			}
			if len(view.FetchFailures) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d of %d projects could not be checked\n", len(view.FetchFailures), len(rows))
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			w := cmd.OutOrStdout()
			fmt.Fprintf(w, "%d projects checked, %d with a new tag\n", view.Checked, view.NewCount)
			for _, r := range view.Projects {
				extra := ""
				if r.PreviousTag != "" {
					extra = " (was " + r.PreviousTag + ")"
				}
				if r.Error != "" {
					extra = " " + r.Error
				}
				fmt.Fprintf(w, "  %-10s %-40s %s %s%s\n", r.Status, r.Project, r.LatestTag, r.TagDate, extra)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&file, "file", "", "File with one project path per line (# comments allowed)")
	cmd.Flags().StringVar(&since, "since", "", "Report tags newer than this window (e.g. 7d, 48h) instead of comparing with the last run")
	cmd.Flags().StringVar(&dbPath, "db", "", "Database path for last-seen tags (default: the CLI's local store)")
	cmd.Flags().BoolVar(&noSave, "no-save", false, "Do not record the tags seen on this run")
	return cmd
}
