// Copyright 2026 Maxime Delavergne and contributors. Licensed under Apache-2.0. See LICENSE.
// Novel command: archive a Substack publication into the local SQLite corpus.
// Hand-implemented (proof-of-concept, Tier-0 keyless). generate --force
// preserves implemented bodies.

package cli

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/substack-reader/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/substack-reader/internal/store"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/substack-reader/internal/substack"
)

// archiveWalk pages through a publication archive until `limit` posts have been
// stored or the archive is exhausted. fetch is FetchArchivePage bound to a
// (base, sort); storeItem persists one raw item and reports whether it counted
// toward the limit (false = skipped, e.g. missing id).
//
// The endpoint pages by cursor (checked live 2026-12-23). Only a missing next
// cursor ends the archive: a short or even empty page that carries a cursor
// does not. A cursor that comes back a second time is an error, because
// following it would never end.
//
// The returned exhausted flag reports WHY the walk ended: true only when every
// item of the last page was used; false when the walk stopped at the limit
// with posts left or an error aborted it. Callers surface this so "Archived 50
// posts" at the default --limit is never mistaken for a complete archive
// (PATCH amend-2026-07-31: silent --limit truncation).
func archiveWalk(limit, pageSize int, fetch func(n int, cursor string) (items []json.RawMessage, next string, err error), storeItem func(raw json.RawMessage) (bool, error)) (archived, skipped int, exhausted bool, err error) {
	cursor := ""
	seen := map[string]bool{}
	for archived < limit {
		n := pageSize
		if remaining := limit - archived; remaining < n {
			n = remaining
		}
		items, next, err := fetch(n, cursor)
		if err != nil {
			return archived, skipped, false, err
		}
		for _, raw := range items {
			if archived >= limit {
				return archived, skipped, false, nil
			}
			stored, err := storeItem(raw)
			if err != nil {
				return archived, skipped, false, err
			}
			if stored {
				archived++
			} else {
				skipped++
			}
		}
		if next == "" {
			return archived, skipped, true, nil
		}
		if seen[next] {
			return archived, skipped, false, fmt.Errorf("the archive endpoint repeated the page cursor %q; stopped after %d posts", next, archived)
		}
		seen[next] = true
		cursor = next
	}
	return archived, skipped, false, nil
}

// bodyTextToStore decides what body text a post's stored record keeps. A body
// already in the corpus always wins — Upsert replaces the whole stored JSON,
// so dropping it would silently degrade an FTS-indexed corpus back to titles
// and previews (exactly what a --metadata-only re-run over a full archive
// would otherwise do). Only when the corpus holds no body does the mode
// matter: metadata-only stores none, the default asks fetch for one.
func bodyTextToStore(db *store.Store, id string, metadataOnly bool, fetch func() (string, error)) (string, error) {
	if body := storedBodyText(db, id); body != "" {
		return body, nil
	}
	if metadataOnly {
		return "", nil
	}
	return fetch()
}

// storedBodyText returns the body text a previous archive run stored for this
// post id, so re-runs never refetch bodies the corpus already holds.
func storedBodyText(db *store.Store, id string) string {
	prev, err := db.Get("posts", id)
	if err != nil || len(prev) == 0 {
		return ""
	}
	var m struct {
		Body string `json:"_pp_body_text"`
	}
	if json.Unmarshal(prev, &m) != nil {
		return ""
	}
	return m.Body
}

