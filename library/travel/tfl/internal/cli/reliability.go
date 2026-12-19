// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source local

package cli

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/travel/tfl/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/travel/tfl/internal/store"
)

type reliabilityRow struct {
	LineID         string  `json:"line_id"`
	Name           string  `json:"name"`
	Mode           string  `json:"mode"`
	Samples        int     `json:"samples"`
	DisruptedShare float64 `json:"disrupted_share"`
	WorstSeverity  int     `json:"worst_severity"`
	WorstStatus    string  `json:"worst_status"`
	Episodes       int     `json:"episodes"`
}

type reliabilityView struct {
	Since     string           `json:"since"`
	Mode      string           `json:"mode,omitempty"`
	Snapshots int              `json:"snapshots"`
	Lines     []reliabilityRow `json:"lines"`
	Note      string           `json:"note,omitempty"`
}

type snapshotSample struct {
	lineID, name, mode, status, fetchedAt string
	severity                              int
}

// aggregateReliability turns time-ordered samples into per-line rows. An
// episode is a run of consecutive non-Good-Service samples for one line.
func aggregateReliability(samples []snapshotSample) []reliabilityRow {
	byLine := map[string]*reliabilityRow{}
	inEpisode := map[string]bool{}
	disrupted := map[string]int{}
	order := make([]string, 0)
	for _, s := range samples {
		r, ok := byLine[s.lineID]
		if !ok {
			r = &reliabilityRow{LineID: s.lineID, Name: s.name, Mode: s.mode, WorstSeverity: goodServiceSeverity, WorstStatus: "Good Service"}
			byLine[s.lineID] = r
			order = append(order, s.lineID)
		}
		if s.severity == serviceClosedSeverity {
			// Overnight "Service Closed" is the timetable, not a disruption.
			continue
		}
		r.Samples++
		bad := isDisruptedSeverity(s.severity)
		if bad {
			disrupted[s.lineID]++
			if !inEpisode[s.lineID] {
				r.Episodes++
			}
			if r.WorstSeverity == goodServiceSeverity || severityRank(s.severity) < severityRank(r.WorstSeverity) {
				r.WorstSeverity, r.WorstStatus = s.severity, s.status
			}
		}
		inEpisode[s.lineID] = bad
	}
	out := make([]reliabilityRow, 0, len(order))
	for _, id := range order {
		r := byLine[id]
		if r.Samples > 0 {
			r.DisruptedShare = float64(int(float64(disrupted[id])/float64(r.Samples)*1000+0.5)) / 1000
		}
		out = append(out, *r)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].DisruptedShare != out[j].DisruptedShare {
			return out[i].DisruptedShare > out[j].DisruptedShare
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func loadSamples(ctx context.Context, db *sql.DB, since time.Time, mode string) ([]snapshotSample, int, error) {
	q := `SELECT line_id, line_name, mode, status, fetched_at, severity FROM tfl_status_snapshots WHERE fetched_at >= ?`
	argv := []any{since.UTC().Format(snapshotTimeLayout)}
	if mode != "" {
		q += ` AND mode = ?`
		argv = append(argv, mode)
	}
	q += ` ORDER BY fetched_at, line_id`
	rows, err := db.QueryContext(ctx, q, argv...)
	if err != nil {
		return nil, 0, fmt.Errorf("reading snapshots: %w", err)
	}
	samples := make([]snapshotSample, 0)
	runs := map[string]bool{}
	for rows.Next() {
		var s snapshotSample
		if err := rows.Scan(&s.lineID, &s.name, &s.mode, &s.status, &s.fetchedAt, &s.severity); err != nil {
			_ = rows.Close()
			return nil, 0, fmt.Errorf("scanning snapshot: %w", err)
		}
		runs[s.fetchedAt] = true
		samples = append(samples, s)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, 0, err
	}
	return samples, len(runs), rows.Close()
}

func newNovelReliabilityCmd(flags *rootFlags) *cobra.Command {
	var flagSince string
	var flagMode string
	var dbPath string

	cmd := &cobra.Command{
		Use:   "reliability",
		Short: "Which lines were disrupted most, from locally stored status snapshots",
		Long: `Use this command for historical disruption rates per line from locally stored snapshots. Do NOT use it for current status; use 'disrupted' instead.

Snapshots are recorded by 'changed'; run it on a schedule (for example every
15 minutes) to build history. TfL itself does not expose status history.`,
		Example: strings.Trim(`
  tfl-pp-cli reliability --since 7d --mode tube --agent
  tfl-pp-cli reliability --json --select lines.name,lines.disrupted_share`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "local"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "reliability")
			}
			window, err := cliutil.ParseDurationLoose(flagSince)
			if err != nil || window <= 0 {
				return usageErr(fmt.Errorf("--since must be a positive duration like 24h, 7d or 2w"))
			}
			view := reliabilityView{Since: flagSince, Mode: strings.ToLower(strings.TrimSpace(flagMode)), Lines: make([]reliabilityRow, 0)}
			if dbPath == "" {
				dbPath = defaultDBPath("tfl-pp-cli")
			}
			if _, statErr := os.Stat(dbPath); os.IsNotExist(statErr) {
				fmt.Fprintf(cmd.ErrOrStderr(), "no local snapshots at %s\nrun: tfl-pp-cli changed --db %s (on a schedule) to record status history\n", dbPath, dbPath)
				view.Note = "no snapshots recorded yet; run 'tfl-pp-cli changed' periodically"
				if !wantsHumanTable(cmd.OutOrStdout(), flags) {
					return printJSONFiltered(cmd.OutOrStdout(), view, flags)
				}
				fmt.Fprintln(cmd.OutOrStdout(), view.Note)
				return nil
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			// Reports never migrate or create tables: open read-only and
			// treat a store without the snapshot table as no history.
			st, err := store.OpenReadOnlyContext(ctx, dbPath)
			if err != nil {
				return fmt.Errorf("opening database: %w", err)
			}
			defer st.Close()
			hasTable, err := store.HasTflStatusSnapshots(ctx, st.DB())
			if err != nil {
				return err
			}
			var samples []snapshotSample
			var runs int
			if hasTable {
				samples, runs, err = loadSamples(ctx, st.DB(), time.Now().Add(-window), view.Mode)
				if err != nil {
					return err
				}
			}
			view.Snapshots = runs
			view.Lines = aggregateReliability(samples)
			if runs == 0 {
				view.Note = "no snapshots in this window; run 'tfl-pp-cli changed' periodically to build history"
			} else if runs < 3 {
				view.Note = fmt.Sprintf("only %d snapshot(s) in this window; shares will firm up as more are recorded", runs)
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			if len(view.Lines) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), view.Note)
				return nil
			}
			for _, r := range view.Lines {
				fmt.Fprintf(cmd.OutOrStdout(), "%-22s %5.1f%% disrupted  %d episodes  worst: %s\n", r.Name, r.DisruptedShare*100, r.Episodes, r.WorstStatus)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&flagSince, "since", "7d", "Look-back window (e.g. 24h, 7d, 2w)")
	cmd.Flags().StringVar(&flagMode, "mode", "", "Only lines of this mode (e.g. tube, dlr, elizabeth-line)")
	cmd.Flags().StringVar(&dbPath, "db", "", "Database path (default: the CLI's local store)")
	return cmd
}
