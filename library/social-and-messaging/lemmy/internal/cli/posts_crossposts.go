// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

type crosspostCommunity struct {
	Community     string `json:"community"`
	Posts         int    `json:"posts"`
	TotalScore    int64  `json:"total_score"`
	TotalComments int64  `json:"total_comments"`
	FirstPosted   string `json:"first_posted"`
	FirstPoster   string `json:"first_poster"`
	FirstPostID   int64  `json:"first_post_id"`
}

type crosspostsView struct {
	URL           string               `json:"url"`
	Instance      string               `json:"instance"`
	Posts         int                  `json:"posts"`
	Communities   []crosspostCommunity `json:"communities"`
	TotalScore    int64                `json:"total_score"`
	TotalComments int64                `json:"total_comments"`
	Truncated     bool                 `json:"truncated"`
}

func newNovelPostsCrosspostsCmd(flags *rootFlags) *cobra.Command {
	var flagPages int
	var flagLoose bool

	cmd := &cobra.Command{
		Use:   "crossposts <url>",
		Short: "Find posts linking a URL (first --pages search pages), grouped by community.",
		Long: strings.Trim(`
Search the instance for posts linking a URL and group them by community, with
post counts, score and comment totals, and who posted it first in each place.
By default only exact URL matches count (ignoring a trailing slash and the
http/https scheme); --loose keeps every search hit.`, "\n"),
		Example: strings.Trim(`
  lemmy-pp-cli posts crossposts https://github.com/LemmyNet/lemmy --agent
  lemmy-pp-cli posts crossposts https://github.com/LemmyNet/lemmy-ui --loose`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "url=https://github.com/LemmyNet/lemmy;--pages=1",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "posts crossposts")
			}
			if len(args) != 1 {
				return usageErr(fmt.Errorf("crossposts takes exactly one URL, e.g. 'posts crossposts https://github.com/LemmyNet/lemmy-ui'"))
			}
			target := strings.TrimSpace(args[0])
			if u, err := url.Parse(target); err != nil || u.Host == "" {
				return usageErr(fmt.Errorf("%q is not an absolute URL", target))
			}
			if flagPages <= 0 {
				return usageErr(fmt.Errorf("--pages must be >= 1"))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			view := crosspostsView{URL: target, Instance: c.RequestBaseURL(), Communities: []crosspostCommunity{}}
			byComm := map[string]*crosspostCommunity{}
			seen := map[int64]bool{}
			want := normalizeLinkURL(target)
			const pageSize = 50
			// Lemmy's Url search matches the stored link exactly, so a
			// trailing slash on either side hides the post. Query both forms
			// and let normalizeLinkURL plus the seen set merge the results.
			for _, q := range crosspostQueryForms(target) {
				for page := 1; page <= flagPages; page++ {
					resp, err := lemmyGet(cmd.Context(), c, "/search", map[string]string{
						"q": q, "type_": "Url", "listing_type": "All", "sort": "New",
						"limit": strconv.Itoa(pageSize), "page": strconv.Itoa(page),
					})
					if err != nil {
						return classifyAPIError(cmd.OutOrStdout(), err, flags)
					}
					posts := jarr(resp, "posts")
					for _, p := range posts {
						id := jnum(p, "post/id")
						if seen[id] {
							continue
						}
						seen[id] = true
						if !flagLoose && normalizeLinkURL(jstr(p, "post/url")) != want {
							continue
						}
						name := qualifiedName(jmap(p, "community"))
						cc := byComm[name]
						if cc == nil {
							cc = &crosspostCommunity{Community: name}
							byComm[name] = cc
						}
						cc.Posts++
						cc.TotalScore += jnum(p, "counts/score")
						cc.TotalComments += jnum(p, "counts/comments")
						published := jstr(p, "post/published")
						if cc.FirstPosted == "" || published < cc.FirstPosted {
							cc.FirstPosted = published
							cc.FirstPoster = qualifiedName(jmap(p, "creator"))
							cc.FirstPostID = id
						}
						view.Posts++
						view.TotalScore += jnum(p, "counts/score")
						view.TotalComments += jnum(p, "counts/comments")
					}
					if len(posts) < pageSize {
						break
					}
					if page == flagPages {
						view.Truncated = true
					}
				}
			}
			for _, cc := range byComm {
				view.Communities = append(view.Communities, *cc)
			}
			sort.Slice(view.Communities, func(i, j int) bool {
				a, b := view.Communities[i], view.Communities[j]
				if a.TotalScore != b.TotalScore {
					return a.TotalScore > b.TotalScore
				}
				return a.Community < b.Community
			})
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				w := cmd.OutOrStdout()
				if view.Posts == 0 {
					fmt.Fprintf(w, "no posts link %s on %s\n", target, view.Instance)
					return nil
				}
				fmt.Fprintf(w, "%d posts in %d communities link %s\n\n", view.Posts, len(view.Communities), target)
				table := make([]map[string]any, 0, len(view.Communities))
				for _, cc := range view.Communities {
					table = append(table, map[string]any{"community": cc.Community, "posts": cc.Posts, "score": cc.TotalScore, "comments": cc.TotalComments, "first_posted": firstN(cc.FirstPosted, 10), "first_poster": cc.FirstPoster})
				}
				return printAutoTable(w, table)
			}
			return printJSONFiltered(cmd.OutOrStdout(), view, flags)
		},
	}
	cmd.Flags().IntVar(&flagPages, "pages", 2, "Search result pages to read (50 posts per page)")
	cmd.Flags().BoolVar(&flagLoose, "loose", false, "Keep every search hit instead of only exact URL matches")
	return cmd
}

// crosspostQueryForms returns the URL with and without a trailing slash on
// its path, so the exact-match Lemmy search finds posts stored either way.
func crosspostQueryForms(target string) []string {
	u, err := url.Parse(strings.TrimSpace(target))
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return []string{target}
	}
	// Keep the escaped path so encoded links (a%2Fb) are searched as given.
	path := strings.TrimRight(u.EscapedPath(), "/")
	query := ""
	if u.RawQuery != "" {
		query = "?" + u.RawQuery
	}
	forms := []string{}
	seen := map[string]bool{}
	for _, scheme := range []string{u.Scheme, map[string]string{"https": "http", "http": "https"}[u.Scheme]} {
		for _, p := range []string{path, path + "/"} {
			s := scheme + "://" + u.Host + p + query
			if !seen[s] {
				seen[s] = true
				forms = append(forms, s)
			}
		}
	}
	return forms
}

// normalizeLinkURL compares links ignoring scheme, a leading www., case of the
// host and a trailing slash.
func normalizeLinkURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return strings.TrimRight(strings.ToLower(strings.TrimSpace(raw)), "/")
	}
	host := strings.TrimPrefix(strings.ToLower(u.Host), "www.")
	out := host + strings.TrimRight(u.EscapedPath(), "/")
	if u.RawQuery != "" {
		out += "?" + u.RawQuery
	}
	return out
}
