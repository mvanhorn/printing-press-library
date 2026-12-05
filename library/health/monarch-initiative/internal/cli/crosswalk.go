// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

type crosswalkMatch struct {
	ID            string `json:"id"`
	Label         string `json:"label,omitempty"`
	Predicate     string `json:"predicate"`
	Justification string `json:"justification,omitempty"`
}

type crosswalkRow struct {
	Input     string           `json:"input"`
	Status    string           `json:"status"`
	Truncated bool             `json:"truncated"`
	Matches   []crosswalkMatch `json:"matches"`
}

type sssomMapping struct {
	SubjectID     string `json:"subject_id"`
	SubjectLabel  string `json:"subject_label"`
	PredicateID   string `json:"predicate_id"`
	ObjectID      string `json:"object_id"`
	ObjectLabel   string `json:"object_label"`
	Justification string `json:"mapping_justification"`
}

// crosswalkPrefixAliases maps user spellings to the CURIE prefix Monarch uses.
var crosswalkPrefixAliases = map[string]string{"orpha": "Orphanet", "orphanet": "Orphanet", "omim": "OMIM", "mondo": "MONDO", "umls": "UMLS", "doid": "DOID", "mesh": "MESH", "ncit": "NCIT", "icd10cm": "ICD10CM", "gard": "GARD", "medgen": "MEDGEN", "efo": "EFO", "hp": "HP"}

func normalizeCrosswalkPrefix(p string) string {
	p = strings.TrimSuffix(strings.TrimSpace(p), ":")
	if v, ok := crosswalkPrefixAliases[strings.ToLower(p)]; ok {
		return v
	}
	return p
}

// normalizeCrosswalkInput rewrites ORPHA:558 to Monarch's Orphanet:558.
func normalizeCrosswalkInput(id string) string {
	i := strings.Index(id, ":")
	if i <= 0 {
		return id
	}
	return normalizeCrosswalkPrefix(id[:i]) + id[i:]
}

// classifyCrosswalk folds mappings for input into a row filtered to the target prefix.
func classifyCrosswalk(input, to string, mappings []sssomMapping) crosswalkRow {
	row := crosswalkRow{Input: input, Matches: make([]crosswalkMatch, 0)}
	seen := map[string]int{}
	exact := 0
	for _, m := range mappings {
		other, label := m.ObjectID, m.ObjectLabel
		if m.ObjectID == input {
			other, label = m.SubjectID, m.SubjectLabel
		}
		if other == "" || other == input {
			continue
		}
		if to != "" && !strings.EqualFold(strings.SplitN(other, ":", 2)[0], to) {
			continue
		}
		if i, ok := seen[other]; ok {
			// Prefer an exact match over a broader predicate for the same target.
			if m.PredicateID == "skos:exactMatch" && row.Matches[i].Predicate != "skos:exactMatch" {
				row.Matches[i].Predicate = m.PredicateID
				row.Matches[i].Justification = m.Justification
				exact++
			}
			continue
		}
		seen[other] = len(row.Matches)
		if m.PredicateID == "skos:exactMatch" {
			exact++
		}
		row.Matches = append(row.Matches, crosswalkMatch{ID: other, Label: label, Predicate: m.PredicateID, Justification: m.Justification})
	}
	switch {
	case len(row.Matches) == 0:
		row.Status = "unmapped"
	case exact > 1:
		row.Status = "one-to-many"
	default:
		row.Status = "ok"
	}
	return row
}

func newNovelCrosswalkCmd(flags *rootFlags) *cobra.Command {
	var file, to string

	cmd := &cobra.Command{
		Use:   "crosswalk [id...]",
		Short: "Map a list of MONDO, OMIM, or Orphanet IDs to their equivalents, flagging unmapped and one-to-many IDs.",
		Long: "Look up SSSOM mappings for each input ID and report its counterparts, optionally limited to one target prefix. Each row is flagged ok, unmapped, or one-to-many (more than one exact match).\n\n" +
			"Use this command to map many external IDs at once. Do NOT use it to browse every mapping of a single entity; use 'mappings' instead.",
		Example: strings.Trim(`
  monarch-initiative-pp-cli crosswalk MONDO:0007947 MONDO:0005015 --to OMIM
  monarch-initiative-pp-cli crosswalk OMIM:154700 ORPHA:558 --to MONDO --agent
  monarch-initiative-pp-cli crosswalk --file disease-ids.txt --to MONDO --csv`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "ids=MONDO:0007947,OMIM:154700;--to=MONDO",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) && requiredInputWaived() {
				return writeDryRun(cmd.OutOrStdout(), flags, "crosswalk")
			}
			inputs := splitTerms(args)
			if file != "" {
				f, err := os.Open(filepath.Clean(file)) // #nosec G304 -- --file is a user-chosen local ID list; reading it is the command's purpose
				if err != nil {
					return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("reading --file: %w", err)))
				}
				sc := bufio.NewScanner(f)
				var lines []string
				for sc.Scan() {
					lines = append(lines, sc.Text())
				}
				_ = f.Close()
				if err := sc.Err(); err != nil {
					return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("reading --file: %w", err)))
				}
				inputs = splitTerms(append(inputs, lines...))
			}
			if len(inputs) == 0 {
				_ = cmd.Usage()
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("pass IDs as arguments or with --file")))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "crosswalk")
			}
			target := ""
			if to != "" {
				target = normalizeCrosswalkPrefix(to)
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			rows := make([]crosswalkRow, 0, len(inputs))
			var truncatedInputs []string
			for _, raw := range inputs {
				id := normalizeCrosswalkInput(raw)
				if !looksLikeCURIE(id) {
					rows = append(rows, crosswalkRow{Input: raw, Status: "invalid-id", Matches: make([]crosswalkMatch, 0)})
					continue
				}
				data, err := c.Get(ctx, "/v3/api/mappings", map[string]string{"entity_id": id, "limit": "500"})
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				var page struct {
					Total int            `json:"total"`
					Items []sssomMapping `json:"items"`
				}
				if err := json.Unmarshal(data, &page); err != nil {
					return fmt.Errorf("decoding mappings for %s: %w", id, err)
				}
				row := classifyCrosswalk(id, target, page.Items)
				row.Input = raw
				row.Truncated = page.Total > len(page.Items)
				if row.Truncated {
					truncatedInputs = append(truncatedInputs, raw)
				}
				rows = append(rows, row)
			}
			if len(truncatedInputs) > 0 && (flags.csv || flags.plain || flags.quiet || wantsHumanTable(cmd.OutOrStdout(), flags)) {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: mappings truncated at 500 rows for %s\n", scrub(strings.Join(truncatedInputs, ", ")))
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFilteredKeep(cmd.OutOrStdout(), rows, flags, "truncated")
			}
			out := make([][]string, 0)
			for _, r := range rows {
				if len(r.Matches) == 0 {
					out = append(out, []string{r.Input, r.Status, "", "", ""})
					continue
				}
				for _, m := range r.Matches {
					out = append(out, []string{r.Input, r.Status, m.ID, m.Label, m.Predicate})
				}
			}
			printRows(cmd.OutOrStdout(), []string{"INPUT", "STATUS", "MAPPED_ID", "LABEL", "PREDICATE"}, out)
			return nil
		},
	}
	cmd.Flags().StringVar(&file, "file", "", "Read IDs from a file (one per line, or comma separated)")
	cmd.Flags().StringVar(&to, "to", "", "Only keep mappings to this prefix (MONDO, OMIM, Orphanet/ORPHA, UMLS, DOID, MESH, NCIT, ...)")
	return cmd
}
