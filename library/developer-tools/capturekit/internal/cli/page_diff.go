// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source auto
// pp:client-call

package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

type fieldChange struct {
	Field  string `json:"field"`
	Before string `json:"before"`
	After  string `json:"after"`
}

type pageDiffResult struct {
	URL             string              `json:"url"`
	Baseline        bool                `json:"baseline"`
	Changed         bool                `json:"changed"`
	PreviousAt      string              `json:"previous_at,omitempty"`
	CurrentAt       string              `json:"current_at,omitempty"`
	MetadataChanges []fieldChange       `json:"metadata_changes"`
	LinksAdded      map[string][]string `json:"links_added"`
	LinksRemoved    map[string][]string `json:"links_removed"`
	Credits         int                 `json:"credits"`
	Note            string              `json:"note,omitempty"`
}

var metadataFields = []string{"title", "description", "favicon", "ogImage"}

// comparePageDocs diffs metadata fields and link sets of two content answers.
func comparePageDocs(prev, cur map[string]any) (changes []fieldChange, added, removed map[string][]string) {
	changes = make([]fieldChange, 0)
	for _, f := range metadataFields {
		a, b := strings.TrimSpace(stringAt(prev, "data.metadata."+f)), strings.TrimSpace(stringAt(cur, "data.metadata."+f))
		if a != b {
			changes = append(changes, fieldChange{Field: f, Before: a, After: b})
		}
	}
	added, removed = map[string][]string{}, map[string][]string{}
	pl, cl := contentLinks(prev), contentLinks(cur)
	for _, k := range []string{"internal", "external", "social"} {
		added[k], removed[k] = setDiff(pl[k], cl[k])
	}
	return changes, added, removed
}

func linkCount(m map[string][]string) int {
	n := 0
	for _, v := range m {
		n += len(v)
	}
	return n
}

