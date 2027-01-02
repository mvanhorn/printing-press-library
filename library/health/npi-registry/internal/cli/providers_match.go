// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/health/npi-registry/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/health/npi-registry/internal/npi"
)

type matchView struct {
	Query          map[string]string `json:"query"`
	Ambiguous      bool              `json:"ambiguous"`
	ScannedResults int               `json:"scanned_results"`
	MaxScanPages   int               `json:"max_scan_pages"`
	Candidates     []npi.Candidate   `json:"candidates"`
	Note           string            `json:"note,omitempty"`
}

const matchPageSize = 100

func newNovelProvidersMatchCmd(flags *rootFlags) *cobra.Command {
	var name, first, last, state, zip, credential, taxonomy string
	var limit, maxScanPages int
	var failAmbiguous bool

	cmd := &cobra.Command{
		Use:   "match",
		Short: "Rank individual providers for a name plus partial context (state, zip, credential, specialty)",
		Long: strings.Trim(`
Use this command to turn a name plus partial context into one ranked NPI. Do
NOT use this command to list every provider matching filters; use
'providers search' instead.

Searches the registry by last name (and first name with alias matching, plus
--state when given), then scores each candidate: last name exact 30, first
name exact 20 or prefix/alias 10, practice zip 15, practices in state 10,
credential 10, taxonomy 10, active 5. Output lists the top --limit candidates
with reasons; "ambiguous" is true when the top two scores tie.
--fail-on-ambiguous exits 3 in that case. --max-scan-pages bounds how many
registry pages (100 results each) are scanned; --limit bounds output.`, "\n"),
		Example: strings.Trim(`
  npi-registry-pp-cli providers match --name "Ardalan Enkeshafi" --state MD --agent
  npi-registry-pp-cli providers match --last smith --first john --zip 98101 --credential MD --taxonomy cardio`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "--name=Ardalan Enkeshafi;--state=MD",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "providers match")
			}
			// --first and --last each override only their part of --name.
			if parts := strings.Fields(name); len(parts) > 0 {
				if last == "" {
					last = parts[len(parts)-1]
				}
				if first == "" && len(parts) > 1 {
					first = parts[0]
				}
			}
			if strings.TrimSpace(last) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("--name or --last is required"))
			}
			if limit < 1 || maxScanPages < 1 {
				return usageErr(fmt.Errorf("--limit and --max-scan-pages must be at least 1"))
			}
			if cliutil.IsDogfoodEnv() {
				maxScanPages = 1
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			params := map[string]string{"enumeration_type": "NPI-1", "last_name": last, "first_name": first, "state": state, "limit": itoa(matchPageSize)}
			var all []npi.Provider
			seen := map[string]bool{}
			capHit, registryCap := true, false
			for page := 0; page < maxScanPages; page++ {
				if page*matchPageSize > registryMaxSkip {
					registryCap = true
					break
				}
				params["skip"] = itoa(page * matchPageSize)
				ps, err := searchNPI(ctx, c, params)
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				added := 0
				for _, p := range ps {
					if !seen[p.Number] {
						seen[p.Number] = true
						all = append(all, p)
						added++
					}
				}
				if len(ps) < matchPageSize {
					capHit = false
					break
				}
				if added == 0 {
					registryCap = true
					break
				}
			}
			ranked := npi.Rank(all, npi.MatchQuery{First: first, Last: last, State: state, Zip: zip, Credential: credential, Taxonomy: taxonomy, FirstSearched: strings.TrimSpace(first) != ""})
			view := matchView{
				Query:          map[string]string{"first": first, "last": last, "state": state, "zip": zip, "credential": credential, "taxonomy": taxonomy},
				ScannedResults: len(all),
				MaxScanPages:   maxScanPages,
				Ambiguous:      len(ranked) > 1 && ranked[0].Score == ranked[1].Score,
				Candidates:     ranked,
			}
			if len(view.Candidates) > limit {
				view.Candidates = view.Candidates[:limit]
			}
			switch {
			case capHit && registryCap:
				view.Note = fmt.Sprintf("the registry returns at most ~%d results per search and %d were scanned; narrow with --state or --first", registryMaxSkip+matchPageSize, len(all))
			case len(ranked) == 0 && capHit:
				view.Note = fmt.Sprintf("no candidates in %d scanned results; raise --max-scan-pages", len(all))
			case len(ranked) == 0:
				view.Note = "no registry records match that name; try --first with fewer letters or drop --state"
			case capHit:
				view.Note = fmt.Sprintf("scanned %d results and more exist; add --state or raise --max-scan-pages for a complete ranking", len(all))
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				if view.Note != "" {
					fmt.Fprintln(cmd.ErrOrStderr(), view.Note)
				}
				if view.Ambiguous {
					fmt.Fprintln(cmd.ErrOrStderr(), "ambiguous: the top two candidates tie; add --zip, --credential, or --taxonomy")
				}
				if err := emitRows(cmd, flags, view.Candidates, "No candidates."); err != nil {
					return err
				}
			} else if err := printJSONFiltered(cmd.OutOrStdout(), view, flags); err != nil {
				return err
			}
			if failAmbiguous && view.Ambiguous {
				return notFoundErr(fmt.Errorf("ambiguous match: top two candidates both score %d", ranked[0].Score))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "Full name, e.g. \"John Smith\" (first and last token are used)")
	cmd.Flags().StringVar(&first, "first", "", "First name (overrides --name)")
	cmd.Flags().StringVar(&last, "last", "", "Last name (overrides --name)")
	cmd.Flags().StringVar(&state, "state", "", "Two-letter state; filters the search and scores practice state")
	cmd.Flags().StringVar(&zip, "zip", "", "Practice ZIP code to score against (5 digits)")
	cmd.Flags().StringVar(&credential, "credential", "", "Credential to score against, e.g. MD, DO, NP")
	cmd.Flags().StringVar(&taxonomy, "taxonomy", "", "Specialty text or taxonomy code to score against, e.g. cardio, 207RC0000X")
	cmd.Flags().IntVar(&limit, "limit", 5, "Maximum candidates to return")
	cmd.Flags().IntVar(&maxScanPages, "max-scan-pages", 2, "Maximum registry pages (100 results each) to scan")
	cmd.Flags().BoolVar(&failAmbiguous, "fail-on-ambiguous", false, "Exit 3 when the top two candidates tie")
	return cmd
}
