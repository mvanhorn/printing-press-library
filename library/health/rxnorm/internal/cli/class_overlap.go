// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type overlapDrug struct {
	Input string `json:"input"`
	RxCUI string `json:"rxcui"`
	Name  string `json:"name"`
}

type overlapClass struct {
	drugClass
	Drugs []string `json:"drugs"`
}

type overlapView struct {
	Drugs         []overlapDrug  `json:"drugs"`
	Overlaps      []overlapClass `json:"overlaps"`
	FetchFailures []fetchFailure `json:"fetch_failures,omitempty"`
	Note          string         `json:"note,omitempty"`
}

func newNovelClassOverlapCmd(flags *rootFlags) *cobra.Command {
	var classTypes string
	var includeCombos bool
	cmd := &cobra.Command{
		Use:   "class-overlap <drug> <drug> [drug...]",
		Short: "Show drug classes shared by two or more drugs in a medication list.",
		Long: strings.Trim(`
Resolves each drug to an RXCUI, looks up its RxClass classes, and lists every
class (ATC, EPC, MoA and VA by default) that two or more drugs share. This is a
mechanical terminology check, not clinical advice about duplication.`, "\n"),
		Example: strings.Trim(`
  rxnorm-pp-cli class-overlap lisinopril benazepril metoprolol --agent
  rxnorm-pp-cli class-overlap atorvastatin simvastatin --class-types EPC`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "drug1=lisinopril;drug2=benazepril"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "class-overlap")
			}
			if len(args) < 2 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("provide at least two drugs to compare"))
			}
			c, err := rxnavClient(flags)
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			types := parseCSVSet(classTypes, defaultClassTypes)
			view := overlapView{Drugs: []overlapDrug{}, Overlaps: []overlapClass{}}
			byKey := map[string]*overlapClass{}
			seenRx := map[string]bool{}
			for _, in := range args {
				r := resolveInput(ctx, c, in, true)
				if r.RxCUI == "" {
					msg := r.Error
					if msg == "" {
						msg = "no RxNorm match"
					}
					view.FetchFailures = append(view.FetchFailures, fetchFailure{in, "resolve", msg})
					continue
				}
				if seenRx[r.RxCUI] {
					view.FetchFailures = append(view.FetchFailures, fetchFailure{in, "resolve", "duplicate of an earlier drug (RXCUI " + r.RxCUI + "); skipped"})
					continue
				}
				seenRx[r.RxCUI] = true
				view.Drugs = append(view.Drugs, overlapDrug{in, r.RxCUI, r.Name})
				classRx := r.RxCUI
				if r.TTY != "IN" && r.TTY != "MIN" {
					if ing := singleIngredient(ctx, c, r.RxCUI); ing != "" {
						classRx = ing
					}
				}
				classes, err := fetchClasses(ctx, c, classRx, types, includeCombos)
				if err != nil {
					view.FetchFailures = append(view.FetchFailures, fetchFailure{in, "classes", err.Error()})
					continue
				}
				for _, cl := range classes {
					k := cl.ClassType + "|" + cl.ClassID
					if byKey[k] == nil {
						byKey[k] = &overlapClass{drugClass: cl}
					}
					byKey[k].Drugs = append(byKey[k].Drugs, r.Name)
				}
			}
			for _, oc := range byKey {
				if len(oc.Drugs) >= 2 {
					view.Overlaps = append(view.Overlaps, *oc)
				}
			}
			sort.Slice(view.Overlaps, func(a, b int) bool {
				if len(view.Overlaps[a].Drugs) != len(view.Overlaps[b].Drugs) {
					return len(view.Overlaps[a].Drugs) > len(view.Overlaps[b].Drugs)
				}
				return view.Overlaps[a].ClassID < view.Overlaps[b].ClassID
			})
			if len(view.FetchFailures) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d lookups failed or were skipped; see fetch_failures\n", len(view.FetchFailures))
			}
			if len(view.Overlaps) == 0 {
				view.Note = "no shared classes among the resolved drugs for the selected class types"
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				t := make([][]string, 0, len(view.Overlaps))
				for _, o := range view.Overlaps {
					t = append(t, []string{o.ClassID, o.ClassName, o.ClassType, strings.Join(o.Drugs, ", ")})
				}
				if len(t) == 0 {
					fmt.Fprintln(cmd.OutOrStdout(), view.Note)
					return nil
				}
				return flags.printTable(cmd, []string{"CLASS", "NAME", "TYPE", "DRUGS"}, t)
			}
			return printJSONFiltered(cmd.OutOrStdout(), view, flags)
		},
	}
	cmd.Flags().BoolVar(&includeCombos, "include-combinations", false, "Also report classes that come only from multi-ingredient products")
	cmd.Flags().StringVar(&classTypes, "class-types", "", "Comma-separated RxClass class types to compare (default ATC1-4,EPC,MOA,VA; ALL for every type)")
	return cmd
}
