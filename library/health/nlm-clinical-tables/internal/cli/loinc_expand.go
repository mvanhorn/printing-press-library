// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/health/nlm-clinical-tables/internal/nlm"
)

var loincNumPattern = regexp.MustCompile(`^\d{1,7}-\d$`)

type loincAnswer struct {
	AnswerStringID string `json:"answer_id"`
	DisplayText    string `json:"text"`
	SequenceNo     any    `json:"sequence,omitempty"`
	Score          any    `json:"score,omitempty"`
}

type loincExpanded struct {
	LoincNum   string        `json:"loinc_num"`
	Text       string        `json:"text"`
	HasAnswers bool          `json:"has_answers"`
	Answers    []loincAnswer `json:"answers"`
	Error      string        `json:"error,omitempty"`
}

func newNovelLoincExpandCmd(flags *rootFlags) *cobra.Command {
	var max int
	cmd := &cobra.Command{
		Use:   "expand <query>",
		Short: "Go from a question phrase or LOINC number to the code plus its answer list in one step.",
		Long: "Find LOINC questions for a phrase (or take a LOINC number) and inline each question's answer list. " +
			"Use this command to go from a question phrase or LOINC number to code plus answer list in one step. " +
			"Do NOT use it for a full form or panel definition; use 'loinc form'.",
		Example: strings.Trim(`
  nlm-clinical-tables-pp-cli loinc expand 45592-3 --agent
  nlm-clinical-tables-pp-cli loinc expand "pain severity" --max 2`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "query=45592-3"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "loinc expand")
			}
			input := strings.TrimSpace(strings.Join(args, " "))
			if input == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("<terms> or <LOINC_NUM> is required"))
			}
			if max < 1 || max > 50 {
				return usageErr(fmt.Errorf("--max must be between 1 and 50"))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			t, _ := nlm.Lookup("loinc")
			var items []nlm.Item
			if loincNumPattern.MatchString(input) {
				item, _, err := nlmExact(ctx, c, t, input)
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				if item != nil {
					items = []nlm.Item{item}
				}
			} else {
				res, err := nlmSearch(ctx, c, t, map[string]string{"terms": input, "type": "question", "maxList": itoa(max)})
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				items = res.Items
			}
			out := make([]loincExpanded, 0, len(items))
			failed := 0
			for _, it := range items {
				row := loincExpanded{LoincNum: it.Code(), Text: it.Name(t), Answers: make([]loincAnswer, 0)}
				data, err := c.Get(ctx, "/loinc_answers", map[string]string{"loinc_num": row.LoincNum})
				if err != nil {
					row.Error = err.Error()
				} else {
					var raw []struct {
						AnswerStringID string `json:"AnswerStringID"`
						DisplayText    string `json:"DisplayText"`
						SequenceNo     any    `json:"SequenceNo"`
						Score          any    `json:"Score"`
					}
					if err := json.Unmarshal(data, &raw); err != nil {
						row.Error = "decoding answer list: " + err.Error()
					} else {
						for _, a := range raw {
							row.Answers = append(row.Answers, loincAnswer{AnswerStringID: a.AnswerStringID, DisplayText: a.DisplayText, SequenceNo: a.SequenceNo, Score: a.Score})
						}
					}
				}
				row.HasAnswers = len(row.Answers) > 0
				if row.Error != "" {
					failed++
				}
				out = append(out, row)
			}
			answersErr := func() error {
				if failed == 0 {
					return nil
				}
				return apiErr(fmt.Errorf("answer list lookup failed for %d of %d questions (see error fields); results are incomplete", failed, len(out)))
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				if err := printJSONFilteredKeep(cmd.OutOrStdout(), out, flags, "error"); err != nil {
					return err
				}
				return answersErr()
			}
			if len(out) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "No matching LOINC questions found.")
				return nil
			}
			for _, r := range out {
				fmt.Fprintf(cmd.OutOrStdout(), "%s  %s\n", r.LoincNum, r.Text)
				switch {
				case r.Error != "":
					fmt.Fprintf(cmd.OutOrStdout(), "    (answer lookup failed: %s)\n", r.Error)
				case !r.HasAnswers:
					fmt.Fprintln(cmd.OutOrStdout(), "    (no answer list)")
				}
				for _, a := range r.Answers {
					fmt.Fprintf(cmd.OutOrStdout(), "    %-10s %s\n", a.AnswerStringID, a.DisplayText)
				}
			}
			return answersErr()
		},
	}
	cmd.Flags().IntVar(&max, "max", 3, "Maximum questions to expand when searching by phrase (1-50)")
	return cmd
}
