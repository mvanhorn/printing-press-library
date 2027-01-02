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

type officialRow struct {
	OrgNPI        string `json:"org_npi"`
	Organization  string `json:"organization"`
	Status        string `json:"status"`
	Official      string `json:"official"`
	OfficialTitle string `json:"official_title,omitempty"`
	OfficialPhone string `json:"official_phone,omitempty"`
	City          string `json:"city,omitempty"`
	State         string `json:"state,omitempty"`
	LastUpdated   string `json:"last_updated,omitempty"`
}

const officialsPageSize = 100

func newNovelOfficialsFindCmd(flags *rootFlags) *cobra.Command {
	var flagFirst, flagLast, flagState string
	var exact bool
	var maxScanPages int

	cmd := &cobra.Command{
		Use:   "find",
		Short: "Find organizations (NPI-2) by the person listed as their authorized official",
		Long: strings.Trim(`
Use this command to find organizations by the person who is their authorized
official. Do NOT use this command to find organizations by organization name;
use 'providers search --organization-name' instead.

Searches NPI-2 records with name_purpose=AO and the official's first and last
name (trailing * wildcards allowed after 2 characters), optionally within a
state, pages up to --max-scan-pages (100 results each), dedupes by
organization NPI, and lists organization, status, official title, and phone.
First-name alias matching (Robert also matches Bob) is on unless --exact.`, "\n"),
		Example: strings.Trim(`
  npi-registry-pp-cli officials find --first Aaron --last Parker --state WA --agent
  npi-registry-pp-cli officials find --last Parker --first Aa* --exact`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "--first=Aaron;--last=Parker;--state=WA",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "officials find")
			}
			if strings.TrimSpace(flagLast) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("--last is required (the authorized official's last name)"))
			}
			if maxScanPages < 1 {
				return usageErr(fmt.Errorf("--max-scan-pages must be at least 1"))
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
			params := map[string]string{
				"enumeration_type": "NPI-2", "name_purpose": "AO",
				"first_name": flagFirst, "last_name": flagLast, "state": flagState,
				"limit": itoa(officialsPageSize),
			}
			if exact {
				params["use_first_name_alias"] = "False"
			}
			rows := make([]officialRow, 0)
			seen := map[string]bool{}
			scanned := 0
			for page := 0; page < maxScanPages; page++ {
				if page*officialsPageSize > registryMaxSkip {
					fmt.Fprintf(cmd.ErrOrStderr(), "the registry returns at most ~%d results per search; narrow with --state or --first\n", registryMaxSkip+officialsPageSize)
					break
				}
				params["skip"] = itoa(page * officialsPageSize)
				ps, err := searchNPI(ctx, c, params)
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				added := 0
				for _, p := range ps {
					if seen[p.Number] {
						continue
					}
					seen[p.Number] = true
					added++
					scanned++
					s := npi.Summarize(p)
					rows = append(rows, officialRow{
						OrgNPI: p.Number, Organization: s.Name, Status: s.Status,
						Official:      strings.TrimSpace(p.Basic.AuthorizedOfficialFirstName + " " + p.Basic.AuthorizedOfficialLastName),
						OfficialTitle: p.Basic.AuthorizedOfficialTitle, OfficialPhone: p.Basic.AuthorizedOfficialPhone,
						City: s.City, State: s.State, LastUpdated: s.LastUpdated,
					})
				}
				if len(ps) < officialsPageSize {
					break
				}
				if added == 0 {
					fmt.Fprintf(cmd.ErrOrStderr(), "the registry returns at most ~%d results per search; narrow with --state or --first\n", registryMaxSkip+officialsPageSize)
					break
				}
				if page == maxScanPages-1 {
					fmt.Fprintf(cmd.ErrOrStderr(), "scanned %d results and more exist; raise --max-scan-pages or add --state\n", scanned)
				}
			}
			return emitRows(cmd, flags, rows, "No organizations list that person as authorized official.")
		},
	}
	cmd.Flags().StringVar(&flagFirst, "first", "", "Authorized official's first name (trailing * allowed after 2 characters)")
	cmd.Flags().StringVar(&flagLast, "last", "", "Authorized official's last name (required; trailing * allowed after 2 characters)")
	cmd.Flags().StringVar(&flagState, "state", "", "Two-letter state of the organization's address")
	cmd.Flags().BoolVar(&exact, "exact", false, "Disable first-name alias matching")
	cmd.Flags().IntVar(&maxScanPages, "max-scan-pages", 3, "Maximum registry pages (100 results each) to scan")
	return cmd
}
