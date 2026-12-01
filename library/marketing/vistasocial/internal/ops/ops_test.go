package ops

import (
	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/snapshots"
	"strings"
	"testing"
	"time"
)

func snap(op string, id int64, scope map[string]any, rows ...map[string]any) *snapshots.Snapshot {
	return &snapshots.Snapshot{ID: id, Operation: op, Scope: scope, Rows: rows, Complete: true, FetchedAt: time.Date(2026, 10, 29, 12, 0, 0, 0, time.UTC), Meta: map[string]any{}}
}
func post(id, profile, status, at string) map[string]any {
	return map[string]any{"id": id, "profile_id": profile, "status": status, "publish_at": at}
}
func coverageScope() map[string]any {
	return map[string]any{"profile_ids": []string{"1", "2"}, "status": []string{"SCHEDULED"}, "dateFrom": "2026-11-02", "dateTo": "2026-11-04", "timezone": "America/Monterrey"}
}
func TestCoverageBehavior(t *testing.T) {
	o := CoverageOptions{WindowOptions: WindowOptions{From: "2026-11-02", To: "2026-11-04", Timezone: "America/Monterrey", ProfileIDs: []string{"1", "2"}}, Minimum: 1}
	p := snap("postsSearch", 1, coverageScope(), post("a", "1", "SCHEDULED", "2026-11-02T12:00:00-06:00"), post("a", "1", "SCHEDULED", "2026-11-02T12:00:00-06:00"), post("wrong-profile", "3", "SCHEDULED", "2026-11-02T12:00:00-06:00"), post("prior-day", "1", "SCHEDULED", "2026-11-02T05:30:00Z"), post("draft", "1", "DRAFT", "2026-11-03T12:00:00-06:00"))
	r, e := Coverage(p, nil, o)
	if e != nil {
		t.Fatal(e)
	}
	if len(r.Results) != 6 {
		t.Fatalf("expected exactly 2 profiles x3 days incl zeros, got %#v", r)
	}
	if r.Results[0]["observed"] != 1 || r.Results[1]["observed"] != 0 || r.Results[1]["state"] != "below_target" {
		t.Fatalf("dedup/filter/zero cells wrong: %#v", r.Results)
	}
	t.Logf("coverage complete: cells=%d first_count=%v zero_state=%s", len(r.Results), r.Results[0]["observed"], r.Results[1]["state"])
	p.Complete = false
	r, e = Coverage(p, nil, o)
	if e != nil || r.Results[1]["state"] != "unknown" || r.Meta["complete"] != false {
		t.Fatalf("partial absence became gap: %#v %v", r, e)
	}
	t.Logf("coverage partial: empty cell state=%s", r.Results[1]["state"])
	p.Complete = true
	p.Scope["timezone"] = "Etc/UTC"
	r, _ = Coverage(p, nil, o)
	if r.Results[1]["state"] != "unknown" {
		t.Fatal("different query timezone claimed coverage")
	}
	o.ProfileIDs = []string{"99"}
	r, _ = Coverage(p, nil, o)
	if len(r.Results) != 3 || r.Results[0]["observed"] != 0 || r.Results[0]["state"] != "unknown" {
		t.Fatalf("wrong profile leaked rows: %#v", r)
	}
}

func TestCollisionsBehavior(t *testing.T) {
	p := snap("postsSearch", 1, map[string]any{"status": []string{"SCHEDULED"}}, post("a", "1", "SCHEDULED", "2026-11-03T12:00:00-06:00"), post("a", "1", "SCHEDULED", "2026-11-03T18:00:00Z"), post("b", "1", "SCHEDULED", "2026-11-03T18:00:00Z"), post("c", "2", "SCHEDULED", "2026-11-03T18:00:00Z"), post("d", "1", "DRAFT", "2026-11-03T18:00:00Z"))
	r, e := Collisions(p, WindowOptions{})
	if e != nil {
		t.Fatal(e)
	}
	if len(r.Results) != 1 || r.Results[0]["count"] != 2 || r.Results[0]["publish_at"] != "2026-11-03T18:00:00Z" {
		t.Fatalf("wrong collision set: %#v", r)
	}
	t.Logf("collisions: groups=%d distinct_ids=%v instant=%s", len(r.Results), r.Results[0]["publication_ids"], r.Results[0]["publish_at"])
	for _, o := range []WindowOptions{{ProfileIDs: []string{"2"}}, {From: "2026-11-04", To: "2026-11-05"}} {
		r, e = Collisions(p, o)
		if e != nil || len(r.Results) != 0 {
			t.Fatalf("mismatched filter leaked collision: %#v %v", r, e)
		}
	}
	p.Rows = p.Rows[:2]
	r, _ = Collisions(p, WindowOptions{})
	if len(r.Results) != 0 {
		t.Fatal("duplicate copies of the same ID formed a collision")
	}
}

