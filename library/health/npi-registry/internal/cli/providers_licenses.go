// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source auto

package cli

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/health/npi-registry/internal/npi"
)

func newNovelProvidersLicensesCmd(flags *rootFlags) *cobra.Command {
	var cached bool
	var dbPath string
	var cacheTTL time.Duration
	var flaggedOnly bool

	cmd := &cobra.Command{
		Use:   "licenses [npi...]",
		Short: "Audit taxonomy licenses: one row per taxonomy with license, state, primary flag, and warnings",
		Long: strings.Trim(`
Use this command to audit taxonomy license and state consistency. Do NOT use
this command for general tabular export of a record; use 'providers flatten'
instead.

Each row is one taxonomy on the record with its license number, license state,
and primary flag. Flags: missing-license (individual providers only),
license-state-not-a-practice-state, no-primary-taxonomy,
multiple-primary-taxonomies, no-taxonomy. Pass NPIs to look them up (cache
first within --cache-ttl), or --cached to audit every record in the local
cache without network calls.`, "\n"),
		Example: strings.Trim(`
  npi-registry-pp-cli providers licenses 1003000126
  npi-registry-pp-cli providers licenses --cached --flagged-only --agent`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "auto",
			"pp:happy-args":  "npi=1003000126",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "providers licenses")
			}
			numbers := splitNPIArgs(args, "")
			if flags.dataSource == "live" {
				// Live reads (also chosen by NPI_REGISTRY_NO_LOCAL_DATA=1)
				// never reuse a snapshot, however recent.
				if cached {
					return usageErr(fmt.Errorf("--cached reads only saved snapshots and conflicts with --data-source live"))
				}
				cacheTTL = 0
			}
			if flags.dataSource == "local" {
				cached = true
			}
			if cached {
				// Cache-only reads report meta.source "local" in --agent output.
				flags.agentSource = "local"
			}
			if len(numbers) == 0 && !cached {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("pass one or more NPIs, or --cached"))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			rows := make([]npi.LicenseRow, 0)
			addRows := func(p npi.Provider) {
				for _, r := range npi.AuditLicenses(p) {
					if flaggedOnly && len(r.Flags) == 0 {
						continue
					}
					rows = append(rows, r)
				}
			}
			if cached && len(numbers) == 0 {
				db, err := openSnapshotStore(ctx, dbPath, false)
				if err != nil {
					return err
				}
				if db == nil {
					fmt.Fprintln(cmd.ErrOrStderr(), "no cached records yet; look providers up with 'providers summary', 'providers licenses <npi>', or 'roster check' first")
					return emitRows(cmd, flags, rows, "No cached records.")
				}
				defer closeSnapshotStore(db)
				snaps, err := listSnapshots(ctx, db, time.Time{}, nil)
				if err != nil {
					return err
				}
				if len(snaps) == 0 {
					fmt.Fprintln(cmd.ErrOrStderr(), "no cached records yet; look providers up with 'providers summary', 'providers licenses <npi>', or 'roster check' first")
				}
				for _, s := range snaps {
					addRows(s.Provider)
				}
				return emitRows(cmd, flags, rows, "No license rows.")
			}
			if err := requireValidNPIs(numbers); err != nil {
				return err
			}
			db, err := openSnapshotStore(ctx, dbPath, !cached)
			if err != nil {
				return err
			}
			defer closeSnapshotStore(db)
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			for _, l := range lookupNPIs(ctx, c, db, numbers, cacheTTL, cached) {
				switch {
				case l.Invalid != "":
					return usageErr(fmt.Errorf("invalid NPI %s: %s", l.NPI, l.Invalid))
				case l.Err != nil:
					return classifyAPIError(cmd.OutOrStdout(), l.Err, flags)
				case l.Provider == nil && cached:
					fmt.Fprintf(cmd.ErrOrStderr(), "warning: NPI %s is not in the local cache\n", l.NPI)
				case l.Provider == nil:
					fmt.Fprintf(cmd.ErrOrStderr(), "warning: NPI %s not found in the registry\n", l.NPI)
				default:
					addRows(*l.Provider)
				}
			}
			return emitRows(cmd, flags, rows, "No license rows (or none flagged).")
		},
	}
	cmd.Flags().BoolVar(&cached, "cached", false, "Audit records from the local cache only (no network)")
	cmd.Flags().BoolVar(&flaggedOnly, "flagged-only", false, "Only print rows that carry at least one flag")
	cmd.Flags().DurationVar(&cacheTTL, "cache-ttl", 24*time.Hour, "Reuse cached records fetched within this window; 0 always looks up live")
	cmd.Flags().StringVar(&dbPath, "db", "", "SQLite database file path (default: resolved data directory data.db)")
	return cmd
}
