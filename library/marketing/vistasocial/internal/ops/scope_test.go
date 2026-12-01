package ops

import (
	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/snapshots"
	"testing"
	"time"
)

func scopedEmptyPosts() *snapshots.Snapshot {
	return &snapshots.Snapshot{Operation: "postsSearch", Complete: true, Scope: map[string]any{"profile_ids": []string{"1"}, "status": []string{"SCHEDULED"}, "dateFrom": "2026-11-02", "dateTo": "2026-11-08", "timezone": "America/Monterrey"}, Projection: []string{"id", "profile_id", "status", "publish_at"}, Rows: []map[string]any{}, Meta: map[string]any{}}
}
func TestOperationalAbsenceRequiresTheRequestedScope(t *testing.T) {
	window := WindowOptions{ProfileIDs: []string{"1"}, From: "2026-11-02", To: "2026-11-08", Timezone: "America/Monterrey"}
	profiles := &snapshots.Snapshot{Complete: true, Projection: []string{"id", "status"}, Rows: []map[string]any{{"id": "1", "status": "ok"}}, Meta: map[string]any{}}
	for _, tc := range []struct {
		name     string
		mutate   func(*snapshots.Snapshot, *WindowOptions)
		complete bool
	}{
		{"matching empty calendar", func(*snapshots.Snapshot, *WindowOptions) {}, true},
		{"different dates", func(s *snapshots.Snapshot, _ *WindowOptions) {
			s.Scope["dateFrom"] = "2026-10-01"
			s.Scope["dateTo"] = "2026-10-02"
		}, false},
		{"narrow tags", func(s *snapshots.Snapshot, _ *WindowOptions) { s.Scope["tags"] = []string{"campaign"} }, false},
		{"direct lookup", func(s *snapshots.Snapshot, _ *WindowOptions) { s.Scope["publication_ids"] = []string{"one-post"} }, false},
		{"different timezone", func(s *snapshots.Snapshot, _ *WindowOptions) { s.Scope["timezone"] = "Etc/UTC" }, false},
		{"unbounded dates requested", func(_ *snapshots.Snapshot, o *WindowOptions) { o.From = ""; o.To = "" }, false},
		{"other profile requested", func(_ *snapshots.Snapshot, o *WindowOptions) { o.ProfileIDs = []string{"2"} }, false},
		{"all profiles requested", func(_ *snapshots.Snapshot, o *WindowOptions) { o.ProfileIDs = nil }, false},
		{"projection omits status", func(s *snapshots.Snapshot, _ *WindowOptions) {
			s.Projection = []string{"id", "profile_id", "publish_at"}
		}, false},
		{"partial fetch", func(s *snapshots.Snapshot, _ *WindowOptions) { s.Complete = false }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := scopedEmptyPosts()
			o := window
			tc.mutate(s, &o)
			c, err := Collisions(s, o)
			if err != nil {
				t.Fatal(err)
			}
			r, err := Readiness(s, profiles, o, time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC))
			if err != nil {
				t.Fatal(err)
			}
			for name, result := range map[string]Result{"collisions": c, "readiness": r} {
				if len(result.Results) != 0 || result.Meta["complete"] != tc.complete {
					t.Fatalf("%s empty result incorrectly certified: %#v", name, result)
				}
			}
		})
	}
}

func TestWaitingDoesNotClearItemsExcludedByReceivedWindow(t *testing.T) {
	now := time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC)
	options := WaitingOptions{WindowOptions: WindowOptions{ProfileIDs: []string{"1"}}, Now: now, OlderThan: 7 * 24 * time.Hour}
	for _, tc := range []struct {
		name       string
		scope      map[string]any
		projection []string
		complete   bool
	}{
		{"whole unanswered profile", map[string]any{}, []string{"inbox_id", "profile_id", "received"}, true},
		{"recent selection excludes old backlog", map[string]any{"received_after": "2026-11-01T00:00:00Z"}, []string{"inbox_id", "profile_id", "received"}, false},
		{"received before excludes matching younger items", map[string]any{"received_before": "2026-10-01T00:00:00Z"}, []string{"inbox_id", "profile_id", "received"}, false},
		{"before covers age range", map[string]any{"received_before": "2026-10-27T00:00:00Z"}, []string{"inbox_id", "profile_id", "received"}, true},
		{"seen filter narrows unanswered", map[string]any{"seen": false}, []string{"inbox_id", "profile_id", "received"}, false},
		{"projection cannot establish age", map[string]any{}, []string{"inbox_id", "profile_id"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.scope["has_replies"] = false
			tc.scope["profile_id"] = []string{"1"}
			s := &snapshots.Snapshot{Operation: "inboxSearch", Complete: true, Scope: tc.scope, Projection: tc.projection, Rows: []map[string]any{}, Meta: map[string]any{}}
			r, err := Waiting(s, nil, options)
			if err != nil {
				t.Fatal(err)
			}
			if len(r.Results) != 0 || r.Meta["complete"] != tc.complete {
				t.Fatalf("empty backlog certification=%#v", r)
			}
		})
	}
}

func TestMissingProjectedFieldsRetainObservedMatchesWithoutAbsenceClaims(t *testing.T) {
	p := scopedEmptyPosts()
	p.Rows = []map[string]any{post("first", "1", "SCHEDULED", "2026-11-03T18:00:00Z"), post("second", "1", "SCHEDULED", "2026-11-03T18:00:00Z"), {"id": "without-status", "profile_id": "1", "publish_at": "2026-11-03T18:00:00Z"}}
	o := WindowOptions{ProfileIDs: []string{"1"}, From: "2026-11-02", To: "2026-11-08", Timezone: "America/Monterrey"}
	r, err := Collisions(p, o)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Results) != 1 || r.Meta["complete"] != false {
		t.Fatalf("observed collisions lost or incomplete projection certified: %#v", r)
	}
	c, err := Coverage(p, nil, CoverageOptions{WindowOptions: o, Minimum: 3})
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range c.Results {
		if row["state"] == "below_target" {
			t.Fatal("missing status manufactured a definitive publishing gap")
		}
	}
}
