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

	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/cliutil/testenv"
	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/ops"
	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/snapshots"
	"github.com/spf13/cobra"
)

func opsTestCommand(name string, f *rootFlags) *cobra.Command {
	switch name {
	case "coverage":
		return newNovelOpsCoverageCmd(f)
	case "collisions":
		return newNovelOpsCollisionsCmd(f)
	case "waiting":
		return newNovelOpsWaitingCmd(f)
	case "changes":
		return newNovelOpsChangesCmd(f)
	default:
		return newNovelOpsReadinessCmd(f)
	}
}
func opsTestInputs(name string) []string {
	if name == "coverage" {
		return []string{"--from", "2026-11-02", "--to", "2026-11-04", "--timezone", "America/Monterrey", "--minimum", "1"}
	}
	return nil
}
func decodeOpsOutput(t *testing.T, cmd *cobra.Command, args []string) (ops.Result, error) {
	t.Helper()
	var out, hints bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&hints)
	cmd.SetArgs(args)
	err := cmd.Execute()
	if err != nil {
		return ops.Result{}, err
	}
	var r ops.Result
	if e := json.Unmarshal(out.Bytes(), &r); e != nil {
		t.Fatalf("invalid operational JSON %q: %v", out.String(), e)
	}
	if r.Results == nil {
		t.Fatalf("results must be [] rather than null: %s", out.String())
	}
	return r, nil
}
func isolateOps(t *testing.T) string {
	t.Helper()
	home := testenv.Isolate(t)
	for _, k := range []string{"VISTA_SOCIAL_API_KEY", "VISTASOCIAL_API_KEY_HEADER", "VISTASOCIAL_AUTH_HEADER", "VISTASOCIAL_ACCESS_TOKEN"} {
		t.Setenv(k, "")
	}
	return filepath.Join(home, "config.toml")
}

func TestOpsMissingMirrorFiveFeaturesStayHonest(t *testing.T) {
	for _, name := range []string{"coverage", "collisions", "waiting", "changes", "readiness"} {
		t.Run(name, func(t *testing.T) {
			cfg := isolateOps(t)
			path := filepath.Join(t.TempDir(), "absent.db")
			cmd := opsTestCommand(name, &rootFlags{asJSON: true, configPath: cfg})
			args := append(opsTestInputs(name), "--db", path)
			r, e := decodeOpsOutput(t, cmd, args)
			if e != nil {
				t.Fatal(e)
			}
			if len(r.Results) != 0 || r.Meta["reason"] != "no_local_mirror" || r.Meta["complete"] != false {
				t.Fatalf("fabricated complete result: %#v", r)
			}
			if _, e := os.Stat(path); !os.IsNotExist(e) {
				t.Fatalf("local report created mirror: %v", e)
			}
			t.Logf("%s missing mirror: results=[] reason=%s complete=false; DB not created", name, r.Meta["reason"])
		})
	}
}

func TestOpsDryRunBeforeRequiredInputsOrAnyIO(t *testing.T) {
	for _, name := range []string{"coverage", "collisions", "waiting", "changes", "readiness"} {
		t.Run(name, func(t *testing.T) {
			cfg := filepath.Join(t.TempDir(), "invalid.toml")
			if e := os.WriteFile(cfg, []byte("invalid [ TOML"), 0600); e != nil {
				t.Fatal(e)
			}
			cmd := opsTestCommand(name, &rootFlags{asJSON: true, dryRun: true, configPath: cfg})
			var out bytes.Buffer
			cmd.SetOut(&out)
			cmd.SetErr(&bytes.Buffer{})
			cmd.SetArgs([]string{"--db", filepath.Join(t.TempDir(), "absent", "bad.db")})
			if e := cmd.Execute(); e != nil {
				t.Fatalf("dry-run touched config/DB before returning: %v", e)
			}
			if !json.Valid(out.Bytes()) {
				t.Fatalf("dry-run not JSON: %s", out.String())
			}
		})
	}
}

