// Copyright 2026 GargantuaX and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source local

package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/ai/yir/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/ai/yir/internal/store"
)

// yirLedgerRow is one locally recorded job.
type yirLedgerRow struct {
	JobID         string   `json:"job_id"`
	CreatedAt     string   `json:"created_at"`
	Model         string   `json:"model"`
	Status        string   `json:"status"`
	FinalProvider string   `json:"final_provider"`
	QuotedAmount  string   `json:"quoted_amount"`
	ChargedAmount string   `json:"charged_amount"`
	BillingStatus string   `json:"billing_status"`
	SavedFiles    []string `json:"saved_files"`
	createdUnix   int64
}

func newNovelLedgerCmd(flags *rootFlags) *cobra.Command {
	var flagSince string
	var flagStatus string
	var flagModel string
	var flagLimit int
	var dbPath string

	cmd := &cobra.Command{
		Use:   "ledger",
		Short: "List the jobs this CLI created, waited on or downloaded, with model, status, serving channel",
		Long: strings.TrimSpace(`
Use this command to list past jobs and their quoted-versus-charged amounts
from the local store that run, wait and download write to. The gateway has no
endpoint that lists your jobs, so this is the CLI's own history; newest first.
Do NOT use it for jobs created outside this CLI; use 'job get <id>' instead.

charged_amount is the latest billing.total_charged_by_yir the CLI saw; it is
final only when billing_status is settled. Rerun 'wait <id>' to refresh it.`),
		Example: strings.Trim(`
  yir-pp-cli ledger --since 7d --agent
  yir-pp-cli ledger --status failed --limit 20`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":       "true",
			"pp:data-source":      "local",
			"pp:typed-exit-codes": "0,2",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "ledger")
			}
			var cutoff int64
			if strings.TrimSpace(flagSince) != "" {
				d, err := cliutil.ParseDurationLoose(flagSince)
				if err != nil || d <= 0 {
					return usageErr(fmt.Errorf("--since %q must be a positive window such as 24h, 7d or 4w", flagSince))
				}
				cutoff = time.Now().Add(-d).Unix()
			}
			if flagLimit < 0 {
				return usageErr(fmt.Errorf("--limit must be 0 (no limit) or more"))
			}
			if dbPath == "" {
				dbPath = defaultDBPath("yir-pp-cli")
			}
			rows := make([]yirLedgerRow, 0)
			if _, statErr := os.Stat(dbPath); os.IsNotExist(statErr) {
				fmt.Fprintf(cmd.ErrOrStderr(), "no local ledger at %s yet\nrun: yir-pp-cli run ... (or wait / download a job) to record jobs\n", dbPath)
				return yirPrintLedger(cmd, flags, rows)
			}
			db, err := store.OpenReadOnlyContext(cmd.Context(), dbPath)
			if err != nil {
				return fmt.Errorf("opening local ledger: %w", err)
			}
			defer db.Close()
			// Drain the scan before any further work on the connection.
			raw := make([]json.RawMessage, 0)
			if err := db.ListScan(yirJobResource, func(_ string, data json.RawMessage) bool {
				raw = append(raw, append(json.RawMessage(nil), data...))
				return true
			}); err != nil {
				return fmt.Errorf("reading local ledger: %w", err)
			}
			rows = yirLedgerRows(raw, cutoff, flagStatus, flagModel, flagLimit)
			return yirPrintLedger(cmd, flags, rows)
		},
	}
	cmd.Flags().StringVar(&flagSince, "since", "", "Only jobs created within this window (24h, 7d, 4w)")
	cmd.Flags().StringVar(&flagStatus, "status", "", "Only jobs with this status: queued, running, delivering, succeeded, failed or cancelled")
	cmd.Flags().StringVar(&flagModel, "model", "", "Only jobs for this model ID")
	cmd.Flags().IntVar(&flagLimit, "limit", 50, "Maximum rows, newest first (0 = all)")
	cmd.Flags().StringVar(&dbPath, "db", "", "Local store path (default: the CLI's data directory)")
	return cmd
}

// yirLedgerRows filters and orders recorded job snapshots, newest first.
func yirLedgerRows(raw []json.RawMessage, cutoff int64, status, model string, limit int) []yirLedgerRow {
	rows := make([]yirLedgerRow, 0, len(raw))
	for _, data := range raw {
		var rec struct {
			ID            string `json:"id"`
			Model         string `json:"model"`
			Status        string `json:"status"`
			FinalProvider string `json:"final_provider"`
			CreatedAt     int64  `json:"created_at"`
			Billing       *struct {
				Status            string `json:"status"`
				TotalChargedByYir string `json:"total_charged_by_yir"`
			} `json:"billing"`
			Local struct {
				QuotedAmount string   `json:"quoted_amount"`
				SavedFiles   []string `json:"saved_files"`
			} `json:"_local"`
		}
		if err := json.Unmarshal(data, &rec); err != nil || rec.ID == "" {
			continue
		}
		if cutoff > 0 && rec.CreatedAt < cutoff {
			continue
		}
		if status != "" && !strings.EqualFold(rec.Status, status) {
			continue
		}
		if model != "" && rec.Model != model {
			continue
		}
		row := yirLedgerRow{
			JobID:         rec.ID,
			Model:         rec.Model,
			Status:        rec.Status,
			FinalProvider: rec.FinalProvider,
			QuotedAmount:  rec.Local.QuotedAmount,
			SavedFiles:    rec.Local.SavedFiles,
			createdUnix:   rec.CreatedAt,
		}
		if row.SavedFiles == nil {
			row.SavedFiles = []string{}
		}
		if rec.CreatedAt > 0 {
			row.CreatedAt = time.Unix(rec.CreatedAt, 0).UTC().Format(time.RFC3339)
		}
		if rec.Billing != nil {
			row.ChargedAmount = rec.Billing.TotalChargedByYir
			row.BillingStatus = rec.Billing.Status
		}
		rows = append(rows, row)
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].createdUnix != rows[j].createdUnix {
			return rows[i].createdUnix > rows[j].createdUnix
		}
		return rows[i].JobID < rows[j].JobID
	})
	if limit > 0 && len(rows) > limit {
		rows = rows[:limit]
	}
	return rows
}

func yirPrintLedger(cmd *cobra.Command, flags *rootFlags, rows []yirLedgerRow) error {
	if !wantsHumanTable(cmd.OutOrStdout(), flags) {
		return printJSONFilteredKeep(cmd.OutOrStdout(), rows, flags, "job_id", "created_at", "model", "status", "final_provider", "quoted_amount", "charged_amount", "billing_status")
	}
	if len(rows) == 0 {
		fmt.Fprintln(cmd.OutOrStdout(), "No recorded jobs match.")
		return nil
	}
	tw := tabwriter.NewWriter(cmd.OutOrStdout(), 2, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "CREATED\tJOB\tMODEL\tSTATUS\tSERVED BY\tQUOTED\tCHARGED")
	for _, r := range rows {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n", dashIfEmpty(r.CreatedAt), r.JobID, r.Model, r.Status, dashIfEmpty(r.FinalProvider), dashIfEmpty(r.QuotedAmount), dashIfEmpty(r.ChargedAmount))
	}
	return tw.Flush()
}
