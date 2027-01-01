// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/bluesky/internal/cliutil"

	"github.com/spf13/cobra"
)

type overlapSide struct {
	Actor    string `json:"actor"`
	DID      string `json:"did"`
	Count    int    `json:"count"`
	Unique   int    `json:"unique"`
	Complete bool   `json:"complete"`
	Pages    int    `json:"scanned_pages"`
}

type overlapView struct {
	Edge        string        `json:"edge"`
	A           overlapSide   `json:"a"`
	B           overlapSide   `json:"b"`
	SharedCount int           `json:"shared_count"`
	Jaccard     float64       `json:"jaccard"`
	Shared      []graphMember `json:"shared"`
	Note        string        `json:"note,omitempty"`
}

// computeOverlap returns shared members (sorted by handle), counts unique to
// each side, and the Jaccard index of the two sets.
func computeOverlap(a, b []bskyProfile) (shared []graphMember, uniqueA, uniqueB int, jaccard float64) {
	setA := make(map[string]string, len(a))
	for _, m := range a {
		setA[m.DID] = m.Handle
	}
	setB := make(map[string]bool, len(b))
	shared = make([]graphMember, 0)
	for _, m := range b {
		if setB[m.DID] {
			continue
		}
		setB[m.DID] = true
		if _, ok := setA[m.DID]; ok {
			shared = append(shared, graphMember{DID: m.DID, Handle: m.Handle})
		}
	}
	sort.Slice(shared, func(i, j int) bool { return shared[i].Handle < shared[j].Handle })
	uniqueA = len(setA) - len(shared)
	uniqueB = len(setB) - len(shared)
	union := len(setA) + len(setB) - len(shared)
	if union > 0 {
		jaccard = math.Round(float64(len(shared))/float64(union)*10000) / 10000
	}
	return shared, uniqueA, uniqueB, jaccard
}

func newNovelGraphOverlapCmd(flags *rootFlags) *cobra.Command {
	var edge string
	var maxPages, limit int

	cmd := &cobra.Command{
		Use:   "overlap [actor-a] [actor-b]",
		Short: "Compare two accounts' followers or follows: shared accounts, counts, and Jaccard similarity.",
		Long: "Use this command to compare two accounts' audiences. " +
			"Do NOT use it to check whether two accounts follow each other; use 'graph relationships' instead.\n\n" +
			"Pages both accounts' followers (or follows with --edge follows) up to --max-pages each and reports " +
			"the shared accounts, counts unique to each side, and the Jaccard index. Results cover only the pages read; " +
			"check the complete flags before treating the numbers as totals.",
		Example: strings.Trim(`
  bluesky-pp-cli graph overlap bsky.app did:plc:oky5czdrnfjpqslsw2a5iclo --edge follows --max-pages 3 --agent
  bluesky-pp-cli graph overlap bsky.app atproto.com --limit 20`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "a=bsky.app;b=did:plc:oky5czdrnfjpqslsw2a5iclo;--edge=follows;--max-pages=1",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "graph overlap")
			}
			if len(args) != 2 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("pass exactly two actors (handles, DIDs, or bsky.app profile URLs)"))
			}
			method, field, err := edgeMethod(edge)
			if err != nil {
				return usageErr(err)
			}
			if limit < 0 {
				return usageErr(fmt.Errorf("--limit must be 0 or more"))
			}
			maxPages = capPages(maxPages)
			if cliutil.IsDogfoodEnv() {
				maxPages = 1
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			// No whole-command deadline: paging can take many requests, and
			// the client already applies --timeout to each one.
			ctx := cmd.Context()

			sides := [2]overlapSide{}
			lists := [2][]bskyProfile{}
			for i, raw := range args {
				actor, err := normalizeActor(raw)
				if err != nil {
					return usageErr(err)
				}
				did, err := resolveDID(ctx, c, actor)
				if err != nil {
					return err
				}
				members, pages, complete, err := pageActorList(ctx, c, method, map[string]string{"actor": did}, field, maxPages, false)
				if err != nil {
					return fmt.Errorf("fetching %s of %s: %w", edge, actor, err)
				}
				sides[i] = overlapSide{Actor: actor, DID: did, Count: len(members), Complete: complete, Pages: pages}
				lists[i] = members
			}
			shared, ua, ub, j := computeOverlap(lists[0], lists[1])
			sides[0].Unique, sides[1].Unique = ua, ub
			view := overlapView{Edge: edge, A: sides[0], B: sides[1], SharedCount: len(shared), Jaccard: j, Shared: shared}
			if limit > 0 && len(view.Shared) > limit {
				view.Shared = view.Shared[:limit]
			}
			if !sides[0].Complete || !sides[1].Complete {
				view.Note = fmt.Sprintf("at least one list was capped at %d pages; raise --max-pages for full coverage", maxPages)
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			w := cmd.OutOrStdout()
			fmt.Fprintf(w, "%s: %s %d, %s %d, shared %d, Jaccard %.4f\n", edge, terminalText(w, sides[0].Actor), sides[0].Count, terminalText(w, sides[1].Actor), sides[1].Count, len(shared), j)
			if view.Note != "" {
				fmt.Fprintln(w, view.Note)
			}
			for _, m := range view.Shared {
				fmt.Fprintf(w, "  @%s\n", terminalText(w, m.Handle))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&edge, "edge", "followers", "Which lists to compare: followers or follows")
	cmd.Flags().IntVar(&maxPages, "max-pages", 5, "Maximum pages (100 accounts each) to read per account")
	cmd.Flags().IntVar(&limit, "limit", 50, "Maximum shared accounts to list (0 for all)")
	return cmd
}
