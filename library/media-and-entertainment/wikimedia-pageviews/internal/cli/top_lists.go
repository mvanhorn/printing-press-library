// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written shared code for trending and top-history.

package cli

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/wikimedia-pageviews/internal/client"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/wikimedia-pageviews/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/wikimedia-pageviews/internal/store"
)

type topArticle struct {
	Article string `json:"article"`
	Views   int64  `json:"views"`
	Rank    int    `json:"rank"`
}

// fetchTop returns the daily top list. found is false when AQS answers 404
// (list not loaded yet), which callers report rather than treat as empty.
func fetchTop(ctx context.Context, c *client.Client, project, access string, day time.Time) (list []topArticle, found bool, err error) {
	path := fmt.Sprintf("/metrics/pageviews/top/%s/%s/%04d/%02d/%02d", cliutil.EscapePathParam(project), cliutil.EscapePathParam(access), day.Year(), int(day.Month()), day.Day())
	raw, err := c.Get(ctx, path, nil)
	if err != nil {
		if isNotFound(err) {
			return nil, false, nil
		}
		return nil, false, err
	}
	var resp struct {
		Items []struct {
			Articles []topArticle `json:"articles"`
		} `json:"items"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, false, fmt.Errorf("parsing top response: %w", err)
	}
	for _, it := range resp.Items {
		list = append(list, it.Articles...)
	}
	return list, true, nil
}

const topSnapshotSchema = `CREATE TABLE IF NOT EXISTS top_snapshots (
	project TEXT NOT NULL,
	access TEXT NOT NULL,
	day TEXT NOT NULL,
	rank INTEGER NOT NULL,
	article TEXT NOT NULL,
	views INTEGER NOT NULL,
	PRIMARY KEY (project, access, day, article)
);
CREATE TABLE IF NOT EXISTS top_snapshot_days (
	project TEXT NOT NULL,
	access TEXT NOT NULL,
	day TEXT NOT NULL,
	saved_at TEXT NOT NULL,
	PRIMARY KEY (project, access, day)
);`

func openTopStore(ctx context.Context) (*store.Store, error) {
	s, err := store.OpenWithContext(ctx, defaultDBPath("wikimedia-pageviews-pp-cli"))
	if err != nil {
		return nil, err
	}
	if _, err := s.DB().ExecContext(ctx, topSnapshotSchema); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

// saveTopSnapshot stores one complete daily top list and records the day as
// covered, so top-history only reasons about days it actually holds.
func saveTopSnapshot(ctx context.Context, db *sql.DB, project, access string, day time.Time, list []topArticle) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	d := day.Format("2006-01-02")
	if _, err := tx.ExecContext(ctx, "DELETE FROM top_snapshots WHERE project=? AND access=? AND day=?", project, access, d); err != nil {
		return err
	}
	stmt, err := tx.PrepareContext(ctx, "INSERT OR REPLACE INTO top_snapshots(project,access,day,rank,article,views) VALUES(?,?,?,?,?,?)")
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, a := range list {
		if _, err := stmt.ExecContext(ctx, project, access, d, a.Rank, a.Article, a.Views); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, "INSERT OR REPLACE INTO top_snapshot_days(project,access,day,saved_at) VALUES(?,?,?,?)", project, access, d, time.Now().UTC().Format(time.RFC3339)); err != nil {
		return err
	}
	return tx.Commit()
}

func hasTopSnapshot(ctx context.Context, db *sql.DB, project, access string, day time.Time) bool {
	var n int
	err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM top_snapshot_days WHERE project=? AND access=? AND day=?", project, access, day.Format("2006-01-02")).Scan(&n)
	return err == nil && n > 0
}

func filterNoise(list []topArticle, include bool) []topArticle {
	if include {
		return list
	}
	out := make([]topArticle, 0, len(list))
	for _, a := range list {
		if !isNoiseTitle(a.Article) {
			out = append(out, a)
		}
	}
	return out
}

// shouldSaveTopLists honors --no-save and the operator's local-data switch,
// which outranks every flag.
func shouldSaveTopLists(noSave bool) bool {
	return !noSave && !localDataDisabled()
}

// dataSourceRequested reports whether the effective data source was asked
// for, by --data-source (or a run profile) or by the data-source env var,
// rather than being the default. It mirrors the root's precedence: flag, then
// env, then default. Under the local-data switch the root ignores the env var
// and forces live for unannotated commands, which is not a request.
func dataSourceRequested(cmd *cobra.Command) bool {
	if cmd.Flags().Changed("data-source") {
		return true
	}
	return !localDataDisabled() && strings.TrimSpace(os.Getenv(dataSourceEnvVar)) != ""
}

// topHistorySourceErr validates the mixed-mode top-history command: saved
// lists are local, --fetch-days calls the API and saves what it fetches.
func topHistorySourceErr(dataSource string, requested bool, fetchDays int) error {
	if fetchDays > 0 && localDataDisabled() {
		return fmt.Errorf("--fetch-days is disabled while %s=1: it would save API data to the local store", noLocalDataEnvVar)
	}
	if fetchDays > 0 && dataSource == "local" {
		return fmt.Errorf("--fetch-days calls the API, which a local data source (--data-source or %s) forbids; drop --fetch-days to read saved lists only", dataSourceEnvVar)
	}
	if fetchDays == 0 && requested && dataSource == "live" {
		return fmt.Errorf("top-history reads saved top lists; with a live data source (--data-source or %s) add --fetch-days N to download them", dataSourceEnvVar)
	}
	return nil
}
