// Copyright 2026 Mini and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-authored: populate the local mirror for {subreddit}-scoped moderator
// resources (modqueue, modlog, roster) that flat `sync` cannot fetch because
// their path templates carry an unresolved {subreddit} key. This is the sync
// path the transcendence commands (triage, rapsheet, mod-audit, ...) read from.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/reddit/internal/client"
	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/reddit/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/reddit/internal/store"
)

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		root.AddCommand(newModSyncCmd(flags))
	})
}

// modSyncSpec describes a per-subreddit resource to fetch: the path template
// (one %s for the subreddit) and the mirror resource_type to store it under.
type modSyncSpec struct {
	path      string
	storeType string
}

// modSyncResources maps a user-facing resource name to its fetch spec. "posts"
// feeds the "subreddit" mirror (read by sub-digest and watch); the mod queues
// feed their own types. "me" is handled separately (no subreddit loop).
var modSyncResources = map[string]modSyncSpec{
	"modqueue": {"/r/%s/about/modqueue", "modqueue"},
	"modlog":   {"/r/%s/about/log", "modlog"},
	"roster":   {"/r/%s/about/banned", "roster"},
	"posts":    {"/r/%s/hot", "subreddit"},
}

// snapshotResources are current-state lists: mod-sync follows every page and
// replaces the subreddit's rows. modlog and posts are feeds and only upsert.
var snapshotResources = map[string]bool{"modqueue": true, "roster": true}

// maxListingPages bounds cursor following; Reddit listings stop near 1000 items.
const maxListingPages = 50

type modSyncResult struct {
	Subreddits []string          `json:"subreddits"`
	Synced     map[string]int    `json:"synced"`
	Errors     map[string]string `json:"errors,omitempty"`
	Total      int               `json:"total_records"`
	Note       string            `json:"note,omitempty"`
}