func TestWaitingBehavior(t *testing.T) {
	now := time.Date(2026, 11, 3, 18, 0, 0, 0, time.UTC)
	inbox := snap("inboxSearch", 1, map[string]any{"has_replies": false}, map[string]any{"inbox_id": "old-seen", "profile_id": "1", "received": "2026-11-01T18:00:00Z", "seen": true, "acknowledged": true}, map[string]any{"inbox_id": "young", "profile_id": "1", "received": "2026-11-03T17:00:00Z"}, map[string]any{"inbox_id": "other", "profile_id": "2", "received": "2026-10-31T18:00:00Z"}, map[string]any{"inbox_id": "replied", "profile_id": "1", "received": "2026-10-30T18:00:00Z", "has_replies": true})
	o := WaitingOptions{WindowOptions: WindowOptions{ProfileIDs: []string{"1"}}, Now: now, OlderThan: 24 * time.Hour}
	r, e := Waiting(inbox, nil, o)
	if e != nil || len(r.Results) != 1 || r.Results[0]["id"] != "old-seen" || r.Results[0]["age_seconds"] != int64(172800) {
		t.Fatalf("unanswered/age predicate wrong: %#v %v", r, e)
	}
	t.Logf("waiting: included seen+acknowledged unanswered id=%s age=%v; replied excluded", r.Results[0]["id"], r.Results[0]["age_seconds"])
	delete(inbox.Scope, "has_replies")
	inbox.Scope["seen"] = false
	r, _ = Waiting(inbox, nil, o)
	if len(r.Results) != 0 || !strings.Contains(Text(r.Meta["reason"]), "does_not_establish_unanswered") {
		t.Fatalf("seen treated as reply state: %#v", r)
	}
	inbox.Scope = map[string]any{"has_replies": false}
	inbox.Complete = false
	r, _ = Waiting(inbox, nil, o)
	if r.Meta["complete"] != false {
		t.Fatal("partial inbox became complete backlog")
	}
}

func TestChangesBehavior(t *testing.T) {
	a := snap("postsSearch", 1, map[string]any{"status": []string{"SCHEDULED"}}, map[string]any{"id": "a", "status": "SCHEDULED"}, map[string]any{"id": "departed"})
	b := snap("postsSearch", 2, map[string]any{"status": []string{"SCHEDULED"}}, map[string]any{"id": "a", "status": "FAILED"}, map[string]any{"id": "new"})
	r := Changes([]snapshots.Snapshot{*a}, 0)
	if len(r.Results) != 0 || !strings.Contains(Text(r.Meta["reason"]), "no_compatible_baseline") {
		t.Fatalf("fabricated baseline: %#v", r)
	}
	r = Changes([]snapshots.Snapshot{*b, *a}, 0)
	kinds := map[string]string{}
	for _, row := range r.Results {
		kinds[Text(row["id"])] = Text(row["change"])
	}
	if len(r.Results) != 3 || kinds["a"] != "modified" || kinds["departed"] != "left_scope" || kinds["new"] != "added_to_scope" {
		t.Fatalf("wrong diff semantics: %#v", r)
	}
	t.Logf("changes complete: %v (no deletion claim)", kinds)
	b.Complete = false
	r = Changes([]snapshots.Snapshot{*b, *a}, 0)
	for _, row := range r.Results {
		if row["change"] == "left_scope" {
			t.Fatal("partial snapshot fabricated departure")
		}
	}
	if r.Meta["departures_suppressed"] != true {
		t.Fatal("missing suppressed metadata")
	}
	t.Logf("changes partial: departures_suppressed=%v results=%d", r.Meta["departures_suppressed"], len(r.Results))
	b.Scope = map[string]any{"status": []string{"FAILED"}}
	r = Changes([]snapshots.Snapshot{*b, *a}, 0)
	if len(r.Results) != 0 {
		t.Fatal("compared changed filter as compatible baseline")
	}
	b.Scope = a.Scope
	b.Projection = []string{"id"}
	r = Changes([]snapshots.Snapshot{*b, *a}, 0)
	if len(r.Results) != 0 {
		t.Fatal("compared changed projection")
	}
	b.Projection = nil
	b.Meta["auth_scope"] = "other-account"
	r = Changes([]snapshots.Snapshot{*b, *a}, 0)
	if len(r.Results) != 0 {
		t.Fatal("compared cross-account snapshots")
	}
}

func TestReadinessBehavior(t *testing.T) {
	now := time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC)
	p := snap("postsSearch", 1, map[string]any{"status": []string{"SCHEDULED"}}, post("suspended", "1", "SCHEDULED", "2026-11-03T12:00:00Z"), post("healthy", "2", "SCHEDULED", "2026-11-03T12:00:00Z"), post("missing", "3", "SCHEDULED", "2026-11-03T12:00:00Z"), post("past", "1", "SCHEDULED", "2026-11-01T12:00:00Z"), post("draft", "1", "DRAFT", "2026-11-03T12:00:00Z"))
	profiles := snap("profilesSearch", 2, map[string]any{}, map[string]any{"id": "1", "name": "Acme", "status": "suspended", "status_detail": "Suspended by network"}, map[string]any{"id": "2", "status": "ok"})
	r, e := Readiness(p, profiles, WindowOptions{}, now)
	if e != nil || len(r.Results) != 2 || r.Meta["checked_future_scheduled"] != 3 {
		t.Fatalf("wrong exposure scope: %#v %v", r, e)
	}
	got := map[string]string{}
	for _, row := range r.Results {
		got[Text(row["id"])] = Text(row["profile_status"])
	}
	if got["suspended"] != "suspended" || got["missing"] != "unknown" || r.Meta["complete"] != false {
		t.Fatalf("health invented/changed: %#v", r)
	}
	t.Logf("readiness: checked=%v exposures=%v missing-health=unknown", r.Meta["checked_future_scheduled"], got)
	r, e = Readiness(p, profiles, WindowOptions{ProfileIDs: []string{"2"}}, now)
	if e != nil || len(r.Results) != 0 {
		t.Fatalf("healthy/wrong-profile leaked: %#v %v", r, e)
	}
	profiles.Meta["auth_scope"] = "other"
	r, _ = Readiness(p, profiles, WindowOptions{}, now)
	if len(r.Results) != 0 || r.Meta["reason"] != "auth_scope_mismatch" {
		t.Fatal("cross-account join accepted")
	}
}
