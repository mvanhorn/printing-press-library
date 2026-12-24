// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/bluesky/internal/store"
)

// Local persistence for graph diff: the snapshot schema, load/save, and the
// revision check that keeps overlapping runs from clobbering each other.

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

// errLocalDataDisabled refuses commands whose output depends on writing to
// the local store while the operator has turned local data off.
func errLocalDataDisabled(command string) error {
	return fmt.Errorf("%s is disabled while %s=1: it saves API-derived data to the local store", command, noLocalDataEnvVar)
}

// loadSnapshotRevision returns the saved snapshot's taken_at, or "" when no
// snapshot exists. Read before fetching so the save can detect that another
// run replaced the snapshot while this one was paging.
func loadSnapshotRevision(ctx context.Context, db sqlQuerier, actorDID, edge string) (string, error) {
	var takenAt string
	err := db.QueryRowContext(ctx, `SELECT taken_at FROM bsky_graph_snapshot_run WHERE actor_did = ? AND edge = ?`, actorDID, edge).Scan(&takenAt)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return takenAt, err
}

func openWritableStore(ctx context.Context) (*store.Store, error) {
	if localDataDisabled() {
		return nil, fmt.Errorf("local store writes are disabled while %s=1", noLocalDataEnvVar)
	}
	db, err := store.OpenWithContext(ctx, defaultDBPath("bluesky-pp-cli"))
	if err != nil {
		return nil, fmt.Errorf("opening local store: %w", err)
	}
	return db, nil
}

// checkSnapshotUnchanged rejects a run whose fetch overlapped another run
// that saved a newer snapshot: comparing the older member list against it
// would report false changes and overwrite the newer baseline.
func checkSnapshotUnchanged(startRev string, prev *graphSnapshot) error {
	current := ""
	if prev != nil {
		current = prev.takenAt
	}
	if current != startRev {
		return fmt.Errorf("another graph diff run saved a newer snapshot (%s) while this run was fetching; nothing was compared or saved, run again", current)
	}
	return nil
}
