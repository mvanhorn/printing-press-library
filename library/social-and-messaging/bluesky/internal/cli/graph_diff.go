// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/bluesky/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/bluesky/internal/store"

	"github.com/spf13/cobra"
)

const graphSnapshotSchema = `
CREATE TABLE IF NOT EXISTS bsky_graph_snapshot (
	actor_did TEXT NOT NULL,
	edge TEXT NOT NULL,
	member_did TEXT NOT NULL,
	handle TEXT,
	PRIMARY KEY (actor_did, edge, member_did)
);
CREATE TABLE IF NOT EXISTS bsky_graph_snapshot_run (
	actor_did TEXT NOT NULL,
	edge TEXT NOT NULL,
	taken_at TEXT NOT NULL,
	member_count INTEGER NOT NULL,
	complete INTEGER NOT NULL,
	PRIMARY KEY (actor_did, edge)
);`

type graphMember struct {
	DID    string `json:"did"`
	Handle string `json:"handle"`
}

type graphDiffView struct {
	Actor          string        `json:"actor"`
	ActorDID       string        `json:"actor_did"`
	Edge           string        `json:"edge"`
	Baseline       bool          `json:"baseline"`
	PreviousAt     string        `json:"previous_at,omitempty"`
	TakenAt        string        `json:"taken_at"`
	Count          int           `json:"count"`
	PreviousCount  int           `json:"previous_count,omitempty"`
	Complete       bool          `json:"complete"`
	ScannedPages   int           `json:"scanned_pages"`
	Added          []graphMember `json:"added"`
	Removed        []graphMember `json:"removed"`
	AddedTracked   bool          `json:"added_tracked"`
	RemovedTracked bool          `json:"removed_tracked"`
	Saved          bool          `json:"saved"`
	Note           string        `json:"note,omitempty"`
}

func edgeMethod(edge string) (method, field string, err error) {
	switch edge {
	case "followers":
		return "app.bsky.graph.getFollowers", "followers", nil
	case "follows":
		return "app.bsky.graph.getFollows", "follows", nil
	}
	return "", "", fmt.Errorf("--edge must be followers or follows, got %q", edge)
}

type graphSnapshot struct {
	takenAt  string
	complete bool
	count    int
	members  map[string]string
}

// loadGraphSnapshot drains the previous snapshot into memory before any
// further queries run on the connection.
func loadGraphSnapshot(ctx context.Context, db sqlQuerier, actorDID, edge string) (*graphSnapshot, error) {
	var snap graphSnapshot
	var complete int
	err := db.QueryRowContext(ctx, `SELECT taken_at, member_count, complete FROM bsky_graph_snapshot_run WHERE actor_did = ? AND edge = ?`, actorDID, edge).
		Scan(&snap.takenAt, &snap.count, &complete)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	snap.complete = complete == 1
	snap.members = map[string]string{}
	rows, err := db.QueryContext(ctx, `SELECT member_did, COALESCE(handle, '') FROM bsky_graph_snapshot WHERE actor_did = ? AND edge = ?`, actorDID, edge)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var did, handle string
		if err := rows.Scan(&did, &handle); err != nil {
			return nil, err
		}
		snap.members[did] = handle
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return &snap, nil
}

