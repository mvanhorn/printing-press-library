// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source auto

package cli

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/health/npi-registry/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/health/npi-registry/internal/npi"
)

type rosterRow struct {
	Line             int    `json:"line,omitempty"`
	NPI              string `json:"npi"`
	Status           string `json:"status"`
	Detail           string `json:"detail,omitempty"`
	Name             string `json:"name,omitempty"`
	RegistryStatus   string `json:"registry_status,omitempty"`
	PrimaryTaxonomy  string `json:"primary_taxonomy,omitempty"`
	ExpectedName     string `json:"expected_name,omitempty"`
	ExpectedTaxonomy string `json:"expected_taxonomy,omitempty"`
	LastUpdated      string `json:"last_updated,omitempty"`
	Source           string `json:"source,omitempty"`
}

func newNovelRosterCheckCmd(flags *rootFlags) *cobra.Command {
	var npisFlag string
	var dbPath string
	var cacheTTL time.Duration
	var maxLookups int
	var failOnProblem bool

	cmd := &cobra.Command{
		Use:   "check [file]",
		Short: "Verify a file of NPIs: check digits, active status, expected name and taxonomy",
		Long: strings.Trim(`
Use this command to verify a list of NPIs against expected names or taxonomies.
Do NOT use this command to detect what changed in already-cached records; use
'providers diff' instead. Do NOT use it for offline check-digit-only
validation; use 'validate' instead.

Input is a CSV with an "npi" header column (optional columns: name, first_name,
last_name, organization_name, taxonomy), a plain list with one NPI per line,
"-" for stdin, or --npis. Each row is checked offline first; only valid NPIs
are looked up, from the local cache when fresher than --cache-ttl, otherwise
live (paced by --rate-limit and capped by --max).

Statuses: match, active (no expectations given), mismatch-name,
mismatch-taxonomy, deactivated, not-found (the public registry does not return
deactivated NPIs, so not-found can also mean deactivated), invalid-checkdigit,
skipped-max, error.`, "\n"),
		Example: strings.Trim(`
  npi-registry-pp-cli roster check --npis 1003000126,1234567890 --agent
  npi-registry-pp-cli roster check roster.csv --json
  cat npis.txt | npi-registry-pp-cli roster check - --fail-on-problem`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "auto",
			"pp:happy-args":  "--npis=1003000126,1234567890",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "roster check")
			}
			if len(args) == 0 && strings.TrimSpace(npisFlag) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("pass a roster file, - for stdin, or --npis"))
			}
			var entries []npi.RosterEntry
			if len(args) > 0 {
				var r io.Reader
				if args[0] == "-" {
					r = cmd.InOrStdin()
				} else {
					f, err := os.Open(args[0])
					if err != nil {
						return usageErr(fmt.Errorf("opening roster: %w", err))
					}
					defer f.Close()
					r = f
				}
				parsed, err := npi.ParseRoster(r)
				if err != nil {
					return usageErr(err)
				}
				entries = append(entries, parsed...)
			}
			for _, n := range splitNPIArgs(nil, npisFlag) {
				entries = append(entries, npi.RosterEntry{NPI: n})
			}
			if maxLookups < 0 {
				return usageErr(fmt.Errorf("--max must be 0 or more"))
			}
			if cliutil.IsDogfoodEnv() && maxLookups > 5 {
				maxLookups = 5
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			db, err := openSnapshotStore(ctx, dbPath, flags.dataSource != "local")
			if err != nil {
				return err
			}
			defer closeSnapshotStore(db)

			// --data-source local reads only cached snapshots and never calls
			// the registry.
			localMode := flags.dataSource == "local"
			// --data-source live (also chosen by NPI_REGISTRY_NO_LOCAL_DATA=1)
			// never answers from a snapshot: every row is a fresh lookup, and
			// rows past --max are skipped rather than served from cache.
			liveMode := flags.dataSource == "live"
			if liveMode {
				cacheTTL = 0
			}
			rows := make([]rosterRow, 0, len(entries))
			live := 0
			problems := 0
			for _, e := range entries {
				row := rosterRow{Line: e.Line, NPI: e.NPI, ExpectedName: e.ExpectedName, ExpectedTaxonomy: e.ExpectedTaxonomy}
				cacheOnly := localMode || live >= maxLookups
				if liveMode && cacheOnly {
					if ok, why := npi.ValidCheckDigit(e.NPI); !ok {
						row.Status, row.Detail = "invalid-checkdigit", why
					} else {
						row.Status, row.Detail = "skipped-max", fmt.Sprintf("--max %d live lookups reached; --data-source live does not reuse cached snapshots, so raise --max to check this NPI", maxLookups)
					}
					row.Source = "none"
					rows = append(rows, row)
					problems++
					continue
				}
				l := lookupNPIs(ctx, c, db, []string{e.NPI}, cacheTTL, cacheOnly)[0]
				if l.Attempted {
					live++
				}
				if !localMode && cacheOnly && l.Source == "cache" && (cacheTTL <= 0 || time.Since(l.FetchedAt) > cacheTTL) {
					// Past the --max cap, a snapshot older than --cache-ttl is not
					// reported as current.
					row.Source = "cache"
					row.Status = "skipped-max"
					row.Detail = fmt.Sprintf("--max %d live lookups reached; cached snapshot is %s old and --cache-ttl %s requires a fresher check", maxLookups, time.Since(l.FetchedAt).Round(time.Minute), cacheTTL)
					rows = append(rows, row)
					problems++
					continue
				}
				row.Source = l.Source
				switch {
				case l.Invalid != "":
					row.Status, row.Detail = "invalid-checkdigit", l.Invalid
				case l.Err != nil:
					row.Status, row.Detail = "error", l.Err.Error()
				case l.Provider == nil && localMode:
					row.Status, row.Detail = "skipped-max", "not in the local cache (--data-source local makes no registry calls)"
				case l.Provider == nil && cacheOnly:
					row.Status, row.Detail = "skipped-max", fmt.Sprintf("--max %d live lookups reached; raise --max to check this NPI", maxLookups)
				case l.Provider == nil:
					row.Status, row.Detail = "not-found", "no record in the public registry (unissued or deactivated)"
				default:
					p := *l.Provider
					s := npi.Summarize(p)
					row.Name, row.RegistryStatus, row.PrimaryTaxonomy, row.LastUpdated = s.Name, s.Status, s.PrimaryTaxonomy, s.LastUpdated
					switch {
					case !p.Active():
						row.Status = "deactivated"
					case !npi.NameMatches(p, e.ExpectedName):
						row.Status, row.Detail = "mismatch-name", fmt.Sprintf("registry name is %q", s.Name)
					case !npi.TaxonomyMatches(p, e.ExpectedTaxonomy):
						row.Status, row.Detail = "mismatch-taxonomy", fmt.Sprintf("no taxonomy matches %q", e.ExpectedTaxonomy)
					case e.ExpectedName == "" && e.ExpectedTaxonomy == "":
						row.Status = "active"
					default:
						row.Status = "match"
					}
				}
				if row.Status != "match" && row.Status != "active" {
					problems++
				}
				rows = append(rows, row)
			}
			if live == 0 {
				for _, r := range rows {
					if r.Source == "cache" {
						// Every answer came from the local snapshot cache, so the
						// --agent envelope reports meta.source "local" rather
						// than the command's default "live".
						flags.agentSource = "local"
						break
					}
				}
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				fmt.Fprintf(cmd.ErrOrStderr(), "%d NPIs checked, %d live lookups, %d with problems\n", len(rows), live, problems)
			}
			if err := emitRows(cmd, flags, rows, "Roster is empty."); err != nil {
				return err
			}
			if failOnProblem && problems > 0 {
				return &cliError{code: 1, err: fmt.Errorf("%d of %d roster rows need attention", problems, len(rows))}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&npisFlag, "npis", "", "Comma-separated NPIs to check (in addition to or instead of a file)")
	cmd.Flags().StringVar(&dbPath, "db", "", "SQLite database file path (default: resolved data directory data.db)")
	cmd.Flags().DurationVar(&cacheTTL, "cache-ttl", 24*time.Hour, "Reuse cached records fetched within this window; 0 always looks up live")
	cmd.Flags().IntVar(&maxLookups, "max", 200, "Maximum live registry lookups this run (NPPES limits queries per hour)")
	cmd.Flags().BoolVar(&failOnProblem, "fail-on-problem", false, "Exit 1 when any row is not match/active")
	return cmd
}
