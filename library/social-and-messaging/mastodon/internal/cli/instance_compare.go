// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

type instanceCompareRow struct {
	Instance          string `json:"instance"`
	Title             string `json:"title,omitempty"`
	Version           string `json:"version,omitempty"`
	ActiveMonth       int    `json:"active_users_month"`
	RegistrationsOpen bool   `json:"registrations_open"`
	ApprovalRequired  bool   `json:"approval_required"`
	// Rules, PublicDomainBlocks and TranslationLanguages are nil when the
	// instance did not expose the endpoint, so "unknown" never reads as zero.
	Rules                *int     `json:"rules,omitempty"`
	Languages            []string `json:"declared_languages,omitempty"`
	PublicDomainBlocks   *int     `json:"public_domain_blocks,omitempty"`
	Statuses12w          int      `json:"statuses_12w"`
	Logins12w            int      `json:"logins_12w"`
	Registrations12w     int      `json:"registrations_12w"`
	StatusesTrend        string   `json:"statuses_trend"`
	TranslationLanguages *int     `json:"translation_source_languages,omitempty"`
	Errors               []string `json:"errors,omitempty"`
}

type activityWeek struct {
	Week          string `json:"week"`
	Statuses      string `json:"statuses"`
	Logins        string `json:"logins"`
	Registrations string `json:"registrations"`
}

// activityTrend compares the newest four complete weeks with the four before.
// Mastodon returns weeks newest first; index 0 is the current partial week.
func activityTrend(weeks []activityWeek) string {
	if len(weeks) < 9 {
		return "unknown"
	}
	recent, prior := 0, 0
	for i := 1; i <= 4; i++ {
		recent += atoiSafe(weeks[i].Statuses)
	}
	for i := 5; i <= 8; i++ {
		prior += atoiSafe(weeks[i].Statuses)
	}
	switch {
	case prior == 0 && recent == 0:
		return "flat"
	case float64(recent) > float64(prior)*1.1:
		return "up"
	case float64(recent) < float64(prior)*0.9:
		return "down"
	default:
		return "flat"
	}
}

func intPtr(n int) *int { return &n }

func newNovelInstanceCompareCmd(flags *rootFlags) *cobra.Command {
	var flagInstance []string

	cmd := &cobra.Command{
		Use:   "compare",
		Short: "Compare instances on users, registrations, rules, weekly activity, languages and public domain blocks in one table",
		Long: "Use this command to compare several instances side by side. Do NOT use this command for one instance's full metadata; use 'instance get' instead.\n\n" +
			"Endpoints an instance does not expose publicly are reported in the row's errors list instead of failing the whole comparison.",
		Example:     "  mastodon-pp-cli instance compare --instance mastodon.social --instance fosstodon.org --agent",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			instances, err := requireInstances(flagInstance)
			if err != nil {
				return err
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "instance compare")
			}
			ctx := cmd.Context()
			var rows []instanceCompareRow
			okCount := 0
			for _, inst := range instances {
				c, host, err := instanceClient(flags, inst)
				if err != nil {
					return err
				}
				row := instanceCompareRow{Instance: host, StatusesTrend: "unknown"}
				var info struct {
					Domain  string `json:"domain"`
					Title   string `json:"title"`
					Version string `json:"version"`
					Usage   struct {
						Users struct {
							ActiveMonth int `json:"active_month"`
						} `json:"users"`
					} `json:"usage"`
					Registrations struct {
						Enabled          bool `json:"enabled"`
						ApprovalRequired bool `json:"approval_required"`
					} `json:"registrations"`
					Languages []string `json:"languages"`
				}
				if err := getJSON(ctx, c, "/api/v2/instance", nil, &info); err != nil {
					row.Errors = append(row.Errors, "instance: "+err.Error())
				} else {
					okCount++
					row.Title, row.Version = info.Title, info.Version
					row.ActiveMonth = info.Usage.Users.ActiveMonth
					row.RegistrationsOpen = info.Registrations.Enabled
					row.ApprovalRequired = info.Registrations.ApprovalRequired
					row.Languages = info.Languages
				}
				var rules []map[string]any
				if err := getJSON(ctx, c, "/api/v1/instance/rules", nil, &rules); err != nil {
					row.Errors = append(row.Errors, "rules: "+err.Error())
				} else {
					row.Rules = intPtr(len(rules))
				}
				var weeks []activityWeek
				if err := getJSON(ctx, c, "/api/v1/instance/activity", nil, &weeks); err != nil {
					row.Errors = append(row.Errors, "activity: "+err.Error())
				} else {
					for _, w := range weeks {
						row.Statuses12w += atoiSafe(w.Statuses)
						row.Logins12w += atoiSafe(w.Logins)
						row.Registrations12w += atoiSafe(w.Registrations)
					}
					row.StatusesTrend = activityTrend(weeks)
				}
				var blocks []map[string]any
				if err := getJSON(ctx, c, "/api/v1/instance/domain_blocks", nil, &blocks); err != nil {
					row.Errors = append(row.Errors, "domain_blocks: "+err.Error())
				} else {
					row.PublicDomainBlocks = intPtr(len(blocks))
				}
				var tl map[string]any
				if err := getJSON(ctx, c, "/api/v1/instance/translation_languages", nil, &tl); err != nil {
					row.Errors = append(row.Errors, "translation_languages: "+err.Error())
				} else {
					row.TranslationLanguages = intPtr(len(tl))
				}
				rows = append(rows, row)
			}
			if okCount == 0 {
				return apiErr(fmt.Errorf("no instance returned metadata"))
			}
			return emitJSON(flags, cmd.OutOrStdout(), rows)
		},
	}
	cmd.Flags().StringSliceVar(&flagInstance, "instance", nil, "Instance hostname to compare (repeat or comma-separate; at least two)")
	return cmd
}
