// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"math"
	"net/url"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

type accountDigest struct {
	Handle          string       `json:"handle"`
	Acct            string       `json:"acct"`
	DisplayName     string       `json:"display_name"`
	URL             string       `json:"url"`
	Bot             bool         `json:"bot"`
	AccountAgeDays  int          `json:"account_age_days"`
	Followers       int          `json:"followers"`
	Following       int          `json:"following"`
	StatusesTotal   int          `json:"statuses_total"`
	Sampled         int          `json:"sampled"`
	SpanDays        float64      `json:"span_days"`
	PostsPerDay     float64      `json:"posts_per_day"`
	Original        int          `json:"original"`
	Replies         int          `json:"replies"`
	Boosts          int          `json:"boosts"`
	ContentWarnings int          `json:"content_warnings"`
	TopTags         []countEntry `json:"top_tags"`
	TopDomains      []countEntry `json:"top_link_domains"`
	Languages       []countEntry `json:"languages"`
}

func digestStatuses(acct mAccount, statuses []mStatus, now time.Time) accountDigest {
	d := accountDigest{Acct: acct.Acct, DisplayName: acct.DisplayName, URL: acct.URL, Bot: acct.Bot,
		Followers: acct.FollowersCount, Following: acct.FollowingCount, StatusesTotal: acct.StatusesCount, Sampled: len(statuses)}
	if t, err := time.Parse(time.RFC3339, acct.CreatedAt); err == nil {
		d.AccountAgeDays = int(now.Sub(t).Hours() / 24)
	}
	tags, domains, langs := map[string]int{}, map[string]int{}, map[string]int{}
	var newest, oldest time.Time
	for _, s := range statuses {
		if t, err := time.Parse(time.RFC3339, s.CreatedAt); err == nil {
			if newest.IsZero() || t.After(newest) {
				newest = t
			}
			if oldest.IsZero() || t.Before(oldest) {
				oldest = t
			}
		}
		if s.Reblog != nil {
			d.Boosts++
			continue
		}
		if s.InReplyToID != "" {
			d.Replies++
		} else {
			d.Original++
		}
		if s.SpoilerText != "" {
			d.ContentWarnings++
		}
		for _, t := range s.Tags {
			tags[strings.ToLower(t.Name)]++
		}
		if d := linkDomain(s.Card); d != "" {
			domains[d]++
		}
		if s.Language != "" {
			langs[s.Language]++
		}
	}
	if !newest.IsZero() && !oldest.IsZero() {
		span := newest.Sub(oldest).Hours() / 24
		d.SpanDays = math.Round(span*10) / 10
		if span < 1 {
			span = 1
		}
		d.PostsPerDay = math.Round(float64(len(statuses))/span*100) / 100
	}
	d.TopTags = topCounts(tags, 10)
	d.TopDomains = topCounts(domains, 10)
	d.Languages = topCounts(langs, 0)
	return d
}

func newNovelDigestCmd(flags *rootFlags) *cobra.Command {
	var flagPages int

	cmd := &cobra.Command{
		Use:   "digest <user[@domain]>",
		Short: "Summarize how an account posts: cadence, original/reply/boost mix, top hashtags, linked domains, languages and content-warning count",
		Long: "Use this command for a computed summary of an account's posting behavior. Do NOT use this command to list the posts themselves; use 'accounts statuses' instead.\n\n" +
			"For user@domain handles the account's home instance is queried directly. Each page fetches 40 statuses.",
		Example:     "  mastodon-pp-cli digest Gargron@mastodon.social --agent",
		Args:        cobra.MaximumNArgs(1),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return cmd.Help()
			}
			if flagPages < 1 || flagPages > 10 {
				return usageErr(fmt.Errorf("--pages must be between 1 and 10"))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "digest")
			}
			user, domain := splitAcct(args[0])
			if user == "" {
				return usageErr(fmt.Errorf("account handle is required"))
			}
			c, host, err := instanceClient(flags, domain)
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			var acct mAccount
			if err := getJSON(ctx, c, "/api/v1/accounts/lookup", map[string]string{"acct": user}, &acct); err != nil {
				if domain == "" {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				// The handle domain may differ from the server's web host
				// (WebFinger delegation); resolve via the configured instance.
				fc, fhost, ferr := instanceClient(flags, "")
				if ferr != nil {
					return ferr
				}
				if err2 := getJSON(ctx, fc, "/api/v1/accounts/lookup", map[string]string{"acct": user + "@" + domain}, &acct); err2 != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				c, host = fc, fhost
			}
			var all []mStatus
			maxID := ""
			for p := 0; p < flagPages; p++ {
				params := map[string]string{"limit": "40"}
				if maxID != "" {
					params["max_id"] = maxID
				}
				var page []mStatus
				if err := getJSON(ctx, c, "/api/v1/accounts/"+url.PathEscape(acct.ID)+"/statuses", params, &page); err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				all = append(all, page...)
				if len(page) < 40 {
					break
				}
				maxID = page[len(page)-1].ID
			}
			d := digestStatuses(acct, all, time.Now())
			d.Handle = acct.Acct
			if !strings.Contains(d.Handle, "@") {
				d.Handle += "@" + host
			}
			return emitJSON(flags, cmd.OutOrStdout(), d)
		},
	}
	cmd.Flags().IntVar(&flagPages, "pages", 2, "Pages of 40 recent statuses to sample (1-10)")
	return cmd
}