func newNovelPageDiffCmd(flags *rootFlags) *cobra.Command {
	var flagFailOnChange bool

	cmd := &cobra.Command{
		Use:   "page-diff [url]",
		Short: "See which title, description, favicon, og:image and links changed on a page since the last fetch.",
		Long: `Fetch a page's content (1 credit) and compare it with the last content
answer stored for the URL: changed metadata fields (title, description,
favicon, og:image) and internal, external and social links added or removed.
The first fetch of a URL stores a baseline; changes are recorded in history.

Use this command to see what changed in a page's title, description,
favicon, og:image or links since the last fetch. Do NOT use this command for
visual or pixel changes; use 'diff' instead. Do NOT use it to export page
text; use 'markdown' instead.

--data-source local compares the last two stored answers (free). Exit code 6
with --fail-on-change when something changed.`,
		Example: strings.Trim(`
  capturekit-pp-cli page-diff https://capturekit.dev --json
  capturekit-pp-cli page-diff https://capturekit.dev/pricing --select metadata_changes,links_added.external
  capturekit-pp-cli page-diff https://capturekit.dev --data-source local --fail-on-change`, "\n"),
		Annotations: map[string]string{
			"pp:data-source":      "auto",
			"pp:happy-args":       "url=https://capturekit.dev",
			"pp:live-happy-path":  "true",
			"pp:typed-exit-codes": "0,6",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "page-diff")
			}
			pageURL, err := singleURLArg(cmd, args, "page-diff")
			if err != nil {
				return err
			}
			ctx, cancel := workCtx(cmd, flags)
			defer cancel()
			db := ckStore(ctx)
			if db == nil && flags.dataSource != "local" {
				return configErr(fmt.Errorf("page-diff compares with earlier answers in the local store, which is off (CAPTUREKIT_NO_LOCAL_DATA) or could not be opened; nothing was fetched"))
			}
			res := pageDiffResult{URL: pageURL, MetadataChanges: make([]fieldChange, 0),
				LinksAdded: map[string][]string{}, LinksRemoved: map[string][]string{}}
			var prevDoc *docRow
			var prev, cur map[string]any
			if flags.dataSource == "local" {
				docs, err := plainContentDocs(ctx, db, pageURL, 2)
				if err != nil {
					return fmt.Errorf("reading local documents: %w", err)
				}
				if len(docs) < 2 {
					res.Baseline = len(docs) == 1
					res.Note = fmt.Sprintf("%d stored content answer(s) for %s; page-diff needs two (run without --data-source local to fetch)", len(docs), pageURL)
					return emitPageDiff(cmd, flags, res, false)
				}
				prevDoc = &docs[1]
				res.CurrentAt = docs[0].At
				if cur, err = decodeObject(docs[0].Body); err != nil {
					return err
				}
			} else {
				docs, err := plainContentDocs(ctx, db, pageURL, 1)
				if err != nil {
					return fmt.Errorf("reading local documents: %w", err)
				}
				if len(docs) == 1 {
					prevDoc = &docs[0]
				}
				c, err := flags.newClient()
				if err != nil {
					return err
				}
				data, err := ckGetJSON(ctx, c, "/v1/content", map[string]string{"url": pageURL}, "page-diff")
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				res.Credits, res.CurrentAt = 1, nowTS()
				if cur, err = decodeObject(data); err != nil {
					return err
				}
			}
			if prevDoc == nil {
				res.Baseline = true
				res.Note = "first content fetch of this URL: stored as the baseline for the next page-diff"
				return emitPageDiff(cmd, flags, res, false)
			}
			res.PreviousAt = prevDoc.At
			if prev, err = decodeObject(prevDoc.Body); err != nil {
				return err
			}
			res.MetadataChanges, res.LinksAdded, res.LinksRemoved = comparePageDocs(prev, cur)
			res.Changed = len(res.MetadataChanges) > 0 || linkCount(res.LinksAdded)+linkCount(res.LinksRemoved) > 0
			if res.Changed && flags.dataSource != "local" {
				recordChange(ctx, db, "content", pageURL, prevDoc.ID, 0, float64(len(res.MetadataChanges)+linkCount(res.LinksAdded)+linkCount(res.LinksRemoved)),
					map[string]any{"metadata_changes": res.MetadataChanges, "links_added": res.LinksAdded, "links_removed": res.LinksRemoved})
			}
			return emitPageDiff(cmd, flags, res, flagFailOnChange)
		},
	}
	cmd.Flags().BoolVar(&flagFailOnChange, "fail-on-change", false, "Exit with code 6 when something changed (for CI)")
	return cmd
}

func emitPageDiff(cmd *cobra.Command, flags *rootFlags, res pageDiffResult, failOnChange bool) error {
	if !wantsHumanTable(cmd.OutOrStdout(), flags) {
		if err := printJSONFiltered(cmd.OutOrStdout(), res, flags); err != nil {
			return err
		}
	} else {
		w := cmd.OutOrStdout()
		switch {
		case res.Baseline && res.PreviousAt == "":
			fmt.Fprintf(w, "%s: baseline stored\n", res.URL)
		case !res.Changed:
			fmt.Fprintf(w, "%s: no change since %s\n", res.URL, res.PreviousAt)
		default:
			fmt.Fprintf(w, "%s: changed since %s\n", res.URL, res.PreviousAt)
			for _, c := range res.MetadataChanges {
				fmt.Fprintf(w, "  %s: %q -> %q\n", c.Field, truncate(c.Before, 80), truncate(c.After, 80))
			}
			for _, k := range []string{"internal", "external", "social"} {
				for _, l := range res.LinksAdded[k] {
					fmt.Fprintf(w, "  + %s link %s\n", k, l)
				}
				for _, l := range res.LinksRemoved[k] {
					fmt.Fprintf(w, "  - %s link %s\n", k, l)
				}
			}
		}
		if res.Note != "" {
			fmt.Fprintln(w, "note: "+res.Note)
		}
	}
	if failOnChange && res.Changed {
		return &cliError{code: 6, err: fmt.Errorf("%s changed since %s", res.URL, res.PreviousAt)}
	}
	return nil
}
