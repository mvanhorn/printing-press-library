// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live
// pp:client-call

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/veille/internal/store"
)

// watchedFields are the answer fields whose change recheck reports, per kind.
var watchedFields = map[string][]string{
	"email":  {"disposable", "risk_score", "dns/mx", "role_account", "relay_domain", "public_domain", "did_you_mean"},
	"emailq": {"qualification", "smtp_valid", "disposable", "risk_score", "dns/mx", "role_account", "relay_domain"},
	"phone":  {"is_valid", "line_type", "carrier", "is_spam", "is_virtual", "is_disposable", "risk_score"},
	"ip":     {"threat_score", "is_vpn", "is_proxy", "is_tor", "is_abuser", "is_datacenter", "asn.asn", "asn/org", "location.country_code"},
	"domain": {"disposable", "dns/mx", "relay_domain", "public_domain", "whois.registrar", "whois.expiration_date"},
	"vat":    {"valid", "company_name", "company_address"},
	"iban":   {"valid", "bic", "bank_name", "in_sepa_zone"},
}

// fieldChange is one watched field that differs between two answers.
type fieldChange struct {
	Field  string `json:"field"`
	Before any    `json:"before"`
	After  any    `json:"after"`
}

// diffAnswers compares two answers of kind on the watched fields.
func diffAnswers(kind string, before, after map[string]any) []fieldChange {
	out := make([]fieldChange, 0)
	for _, f := range watchedFields[kind] {
		a, b := jsonPath(before, f), jsonPath(after, f)
		if fmt.Sprint(normalizeJSONValue(a)) != fmt.Sprint(normalizeJSONValue(b)) {
			out = append(out, fieldChange{Field: strings.ReplaceAll(f, "/", "."), Before: a, After: b})
		}
	}
	return out
}

// normalizeJSONValue makes strings compare without surrounding spaces or case.
func normalizeJSONValue(v any) any {
	if s, ok := v.(string); ok {
		return strings.ToLower(strings.TrimSpace(s))
	}
	return v
}

