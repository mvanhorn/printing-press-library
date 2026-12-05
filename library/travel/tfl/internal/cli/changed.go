// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/travel/tfl/internal/store"
)

type statusChange struct {
	LineID      string `json:"line_id"`
	Name        string `json:"name"`
	Mode        string `json:"mode"`
	OldStatus   string `json:"old_status"`
	OldSeverity int    `json:"old_severity"`
	NewStatus   string `json:"new_status"`
	NewSeverity int    `json:"new_severity"`
	Reason      string `json:"reason,omitempty"`
	Direction   string `json:"direction"`
}

type changedView struct {
	Modes        string         `json:"modes"`
	CheckedAt    string         `json:"checked_at"`
	PreviousAt   string         `json:"previous_at,omitempty"`
	LinesChecked int            `json:"lines_checked"`
	Changes      []statusChange `json:"changes"`
	Baseline     bool           `json:"baseline"`
	Note         string         `json:"note,omitempty"`
}

// snapshotQueryer is satisfied by *sql.DB, *sql.Conn and *sql.Tx.
type snapshotQueryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

type snapshotExecer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

type prevSnapshot struct {
	fetchedAt string
	rows      map[string]lineStatus
}

// loadPreviousSnapshots returns, per line, the most recent stored status.
// Rows are drained before returning so callers can write afterwards.
func loadPreviousSnapshots(ctx context.Context, db snapshotQueryer, lineIDs []string) (prevSnapshot, error) {
	prev := prevSnapshot{rows: map[string]lineStatus{}}
	if len(lineIDs) == 0 {
		return prev, nil
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(lineIDs)), ",")
	q := `SELECT s.line_id, s.line_name, s.mode, s.severity, s.status, s.reason, s.fetched_at
		FROM tfl_status_snapshots s
		JOIN (SELECT line_id, MAX(fetched_at) AS fa FROM tfl_status_snapshots WHERE line_id IN (` + placeholders + `) GROUP BY line_id) m
		  ON s.line_id = m.line_id AND s.fetched_at = m.fa`
	argv := make([]any, len(lineIDs))
	for i, id := range lineIDs {
		argv[i] = id
	}
	rows, err := db.QueryContext(ctx, q, argv...)
	if err != nil {
		return prev, fmt.Errorf("reading previous snapshot: %w", err)
	}
	for rows.Next() {
		var ls lineStatus
		var fetched string
		if err := rows.Scan(&ls.LineID, &ls.Name, &ls.Mode, &ls.Severity, &ls.Status, &ls.Reason, &fetched); err != nil {
			_ = rows.Close()
			return prev, fmt.Errorf("scanning snapshot: %w", err)
		}
		prev.rows[ls.LineID] = ls
		if fetched > prev.fetchedAt {
			prev.fetchedAt = fetched
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return prev, err
	}
	return prev, rows.Close()
}

// diffStatuses compares current statuses to the previous snapshot. Lines with
// no previous row are not reported as changes.
func diffStatuses(prev map[string]lineStatus, cur []lineStatus) []statusChange {
	out := make([]statusChange, 0)
	for _, c := range cur {
		p, ok := prev[c.LineID]
		if !ok || (p.Severity == c.Severity && p.Status == c.Status) {
			continue
		}
		dir := "worse"
		if severityRank(c.Severity) > severityRank(p.Severity) {
			dir = "better"
		} else if severityRank(c.Severity) == severityRank(p.Severity) {
			dir = "changed"
		}
		out = append(out, statusChange{LineID: c.LineID, Name: c.Name, Mode: c.Mode, OldStatus: p.Status, OldSeverity: p.Severity, NewStatus: c.Status, NewSeverity: c.Severity, Reason: c.Reason, Direction: dir})
	}
	return out
}

func saveSnapshot(ctx context.Context, db snapshotExecer, at string, cur []lineStatus) error {
	for _, c := range cur {
		if _, err := db.ExecContext(ctx, `INSERT OR REPLACE INTO tfl_status_snapshots (run_id, fetched_at, line_id, line_name, mode, severity, status, reason) VALUES (?,?,?,?,?,?,?,?)`, at, at, c.LineID, c.Name, c.Mode, c.Severity, c.Status, c.Reason); err != nil {
			return fmt.Errorf("saving snapshot for %s: %w", c.LineID, err)
		}
	}
	return nil
}

