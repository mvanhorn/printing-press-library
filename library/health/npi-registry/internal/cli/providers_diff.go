// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source auto

package cli

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/health/npi-registry/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/health/npi-registry/internal/npi"
)

type diffRow struct {
	NPI         string       `json:"npi"`
	Name        string       `json:"name"`
	Outcome     string       `json:"outcome"`
	SnapshotAge string       `json:"snapshot_age"`
	Changes     []npi.Change `json:"changes"`
	Error       string       `json:"error,omitempty"`
}

func newNovelProvidersDiffCmd(flags *rootFlags) *cobra.Command {
	var flagOlderThan time.Duration
	var npisFlag string
	var maxLookups int
	var dbPath string
	var showUnchanged bool

	cmd := &cobra.Command{
		Use:   "diff",
		Short: "Show which fields changed in cached providers since you last looked them up",
		Long: strings.Trim(`
Use this command to see what changed in providers you have already looked up.
Do NOT use this command to verify a fresh roster file; use 'roster check'
instead.

Selects cached records whose snapshot is older than --older-than (all cached
records by default, or only --npi), re-fetches each from the registry (paced,
capped by --max), compares status, name, credential, last_updated, practice
address and phone, taxonomies, and licenses, stores the fresh snapshot, and
prints only records that changed (outcome changed, gone, or error).`, "\n"),
		Example: strings.Trim(`
  npi-registry-pp-cli providers diff --older-than 720h --agent
  npi-registry-pp-cli providers diff --npi 1003000126 --show-unchanged`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "auto",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "providers diff")
			}
			if maxLookups < 0 || flagOlderThan < 0 {
				return usageErr(fmt.Errorf("--max and --older-than must not be negative"))
			}
			if cliutil.IsDogfoodEnv() && maxLookups > 5 {
				maxLookups = 5
			}
			if flags.dataSource == "local" {
				return usageErr(fmt.Errorf("providers diff compares cached records with the live registry; --data-source local is not supported"))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			rows := make([]diffRow, 0)
			db, err := openSnapshotStore(ctx, dbPath, false)
			if err != nil {
				return err
			}
			if db == nil {
				fmt.Fprintln(cmd.ErrOrStderr(), "no cached records yet; providers are cached by 'providers summary', 'providers licenses', and 'roster check'")
				return emitRows(cmd, flags, rows, "Nothing to diff.")
			}
			defer closeSnapshotStore(db)
			var cutoff time.Time
			if flagOlderThan > 0 {
				cutoff = time.Now().Add(-flagOlderThan)
			}
			snaps, err := listSnapshots(ctx, db, cutoff, splitNPIArgs(nil, npisFlag))
			if err != nil {
				return err
			}
			if len(snaps) == 0 {
				fmt.Fprintln(cmd.ErrOrStderr(), "no cached records match; lower --older-than or look providers up first")
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			checked, failed := 0, 0
			var firstErr error
			for _, s := range snaps {
				if checked >= maxLookups {
					fmt.Fprintf(cmd.ErrOrStderr(), "stopped after --max %d lookups; %d cached records not checked\n", maxLookups, len(snaps)-checked)
					break
				}
				checked++
				row := diffRow{NPI: s.Provider.Number, Name: s.Provider.Name(), SnapshotAge: time.Since(s.FetchedAt).Round(time.Second).String(), Changes: []npi.Change{}}
				p, raw, err := fetchNPI(ctx, c, s.Provider.Number)
				switch {
				case err != nil:
					failed++
					if firstErr == nil {
						firstErr = err
					}
					row.Outcome, row.Error = "error", err.Error()
				case p == nil:
					row.Outcome = "gone"
					row.Changes = append(row.Changes, npi.Change{Field: "record", Before: "present", After: "not returned by the registry (deactivated or removed)"})
				default:
					row.Changes = npi.Diff(s.Provider, *p)
					row.Outcome = "unchanged"
					if len(row.Changes) > 0 {
						row.Outcome = "changed"
					}
					if err := saveSnapshot(ctx, db, p.Number, raw); err != nil {
						return err
					}
				}
				if row.Outcome == "unchanged" && !showUnchanged {
					continue
				}
				rows = append(rows, row)
			}
			if failed > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d of %d lookups failed; see error rows\n", failed, checked)
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				fmt.Fprintf(cmd.ErrOrStderr(), "%d cached records re-checked\n", checked)
			}
			if failed > 0 && failed == checked {
				_ = emitRows(cmd, flags, rows, "")
				fmt.Fprintf(cmd.ErrOrStderr(), "all %d re-checks failed\n", failed)
				return classifyAPIErrorOnly(firstErr)
			}
			return emitRows(cmd, flags, rows, "No changes since the cached snapshots.")
		},
	}
	cmd.Flags().DurationVar(&flagOlderThan, "older-than", 0, "Only re-check snapshots older than this (e.g. 720h); 0 re-checks all")
	cmd.Flags().StringVar(&npisFlag, "npi", "", "Comma-separated cached NPIs to re-check (default: all cached)")
	cmd.Flags().IntVar(&maxLookups, "max", 50, "Maximum registry lookups this run (NPPES limits queries per hour)")
	cmd.Flags().BoolVar(&showUnchanged, "show-unchanged", false, "Also list records with no changes")
	cmd.Flags().StringVar(&dbPath, "db", "", "SQLite database file path (default: resolved data directory data.db)")
	return cmd
}
