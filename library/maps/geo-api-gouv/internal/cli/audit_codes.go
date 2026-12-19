// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source local

package cli

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/maps/geo-api-gouv/internal/store"
)

var inseeCodeRe = regexp.MustCompile(`^([0-9]{5}|2[ABab][0-9]{3})$`)

type auditCodeRow struct {
	Code        string `json:"code"`
	Status      string `json:"status"`
	Nom         string `json:"nom,omitempty"`
	Type        string `json:"type,omitempty"`
	CurrentCode string `json:"current_code,omitempty"`
	CurrentNom  string `json:"current_nom,omitempty"`
}

type auditSummary struct {
	Current int `json:"current"`
	Merged  int `json:"merged"`
	Unknown int `json:"unknown"`
	// Unverified counts codes that could not be checked offline because the
	// local mirror is missing or incomplete, so the summary always adds up to
	// the input size.
	Unverified int `json:"unverified"`
}

type auditMissing struct {
	Code       string `json:"code"`
	Nom        string `json:"nom"`
	Population int64  `json:"population"`
}

type auditResult struct {
	Codes   []auditCodeRow `json:"codes"`
	Summary auditSummary   `json:"summary"`
	Missing []auditMissing `json:"missing,omitempty"`
	Note    string         `json:"note,omitempty"`
}

type auditFormer struct {
	Nom      string `json:"nom"`
	Code     string `json:"code"`
	Type     string `json:"type"`
	ChefLieu string `json:"chefLieu"`
}

// classifyInseeCodes labels each input code as current, merged (with the
// commune it now belongs to), unknown, or unverified. A code absent from both
// tables is only "unknown" when both mirrors completed a full sync
// (mirrorComplete); otherwise its absence proves nothing and it is
// "unverified".
func classifyInseeCodes(codes []string, current map[string]geoCommune, former map[string]auditFormer, mirrorComplete bool) auditResult {
	res := auditResult{Codes: make([]auditCodeRow, 0, len(codes))}
	for _, code := range codes {
		row := auditCodeRow{Code: code}
		if c, ok := current[code]; ok {
			row.Status, row.Nom = "current", c.Nom
			res.Summary.Current++
		} else if f, ok := former[code]; ok {
			row.Status, row.Nom, row.Type, row.CurrentCode = "merged", f.Nom, f.Type, f.ChefLieu
			if parent, ok := current[f.ChefLieu]; ok {
				row.CurrentNom = parent.Nom
			}
			res.Summary.Merged++
		} else if mirrorComplete {
			row.Status = "unknown"
			res.Summary.Unknown++
		} else {
			row.Status = "unverified"
			res.Summary.Unverified++
		}
		res.Codes = append(res.Codes, row)
	}
	return res
}

func loadFormerCommunes(ctx context.Context, db *store.Store) (map[string]auditFormer, error) {
	rows, err := db.DB().QueryContext(ctx, `SELECT data FROM resources WHERE resource_type = 'communes-associees-deleguees'`)
	if err != nil {
		return nil, fmt.Errorf("query communes associées/déléguées: %w", err)
	}
	out := map[string]auditFormer{}
	for rows.Next() {
		var raw sql.NullString
		if err := rows.Scan(&raw); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("scan row: %w", err)
		}
		var f auditFormer
		if json.Unmarshal([]byte(raw.String), &f) == nil && f.Code != "" {
			out[f.Code] = f
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, fmt.Errorf("iterate rows: %w", err)
	}
	return out, rows.Close()
}

