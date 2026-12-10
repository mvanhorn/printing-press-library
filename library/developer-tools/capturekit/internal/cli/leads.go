// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source local

package cli

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/capturekit/internal/store"
)

type leadRow struct {
	Kind       string   `json:"kind"` // email or phone
	Value      string   `json:"value"`
	Domain     string   `json:"domain"`
	URL        string   `json:"url"`
	Domains    []string `json:"domains"`
	Categories string   `json:"categories"`
	Summary    string   `json:"summary,omitempty"`
	AnalyzedAt string   `json:"analyzed_at"`
}

type missingRow struct {
	Input string `json:"input"`
	Host  string `json:"host"`
}

// leadKey folds an email to lowercase and a phone to its digits (with +).
func leadKey(kind, v string) string {
	v = strings.TrimSpace(v)
	if kind == "email" {
		return "email:" + strings.ToLower(strings.TrimPrefix(v, "mailto:"))
	}
	var b strings.Builder
	for i, r := range v {
		if (r >= '0' && r <= '9') || (r == '+' && i == 0) {
			b.WriteRune(r)
		}
	}
	return "phone:" + b.String()
}

// flattenLeads turns analyze documents (newest first) into one row per
// distinct email or phone, keeping the newest sighting and every domain.
func flattenLeads(docs []docRow, kindFilter string) []leadRow {
	out := make([]leadRow, 0)
	index := map[string]int{}
	seenURL := map[string]bool{}
	for _, d := range docs {
		if seenURL[d.URL] {
			continue // only the newest analysis of each URL
		}
		seenURL[d.URL] = true
		m, err := decodeObject(d.Body)
		if err != nil {
			continue
		}
		cats := strings.Join(stringsAt(m, "data.categories"), "; ")
		summary := stringAt(m, "data.summary")
		add := func(kind string, vals []string) {
			if kindFilter != "" && kindFilter != kind {
				return
			}
			for _, v := range vals {
				v = strings.TrimSpace(strings.TrimPrefix(v, "mailto:"))
				k := leadKey(kind, v)
				if v == "" || k == kind+":" {
					continue
				}
				if i, ok := index[k]; ok {
					found := false
					for _, dom := range out[i].Domains {
						found = found || dom == d.Host
					}
					if !found {
						out[i].Domains = append(out[i].Domains, d.Host)
					}
					continue
				}
				index[k] = len(out)
				out = append(out, leadRow{Kind: kind, Value: v, Domain: d.Host, URL: d.URL, Domains: []string{d.Host},
					Categories: cats, Summary: truncate(summary, 160), AnalyzedAt: d.At})
			}
		}
		add("email", stringsAt(m, "data.emails"))
		add("phone", stringsAt(m, "data.phoneNumbers"))
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Domain != out[j].Domain {
			return out[i].Domain < out[j].Domain
		}
		return out[i].Kind < out[j].Kind
	})
	return out
}

// loadAnalyzeDocs reads analyze documents, newest first (drained before use).
func loadAnalyzeDocs(ctx context.Context, db *store.Store, domain, since string) ([]docRow, error) {
	q := `SELECT ` + docCols + ` FROM ck_documents WHERE kind = 'analyze' AND at >= ?`
	args := []any{since}
	if domain != "" {
		q += ` AND (host = ? OR host LIKE ?)`
		args = append(args, domain, "%."+domain)
	}
	q += ` ORDER BY at DESC, id DESC`
	rows, err := db.DB().QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	return scanDocs(rows)
}