// staleChecks returns the newest stored answer of each value of kind whose
// newest answer is older than cutoff, oldest first.
func staleChecks(ctx context.Context, db *store.Store, kind, cutoff string, limit int) ([]storedCheck, error) {
	if db == nil {
		return []storedCheck{}, nil
	}
	rows, err := db.DB().QueryContext(ctx, `SELECT `+checkColumns+` FROM vl_checks c
		WHERE kind = ? AND id = (SELECT id FROM vl_checks d WHERE d.kind = c.kind AND d.input = c.input AND d.options = c.options
			ORDER BY at DESC, id DESC LIMIT 1)
		AND at < ? ORDER BY at ASC LIMIT ?`, kind, cutoff, limit)
	if err != nil {
		return nil, fmt.Errorf("reading local history: %w", err)
	}
	defer rows.Close()
	out := make([]storedCheck, 0)
	for rows.Next() {
		c, err := scanCheck(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

type recheckItem struct {
	Input      string        `json:"input"`
	PreviousAt string        `json:"previous_at"`
	Before     string        `json:"verdict_before"`
	After      string        `json:"verdict_after,omitempty"`
	Changed    bool          `json:"changed"`
	Changes    []fieldChange `json:"changes,omitempty"`
	Credits    int           `json:"credits"`
	Error      string        `json:"error,omitempty"`
}

type recheckView struct {
	Kind          string         `json:"kind"`
	OlderThan     string         `json:"older_than"`
	DryRun        bool           `json:"dry_run,omitempty"`
	Success       bool           `json:"success,omitempty"`
	Action        string         `json:"action,omitempty"`
	Would         string         `json:"would,omitempty"`
	Due           int            `json:"due"`
	Rechecked     int            `json:"rechecked"`
	Changed       int            `json:"changed"`
	Credits       int            `json:"credits"`
	Estimated     int            `json:"estimated_credits"`
	NotRun        int            `json:"not_run,omitempty"`
	StoppedBy     string         `json:"stopped_by,omitempty"`
	Results       []recheckItem  `json:"results"`
	FetchFailures []fetchFailure `json:"fetch_failures,omitempty"`
}

func newNovelRecheckCmd(flags *rootFlags) *cobra.Command {
	var flagKind, flagOlderThan string
	var flagLimit int
	var fo fanOutFlags
	var flagChangedOnly bool

	cmd := &cobra.Command{
		Use:   "recheck",
		Short: "Re-verify stored VAT numbers, IBANs, emails, phones, IPs or domains older than a cutoff and report what changed",
		Long: `Use this command to re-verify values already checked and report what changed
since the last check. Do NOT use this command for values never checked
before; use 'kyb' for VAT/IBAN vendor files or 'batch' for other kinds.

recheck takes the values of --kind whose newest stored answer is older than
--older-than (oldest first, up to --limit), checks them again at the normal
price, and compares the new answer with the previous one on the fields that
matter for that kind (a VAT number that became invalid, a company that
changed name or address, an IP that turned into a VPN exit, a mailbox that
stopped accepting mail). Every change is kept in the local history.
--dry-run lists what is due and what it would cost without calling the API.
With nothing due, it reports zero rechecks.`,
		Example: strings.Trim(`
  veille-pp-cli recheck --kind vat --older-than 30d --dry-run
  veille-pp-cli recheck --kind vat --older-than 30d --changed-only --json
  veille-pp-cli recheck --kind ip --older-than 7d --limit 200 --max-credits 400`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":      "true",
			"pp:data-source":     "live",
			"pp:happy-args":      "--kind=vat;--older-than=30d;--limit=1;--max-credits=1",
			"pp:live-happy-path": "true",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && !hasChangedLocalFlags(cmd) && !flags.dryRun {
				return cmd.Help()
			}
			if len(args) > 0 {
				return usageErr(fmt.Errorf("recheck takes flags, not arguments: --kind and --older-than"))
			}
			if strings.TrimSpace(flagKind) == "" {
				if flags.dryRun {
					return writeDryRun(cmd.OutOrStdout(), flags, "recheck")
				}
				return usageErr(fmt.Errorf("--kind is required: one of %s", strings.Join(kindNames, ", ")))
			}
			kind, err := lookupKind(flagKind)
			if err != nil {
				return err
			}
			cutoff, err := parseSinceFlag("older-than", firstNonEmpty(flagOlderThan, "30d"))
			if err != nil {
				return err
			}
			if flagLimit < 1 {
				return usageErr(fmt.Errorf("--limit must be at least 1"))
			}
			if err := fo.prepare(cmd, flags); err != nil {
				return err
			}
			// Under an MCP host without an explicit --limit, shrink the batch
			// to what the default credit cap can pay for.
			if fo.cap > 0 && !cmd.Flags().Changed("limit") && kind.Credits > 0 {
				flagLimit = max(1, min(flagLimit, fo.cap/kind.Credits))
			}
			db := vlStoreIfPresent(cmd.Context())
			due, err := staleChecks(cmd.Context(), db, kind.Name, cutoff, flagLimit)
			if err != nil {
				return err
			}
			view := recheckView{Kind: kind.Name, OlderThan: firstNonEmpty(flagOlderThan, "30d"), Due: len(due),
				Estimated: len(due) * kind.Credits, Results: make([]recheckItem, 0, len(due))}
			if flags.dryRun {
				// The dry run states its plan even when nothing is due.
				view.DryRun, view.Success, view.Action = true, true, "recheck"
				view.Would = fmt.Sprintf("recheck %d %s values whose newest answer is older than %s, for %d credits; no API call made",
					len(due), kind.Name, view.OlderThan, view.Estimated)
				for _, d := range due {
					view.Results = append(view.Results, recheckItem{Input: d.Input, PreviousAt: d.At, Before: d.Verdict, Credits: kind.Credits})
				}
				return emitRecheck(cmd, flags, view)
			}
			if err := fo.checkEstimate(view.Estimated, fmt.Sprintf("rechecking %d values", len(due))); err != nil {
				return err
			}
			if len(due) == 0 {
				return emitRecheck(cmd, flags, view)
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := workCtx(cmd, flags)
			defer cancel()
			jobs := make([]checkJob, len(due))
			for i, prev := range due {
				jobs[i] = checkJob{Kind: kind.Name, Value: prev.Input, Extra: optionsParams(prev.Options)}
			}
			run := runChecks(ctx, c, jobs, fo.Concurrency, fo.cap, 0, "recheck")
			view.StoppedBy = run.StoppedBy
			for i, prev := range due {
				if !run.answered(i) {
					continue
				}
				r := run.Results[i]
				it := recheckItem{Input: prev.Input, PreviousAt: prev.At, Before: prev.Verdict, After: r.Verdict, Credits: r.Credits, Error: firstNonEmpty(r.Error, r.Skipped)}
				view.Credits += it.Credits
				if !r.OK {
					view.FetchFailures = append(view.FetchFailures, fetchFailure{Input: it.Input, Error: it.Error})
					continue
				}
				var before map[string]any
				_ = json.Unmarshal(prev.Body, &before)
				it.Changes = diffAnswers(kind.Name, before, r.object())
				it.Changed = len(it.Changes) > 0 || prev.Verdict != r.Verdict
				view.Rechecked++
				if it.Changed {
					recordChange(ctx, kind.Name, prev, it.Changes)
					view.Changed++
				}
				if it.Changed || !flagChangedOnly {
					view.Results = append(view.Results, it)
				}
			}
			view.NotRun = run.NotRun
			if err := emitRecheck(cmd, flags, view); err != nil {
				return err
			}
			if err := run.err(); err != nil {
				return err
			}
			if view.Rechecked == 0 && len(view.FetchFailures) > 0 {
				return allFailedErr(view.FetchFailures)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&flagKind, "kind", "", "Kind of value to recheck: "+strings.Join(kindNames, ", "))
	cmd.Flags().StringVar(&flagOlderThan, "older-than", "30d", "Recheck values whose newest answer is older than this (7d, 12h, 2w or a date)")
	cmd.Flags().IntVar(&flagLimit, "limit", 100, "Recheck at most this many values, oldest first")
	addSpendFlags(cmd, &fo, ", which also shrinks the default --limit")
	cmd.Flags().BoolVar(&flagChangedOnly, "changed-only", false, "List only the values whose answer changed")
	return cmd
}

// recordChange stores the differences recheck found in vl_changes.
func recordChange(ctx context.Context, kind string, prev storedCheck, changes []fieldChange) {
	ctx = context.WithoutCancel(ctx)
	db := vlStore(ctx)
	if db == nil {
		return
	}
	cur, ok := latestCheck(ctx, db, kind, prev.Input, prev.Options)
	if !ok || cur.ID == prev.ID {
		return
	}
	raw, _ := json.Marshal(changes)
	if _, err := db.DB().ExecContext(ctx, `INSERT INTO vl_changes (at, kind, input, previous_id, current_id, changes_json) VALUES (?,?,?,?,?,?)`,
		nowTS(), kind, prev.Input, prev.ID, cur.ID, string(raw)); err != nil {
		fmt.Fprintf(os.Stderr, "warning: recording change locally: %v\n", err)
	}
}

func emitRecheck(cmd *cobra.Command, flags *rootFlags, view recheckView) error {
	rows := make([]map[string]any, 0, len(view.Results))
	for _, it := range view.Results {
		parts := make([]string, 0, len(it.Changes))
		for _, ch := range it.Changes {
			parts = append(parts, fmt.Sprintf("%s: %v -> %v", ch.Field, ch.Before, ch.After))
		}
		rows = append(rows, map[string]any{"input": it.Input, "previous_at": it.PreviousAt, "before": it.Before, "after": it.After,
			"changed": it.Changed, "changes": strings.Join(parts, "; "), "error": it.Error})
	}
	empty := fmt.Sprintf("nothing to recheck: no %s answer older than %s in the local history", view.Kind, view.OlderThan)
	if view.DryRun && wantsHumanTable(cmd.OutOrStdout(), flags) && len(rows) > 0 {
		fmt.Fprintf(cmd.ErrOrStderr(), "dry-run: %d values due, %d credits\n", view.Due, view.Estimated)
	}
	return emitResult(cmd, flags, view, rows, []string{"input", "previous_at", "before", "after", "changed", "changes", "error"}, empty)
}