// attachBodyText annotates a stored post with its rendered plain-text body
// (_pp_body_text), which the store's FTS indexer picks up like any other
// string field. Best-effort like tagSourceHost: on any JSON error the item is
// stored unchanged.
func attachBodyText(raw json.RawMessage, body string) json.RawMessage {
	if body == "" {
		return raw
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil {
		return raw
	}
	bb, err := json.Marshal(body)
	if err != nil {
		return raw
	}
	m["_pp_body_text"] = bb
	out, err := json.Marshal(m)
	if err != nil {
		return raw
	}
	return out
}

// tagSourceHost annotates a stored post with the publication host it was
// archived from (_pp_source_host), the join key digest/author-compare use to
// group posts by publication. Best-effort: on any JSON error the item is
// stored unchanged.
func tagSourceHost(raw json.RawMessage, host string) json.RawMessage {
	if host == "" {
		return raw
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil {
		return raw
	}
	hb, err := json.Marshal(host)
	if err != nil {
		return raw
	}
	m["_pp_source_host"] = hb
	out, err := json.Marshal(m)
	if err != nil {
		return raw
	}
	return out
}

// archiveStopHint explains a non-exhausted walk in terms of who stopped it.
// The user's own --limit gets a rerun hint; the dogfood-env cap names itself
// instead — telling a --limit 0 caller to "rerun with --limit 0" would be a
// useless loop (Greptile round-1 finding).
func archiveStopHint(exhausted, dogfoodCapped bool, userLimit, capValue int) string {
	if exhausted {
		return ""
	}
	if dogfoodCapped {
		return fmt.Sprintf("(stopped at %d posts: dogfood mode caps archive walks at %d; run outside dogfood mode for the rest)", capValue, capValue)
	}
	return fmt.Sprintf("(stopped at --limit %d; the archive has more posts — rerun with a higher --limit or --limit 0 for all)", userLimit)
}

// pp:data-source live
func newNovelArchiveCmd(flags *rootFlags) *cobra.Command {
	var limit int
	var sort string
	var dbPath string
	var metadataOnly bool

	cmd := &cobra.Command{
		Use:   "archive <publication>",
		Short: "Archive a whole Substack publication into a local SQLite mirror you can read, search",
		Long: "Archive a Substack publication's posts into the local SQLite corpus for offline read, " +
			"search, and SQL. Accepts a handle (astralcodexten), a bare host (blog.bytebytego.com), or a " +
			"full URL.\n\n" +
			"Walks the archive newest-first until --limit posts are stored or the archive is exhausted " +
			"(the endpoint pages by cursor; the walk is complete when no next page is left). --limit 0 " +
			"removes the cap and walks the whole archive. When the walk stops at --limit instead, the " +
			"output says so (and JSON carries \"exhausted\": false) — an archive is only complete when " +
			"exhausted is true. By default " +
			"each new post's body is also fetched — one keyless request per post, rate-limited — and " +
			"indexed for full-text search: free posts index their full text, paid posts the public " +
			"preview (a full paid body requires your own session; see the read command). Bodies already " +
			"in the corpus are never refetched, so re-runs are cheap and incremental. --metadata-only " +
			"skips body fetching; search then covers titles and previews only.",
		Example: "  substack-reader-pp-cli archive astralcodexten --limit 0",
		// No mcp:read-only annotation: archive WRITES the local SQLite corpus
		// (db.Upsert + db.SaveSyncState below), so per the MCP readOnlyHint
		// contract ("does not modify its environment") it is not read-only. It
		// inherits the conservative default, matching the other store-writing
		// command (sync). read/digest/author-compare stay read-only — they only
		// read Substack or the local corpus, never write it.
		//
		// pp:happy-args gives the live-dogfood probe a real <publication> so
		// happy_path/json_fidelity execute instead of skipping on the non-ID
		// positional. On its own that is not coverage: the harness dry-runs a
		// writer's happy path and discards dry-run results (cli-printing-press
		// #4539). pp:live-happy-path (#4872) lets `dogfood --live
		// --allow-destructive` run that happy path once for real from a scratch
		// directory, which is safe here: five keyless GETs of a public archive
		// and a write to the sandboxed local corpus.
		Annotations: map[string]string{
			"pp:happy-args":      "publication=astralcodexten;--limit=5",
			"pp:live-happy-path": "true",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "archive")
			}
			// archive exists to copy a publication into the local store, so it
			// refuses under the operator's no-local-data switch, like sync.
			if err := archiveAllowed(); err != nil {
				return err
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("a <publication> (handle, host, or URL) is required"))
			}
			base := substack.ResolveHost(args[0])
			if base == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("could not resolve publication %q", args[0]))
			}
			sourceHost := strings.TrimPrefix(base, "https://")

			// A full archive walk is one command but MANY requests (pages plus
			// one body fetch per new post), so the 60s default of --timeout
			// ("Request timeout") must not cap the whole walk — a ~100-post
			// first archive takes longer than that by design (rate-limited).
			// Each request stays bounded by the client's own per-request
			// timeout; an EXPLICIT --timeout opts into a whole-walk deadline.
			ctx := cmd.Context()
			cancel := func() {}
			if cmd.Flags().Changed("timeout") {
				ctx, cancel = boundCtx(cmd.Context(), flags)
			}
			defer cancel()

			if dbPath == "" {
				dbPath = defaultDBPath("substack-reader-pp-cli")
			}
			db, err := store.OpenWithContext(ctx, dbPath)
			if err != nil {
				return fmt.Errorf("opening database: %w", err)
			}
			defer db.Close()

			const dogfoodPostCap = 50
			// --limit 0 (or negative) means "walk the whole archive"; the walk
			// still ends on the last page, which has no next cursor.
			userLimit := limit
			if limit <= 0 {
				limit = int(^uint(0) >> 1) // math.MaxInt without the import
			}
			// The dogfood cap is OURS, not the user's: keep userLimit intact
			// and remember who stopped the walk, so the stop hint never tells
			// a --limit 0 caller to "rerun with --limit 0".
			dogfoodCapped := false
			if cliutil.IsDogfoodEnv() && limit > dogfoodPostCap {
				limit = dogfoodPostCap
				dogfoodCapped = true
			}

			sc := substack.NewClient()
			bodies, bodyErrs := 0, 0
			archived, skipped, exhausted, err := archiveWalk(limit, substack.MaxArchivePageSize,
				func(n int, cursor string) ([]json.RawMessage, string, error) {
					items, next, err := sc.FetchArchivePage(ctx, base, sort, n, cursor)
					if err != nil {
						return nil, "", fmt.Errorf("fetching archive: %w", err)
					}
					return items, next, nil
				},
				func(raw json.RawMessage) (bool, error) {
					s, _ := substack.Summarize(raw)
					id := s.ID.String()
					if id == "" {
						return false, nil
					}
					// Tag each post with the publication host we archived it
					// from, so digest/author-compare can attribute posts to a
					// publication without relying on canonical_url parsing. The
					// key is stable across runs because the same user argument
					// resolves to the same host (playbook B5: store the
					// user-facing identifier alongside the record).
					raw = tagSourceHost(raw, sourceHost)
					body, bodyErr := bodyTextToStore(db, id, metadataOnly, func() (string, error) {
						if s.Slug == "" {
							return "", nil
						}
						post, ferr := sc.FetchPost(ctx, base, s.Slug)
						if ferr != nil {
							// A canceled/expired context means every further
							// fetch fails too — abort instead of spraying
							// one warning per remaining post.
							if ctx.Err() != nil {
								return "", fmt.Errorf("fetching body for %s: %w", s.Slug, ferr)
							}
							bodyErrs++
							fmt.Fprintf(cmd.ErrOrStderr(), "warning: fetching body for %s: %v\n", s.Slug, ferr)
							return "", nil
						}
						meta, perr := substack.ParsePostMeta(post)
						if perr != nil {
							bodyErrs++
							fmt.Fprintf(cmd.ErrOrStderr(), "warning: parsing body for %s: %v\n", s.Slug, perr)
							return "", nil
						}
						b := substack.HTMLToText(meta.BodyHTML)
						if b != "" {
							bodies++
						}
						return b, nil
					})
					if bodyErr != nil {
						return false, bodyErr
					}
					raw = attachBodyText(raw, body)
					// The write replaces the post's whole record: carry over the
					// full text a `read` stored, or this re-run would turn it back
					// into the anonymous preview the archive endpoint serves. The
					// stored record is read inside the write, so a read that lands
					// while this post's body is being fetched is kept too.
					if _, err := db.UpsertWith("posts", id, func(prev json.RawMessage) (json.RawMessage, bool) {
						return keepReadFields(prev, raw), true
					}); err != nil {
						return false, fmt.Errorf("storing post %s: %w", id, err)
					}
					return true, nil
				})
			if err != nil {
				return err
			}

			// Stamp sync state so the framework's local-first commands (search,
			// digest) trust the corpus. The generated store ships SaveSyncState
			// but nothing on a hand-built populate path calls it — the playbook's
			// meta-pattern 8 ("sync_state never stamped on a novel populate path").
			if archived > 0 {
				_ = db.SaveSyncState("posts", "", archived)
			}

			if flags.asJSON || flags.agent {
				enc := json.NewEncoder(cmd.OutOrStdout())
				enc.SetIndent("", "  ")
				return enc.Encode(map[string]any{
					"publication":    base,
					"archived":       archived,
					"skipped":        skipped,
					"bodies_fetched": bodies,
					"body_errors":    bodyErrs,
					"exhausted":      exhausted,
					"db":             dbPath,
				})
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Archived %d posts from %s into %s\n", archived, base, dbPath)
			if hint := archiveStopHint(exhausted, dogfoodCapped, userLimit, dogfoodPostCap); hint != "" {
				fmt.Fprintf(cmd.OutOrStdout(), "  %s\n", hint)
			}
			if !metadataOnly {
				fmt.Fprintf(cmd.OutOrStdout(), "  (%d post bodies fetched for full-text search", bodies)
				if bodyErrs > 0 {
					fmt.Fprintf(cmd.OutOrStdout(), ", %d body fetches failed", bodyErrs)
				}
				fmt.Fprintln(cmd.OutOrStdout(), ")")
			}
			if skipped > 0 {
				fmt.Fprintf(cmd.OutOrStdout(), "  (%d items skipped: missing id)\n", skipped)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Search them offline: substack-reader-pp-cli search \"<term>\"\n")
			return nil
		},
	}
	cmd.Flags().IntVar(&limit, "limit", 50, "maximum posts to archive (0 = no cap, walk the whole archive)")
	cmd.Flags().StringVar(&sort, "sort", "new", "archive sort order: new | top | community")
	cmd.Flags().StringVar(&dbPath, "db", "", "database path (default: standard location)")
	cmd.Flags().BoolVar(&metadataOnly, "metadata-only", false, "skip fetching post bodies (faster; search covers titles and previews only)")
	return cmd
}

// archiveAllowed applies the operator's no-local-data switch to archive, with
// the same wording root.go uses for sync and workflow archive.
func archiveAllowed() error {
	if localDataDisabled() {
		return fmt.Errorf("archive is disabled while %s=1: it would save API data to the local store", noLocalDataEnvVar)
	}
	return nil
}