func TestOpsSnapshotScopeAndBehaviorIntegration(t *testing.T) {
	cfg := isolateOps(t)
	path := filepath.Join(t.TempDir(), "mirror.db")
	db, e := snapshots.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	now := time.Now()
	future := now.Add(48 * time.Hour).UTC().Format(time.RFC3339)
	saves := []snapshots.Snapshot{
		{Operation: "profilesSearch", FetchedAt: now, Scope: map[string]any{}, Complete: true, Rows: []map[string]any{{"id": "1", "name": "Acme", "status": "suspended", "status_detail": "Network suspension"}}},
		{Operation: "postsSearch", FetchedAt: now, Scope: map[string]any{"profile_ids": []string{"1"}, "status": []string{"SCHEDULED"}}, Complete: true, Rows: []map[string]any{{"id": "a", "profile_id": "1", "status": "SCHEDULED", "publish_at": future}, {"id": "b", "profile_id": "1", "status": "SCHEDULED", "publish_at": future}}},
		{Operation: "inboxSearch", FetchedAt: now, Scope: map[string]any{"has_replies": false, "profile_id": []string{"1"}}, Complete: true, Rows: []map[string]any{{"inbox_id": "i", "profile_id": "1", "received": now.Add(-72 * time.Hour).UTC().Format(time.RFC3339), "seen": true}}},
	}
	for _, s := range saves {
		if _, e = db.Save(context.Background(), s); e != nil {
			t.Fatal(e)
		}
	}
	if e = db.Close(); e != nil {
		t.Fatal(e)
	}
	for _, name := range []string{"collisions", "waiting", "readiness"} {
		t.Run(name, func(t *testing.T) {
			r, e := decodeOpsOutput(t, opsTestCommand(name, &rootFlags{asJSON: true, configPath: cfg}), []string{"--db", path})
			if e != nil || len(r.Results) == 0 {
				t.Fatalf("snapshot analysis did not run: %#v %v", r, e)
			}
			t.Logf("%s actual SQLite snapshot result=%v", name, r.Results)
		})
	}
	r, e := decodeOpsOutput(t, opsTestCommand("changes", &rootFlags{asJSON: true, configPath: cfg}), []string{"--db", path})
	if e != nil || len(r.Results) != 0 || !strings.Contains(ops.Text(r.Meta["reason"]), "no_compatible_baseline") {
		t.Fatalf("one baseline fabricated changes: %#v %v", r, e)
	}
	db, e = snapshots.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	_, e = db.Save(context.Background(), snapshots.Snapshot{Operation: "profilesSearch", FetchedAt: now, Rows: []map[string]any{}, Meta: map[string]any{"auth_scope": "other-account"}})
	db.Close()
	if e != nil {
		t.Fatal(e)
	}
	_, e = decodeOpsOutput(t, opsTestCommand("readiness", &rootFlags{asJSON: true, configPath: cfg}), []string{"--db", path})
	if e == nil || !strings.Contains(e.Error(), "authentication scope differs") {
		t.Fatalf("cross-account mirror accepted: %v", e)
	}
	t.Log("cross-account snapshot mirror refused before join")
}

func TestOpsRejectLiveSourceBeforeReadingMirror(t *testing.T) {
	for _, name := range []string{"coverage", "collisions", "waiting", "changes", "readiness"} {
		t.Run(name, func(t *testing.T) {
			cmd := opsTestCommand(name, &rootFlags{asJSON: true, dataSource: "live"})
			var out bytes.Buffer
			cmd.SetOut(&out)
			cmd.SetErr(&out)
			cmd.SetArgs(opsTestInputs(name))
			e := cmd.Execute()
			if e == nil || !strings.Contains(e.Error(), "no live equivalent") {
				t.Fatalf("live source accepted: %v", e)
			}
		})
	}
}

