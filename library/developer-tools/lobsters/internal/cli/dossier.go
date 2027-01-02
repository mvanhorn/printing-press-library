// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/lobsters/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/developer-tools/lobsters/internal/lobsters"
)

func newNovelDossierCmd(flags *rootFlags) *cobra.Command {
	var pages int
	var top int

	cmd := &cobra.Command{
		Use:   "dossier <username>",
		Short: "Computed activity summary for one user: tag mix, mean score, self-authored ratio, top domains",
		Long: "Use this command for a computed activity summary of one user. " +
			"Do NOT use it for the raw profile record; use 'users get' instead.\n\n" +
			"dossier joins the user's profile with their recent submissions (--pages of 25) and reports karma, " +
			"account age, inviter, mean score, comments per story, the share of stories they wrote themselves, " +
			"their most-used tags and domains, and their best-scoring story. scan_complete is false when older submissions exist beyond --pages.",
		Example: strings.Trim(`
  lobsters-pp-cli dossier jcs
  lobsters-pp-cli dossier jcs --pages 3 --agent`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "username=jcs",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "dossier")
			}
			if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("username is required (e.g. lobsters-pp-cli dossier jcs)"))
			}
			if pages < 1 {
				return usageErr(fmt.Errorf("--pages must be at least 1"))
			}
			if cliutil.IsDogfoodEnv() && pages > 1 {
				pages = 1
			}
			name := strings.TrimPrefix(strings.TrimSpace(args[0]), "~")
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			data, err := c.Get(cmd.Context(), "/~"+cliutil.EscapePathParam(name)+".json", map[string]string{})
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			var user lobsters.User
			if err := json.Unmarshal(data, &user); err != nil {
				return fmt.Errorf("decoding profile for %s: %w", name, err)
			}
			stories := make([]lobsters.Story, 0)
			complete := false
			for p := 1; p <= pages; p++ {
				page, err := fetchLobstersStories(cmd.Context(), c, fmt.Sprintf("/~%s/stories/page/%d.json", cliutil.EscapePathParam(name), p))
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				stories = append(stories, page...)
				if len(page) < 25 {
					complete = true
					break
				}
			}
			d := lobsters.BuildDossier(user, stories, time.Now(), top)
			d.ScanComplete = complete
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), d, flags)
			}
			w := cmd.OutOrStdout()
			fmt.Fprintf(w, "%s  karma %d  joined %s (%d days)", d.Username, d.Karma, d.CreatedAt, d.AccountAgeDays)
			if d.InvitedBy != "" {
				fmt.Fprintf(w, "  invited by %s", d.InvitedBy)
			}
			fmt.Fprintln(w)
			if d.StoriesScanned == 0 {
				fmt.Fprintln(w, "No submitted stories.")
				return nil
			}
			fmt.Fprintf(w, "stories scanned %d  mean score %.2f  comments/story %.2f  authored %.0f%%\n",
				d.StoriesScanned, d.MeanScore, d.CommentsPerStory, d.AuthoredRatio*100)
			fmt.Fprintf(w, "top tags:    %s\n", formatCounts(d.TopTags))
			fmt.Fprintf(w, "top domains: %s\n", formatCounts(d.TopDomains))
			if d.BestStory != nil {
				fmt.Fprintf(w, "best story:  %s (%+d) %s\n", d.BestStory.Title, d.BestStory.Score, d.BestStory.ShortIDURL)
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&pages, "pages", 2, "Pages of 25 submissions to scan")
	cmd.Flags().IntVar(&top, "top", 5, "How many top tags and domains to list")
	return cmd
}

func formatCounts(counts []lobsters.Count) string {
	if len(counts) == 0 {
		return "-"
	}
	parts := make([]string, 0, len(counts))
	for _, c := range counts {
		parts = append(parts, fmt.Sprintf("%s (%d)", c.Key, c.Count))
	}
	return strings.Join(parts, ", ")
}

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		addNovelCommandIfAbsent(root, newNovelDossierCmd(flags))
	})
}
