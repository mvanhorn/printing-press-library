// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source local

package cli

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

// statusResourceTypes are the synced resources whose rows are Mastodon statuses.
var statusResourceTypes = []string{"trends", "timelines"}

type cooccurReport struct {
	Tag             string       `json:"tag"`
	MatchedStatuses int          `json:"matched_statuses"`
	ScannedStatuses int          `json:"scanned_statuses"`
	RelatedTags     []countEntry `json:"related_tags"`
	TopAccounts     []countEntry `json:"top_accounts"`
	TopInstances    []countEntry `json:"top_instances"`
	TopLinkDomains  []countEntry `json:"top_link_domains"`
}

func cooccur(tag string, statuses []mStatus, limit int) cooccurReport {
	target := strings.ToLower(strings.TrimPrefix(tag, "#"))
	rep := cooccurReport{Tag: target, ScannedStatuses: len(statuses)}
	tags, accts, insts, domains := map[string]int{}, map[string]int{}, map[string]int{}, map[string]int{}
	seen := map[string]bool{}
	for _, s := range statuses {
		if s.Reblog != nil {
			s = *s.Reblog
		}
		key := s.URI
		if key == "" {
			key = s.ID
		}
		if seen[key] {
			continue
		}
		has := false
		for _, t := range s.Tags {
			if strings.ToLower(t.Name) == target {
				has = true
				break
			}
		}
		if !has {
			continue
		}
		seen[key] = true
		rep.MatchedStatuses++
		for _, t := range s.Tags {
			n := strings.ToLower(t.Name)
			if n != target {
				tags[n]++
			}
		}
		if s.Account.Acct != "" {
			user, _ := splitAcct(s.Account.Acct)
			dom := acctDomain(s.Account.Acct, hostOf(s.URI))
			accts[user+"@"+dom]++
			insts[dom]++
		}
		if d := linkDomain(s.Card); d != "" {
			domains[d]++
		}
	}
	rep.RelatedTags = topCounts(tags, limit)
	rep.TopAccounts = topCounts(accts, limit)
	rep.TopInstances = topCounts(insts, limit)
	rep.TopLinkDomains = topCounts(domains, limit)
	return rep
}

func newNovelTagsCooccurCmd(flags *rootFlags) *cobra.Command {
	var flagSince string
	var flagLimit int

	cmd := &cobra.Command{
		Use:   "cooccur <tag>",
		Short: "Find the hashtags, accounts and link domains that show up alongside a tag in posts you have synced",
		Long: "Use this command to find related tags and active posters from synced data. Do NOT use this command for live tag momentum; use 'tags pulse' instead.\n\n" +
			"Reads statuses synced by 'sync --resources trends,timelines'. Server-side status search needs a login, so this works over the local store only.",
		Example:     "  mastodon-pp-cli tags cooccur rustlang --agent",
		Args:        cobra.MaximumNArgs(1),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "local", "pp:happy-args": "tag=mastodon", "pp:no-error-path-probe": "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return cmd.Help()
			}
			if flagLimit < 1 {
				return usageErr(fmt.Errorf("--limit must be at least 1"))
			}
			var cutoff time.Time
			if flagSince != "" {
				t, err := parseSinceDuration(flagSince)
				if err != nil {
					return usageErr(fmt.Errorf("invalid --since %q: %w", flagSince, err))
				}
				cutoff = t
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "tags cooccur")
			}
			db, err := openStoreForRead(cmd.Context(), "mastodon-pp-cli")
			if err != nil {
				return err
			}
			if db == nil {
				fmt.Fprintf(cmd.ErrOrStderr(), "hint: no local data for %s yet; run 'mastodon-pp-cli sync --resources trends,timelines' first\n", storeInstanceLabel())
				return emitJSON(flags, cmd.OutOrStdout(), cooccur(args[0], nil, flagLimit))
			}
			defer db.Close()
			if !hintIfUnsynced(cmd, db, "") {
				hintIfStale(cmd, db, "", flags.maxAge)
			}
			placeholders := strings.TrimSuffix(strings.Repeat("?,", len(statusResourceTypes)), ",")
			qargs := make([]any, 0, len(statusResourceTypes))
			for _, r := range statusResourceTypes {
				qargs = append(qargs, r)
			}
			rows, err := db.DB().QueryContext(cmd.Context(), "SELECT data FROM resources WHERE resource_type IN ("+placeholders+")", qargs...)
			if err != nil {
				return fmt.Errorf("reading local store: %w", err)
			}
			defer func() { _ = rows.Close() }()
			var statuses []mStatus
			for rows.Next() {
				var raw string
				if err := rows.Scan(&raw); err != nil {
					return err
				}
				var s mStatus
				if json.Unmarshal([]byte(raw), &s) != nil {
					continue
				}
				if !cutoff.IsZero() {
					if t, err := time.Parse(time.RFC3339, s.CreatedAt); err == nil && t.Before(cutoff) {
						continue
					}
				}
				statuses = append(statuses, s)
			}
			if err := rows.Err(); err != nil {
				return err
			}
			rep := cooccur(args[0], statuses, flagLimit)
			if rep.MatchedStatuses == 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "hint: none of the %d locally synced statuses use #%s; sync more with 'mastodon-pp-cli sync --resources trends,timelines' (against an instance whose public timeline is open, e.g. MASTODON_BASE_URL=https://fosstodon.org)\n", rep.ScannedStatuses, rep.Tag)
			}
			return emitJSON(flags, cmd.OutOrStdout(), rep)
		},
	}
	cmd.Flags().StringVar(&flagSince, "since", "", "Only statuses posted within this window (e.g. 7d, 24h)")
	cmd.Flags().IntVar(&flagLimit, "limit", 10, "Max entries per ranking")
	return cmd
}
