package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/snapshots"
	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/store"
)

func TestVistaSearchUnmatchedQueriesRemainSuccessful(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mirror.db")
	db, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Upsert("posts", "synthetic", json.RawMessage(`{"id":"synthetic","message":"known campaign"}`)); err != nil {
		db.Close()
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{"nonexistent-campaign-token", "~~~"} {
		t.Run(query, func(t *testing.T) {
			cmd := newVistaSearch(&rootFlags{asJSON: true})
			var out, hints bytes.Buffer
			cmd.SetOut(&out)
			cmd.SetErr(&hints)
			cmd.SetArgs([]string{query, "--db", path})
			if err := cmd.Execute(); err != nil {
				t.Fatalf("an unmatched search is a valid empty result: %v", err)
			}
			if strings.TrimSpace(out.String()) != "[]" {
				t.Fatalf("unmatched search returned %s", out.String())
			}
			if cmd.Annotations["pp:no-error-path-probe"] != "true" {
				t.Fatal("matrix must not invent invalid text semantics for search")
			}
		})
	}
	cmd := newVistaSearch(&rootFlags{asJSON: true})
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{" ", "--db", path})
	if err := cmd.Execute(); err == nil || ExitCode(err) != 2 {
		t.Fatalf("actual empty input must remain invalid: %v", err)
	}
}

func TestVistaSnapshotShowRequiresAnExistingObservation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "snapshots.db")
	show := func() (string, error) {
		cmd := newVistaSnapshotShow(&rootFlags{asJSON: true}, &path)
		if cmd.Annotations["pp:happy-args"] != "id=example-value" {
			t.Fatal("retained snapshot IDs require a real local fixture")
		}
		var out, hints bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&hints)
		cmd.SetArgs([]string{"1"})
		err := cmd.Execute()
		return out.String(), err
	}
	if _, err := show(); err == nil || ExitCode(err) != 3 {
		t.Fatalf("missing DB must remain not-found: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("reading missing snapshots created a DB")
	}
	db, err := snapshots.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := show(); err == nil || ExitCode(err) != 3 {
		t.Fatalf("existing empty DB must remain not-found: %v", err)
	}
	db, err = snapshots.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	id, err := db.Save(context.Background(), snapshots.Snapshot{Operation: "profilesSearch", FetchedAt: time.Now(), Scope: map[string]any{}, Rows: []map[string]any{{"id": "synthetic", "status": "ok"}}})
	if err != nil {
		db.Close()
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if id != 1 {
		t.Fatalf("unexpected synthetic fixture ID=%d", id)
	}
	out, err := show()
	if err != nil {
		t.Fatal(err)
	}
	var retained snapshots.Snapshot
	if err := json.Unmarshal([]byte(out), &retained); err != nil {
		t.Fatal(err)
	}
	if retained.ID != id || len(retained.Rows) != 1 || retained.Rows[0]["id"] != "synthetic" {
		t.Fatalf("retained observation changed: %#v", retained)
	}
}