func saveGraphSnapshot(ctx context.Context, tx sqlQuerier, actorDID, edge, takenAt string, members []bskyProfile, complete bool) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM bsky_graph_snapshot WHERE actor_did = ? AND edge = ?`, actorDID, edge); err != nil {
		return err
	}
	stmt, err := tx.PrepareContext(ctx, `INSERT OR REPLACE INTO bsky_graph_snapshot (actor_did, edge, member_did, handle) VALUES (?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, m := range members {
		if _, err := stmt.ExecContext(ctx, actorDID, edge, m.DID, m.Handle); err != nil {
			return err
		}
	}
	c := 0
	if complete {
		c = 1
	}
	if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO bsky_graph_snapshot_run (actor_did, edge, taken_at, member_count, complete) VALUES (?, ?, ?, ?, ?)`,
		actorDID, edge, takenAt, len(members), c); err != nil {
		return err
	}
	return nil
}

// diffGraph compares a previous snapshot to the current member list.
// Removals are only meaningful when both snapshots covered the whole list.
// Additions are only meaningful when the previous snapshot covered the whole
// list; otherwise accounts past its page cap would look new.
func diffGraph(prev *graphSnapshot, current []bskyProfile, currentComplete bool) (added, removed []graphMember, addedTracked, removedTracked bool) {
	added = make([]graphMember, 0)
	removed = make([]graphMember, 0)
	if prev == nil {
		return added, removed, false, false
	}
	now := make(map[string]bool, len(current))
	addedTracked = prev.complete
	for _, m := range current {
		now[m.DID] = true
		if _, ok := prev.members[m.DID]; !ok && addedTracked {
			added = append(added, graphMember{DID: m.DID, Handle: m.Handle})
		}
	}
	removedTracked = prev.complete && currentComplete
	if removedTracked {
		for did, handle := range prev.members {
			if !now[did] {
				removed = append(removed, graphMember{DID: did, Handle: handle})
			}
		}
		sort.Slice(removed, func(i, j int) bool { return removed[i].Handle < removed[j].Handle })
	}
	return added, removed, addedTracked, removedTracked
}

func openWritableStore(ctx context.Context) (*store.Store, error) {
	db, err := store.OpenWithContext(ctx, defaultDBPath("bluesky-pp-cli"))
	if err != nil {
		return nil, fmt.Errorf("opening local store: %w", err)
	}
	return db, nil
}

func newNovelGraphDiffCmd(flags *rootFlags) *cobra.Command {
	var edge string
	var maxPages int
	var noSave bool

	cmd := &cobra.Command{
		Use:   "diff [actor]",
		Short: "Find out who followed or unfollowed an account since the last time you checked.",
		Long: "Use this command to see follower changes since the last snapshot. " +
			"Do NOT use it for a one-off follower list; use 'graph followers' instead.\n\n" +
			"Each run pages the account's followers (or follows with --edge follows), compares them with the " +
			"snapshot saved in the local store by the previous run, and saves the new snapshot. The first run " +
			"records a baseline. Unfollows are reported only when both snapshots covered the full list; raise " +
			"--max-pages for large accounts.",
		Example: strings.Trim(`
  bluesky-pp-cli graph diff bsky.app --max-pages 2 --agent
  bluesky-pp-cli graph diff did:plc:oky5czdrnfjpqslsw2a5iclo --edge follows`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":      "false",
			"pp:live-happy-path": "true",
			"pp:data-source":     "live",
			"pp:happy-args":      "actor=jay.bsky.team;--edge=follows;--max-pages=1",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "graph diff")
			}
			if len(args) != 1 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("pass exactly one actor (handle, DID, or bsky.app profile URL)"))
			}
			actor, err := normalizeActor(args[0])
			if err != nil {
				return usageErr(err)
			}
			method, field, err := edgeMethod(edge)
			if err != nil {
				return usageErr(err)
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
			did, err := resolveDID(ctx, c, actor)
			if err != nil {
				return err
			}
			members, pages, complete, err := pageActorList(ctx, c, method, map[string]string{"actor": did}, field, maxPages, true)
			if err != nil {
				return fmt.Errorf("fetching %s of %s: %w", edge, actor, err)
			}

			db, err := openWritableStore(ctx)
			if err != nil {
				return err
			}
			defer db.Close()
			if _, err := db.DB().ExecContext(ctx, graphSnapshotSchema); err != nil {
				return fmt.Errorf("preparing snapshot tables: %w", err)
			}
			// Load and save in one immediate transaction so concurrent runs
			// cannot both diff against the same snapshot.
			tx, err := db.DB().BeginTx(ctx, nil)
			if err != nil {
				return fmt.Errorf("opening snapshot transaction: %w", err)
			}
			defer tx.Rollback() //nolint:errcheck // no-op after commit
			prev, err := loadGraphSnapshot(ctx, tx, did, edge)
			if err != nil {
				return fmt.Errorf("reading previous snapshot: %w", err)
			}
			takenAt := time.Now().UTC().Format(time.RFC3339)
			added, removed, addedTracked, tracked := diffGraph(prev, members, complete)
			// Never replace a complete snapshot with a capped one: that would
			// stop unfollow tracking until the next full run.
			save := !noSave && (prev == nil || !prev.complete || complete)
			view := graphDiffView{
				Actor: actor, ActorDID: did, Edge: edge, Baseline: prev == nil,
				TakenAt: takenAt, Count: len(members), Complete: complete, ScannedPages: pages,
				Added: added, Removed: removed, AddedTracked: addedTracked, RemovedTracked: tracked, Saved: save,
			}
			if prev != nil {
				view.PreviousAt = prev.takenAt
				view.PreviousCount = prev.count
			}
			switch {
			case prev == nil && noSave:
				view.Note = fmt.Sprintf("no saved snapshot yet and --no-save is set, so nothing was recorded (%d accounts read)", len(members))
			case prev == nil:
				view.Note = fmt.Sprintf("baseline snapshot saved with %d accounts; run again later to see changes", len(members))
			case !addedTracked:
				view.Note = "the saved snapshot did not read the full list, so new and lost accounts cannot be told apart; this run replaced it, so the next run can diff"
			case !tracked:
				view.Note = "this run did not read the full list, so unfollows are not tracked and the complete saved snapshot was kept; raise --max-pages to cover the full list"
			}
			if save {
				if err := saveGraphSnapshot(ctx, tx, did, edge, takenAt, members, complete); err != nil {
					return fmt.Errorf("saving snapshot: %w", err)
				}
			}
			if err := tx.Commit(); err != nil {
				return fmt.Errorf("committing snapshot: %w", err)
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			w := cmd.OutOrStdout()
			fmt.Fprintf(w, "%s %s: %d accounts (%s)\n", actor, edge, len(members), takenAt)
			if view.Note != "" {
				fmt.Fprintln(w, view.Note)
			}
			for _, m := range added {
				fmt.Fprintf(w, "+ @%s\n", m.Handle)
			}
			for _, m := range removed {
				fmt.Fprintf(w, "- @%s\n", m.Handle)
			}
			if prev != nil && len(added) == 0 && len(removed) == 0 {
				fmt.Fprintln(w, "No changes since the previous snapshot.")
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&edge, "edge", "followers", "Which list to track: followers or follows")
	cmd.Flags().IntVar(&maxPages, "max-pages", 10, "Maximum pages (100 accounts each) to read")
	cmd.Flags().BoolVar(&noSave, "no-save", false, "Compare without replacing the saved snapshot")
	return cmd
}