func newNovelAuditCodesCmd(flags *rootFlags) *cobra.Command {
	var dept, dbPath string
	var fromStdin bool
	cmd := &cobra.Command{
		Use:   "audit-codes [insee-code...]",
		Short: "Classify a list of INSEE codes as current, merged into a commune nouvelle, or unknown",
		Long: strings.Trim(`
Audit INSEE commune codes against the local mirror. Codes of communes that were
merged into a commune nouvelle return 404 from API Géo; audit-codes finds them
in the communes associées/déléguées table and names the commune they belong to
now. With --dept it also lists current communes of that département that are
missing from your list. Run 'sync --resources communes,communes-associees-deleguees' first.

Use this command to check a list of INSEE codes for merged, obsolete or missing communes.
Do NOT use it for free-text names; use 'resolve' instead.`, "\n"),
		Example: strings.Trim(`
  geo-api-gouv-pp-cli audit-codes 01120 75056 --agent
  cut -d, -f1 results.csv | geo-api-gouv-pp-cli audit-codes --stdin --dept 35 --json`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "local", "pp:happy-args": "code=01120"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "audit-codes")
			}
			codes := append([]string{}, args...)
			if fromStdin {
				lines, err := readStdinLines(cmd)
				if err != nil {
					return fmt.Errorf("reading stdin: %w", err)
				}
				codes = append(codes, lines...)
			}
			if err := normalizeScopeFlags(&dept, nil); err != nil {
				return err
			}
			if len(codes) == 0 && dept == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("pass INSEE codes as arguments, via --stdin, or --dept to list a département"))
			}
			for i, c := range codes {
				c = strings.ToUpper(strings.TrimSpace(c))
				if !inseeCodeRe.MatchString(c) {
					return usageErr(fmt.Errorf("invalid INSEE code %q: expected 5 characters like 75056 or 2A004", c))
				}
				codes[i] = c
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			db, err := openGeoStore(ctx, cmd, dbPath, "communes,communes-associees-deleguees")
			if err != nil {
				return err
			}
			if db == nil {
				// No mirror yet: echo every input code as unverified instead of
				// dropping it, so callers can tell "not checked" from "unknown".
				pending := auditResult{Codes: make([]auditCodeRow, 0, len(codes))}
				for _, c := range codes {
					pending.Codes = append(pending.Codes, auditCodeRow{Code: c, Status: "unverified"})
				}
				pending.Summary.Unverified = len(pending.Codes)
				return printJSONOrEmpty(cmd, flags, pending)
			}
			defer db.Close()
			for _, r := range []string{"communes", "communes-associees-deleguees"} {
				if !hintIfUnsynced(cmd, db, r) {
					hintIfStale(cmd, db, r, flags.maxAge)
				}
			}
			all, err := loadLocalCommunes(ctx, db, "", "", "")
			if err != nil {
				return err
			}
			former, err := loadFormerCommunes(ctx, db)
			if err != nil {
				return err
			}
			current := make(map[string]geoCommune, len(all))
			for _, c := range all {
				current[c.Code] = c
			}
			communesDone, err := geoMirrorComplete(ctx, db, "communes")
			if err != nil {
				return err
			}
			formerDone, err := geoMirrorComplete(ctx, db, "communes-associees-deleguees")
			if err != nil {
				return err
			}
			res := classifyInseeCodes(codes, current, former, communesDone && formerDone)
			if !communesDone || !formerDone {
				res.Note = "local mirror incomplete: codes not found locally are reported as unverified; run 'sync --resources communes,communes-associees-deleguees' for a full audit"
			}
			if dept != "" && !communesDone {
				res.Note = strings.TrimSpace(res.Note + "; --dept missing list needs a complete communes sync")
			} else if dept != "" {
				seen := make(map[string]bool, len(codes))
				for _, row := range res.Codes {
					seen[row.Code] = true
					if row.CurrentCode != "" {
						seen[row.CurrentCode] = true
					}
				}
				res.Missing = make([]auditMissing, 0)
				for _, c := range all {
					if c.CodeDepartement == dept && !seen[c.Code] {
						res.Missing = append(res.Missing, auditMissing{Code: c.Code, Nom: c.Nom, Population: c.Population})
					}
				}
				sort.Slice(res.Missing, func(i, j int) bool { return res.Missing[i].Code < res.Missing[j].Code })
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFilteredKeep(cmd.OutOrStdout(), res, flags, "codes", "summary", "missing", "note", "code", "status", "current_code", "current_nom")
			}
			for _, r := range res.Codes {
				switch r.Status {
				case "merged":
					fmt.Fprintf(cmd.OutOrStdout(), "%s\tmerged\t%s (%s) -> %s %s\n", r.Code, r.Nom, r.Type, r.CurrentCode, r.CurrentNom)
				default:
					fmt.Fprintf(cmd.OutOrStdout(), "%s\t%s\t%s\n", r.Code, r.Status, r.Nom)
				}
			}
			fmt.Fprintf(cmd.OutOrStdout(), "current %d, merged %d, unknown %d, unverified %d\n", res.Summary.Current, res.Summary.Merged, res.Summary.Unknown, res.Summary.Unverified)
			if res.Note != "" {
				fmt.Fprintln(cmd.OutOrStdout(), "note: "+res.Note)
			}
			if res.Missing != nil {
				fmt.Fprintf(cmd.OutOrStdout(), "%d current communes of département %s missing from the list\n", len(res.Missing), dept)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&dept, "dept", "", "Also list current communes of this département missing from the input")
	cmd.Flags().BoolVar(&fromStdin, "stdin", false, "Read one INSEE code per line from stdin")
	cmd.Flags().StringVar(&dbPath, "db", "", "SQLite database path (default: resolved data directory data.db)")
	return cmd
}