func newNovelLeadsCmd(flags *rootFlags) *cobra.Command {
	var flagDomain, flagSince, flagMissing, flagKind string
	var flagLimit int

	cmd := &cobra.Command{
		Use:   "leads",
		Short: "Export emails and phone numbers from stored AI page analyses as one deduplicated row per contact (local only).",
		Long: `Read the analyze answers stored locally (from analyze, batch analyze or
finished async jobs) and flatten their emails and phone numbers into one row
per distinct contact, with the domain, page, categories and analysis date.
Only the newest analysis of each page counts. --missing reads a list of
URLs or domains and prints the ones not analyzed yet, to feed into
'batch analyze'. No API call, no credit.

Use this command to export contact signals (emails, phone numbers) and
categories from pages already analyzed, one row per contact. Do NOT use this
command to analyze a new URL; use 'analyze' or 'batch' instead. Do NOT use
it to browse what was fetched for a site; use 'history' instead.`,
		Example: strings.Trim(`
  capturekit-pp-cli leads --since 30d --csv
  capturekit-pp-cli leads --domain capturekit.dev --kind email --json
  capturekit-pp-cli leads --missing prospects.txt --json`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "local",
			"mcp:read-flags": "missing",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "leads")
			}
			if len(args) > 0 {
				return usageErr(fmt.Errorf("leads takes no arguments; filter with --domain"))
			}
			since, err := parseSinceFlag("since", flagSince)
			if err != nil {
				return err
			}
			kind := strings.ToLower(strings.TrimSpace(flagKind))
			if kind != "" && kind != "email" && kind != "phone" {
				return usageErr(fmt.Errorf("--kind must be email or phone"))
			}
			domain := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(flagDomain)), "www.")
			if strings.Contains(domain, "/") {
				domain = hostOf(domain)
			}
			var inputs []string
			if flagMissing != "" {
				if inputs, err = readURLInputs(cmd, nil, flagMissing); err != nil {
					return err
				}
			}
			ctx, cancel := workCtx(cmd, flags)
			defer cancel()
			docs := make([]docRow, 0)
			if db := ckStoreIfPresent(ctx); db != nil {
				if docs, err = loadAnalyzeDocs(ctx, db, domain, since); err != nil {
					return fmt.Errorf("reading local analyses: %w", err)
				}
			} else {
				fmt.Fprintf(cmd.ErrOrStderr(), "no local history at %s yet; run 'capturekit-pp-cli analyze --url <page>' or 'batch analyze' first\n", ckDBPath())
			}
			if flagMissing != "" {
				analyzedHosts := map[string]bool{}
				for _, d := range docs {
					analyzedHosts[d.Host] = true
				}
				missing := make([]missingRow, 0)
				for _, in := range inputs {
					h := hostOf(in)
					if h != "" && !analyzedHosts[h] {
						missing = append(missing, missingRow{Input: in, Host: h})
					}
				}
				rows := make([]map[string]any, 0, len(missing))
				for _, m := range missing {
					rows = append(rows, map[string]any{"input": m.Input, "host": m.Host})
				}
				if csvHeaderOnly(cmd, flags, len(missing), "host", "input") {
					return nil
				}
				return emitResult(cmd, flags, missing, rows, "every input already has an analysis")
			}
			leads := flattenLeads(docs, kind)
			if flagLimit > 0 && len(leads) > flagLimit {
				leads = leads[:flagLimit]
			}
			rows := make([]map[string]any, 0, len(leads))
			for _, l := range leads {
				rows = append(rows, map[string]any{"kind": l.Kind, "value": l.Value, "domain": l.Domain,
					"categories": truncate(l.Categories, 40), "analyzed_at": l.AnalyzedAt})
			}
			if csvHeaderOnly(cmd, flags, len(leads), "analyzed_at", "categories", "domain", "domains", "kind", "url", "value") {
				return nil
			}
			return emitResult(cmd, flags, leads, rows, "no emails or phone numbers in the stored analyses")
		},
	}
	cmd.Flags().StringVar(&flagDomain, "domain", "", "Only analyses of this domain (and its subdomains)")
	cmd.Flags().StringVar(&flagSince, "since", "", "Only analyses this recent: 30d, 2w, 12h or a date")
	cmd.Flags().StringVar(&flagKind, "kind", "", "Only email or phone rows")
	cmd.Flags().StringVar(&flagMissing, "missing", "", "File of URLs or domains: print those with no stored analysis instead")
	cmd.Flags().IntVar(&flagLimit, "limit", 0, "Maximum rows (0 = all)")
	return cmd
}
