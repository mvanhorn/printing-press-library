// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type federationDomainState struct {
	Domain   string   `json:"domain"`
	States   []string `json:"states"`
	Software string   `json:"software,omitempty"`
	Version  string   `json:"version,omitempty"`
	Updated  string   `json:"updated,omitempty"`
}

type federationSummaryView struct {
	Instance        string                 `json:"instance"`
	Linked          int                    `json:"linked"`
	Allowed         int                    `json:"allowed"`
	Blocked         int                    `json:"blocked"`
	LinkedSoftware  []countEntry           `json:"linked_by_software"`
	LemmyVersions   []countEntry           `json:"lemmy_versions"`
	BlockedSoftware []countEntry           `json:"blocked_by_software"`
	Domain          *federationDomainState `json:"domain,omitempty"`
}

func newNovelFederationSummaryCmd(flags *rootFlags) *cobra.Command {
	var flagDomain string
	var flagTop int

	cmd := &cobra.Command{
		Use:   "summary",
		Short: "See how many instances this server links, allows and blocks, broken down by software and version.",
		Long: strings.Trim(`
Download the instance's federation list once and roll it up: how many
instances are linked, allowed and blocked, which server software the linked
instances run, and which Lemmy versions are most common. With --domain, also
report whether one domain is linked, allowed or blocked.

Use this command for counts and rollups of this instance's federation.
Do NOT use it to list every federated instance; use 'federation' instead.`, "\n"),
		Example: strings.Trim(`
  lemmy-pp-cli federation summary --agent
  lemmy-pp-cli federation summary --domain lemmy.ml`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "--domain=lemmy.ml",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "federation summary")
			}
			if flagTop < 0 {
				return usageErr(fmt.Errorf("--top must be >= 0"))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			resp, err := lemmyGet(cmd.Context(), c, "/federated_instances", nil)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			fed := jmap(resp, "federated_instances")
			if fed == nil {
				return notFoundErr(fmt.Errorf("instance returned no federated_instances object (federation may be disabled)"))
			}
			linked, allowed, blocked := jarr(fed, "linked"), jarr(fed, "allowed"), jarr(fed, "blocked")
			view := federationSummaryView{
				Instance: c.RequestBaseURL(),
				Linked:   len(linked),
				Allowed:  len(allowed),
				Blocked:  len(blocked),
			}
			soft := func(list []map[string]any) map[string]int {
				m := map[string]int{}
				for _, inst := range list {
					s := strings.ToLower(jstr(inst, "software"))
					if s == "" {
						s = "unknown"
					}
					m[s]++
				}
				return m
			}
			versions := map[string]int{}
			for _, inst := range linked {
				if strings.EqualFold(jstr(inst, "software"), "lemmy") {
					v := jstr(inst, "version")
					if v == "" {
						v = "unknown"
					}
					versions[v]++
				}
			}
			view.LinkedSoftware = topN(sortedCounts(soft(linked)), flagTop)
			view.BlockedSoftware = topN(sortedCounts(soft(blocked)), flagTop)
			view.LemmyVersions = topN(sortedCounts(versions), flagTop)

			if d := strings.ToLower(strings.TrimSpace(flagDomain)); d != "" {
				state := &federationDomainState{Domain: d, States: []string{}}
				for name, list := range map[string][]map[string]any{"linked": linked, "allowed": allowed, "blocked": blocked} {
					for _, inst := range list {
						if strings.EqualFold(jstr(inst, "domain"), d) {
							state.States = append(state.States, name)
							if state.Software == "" {
								state.Software = jstr(inst, "software")
								state.Version = jstr(inst, "version")
								state.Updated = jstr(inst, "updated")
							}
						}
					}
				}
				sort.Strings(state.States)
				if len(state.States) == 0 {
					state.States = append(state.States, "unknown")
				}
				view.Domain = state
			}

			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				w := cmd.OutOrStdout()
				fmt.Fprintf(w, "%s: %d linked, %d allowed, %d blocked\n\n", view.Instance, view.Linked, view.Allowed, view.Blocked)
				fmt.Fprintln(w, "Linked instances by software:")
				for _, e := range view.LinkedSoftware {
					fmt.Fprintf(w, "  %-14s %d\n", e.Name, e.Count)
				}
				if len(view.BlockedSoftware) > 0 {
					fmt.Fprintln(w, "\nBlocked instances by software:")
					for _, e := range view.BlockedSoftware {
						fmt.Fprintf(w, "  %-14s %d\n", e.Name, e.Count)
					}
				}
				fmt.Fprintln(w, "\nLemmy versions among linked instances:")
				for _, e := range view.LemmyVersions {
					fmt.Fprintf(w, "  %-14s %d\n", e.Name, e.Count)
				}
				if view.Domain != nil {
					fmt.Fprintf(w, "\n%s: %s", view.Domain.Domain, strings.Join(view.Domain.States, ", "))
					if view.Domain.Software != "" {
						fmt.Fprintf(w, " (%s %s)", view.Domain.Software, view.Domain.Version)
					}
					fmt.Fprintln(w)
				}
				return nil
			}
			return printJSONFiltered(cmd.OutOrStdout(), view, flags)
		},
	}
	cmd.Flags().StringVar(&flagDomain, "domain", "", "Also report whether this domain (e.g. lemmy.ml) is linked, allowed or blocked")
	cmd.Flags().IntVar(&flagTop, "top", 10, "Rows to keep in each breakdown (0 for all)")
	return cmd
}

func topN(list []countEntry, n int) []countEntry {
	if n > 0 && len(list) > n {
		return list[:n]
	}
	return list
}