func newModSyncCmd(flags *rootFlags) *cobra.Command {
	var subs []string
	var resources string
	var limit int
	cmd := &cobra.Command{
		Use:   "mod-sync",
		Short: "Sync moderator queues, mod log, and ban roster into the local mirror for the subs you moderate.",
		Long: "Fetches the {subreddit}-scoped moderator resources that flat 'sync' cannot (their paths need a subreddit), " +
			"and writes them to the local mirror that triage/rapsheet/mod-audit/queue-age/sub-digest/bans read.\n\n" +
			"With no --sub, it first fetches the subreddits you moderate and syncs all of them.",
		Example:     "  reddit-pp-cli mod-sync --sub mysubreddit --resources modqueue,modlog,roster",
		Annotations: map[string]string{"pp:endpoint": "mod.sync"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "mod-sync")
			}
			if cliutil.IsVerifyEnv() {
				fmt.Fprintln(cmd.OutOrStdout(), "would fetch moderator resources and populate the local mirror")
				return nil
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()

			wanted := splitCSV(resources)
			if len(wanted) == 0 {
				// PATCH(amend-2026-08-28): include "posts" so sub-digest's
				// subreddit mirror is populated by a default mod-sync run.
				wanted = []string{"modqueue", "modlog", "roster", "posts"}
			}
			syncMe := false
			perSub := make([]string, 0, len(wanted))
			for _, r := range wanted {
				if r == "me" {
					syncMe = true
					continue
				}
				if _, ok := modSyncResources[r]; !ok {
					return usageErr(fmt.Errorf("unknown resource %q (valid: modqueue, modlog, roster, posts, me)", r))
				}
				perSub = append(perSub, r)
			}

			c, err := flags.newClient()
			if err != nil {
				return err
			}

			res := modSyncResult{Synced: map[string]int{}, Errors: map[string]string{}}

			// "me" syncs the authenticated user's own overview into the "user"
			// mirror that `since` reads — no subreddit loop.
			if syncMe {
				if n, err := syncMyOverview(ctx, c, defaultDBPath("reddit-pp-cli")); err != nil {
					res.Errors["me"] = err.Error()
				} else {
					res.Synced["user"] += n
					res.Total += n
				}
			}

			// Resolve the target subreddits for the per-sub resources.
			var targetSubs []string
			if len(perSub) > 0 {
				targetSubs = normalizeSubs(subs)
				if len(targetSubs) == 0 {
					targetSubs, err = fetchModeratedSubs(ctx, c)
					if err != nil {
						return fmt.Errorf("resolving moderated subreddits: %w (pass --sub to name them explicitly)", err)
					}
				}
				if len(targetSubs) == 0 && !syncMe {
					return fmt.Errorf("no subreddits to sync; pass --sub <name> or ensure the account moderates at least one sub")
				}
			}
			res.Subreddits = targetSubs

			// Under live dogfood, curtail to the first sub to fit the timeout.
			if cliutil.IsDogfoodEnv() && len(targetSubs) > 1 {
				targetSubs = targetSubs[:1]
			}

			pageLimit := limit
			if pageLimit <= 0 {
				pageLimit = 100
			}
			if len(targetSubs) > 0 {
				db, err := store.Open(defaultDBPath("reddit-pp-cli"))
				if err != nil {
					return fmt.Errorf("opening mirror: %w", err)
				}
				defer db.Close()
				for _, sub := range targetSubs {
					for _, r := range perSub {
						spec := modSyncResources[r]
						path := fmt.Sprintf(spec.path, sub)
						if snapshotResources[r] {
							// Current-state lists: fetch every page, then replace
							// this sub's snapshot so resolved items and lifted bans drop out.
							rows, err := fetchAllPages(ctx, c, path, pageLimit, spec.storeType, sub)
							if err == nil {
								err = db.ReplaceSubredditSnapshot(spec.storeType, sub, rows)
							}
							if err != nil {
								res.Errors[sub+"/"+r] = err.Error()
								continue
							}
							res.Synced[spec.storeType] += len(rows)
							res.Total += len(rows)
							continue
						}
						data, err := c.Get(ctx, path, map[string]string{"limit": fmt.Sprintf("%d", pageLimit)})
						if err != nil {
							res.Errors[sub+"/"+r] = err.Error()
							continue
						}
						n, err := upsertListing(db, spec.storeType, sub, data)
						if err != nil {
							res.Errors[sub+"/"+r] = err.Error()
							continue
						}
						res.Synced[spec.storeType] += n
						res.Total += n
					}
				}
			}
			if len(res.Errors) == 0 {
				res.Errors = nil
			}
			if res.Total == 0 && res.Errors == nil {
				res.Note = "no moderator items returned; the queues may be empty or the account may lack mod permissions on these subs"
			}
			if err := emitMirror(cmd, flags, res); err != nil {
				return err
			}
			if len(res.Errors) > 0 {
				return fmt.Errorf("mod-sync failed for %d requested resources", len(res.Errors))
			}
			return nil
		},
	}
	cmd.Flags().StringSliceVar(&subs, "sub", nil, "Subreddit(s) to sync (repeatable or comma-separated); default: all subs you moderate")
	// PATCH(amend-2026-08-28): default now includes "posts" so a bare
	// `mod-sync --sub <s>` also feeds the subreddit mirror that sub-digest reads.
	cmd.Flags().StringVar(&resources, "resources", "modqueue,modlog,roster,posts", "Comma-separated mod resources to sync")
	cmd.Flags().IntVar(&limit, "limit", 100, "Items per request (Reddit max 100); modqueue and roster follow every page, modlog and posts fetch one page")
	return cmd
}

// fetchModeratedSubs pulls the display names of subreddits the account moderates.
func fetchModeratedSubs(ctx context.Context, c *client.Client) ([]string, error) {
	var subs []string
	err := walkListingPages(ctx, c, "/subreddits/mine/moderator", 100, func(child map[string]any) {
		if name := sVal(child, "display_name"); name != "" {
			subs = append(subs, name)
		}
	})
	if err != nil {
		return nil, err
	}
	return subs, nil
}

// syncMyOverview fetches the authenticated user's own overview into the "user"
// mirror that `since` reads. Returns the count written.
func syncMyOverview(ctx context.Context, c *client.Client, dbPath string) (int, error) {
	meRaw, err := c.Get(ctx, "/api/v1/me", nil)
	if err != nil {
		return 0, err
	}
	var me map[string]any
	if json.Unmarshal(meRaw, &me) != nil {
		return 0, fmt.Errorf("decoding /api/v1/me")
	}
	name := sVal(me, "name")
	if name == "" {
		return 0, fmt.Errorf("could not determine authenticated username")
	}
	data, err := c.Get(ctx, "/user/"+name+"/overview", map[string]string{"limit": "100"})
	if err != nil {
		return 0, err
	}
	db, err := store.Open(dbPath)
	if err != nil {
		return 0, err
	}
	defer db.Close()
	return upsertListing(db, "user", "", data)
}