func TestOpsLatestCompatibleScopeSelectors(t *testing.T) {
	history := []snapshots.Snapshot{
		{ID: 4, Operation: "inboxSearch", Scope: map[string]any{"seen": false}},
		{ID: 3, Operation: "inboxSearch", Scope: map[string]any{"has_replies": false, "profile_id": []string{"1"}}},
		{ID: 2, Operation: "postsSearch", Scope: map[string]any{"status": []string{"PUBLISHED"}, "profile_ids": []string{"1"}}},
		{ID: 1, Operation: "postsSearch", Scope: map[string]any{"status": []string{"SCHEDULED"}, "profile_ids": []string{"1"}, "dateFrom": "2026-11-02", "dateTo": "2026-11-04", "timezone": "America/Monterrey"}},
	}
	if s := unansweredOpsSnapshot(history, []string{"1"}); s == nil || s.ID != 3 {
		t.Fatalf("newer seen-filter snapshot displaced unanswered scope: %#v", s)
	}
	if s := scheduledOpsSnapshot(history, []string{"1"}); s == nil || s.ID != 1 {
		t.Fatalf("published-only snapshot displaced scheduled scope: %#v", s)
	}
	if s := scheduledOpsSnapshot(history, []string{"99"}); s != nil {
		t.Fatalf("selected different profile scope: %#v", s)
	}
	o := ops.CoverageOptions{WindowOptions: ops.WindowOptions{ProfileIDs: []string{"1"}, From: "2026-11-02", To: "2026-11-04", Timezone: "America/Monterrey"}, Statuses: []string{"SCHEDULED"}, Minimum: 1}
	if s := coverageOpsSnapshot(history, o); s == nil || s.ID != 1 {
		t.Fatalf("failed to select compatible calendar scope: %#v", s)
	}
	t.Log("latest-compatible selection: unanswered=3 scheduled=1 coverage=1; mismatched profile rejected")
}

func TestOpsWindowSelectorsPreferScopeThatCanAnswerRequest(t *testing.T) {
	o := ops.WindowOptions{ProfileIDs: []string{"1"}, From: "2026-11-02", To: "2026-11-08", Timezone: "America/Monterrey"}
	posts := []snapshots.Snapshot{
		{ID: 2, Operation: "postsSearch", Scope: map[string]any{"profile_ids": []string{"1"}, "status": []string{"SCHEDULED"}, "dateFrom": "2026-10-01", "dateTo": "2026-10-02", "timezone": "America/Monterrey"}, Projection: []string{"id", "profile_id", "status", "publish_at"}},
		{ID: 1, Operation: "postsSearch", Scope: map[string]any{"profile_ids": []string{"1"}, "status": []string{"SCHEDULED"}, "dateFrom": "2026-11-02", "dateTo": "2026-11-08", "timezone": "America/Monterrey"}, Projection: []string{"id", "profile_id", "status", "publish_at"}},
	}
	if s := scheduledOpsWindowSnapshot(posts, o); s == nil || s.ID != 1 {
		t.Fatal("newer unrelated calendar displaced the requested window")
	}
	now := time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC)
	waiting := ops.WaitingOptions{WindowOptions: ops.WindowOptions{ProfileIDs: []string{"1"}}, Now: now, OlderThan: 7 * 24 * time.Hour}
	inbox := []snapshots.Snapshot{
		{ID: 4, Operation: "inboxSearch", Scope: map[string]any{"has_replies": false, "profile_id": []string{"1"}, "received_after": "2026-11-01T00:00:00Z"}, Projection: []string{"inbox_id", "profile_id", "received"}},
		{ID: 3, Operation: "inboxSearch", Scope: map[string]any{"has_replies": false, "profile_id": []string{"1"}}, Projection: []string{"inbox_id", "profile_id", "received"}},
	}
	if s := unansweredOpsWindowSnapshot(inbox, waiting); s == nil || s.ID != 3 {
		t.Fatal("recent-only inbox displaced an observation of the old backlog")
	}
}
