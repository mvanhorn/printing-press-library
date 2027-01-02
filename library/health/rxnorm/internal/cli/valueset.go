// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/health/rxnorm/internal/cliutil"

	"github.com/spf13/cobra"
)

type valuesetRow struct {
	ClassID        string   `json:"class_id"`
	IngredientID   string   `json:"ingredient_rxcui"`
	IngredientName string   `json:"ingredient_name"`
	RxCUI          string   `json:"rxcui"`
	Name           string   `json:"name"`
	TTY            string   `json:"tty"`
	NDCs           []string `json:"ndcs,omitempty"`
}

type valuesetView struct {
	ClassID        string         `json:"class_id"`
	RelaSource     string         `json:"rela_source"`
	Members        int            `json:"members"`
	ScannedMembers int            `json:"scanned_members"`
	Products       []valuesetRow  `json:"products"`
	FetchFailures  []fetchFailure `json:"fetch_failures,omitempty"`
	Note           string         `json:"note,omitempty"`
}

func newNovelValuesetCmd(flags *rootFlags) *cobra.Command {
	var relaSource, rela, ttys string
	var withNDCs bool
	var maxMembers int
	cmd := &cobra.Command{
		Use:   "valueset <class-id>",
		Short: "Expand a drug class into its clinical and branded products, optionally with NDCs.",
		Long: strings.Trim(`
Reads the class's ingredient members from RxClass, then expands each ingredient
to related products (SCD and SBD by default) and, with --ndcs, their NDCs.
Output is one flat row per product, ready for CSV or JSON value-set authoring.
--max-members bounds how many ingredient members are expanded.`, "\n"),
		Example: strings.Trim(`
  rxnorm-pp-cli valueset N02BA --rela-source ATC --agent
  rxnorm-pp-cli valueset C10AA --rela-source ATC --tty SCD --csv
  rxnorm-pp-cli valueset N0000175589 --rela-source DAILYMED --rela has_epc --ndcs`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "class=N02BA;--rela-source=ATC"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "valueset")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("a class ID argument is required (e.g. N02BA)"))
			}
			if (cliutil.IsAnyHarness() || cliutil.IsDogfoodEnv()) && (maxMembers == 0 || maxMembers > 3) {
				maxMembers = 3
			}
			c, err := rxnavClient(flags)
			if err != nil {
				return err
			}
			params := map[string]string{"classId": args[0], "relaSource": relaSource}
			if rela != "" {
				params["rela"] = rela
			}
			var mem struct {
				Group struct {
					Member []struct {
						Min conceptProps `json:"minConcept"`
					} `json:"drugMember"`
				} `json:"drugMemberGroup"`
			}
			// --timeout bounds each request group (the member list, then each
			// member's expansion), not the whole value set.
			memCtx, memCancel := boundCtx(cmd.Context(), flags)
			err = rxGet(memCtx, c, "/rxclass/classMembers.json", params, &mem)
			memCancel()
			if err != nil {
				return err
			}
			view := valuesetView{ClassID: args[0], RelaSource: relaSource, Members: len(mem.Group.Member), Products: []valuesetRow{}}
			tty := strings.Join(strings.FieldsFunc(ttys, func(r rune) bool { return r == ',' || r == ' ' }), " ")
			if tty == "" {
				return usageErr(fmt.Errorf("--tty must list at least one term type, e.g. SCD,SBD"))
			}
			relatedFailures := 0
			for i, m := range mem.Group.Member {
				if maxMembers > 0 && i >= maxMembers {
					break
				}
				view.ScannedMembers++
				func() {
					ctx, cancel := boundCtx(cmd.Context(), flags)
					defer cancel()
					var rel struct {
						RelatedGroup struct {
							ConceptGroup []struct {
								ConceptProperties []conceptProps `json:"conceptProperties"`
							} `json:"conceptGroup"`
						} `json:"relatedGroup"`
					}
					if err := rxGet(ctx, c, "/rxcui/"+m.Min.RxCUI+"/related.json", map[string]string{"tty": tty}, &rel); err != nil {
						view.FetchFailures = append(view.FetchFailures, fetchFailure{m.Min.RxCUI, "related", err.Error()})
						relatedFailures++
						return
					}
					for _, g := range rel.RelatedGroup.ConceptGroup {
						for _, p := range g.ConceptProperties {
							row := valuesetRow{ClassID: args[0], IngredientID: m.Min.RxCUI, IngredientName: m.Min.Name, RxCUI: p.RxCUI, Name: p.Name, TTY: p.TTY}
							if withNDCs {
								var nd struct {
									G struct {
										L struct {
											NDC []string `json:"ndc"`
										} `json:"ndcList"`
									} `json:"ndcGroup"`
								}
								if err := rxGet(ctx, c, "/rxcui/"+p.RxCUI+"/ndcs.json", nil, &nd); err != nil {
									view.FetchFailures = append(view.FetchFailures, fetchFailure{p.RxCUI, "ndcs", err.Error()})
								} else {
									row.NDCs = nd.G.L.NDC
								}
							}
							view.Products = append(view.Products, row)
						}
					}
				}()
			}
			if view.Members == 0 {
				view.Note = "class has no members for this rela-source; check the class ID with 'rxclass by-id' or try another --rela-source"
			} else if view.ScannedMembers < view.Members {
				view.Note = fmt.Sprintf("expanded %d of %d members; raise --max-members to include the rest", view.ScannedMembers, view.Members)
			}
			if len(view.FetchFailures) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d lookups failed; see fetch_failures\n", len(view.FetchFailures))
			}
			var perr error
			if flags.csv || wantsHumanTable(cmd.OutOrStdout(), flags) {
				// These formats print only the product rows, so surface the
				// partial-expansion note on stderr where it is not lost.
				if view.Note != "" {
					fmt.Fprintf(cmd.ErrOrStderr(), "note: %s\n", view.Note)
				}
				perr = printJSONFiltered(cmd.OutOrStdout(), view.Products, flags)
			} else {
				perr = printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			if perr != nil {
				return perr
			}
			if view.Members == 0 {
				return notFoundErr(fmt.Errorf("class %q has no members for rela-source %s", args[0], relaSource))
			}
			if view.ScannedMembers > 0 && relatedFailures == view.ScannedMembers {
				return apiErr(fmt.Errorf("all %d member expansions failed; see fetch_failures", relatedFailures))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&relaSource, "rela-source", "ATC", "RxClass relation source (ATC, DAILYMED, MEDRT, VA, FDASPL, ...)")
	cmd.Flags().StringVar(&rela, "rela", "", "Relationship, required by some sources (e.g. has_epc for DAILYMED)")
	cmd.Flags().StringVar(&ttys, "tty", "SCD,SBD", "Comma-separated product term types to expand each ingredient into")
	cmd.Flags().BoolVar(&withNDCs, "ndcs", false, "Also list NDCs for each product (one extra request per product)")
	cmd.Flags().IntVar(&maxMembers, "max-members", 10, "Maximum class members to expand (0 for all)")
	return cmd
}