// compareAndSaveSnapshot reads the previous snapshot, diffs it against cur and
// stores cur, all inside one BEGIN IMMEDIATE transaction so overlapping
// 'changed' runs are serialized. observedAt is when cur was fetched; if a
// newer observation was stored meanwhile, cur is discarded rather than saved
// as the latest state (which would reverse the apparent change).
func compareAndSaveSnapshot(ctx context.Context, db *sql.DB, observedAt string, cur []lineStatus) (changedView, bool, error) {
	view := changedView{CheckedAt: observedAt, LinesChecked: len(cur), Changes: make([]statusChange, 0)}
	conn, err := db.Conn(ctx)
	if err != nil {
		return view, false, err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return view, false, fmt.Errorf("locking snapshot store: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_, _ = conn.ExecContext(context.Background(), "ROLLBACK")
		}
	}()
	ids := make([]string, 0, len(cur))
	for _, l := range cur {
		ids = append(ids, l.LineID)
	}
	prev, err := loadPreviousSnapshots(ctx, conn, ids)
	if err != nil {
		return view, false, err
	}
	view.PreviousAt = prev.fetchedAt
	if prev.fetchedAt != "" && prev.fetchedAt >= observedAt {
		// Another run stored a newer (or same-instant) observation while
		// this one was fetching. Report nothing rather than a reversal.
		view.Note = "a newer snapshot was recorded by an overlapping run; this observation was discarded"
		if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
			return view, false, err
		}
		committed = true
		return view, true, nil
	}
	view.Changes = diffStatuses(prev.rows, cur)
	if len(prev.rows) == 0 {
		view.Baseline = true
		view.Note = "first snapshot for these lines recorded; run again later to see changes"
	}
	if err := saveSnapshot(ctx, conn, observedAt, cur); err != nil {
		return view, false, err
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return view, false, fmt.Errorf("committing snapshot: %w", err)
	}
	committed = true
	return view, false, nil
}

func newNovelChangedCmd(flags *rootFlags) *cobra.Command {
	var flagModes string
	var dbPath string

	cmd := &cobra.Command{
		Use:   "changed",
		Short: "Only the lines whose status changed since the last check",
		Long: `Use this command when polling, to get only lines whose status changed since the previous run. Do NOT use it for the full current picture; use 'disrupted' instead.

Each run fetches live line status, compares it with the last snapshot stored in
the local database, prints the differences, and stores the new snapshot. The
first run records a baseline and reports no changes. Snapshots also feed
'reliability'.`,
		Example: strings.Trim(`
  tfl-pp-cli changed --modes tube,elizabeth-line --agent
  tfl-pp-cli changed --json --select changes.name,changes.new_status`, "\n"),
		Annotations: map[string]string{"pp:data-source": "live", "pp:verified-by-proof": "changed-proof.md"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "changed")
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			modes := normalizeModes(flagModes)
			if dbPath == "" {
				dbPath = defaultDBPath("tfl-pp-cli")
			}
			st, err := store.OpenWithContext(ctx, dbPath)
			if err != nil {
				return fmt.Errorf("opening database: %w", err)
			}
			defer st.Close()
			if err := store.EnsureTflStatusSnapshots(ctx, st.DB()); err != nil {
				return err
			}
			cur, err := fetchLineStatusByMode(ctx, c, modes)
			if err != nil {
				return classifyAPIError(cmd.ErrOrStderr(), err, flags)
			}
			observedAt := time.Now().UTC().Format(snapshotTimeLayout)
			view, discarded, err := compareAndSaveSnapshot(ctx, st.DB(), observedAt, cur)
			if err != nil {
				return err
			}
			view.Modes = modes
			if discarded && wantsHumanTable(cmd.OutOrStdout(), flags) {
				fmt.Fprintln(cmd.OutOrStdout(), view.Note)
				return nil
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			if view.Baseline {
				fmt.Fprintln(cmd.OutOrStdout(), view.Note)
				return nil
			}
			if len(view.Changes) == 0 {
				fmt.Fprintf(cmd.OutOrStdout(), "No status changes on %d lines since %s.\n", view.LinesChecked, view.PreviousAt)
				return nil
			}
			for _, ch := range view.Changes {
				fmt.Fprintf(cmd.OutOrStdout(), "%-20s %s -> %s (%s)\n", ch.Name, ch.OldStatus, ch.NewStatus, ch.Direction)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&flagModes, "modes", "", "Comma-separated TfL modes to check (default tube,dlr,overground,elizabeth-line,tram)")
	cmd.Flags().StringVar(&dbPath, "db", "", "Database path (default: the CLI's local store)")
	return cmd
}
