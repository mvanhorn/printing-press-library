package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/marketing/pinclicks/internal/store"
	"github.com/spf13/cobra"
)

func TestCaptureBestEffortHonorsNoLocalData(t *testing.T) {
	t.Setenv("PINCLICKS_NO_LOCAL_DATA", "1")
	t.Setenv("HOME", t.TempDir())
	called := false
	cmd := &cobra.Command{}
	captureBestEffort(cmd, &rootFlags{}, func(*store.Store) error { called = true; return nil })
	if called {
		t.Fatal("snapshot save ran despite PINCLICKS_NO_LOCAL_DATA=1")
	}
}

func TestMergeLiveSnapshot(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	old := []store.ResourceSnapshot{{Kind: "rankings", Key: "all", CapturedAt: at.Add(-time.Hour), Data: json.RawMessage(`[]`)}}
	got := mergeLiveSnapshot(old, "rankings", "all", json.RawMessage(`[{"keyword":"garden ideas"}]`), at)
	if len(got) != 2 || !got[1].CapturedAt.Equal(at) {
		t.Fatalf("live snapshot not appended as newest: %+v", got)
	}
	if again := mergeLiveSnapshot(got, "rankings", "all", json.RawMessage(`[]`), at); len(again) != 2 {
		t.Fatalf("already-stored live snapshot duplicated: %d", len(again))
	}
	if none := mergeLiveSnapshot(old, "rankings", "all", nil, at); len(none) != 1 {
		t.Fatalf("empty live payload should not be appended")
	}
}

func TestAccountsShowDryRunDoesNotFetch(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	cmd := RootCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"accounts", "show", "example_user", "--dry-run", "--json"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("accounts show --dry-run failed: %v\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), `"dry_run"`) {
		t.Fatalf("expected a dry-run envelope, got %s", out.String())
	}
}
