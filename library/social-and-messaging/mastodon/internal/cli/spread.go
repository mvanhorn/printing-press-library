// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"net/url"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type spreadInstance struct {
	Instance   string `json:"instance"`
	Boosts     int    `json:"boosts"`
	Favourites int    `json:"favourites"`
	Accounts   int    `json:"accounts"`
}

type spreadAmplifier struct {
	Acct      string `json:"acct"`
	Followers int    `json:"followers"`
	Boosted   bool   `json:"boosted"`
	Favourite bool   `json:"favourited"`
}

type spreadReport struct {
	StatusID          string            `json:"status_id"`
	Author            string            `json:"author"`
	ReportedBoosts    int               `json:"reported_boosts"`
	ReportedFavs      int               `json:"reported_favourites"`
	SampledBoosters   int               `json:"sampled_boosters"`
	SampledFavourites int               `json:"sampled_favouriters"`
	Instances         []spreadInstance  `json:"instances"`
	TopAmplifiers     []spreadAmplifier `json:"top_amplifiers"`
}

func summarizeSpread(home string, boosters, favers []mAccount) ([]spreadInstance, []spreadAmplifier) {
	inst := map[string]*spreadInstance{}
	amp := map[string]*spreadAmplifier{}
	seenAcct := map[string]map[string]bool{}
	add := func(a mAccount, boost bool) {
		dom := acctDomain(a.Acct, home)
		si, ok := inst[dom]
		if !ok {
			si = &spreadInstance{Instance: dom}
			inst[dom] = si
			seenAcct[dom] = map[string]bool{}
		}
		if boost {
			si.Boosts++
		} else {
			si.Favourites++
		}
		key := strings.ToLower(a.Acct)
		if !seenAcct[dom][key] {
			seenAcct[dom][key] = true
			si.Accounts++
		}
		am, ok := amp[key]
		if !ok {
			am = &spreadAmplifier{Acct: a.Acct, Followers: a.FollowersCount}
			amp[key] = am
		}
		if boost {
			am.Boosted = true
		} else {
			am.Favourite = true
		}
	}
	for _, a := range boosters {
		add(a, true)
	}
	for _, a := range favers {
		add(a, false)
	}
	instances := make([]spreadInstance, 0, len(inst))
	for _, v := range inst {
		instances = append(instances, *v)
	}
	sort.Slice(instances, func(i, j int) bool {
		if instances[i].Accounts != instances[j].Accounts {
			return instances[i].Accounts > instances[j].Accounts
		}
		return instances[i].Instance < instances[j].Instance
	})
	amps := make([]spreadAmplifier, 0, len(amp))
	for _, v := range amp {
		amps = append(amps, *v)
	}
	sort.Slice(amps, func(i, j int) bool {
		if amps[i].Followers != amps[j].Followers {
			return amps[i].Followers > amps[j].Followers
		}
		return amps[i].Acct < amps[j].Acct
	})
	if len(amps) > 10 {
		amps = amps[:10]
	}
	return instances, amps
}

func newNovelSpreadCmd(flags *rootFlags) *cobra.Command {
	var flagMaxPages int

	cmd := &cobra.Command{
		Use:   "spread <status-id-or-url>",
		Short: "See which instances boosted or favourited a post and who the biggest amplifiers were",
		Long: "Use this command to see where a post spread across the fediverse. Do NOT use this command for the raw lists; use 'statuses favourited-by' or 'statuses reblogged-by' instead.\n\n" +
			"Boost and favourite lists are paged 80 at a time up to --max-pages each, to stay inside the 300 requests per 5 minutes rate limit.",
		Example:     "  mastodon-pp-cli spread 117424335791768954 --agent",
		Args:        cobra.MaximumNArgs(1),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "status-id-or-url=117424335791768954;--max-pages=1"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return cmd.Help()
			}
			if flagMaxPages < 1 || flagMaxPages > 20 {
				return usageErr(fmt.Errorf("--max-pages must be between 1 and 20"))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "spread")
			}
			id, host, err := parseStatusRef(args[0])
			if err != nil {
				return err
			}
			c, home, err := instanceClient(flags, host)
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			var st mStatus
			if err := getJSON(ctx, c, "/api/v1/statuses/"+id, nil, &st); err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			// A boost has no thread or engagement of its own; follow it to the original post.
			if st.Reblog != nil {
				st = *st.Reblog
				id = st.ID
			}
			fetch := func(path string) ([]mAccount, error) {
				return fetchAccountPages(ctx, c, path, 80, flagMaxPages)
			}
			boosters, err := fetch("/api/v1/statuses/" + url.PathEscape(id) + "/reblogged_by")
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			favers, err := fetch("/api/v1/statuses/" + url.PathEscape(id) + "/favourited_by")
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			instances, amps := summarizeSpread(home, boosters, favers)
			return emitJSON(flags, cmd.OutOrStdout(), spreadReport{
				StatusID: id, Author: st.Account.Acct, ReportedBoosts: st.ReblogsCount, ReportedFavs: st.FavouritesCount,
				SampledBoosters: len(boosters), SampledFavourites: len(favers), Instances: instances, TopAmplifiers: amps,
			})
		},
	}
	cmd.Flags().IntVar(&flagMaxPages, "max-pages", 3, "Max pages of 80 accounts to fetch per list (1-20)")
	return cmd
}
