// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type trendCompareRow struct {
	Key        string         `json:"key"`
	Title      string         `json:"title,omitempty"`
	Instances  int            `json:"instances"`
	Shared     bool           `json:"shared"`
	Ranks      map[string]int `json:"ranks"`
	BestRank   int            `json:"best_rank"`
	TodayUses  int            `json:"today_uses"`
	OnlyOnHost string         `json:"only_on,omitempty"`
}

type trendItem struct {
	key, title string
	uses       int
}

func trendItems(kind string, raw []map[string]any) []trendItem {
	out := make([]trendItem, 0, len(raw))
	for _, m := range raw {
		var it trendItem
		switch kind {
		case "tags":
			name, _ := m["name"].(string)
			it.key = strings.ToLower(name)
			it.title = "#" + name
			if hist, ok := m["history"].([]any); ok && len(hist) > 0 {
				if h, ok := hist[0].(map[string]any); ok {
					if s, ok := h["uses"].(string); ok {
						it.uses = atoiSafe(s)
					}
				}
			}
		case "links":
			u, _ := m["url"].(string)
			it.key = linkTrendKey(u)
			it.title, _ = m["title"].(string)
		default:
			// statuses: the URI is global across instances; the local id is not.
			it.key, _ = m["uri"].(string)
			if c, ok := m["content"].(string); ok {
				t := stripHTML(c)
				if len([]rune(t)) > 100 {
					t = string([]rune(t)[:100]) + "..."
				}
				it.title = t
			}
		}
		if it.key != "" {
			out = append(out, it)
		}
	}
	return out
}

func mergeTrends(perHost map[string][]trendItem, hosts []string) []trendCompareRow {
	rows := map[string]*trendCompareRow{}
	for _, h := range hosts {
		for i, it := range perHost[h] {
			r, ok := rows[it.key]
			if !ok {
				r = &trendCompareRow{Key: it.key, Title: it.title, Ranks: map[string]int{}}
				rows[it.key] = r
			}
			if _, dup := r.Ranks[h]; dup {
				continue
			}
			r.Ranks[h] = i + 1
			r.TodayUses += it.uses
		}
	}
	out := make([]trendCompareRow, 0, len(rows))
	for _, r := range rows {
		r.Instances = len(r.Ranks)
		r.Shared = r.Instances > 1
		r.BestRank = 0
		for h, rank := range r.Ranks {
			if r.BestRank == 0 || rank < r.BestRank {
				r.BestRank = rank
			}
			if r.Instances == 1 {
				r.OnlyOnHost = h
			}
		}
		out = append(out, *r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Instances != out[j].Instances {
			return out[i].Instances > out[j].Instances
		}
		if out[i].BestRank != out[j].BestRank {
			return out[i].BestRank < out[j].BestRank
		}
		return out[i].Key < out[j].Key
	})
	return out
}

func newNovelTrendsCompareCmd(flags *rootFlags) *cobra.Command {
	var flagInstance []string
	var flagKind string
	var flagLimit int

	cmd := &cobra.Command{
		Use:   "compare",
		Short: "See which hashtags, links or posts are trending on several instances at once, with per-instance rank and shared vs unique flags",
		Long: "Use this command to compare trends across several instances. Do NOT use this command for one instance's raw trends; use 'trends tags', 'trends links' or 'trends statuses' instead.\n\n" +
			"Rows trending on more instances sort first, then by best rank. Statuses are matched by their global URI.",
		Example:     "  mastodon-pp-cli trends compare --instance mastodon.social --instance fosstodon.org --kind tags --agent",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			kind := strings.ToLower(strings.TrimSpace(flagKind))
			if kind != "tags" && kind != "links" && kind != "statuses" {
				return usageErr(fmt.Errorf("--kind must be tags, links or statuses (got %q)", flagKind))
			}
			instances, err := requireInstances(flagInstance)
			if err != nil {
				return err
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "trends compare")
			}
			perHost := map[string][]trendItem{}
			var hosts []string
			var failures []map[string]string
			for _, inst := range instances {
				c, host, err := instanceClient(flags, inst)
				if err != nil {
					return err
				}
				var raw []map[string]any
				params := map[string]string{}
				if flagLimit > 0 {
					params["limit"] = fmt.Sprint(flagLimit)
				}
				if err := getJSON(cmd.Context(), c, "/api/v1/trends/"+kind, params, &raw); err != nil {
					failures = append(failures, map[string]string{"instance": host, "error": err.Error()})
					continue
				}
				hosts = append(hosts, host)
				perHost[host] = trendItems(kind, raw)
			}
			if len(hosts) == 0 {
				return apiErr(fmt.Errorf("no instance returned trends: %v", failures))
			}
			rows := mergeTrends(perHost, hosts)
			for _, f := range failures {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %s: %s\n", termSafe(fmt.Sprint(f["instance"])), termSafe(fmt.Sprint(f["error"])))
			}
			return emitJSON(flags, cmd.OutOrStdout(), rows)
		},
	}
	cmd.Flags().StringSliceVar(&flagInstance, "instance", nil, "Instance hostname to compare (repeat or comma-separate; at least two)")
	cmd.Flags().StringVar(&flagKind, "kind", "tags", "What to compare: tags, links or statuses")
	cmd.Flags().IntVar(&flagLimit, "limit", 0, "Trends to fetch per instance (server default when 0)")
	return cmd
}
