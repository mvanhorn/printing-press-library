// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/bluesky/internal/cliutil/testenv"
	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/bluesky/internal/store"
)

// A run whose fetch overlapped a newer run's save must not diff against or
// overwrite the newer snapshot.
func TestGraphDiffRejectsStaleFetch(t *testing.T) {
	ctx := context.Background()
	db, err := store.OpenWithContext(ctx, filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.DB().ExecContext(ctx, graphSnapshotSchema); err != nil {
		t.Fatal(err)
	}
	const did, edge = "did:plc:alice", "followers"

	// Older run reads the revision (no snapshot yet), then starts fetching.
	olderStart, err := loadSnapshotRevision(ctx, db.DB(), did, edge)
	if err != nil || olderStart != "" {
		t.Fatalf("initial revision = %q, %v", olderStart, err)
	}
	// Newer run fetches and saves while the older one is still paging.
	if err := saveGraphSnapshot(ctx, db.DB(), did, edge, "2026-12-05T10:00:00.123Z", mkProfiles("a", "b"), true); err != nil {
		t.Fatal(err)
	}
	// Older run finishes and loads the snapshot inside its transaction.
	tx, err := db.DB().BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback() //nolint:errcheck
	prev, err := loadGraphSnapshot(ctx, tx, did, edge)
	if err != nil {
		t.Fatal(err)
	}
	if err := checkSnapshotUnchanged(olderStart, prev); err == nil || !strings.Contains(err.Error(), "newer snapshot") {
		t.Fatalf("stale fetch accepted: %v", err)
	}
	// A run that started after the newer save sees the same revision and proceeds.
	if err := checkSnapshotUnchanged("2026-12-05T10:00:00.123Z", prev); err != nil {
		t.Fatalf("current revision rejected: %v", err)
	}
	if err := checkSnapshotUnchanged("", nil); err != nil {
		t.Fatalf("first run rejected: %v", err)
	}
}

// BLUESKY_NO_LOCAL_DATA=1 must refuse the store-writing novel commands before
// any network call or store initialization.
func TestNoLocalDataRefusesStoreWriters(t *testing.T) {
	for _, args := range [][]string{
		{"fresh", "atproto"},
		{"graph", "diff", "bsky.app"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			testenv.Isolate(t)
			t.Setenv(noLocalDataEnvVar, "1")
			t.Setenv("BLUESKY_BASE_URL", "http://127.0.0.1:1")
			cmd := RootCmd()
			cmd.SetArgs(args)
			var out bytes.Buffer
			cmd.SetOut(&out)
			cmd.SetErr(&out)
			err := cmd.Execute()
			if err == nil || !strings.Contains(err.Error(), noLocalDataEnvVar) {
				t.Fatalf("%v: err = %v, want refusal naming %s", args, err, noLocalDataEnvVar)
			}
			if strings.Contains(err.Error(), "fetching") || strings.Contains(err.Error(), "searching") || strings.Contains(err.Error(), "resolving") {
				t.Fatalf("%v: refusal came after a network call: %v", args, err)
			}
		})
	}
	t.Setenv(noLocalDataEnvVar, "1")
	if _, err := openWritableStore(context.Background()); err == nil {
		t.Fatal("openWritableStore opened a store while local data is disabled")
	}
}

type escapingBuffer struct{ bytes.Buffer }

func (*escapingBuffer) EscapesTerminalControls() bool { return true }

// Remote post text is escaped for a terminal while its line breaks survive.
func TestTerminalLinesEscapesControlsKeepsBreaks(t *testing.T) {
	w := &escapingBuffer{}
	got := terminalLines(w, "hello\x1b[2Jworld\nsecond\x1b]0;pwn\x07line", "\n  ")
	if strings.ContainsRune(got, '\x1b') || strings.ContainsRune(got, '\x07') {
		t.Fatalf("control bytes survived: %q", got)
	}
	if strings.Count(got, "\n  ") != 1 {
		t.Fatalf("line break not kept with indent: %q", got)
	}
	if plain := terminalLines(&bytes.Buffer{}, "a\nb", "\n  "); plain != "a\n  b" {
		t.Fatalf("non-terminal output changed: %q", plain)
	}
}