// fetchAllPages follows a Listing's after cursor and returns every row in
// storage form. It fails rather than return a partial snapshot.
func fetchAllPages(ctx context.Context, c *client.Client, path string, pageLimit int, resourceType, sub string) ([]store.SnapshotRow, error) {
	var rows []store.SnapshotRow
	err := walkListingPages(ctx, c, path, pageLimit, func(child map[string]any) {
		if id, raw, ok := listingRow(resourceType, sub, child, time.Now()); ok {
			rows = append(rows, store.SnapshotRow{ID: id, Data: raw})
		}
	})
	if err != nil {
		return nil, err
	}
	return rows, nil
}

func walkListingPages(ctx context.Context, c *client.Client, path string, pageLimit int, visit func(map[string]any)) error {
	after := ""
	for page := 0; page < maxListingPages; page++ {
		params := map[string]string{"limit": fmt.Sprintf("%d", pageLimit)}
		if after != "" {
			params["after"] = after
		}
		data, err := c.Get(ctx, path, params)
		if err != nil {
			return err
		}
		if !isListing(data) {
			return fmt.Errorf("unexpected response (not a Listing)")
		}
		for _, child := range listingChildren(data) {
			visit(child)
		}
		after = listingAfter(data)
		if after == "" {
			return nil
		}
	}
	return fmt.Errorf("listing exceeds %d pages", maxListingPages)
}

// isListing reports whether data is a Listing with a children array (which
// may be empty).
func isListing(data json.RawMessage) bool {
	var env struct {
		Data struct {
			Children *[]json.RawMessage `json:"children"`
		} `json:"data"`
	}
	return json.Unmarshal(data, &env) == nil && env.Data.Children != nil
}

// listingAfter returns a Listing's next-page cursor, or "" on the last page.
func listingAfter(data json.RawMessage) string {
	var env struct {
		Data struct {
			After *string `json:"after"`
		} `json:"data"`
	}
	if json.Unmarshal(data, &env) != nil || env.Data.After == nil {
		return ""
	}
	return *env.Data.After
}

// listingRow tags a Listing child with its subreddit and returns its storage
// id and JSON. Ban rows key on subreddit+username because the same user can be
// banned in several subs, and carry expires_utc because days_left goes stale.
func listingRow(resourceType, sub string, child map[string]any, now time.Time) (string, json.RawMessage, bool) {
	if _, ok := child["subreddit"]; !ok {
		child["subreddit"] = sub
	}
	id := sVal(child, "name")
	if id == "" {
		id = sVal(child, "id")
	}
	if resourceType == "roster" {
		if id == "" {
			return "", nil, false
		}
		id = strings.ToLower(sVal(child, "subreddit")) + ":" + id
		if dl, ok := child["days_left"].(float64); ok {
			child["expires_utc"] = float64(now.Unix()) + dl*86400
		}
	}
	if id == "" {
		return "", nil, false
	}
	raw, err := json.Marshal(child)
	if err != nil {
		return "", nil, false
	}
	return id, raw, true
}

// upsertListing unwraps a Reddit Listing, tags each item with its subreddit,
// and writes it to the mirror under resourceType. Returns the count written.
func upsertListing(db *store.Store, resourceType, sub string, data json.RawMessage) (int, error) {
	n := 0
	now := time.Now()
	for _, child := range listingChildren(data) {
		id, raw, ok := listingRow(resourceType, sub, child, now)
		if !ok {
			continue
		}
		if err := db.Upsert(resourceType, id, raw); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// listingChildren extracts and unwraps the children of a Reddit Listing
// response, returning the meaningful inner objects.
func listingChildren(data json.RawMessage) []map[string]any {
	var env map[string]json.RawMessage
	if json.Unmarshal(data, &env) != nil {
		return nil
	}
	inner := env
	if d, ok := env["data"]; ok {
		var dm map[string]json.RawMessage
		if json.Unmarshal(d, &dm) == nil {
			inner = dm
		}
	}
	rawChildren, ok := inner["children"]
	if !ok {
		return nil
	}
	var children []json.RawMessage
	if json.Unmarshal(rawChildren, &children) != nil {
		return nil
	}
	out := make([]map[string]any, 0, len(children))
	for _, ch := range children {
		if m := unwrapThing(ch); m != nil {
			out = append(out, m)
		}
	}
	return out
}

func splitCSV(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func normalizeSubs(subs []string) []string {
	var out []string
	for _, s := range subs {
		s = strings.TrimPrefix(strings.TrimSpace(s), "r/")
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}
