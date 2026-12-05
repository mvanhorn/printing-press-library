// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

type instanceCompareRow struct {
	Instance     string `json:"instance"`
	Name         string `json:"name"`
	Version      string `json:"version"`
	Users        int64  `json:"users"`
	Communities  int64  `json:"communities"`
	Posts        int64  `json:"posts"`
	Comments     int64  `json:"comments"`
	ActiveDay    int64  `json:"users_active_day"`
	ActiveWeek   int64  `json:"users_active_week"`
	ActiveMonth  int64  `json:"users_active_month"`
	Registration string `json:"registration_mode"`
	Admins       int    `json:"admins"`
	Federation   bool   `json:"federation_enabled"`
	Error        string `json:"error,omitempty"`
}

func newNovelInstanceCompareCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "compare <instance> <instance> [instance...]",
		Short: "Compare several Lemmy instances' versions, user counts and activity side by side.",
		Long: strings.Trim(`
Fetch each instance's public site info and show them side by side: software
version, registered and active users, communities, posts, comments,
registration mode and admin count. Instances are host names such as
lemmy.world; unreachable instances are reported per row instead of failing
the whole comparison.

Use this command to compare several instances.
Do NOT use it for this instance's own site info; use 'site get' instead.`, "\n"),
		Example: strings.Trim(`
  lemmy-pp-cli instance compare lemmy.world lemmy.ml --agent
  lemmy-pp-cli instance compare lemmy.world lemmy.ml sh.itjust.works`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "first=lemmy.world;second=lemmy.ml",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "instance compare")
			}
			if len(args) < 2 {
				return usageErr(fmt.Errorf("compare needs at least two instances, e.g. 'instance compare lemmy.world lemmy.ml'"))
			}
			for _, h := range args {
				if _, err := instanceAPIBase(h); err != nil {
					return usageErr(err)
				}
			}
			rows := make([]instanceCompareRow, 0, len(args))
			reached := 0
			for _, host := range args {
				c, base, err := clientForInstance(flags, host)
				if err != nil {
					return err
				}
				row := instanceCompareRow{Instance: strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(base, "https://"), "http://"), "/api/v3")}
				resp, err := lemmyGet(cmd.Context(), c, "/site", nil)
				if err != nil {
					row.Error = firstN(err.Error(), 160)
					rows = append(rows, row)
					continue
				}
				sv := jmap(resp, "site_view")
				row.Name = jstr(sv, "site/name")
				row.Version = jstr(resp, "version")
				row.Users = jnum(sv, "counts/users")
				row.Communities = jnum(sv, "counts/communities")
				row.Posts = jnum(sv, "counts/posts")
				row.Comments = jnum(sv, "counts/comments")
				row.ActiveDay = jnum(sv, "counts/users_active_day")
				row.ActiveWeek = jnum(sv, "counts/users_active_week")
				row.ActiveMonth = jnum(sv, "counts/users_active_month")
				row.Registration = jstr(sv, "local_site/registration_mode")
				row.Federation = jbool(sv, "local_site/federation_enabled")
				row.Admins = len(jarr(resp, "admins"))
				rows = append(rows, row)
				reached++
			}
			if reached == 0 {
				return apiErr(fmt.Errorf("none of the instances answered /api/v3/site; check the host names"))
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				table := make([]map[string]any, 0, len(rows))
				for _, r := range rows {
					if r.Error != "" {
						table = append(table, map[string]any{"instance": r.Instance, "version": "-", "users": "-", "active_month": "-", "communities": "-", "posts": "-", "registration": "unreachable"})
						continue
					}
					table = append(table, map[string]any{"instance": r.Instance, "version": r.Version, "users": r.Users, "active_month": r.ActiveMonth, "communities": r.Communities, "posts": r.Posts, "registration": r.Registration})
				}
				return printAutoTable(cmd.OutOrStdout(), table)
			}
			return printJSONFiltered(cmd.OutOrStdout(), rows, flags)
		},
	}
	return cmd
}
