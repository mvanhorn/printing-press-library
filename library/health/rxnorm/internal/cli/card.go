// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type drugCard struct {
	Input         string         `json:"input"`
	RxCUI         string         `json:"rxcui"`
	Name          string         `json:"name"`
	TTY           string         `json:"tty"`
	MatchMethod   string         `json:"match_method"`
	Ingredients   []conceptProps `json:"ingredients"`
	Brands        []conceptProps `json:"brands"`
	ClinicalDrugs []conceptProps `json:"clinical_drugs"`
	BrandedDrugs  []conceptProps `json:"branded_drugs"`
	Generic       []conceptProps `json:"generic"`
	NDCCount      int            `json:"ndc_count"`
	NDCSample     []string       `json:"ndc_sample"`
	Classes       []drugClass    `json:"classes"`
	Note          string         `json:"note,omitempty"`
	FetchFailures []fetchFailure `json:"fetch_failures,omitempty"`
}

func newNovelCardCmd(flags *rootFlags) *cobra.Command {
	var classTypes string
	var includeCombos bool
	var maxList int
	cmd := &cobra.Command{
		Use:   "card <drug-or-rxcui>",
		Short: "One record with a drug's properties, ingredients, brands, generic, NDC count, and drug classes.",
		Long: strings.Trim(`
Use this command for a full profile of one drug.
Do NOT use this command to match lists of names; use 'resolve' instead.

Input may be a drug name, misspelling, NDC, or a numeric RXCUI. The card joins
properties, related ingredients/brands/clinical and branded drugs, the generic
product, NDCs and RxClass classes (ATC, EPC, MoA and VA by default).
NDCs attach to product concepts (SCD, SBD, packs); ingredient and brand-name
concepts report ndc_count 0, so pass a product name or RXCUI to see NDCs.
Classes reached only through combination products are left out unless
--include-combinations is set.`, "\n"),
		Example: strings.Trim(`
  rxnorm-pp-cli card atorvastatin --agent
  rxnorm-pp-cli card 617314 --select rxcui,name,generic,classes
  rxnorm-pp-cli card lisinopril --class-types ATC1-4,EPC`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "drug=atorvastatin"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "card")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("a drug name, NDC or RXCUI argument is required"))
			}
			input := strings.Join(args, " ")
			c, err := rxnavClient(flags)
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			card := drugCard{Input: input, Ingredients: []conceptProps{}, Brands: []conceptProps{}, ClinicalDrugs: []conceptProps{}, BrandedDrugs: []conceptProps{}, Generic: []conceptProps{}, NDCSample: []string{}, Classes: []drugClass{}}
			if isAllDigits(input) && !looksLikeNDC(input) {
				p, err := fetchProperties(ctx, c, input)
				if err != nil {
					return err
				}
				if p.Name == "" {
					return notFoundErr(fmt.Errorf("RXCUI %s has no active RxNorm properties; if it was retired, run 'rxnorm-pp-cli remap %s'", input, input))
				}
				card.RxCUI, card.Name, card.TTY, card.MatchMethod = p.RxCUI, p.Name, p.TTY, "rxcui"
			} else {
				r := resolveInput(ctx, c, input, true)
				if r.Error != "" {
					return apiErr(fmt.Errorf("resolving %q: %s", input, r.Error))
				}
				if r.RxCUI == "" {
					return notFoundErr(fmt.Errorf("no RxNorm concept matches %q", input))
				}
				if r.Confidence == "low" {
					return notFoundErr(fmt.Errorf("no confident RxNorm match for %q (best guess %s %q, method %s); run 'rxnorm-pp-cli resolve %q' to inspect candidates", input, r.RxCUI, r.Name, r.Method, input))
				}
				card.RxCUI, card.Name, card.TTY, card.MatchMethod = r.RxCUI, r.Name, r.TTY, r.Method
			}
			var rel struct {
				RelatedGroup struct {
					ConceptGroup []struct {
						TTY               string         `json:"tty"`
						ConceptProperties []conceptProps `json:"conceptProperties"`
					} `json:"conceptGroup"`
				} `json:"relatedGroup"`
			}
			if err := rxGet(ctx, c, "/rxcui/"+card.RxCUI+"/related.json", map[string]string{"tty": "IN MIN BN SCD SBD"}, &rel); err != nil {
				card.FetchFailures = append(card.FetchFailures, fetchFailure{card.RxCUI, "related", err.Error()})
			}
			for _, g := range rel.RelatedGroup.ConceptGroup {
				for _, p := range g.ConceptProperties {
					cp := conceptProps{RxCUI: p.RxCUI, Name: p.Name, TTY: p.TTY}
					switch g.TTY {
					case "IN", "MIN":
						card.Ingredients = append(card.Ingredients, cp)
					case "BN":
						card.Brands = append(card.Brands, cp)
					case "SCD":
						card.ClinicalDrugs = append(card.ClinicalDrugs, cp)
					case "SBD":
						card.BrandedDrugs = append(card.BrandedDrugs, cp)
					}
				}
			}
			sortProducts(card.ClinicalDrugs)
			sortProducts(card.BrandedDrugs)
			card.Brands = capList(card.Brands, maxList)
			card.ClinicalDrugs = capList(card.ClinicalDrugs, maxList)
			card.BrandedDrugs = capList(card.BrandedDrugs, maxList)
			if card.TTY == "SBD" || card.TTY == "BPCK" || card.TTY == "SBDF" || card.TTY == "SBDC" {
				var gen struct {
					MinConceptGroup struct {
						MinConcept []conceptProps `json:"minConcept"`
					} `json:"minConceptGroup"`
				}
				if err := rxGet(ctx, c, "/rxcui/"+card.RxCUI+"/generic.json", nil, &gen); err != nil {
					card.FetchFailures = append(card.FetchFailures, fetchFailure{card.RxCUI, "generic", err.Error()})
				} else if gen.MinConceptGroup.MinConcept != nil {
					card.Generic = gen.MinConceptGroup.MinConcept
				}
			}
			var ndcs struct {
				NDCGroup struct {
					NDCList struct {
						NDC []string `json:"ndc"`
					} `json:"ndcList"`
				} `json:"ndcGroup"`
			}
			if err := rxGet(ctx, c, "/rxcui/"+card.RxCUI+"/ndcs.json", nil, &ndcs); err != nil {
				card.FetchFailures = append(card.FetchFailures, fetchFailure{card.RxCUI, "ndcs", err.Error()})
			}
			card.NDCCount = len(ndcs.NDCGroup.NDCList.NDC)
			card.NDCSample = append(card.NDCSample, ndcs.NDCGroup.NDCList.NDC[:min(5, card.NDCCount)]...)
			// Product concepts carry few classes; classify through the ingredient when there is exactly one.
			classRxcui := card.RxCUI
			if card.TTY != "IN" && card.TTY != "MIN" && len(card.Ingredients) == 1 {
				classRxcui = card.Ingredients[0].RxCUI
			}
			classes, err := fetchClasses(ctx, c, classRxcui, parseCSVSet(classTypes, defaultClassTypes), includeCombos)
			if err != nil {
				card.FetchFailures = append(card.FetchFailures, fetchFailure{classRxcui, "classes", err.Error()})
			} else {
				card.Classes = classes
			}
			switch card.TTY {
			case "IN", "MIN", "PIN", "BN":
				card.Note = "NDCs and the generic product attach to product concepts (SCD/SBD); run card on an entry from clinical_drugs or branded_drugs to see them"
			}
			if len(card.FetchFailures) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d of the card's lookups failed; see fetch_failures\n", len(card.FetchFailures))
			}
			return printJSONFiltered(cmd.OutOrStdout(), card, flags)
		},
	}
	cmd.Flags().BoolVar(&includeCombos, "include-combinations", false, "Also report classes that come only from multi-ingredient products")
	cmd.Flags().StringVar(&classTypes, "class-types", "", "Comma-separated RxClass class types to include (default ATC1-4,EPC,MOA,VA; ALL for every type)")
	cmd.Flags().IntVar(&maxList, "max-list", 25, "Maximum brands, clinical drugs and branded drugs to list (0 for no cap)")
	return cmd
}

// sortProducts lists single-ingredient products before combinations, then by name.
func sortProducts(p []conceptProps) {
	sort.SliceStable(p, func(a, b int) bool {
		ca, cb := strings.Contains(p[a].Name, " / "), strings.Contains(p[b].Name, " / ")
		if ca != cb {
			return !ca
		}
		return p[a].Name < p[b].Name
	})
}

func capList(in []conceptProps, n int) []conceptProps {
	if n > 0 && len(in) > n {
		return in[:n]
	}
	return in
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
