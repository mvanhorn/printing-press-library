package snapshots

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestNormalizeVendorShapes(t *testing.T) {
	cases := []struct {
		name, raw string
		rows      int
		complete  bool
		field     string
		value     any
		bad       bool
	}{
		{"columnar complete", `{"ok":true,"data":{"meta":{"matched_count":2},"columns":["id","profile_id","status"],"rows":[["p1",12345,"SCHEDULED"],["p2",12346,"PUBLISHED"]]}}`, 2, true, "status", "SCHEDULED", false},
		{"columnar partial", `{"meta":{"matched_count":5},"columns":["id","status"],"rows":[["p1","SCHEDULED"]]}`, 1, false, "id", "p1", false},
		{"inbox explicit end", `{"items":[{"inbox_id":"i1","received":"2026-10-29T12:00:00Z"}],"has_more":false,"total":1}`, 1, true, "inbox_id", "i1", false},
		{"unproven short array", `[{"id":12345,"name":"Brand","status":"ok"}]`, 1, false, "id", json.Number("12345"), false},
		{"proven empty", `{"items":[],"total":0,"has_more":false}`, 0, true, "", nil, false},
		{"has more wins", `{"items":[{"id":"1"}],"total":1,"has_more":true}`, 1, false, "id", "1", false},
		{"single report", `{"count":12,"metric":"impressions"}`, 1, false, "count", json.Number("12"), false},
		{"wrong column width", `{"columns":["id","status"],"rows":[["1"]]}`, 0, false, "", nil, true},
		{"duplicate columns", `{"columns":["id","id"],"rows":[[1,2]]}`, 0, false, "", nil, true},
		{"unsuccessful API", `{"ok":false,"error":{"message":"denied"}}`, 0, false, "", nil, true},
		{"array scalar", `[1,2]`, 0, false, "", nil, true},
		{"trailing JSON", `[] {}`, 0, false, "", nil, true},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			p, err := Normalize(json.RawMessage(tt.raw))
			if tt.bad {
				if err == nil {
					t.Fatal("expected malformed shape to fail")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(p.Rows) != tt.rows || p.Complete != tt.complete {
				t.Fatalf("rows=%d complete=%v; want %d/%v", len(p.Rows), p.Complete, tt.rows, tt.complete)
			}
			if p.Rows == nil {
				t.Fatal("empty rows must serialize as []")
			}
			if tt.field != "" && !reflect.DeepEqual(p.Rows[0][tt.field], tt.value) {
				t.Fatalf("field %s=%#v want %#v", tt.field, p.Rows[0][tt.field], tt.value)
			}
		})
	}
}

func TestSelectionScopeAndCompatibility(t *testing.T) {
	scope, projection, err := SelectionScope(map[string]any{"profile_ids": []any{12345}, "status": []any{"SCHEDULED"}, "offset": 50, "limit": 50, "fields": []any{"status", "id"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := scope["offset"]; ok {
		t.Fatal("pagination leaked into selection scope")
	}
	if _, ok := scope["fields"]; ok {
		t.Fatal("projection leaked into selection scope")
	}
	if strings.Join(projection, ",") != "id,status" {
		t.Fatalf("projection=%v", projection)
	}
	a := Snapshot{Operation: "postsSearch", Scope: scope, Projection: projection}
	cases := []struct {
		name string
		b    Snapshot
		want bool
	}{
		{"same exact selection", Snapshot{Operation: a.Operation, Scope: a.Scope, Projection: []string{"status", "id"}}, true},
		{"different status", Snapshot{Operation: a.Operation, Scope: map[string]any{"status": []any{"PUBLISHED"}}, Projection: a.Projection}, false},
		{"different endpoint", Snapshot{Operation: "inboxSearch", Scope: a.Scope, Projection: a.Projection}, false},
		{"different fields", Snapshot{Operation: a.Operation, Scope: a.Scope, Projection: []string{"id"}}, false},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			if got := Compatible(a, tt.b); got != tt.want {
				t.Fatalf("compatible=%v want %v", got, tt.want)
			}
		})
	}
	if _, _, err := SelectionScope(map[string]any{"fields": []any{12}}); err == nil {
		t.Fatal("non-string fields accepted")
	}
}

func TestCaptureCompletenessAndPagination(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name     string
		schema   map[string]any
		input    map[string]any
		pages    []string
		max      int
		rows     int
		complete bool
		calls    int
	}{
		{"documented offset exhausted", map[string]any{"properties": map[string]any{"offset": map[string]any{}, "limit": map[string]any{}}}, map[string]any{}, []string{`[{"id":1},{"id":2}]`, `[{"id":3}]`, `[]`}, 3, 3, true, 3},
		{"max page stop", map[string]any{"properties": map[string]any{"skip": map[string]any{}, "limit": map[string]any{}}}, map[string]any{"has_replies": false}, []string{`{"items":[{"inbox_id":"i1"}],"total":10,"has_more":true}`}, 1, 1, false, 1},
		{"limit only partial", map[string]any{"properties": map[string]any{"limit": map[string]any{}}}, map[string]any{}, []string{`{"meta":{"matched_count":20},"columns":["id"],"rows":[["p1"],["p2"]]}`}, 5, 2, false, 1},
		{"zero result proven", map[string]any{"properties": map[string]any{"limit": map[string]any{}}}, map[string]any{}, []string{`{"items":[],"total":0,"has_more":false}`}, 5, 0, true, 1},
		{"nonzero start stays partial", map[string]any{"properties": map[string]any{"skip": map[string]any{}}}, map[string]any{"skip": 20}, []string{`{"items":[{"id":21}],"total":21,"has_more":false}`}, 5, 1, false, 1},
		{"metadata total proves all", map[string]any{"properties": map[string]any{"offset": map[string]any{}, "limit": map[string]any{}}}, map[string]any{}, []string{`{"items":[{"id":1}],"total":2,"has_more":true}`, `{"items":[{"id":2}],"total":2,"has_more":false}`}, 5, 2, true, 2},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			offsets := make([]any, 0)
			s, err := Capture(ctx, "testRead", tt.input, tt.schema, tt.max, func(_ context.Context, input map[string]any) (json.RawMessage, error) {
				offsets = append(offsets, input["offset"])
				if calls >= len(tt.pages) {
					t.Fatal("unexpected additional request")
				}
				raw := tt.pages[calls]
				calls++
				return json.RawMessage(raw), nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if len(s.Rows) != tt.rows || s.Complete != tt.complete || calls != tt.calls {
				t.Fatalf("rows=%d complete=%v calls=%d; want %d/%v/%d", len(s.Rows), s.Complete, calls, tt.rows, tt.complete, tt.calls)
			}
			if tt.name == "documented offset exhausted" && (offsets[1] != 2 || offsets[2] != 3) {
				t.Fatalf("offset progression=%#v", offsets)
			}
			if _, ok := s.Scope["skip"]; ok {
				t.Fatal("skip persisted as a row filter")
			}
		})
	}
	_, err := Capture(ctx, "x", nil, nil, 0, func(context.Context, map[string]any) (json.RawMessage, error) {
		t.Fatal("invalid max should not fetch")
		return nil, nil
	})
	if err == nil {
		t.Fatal("zero max-pages accepted")
	}
	_, err = Capture(ctx, "x", nil, nil, 1, func(context.Context, map[string]any) (json.RawMessage, error) {
		return nil, errors.New("network failed")
	})
	if err == nil || !strings.Contains(err.Error(), "network failed") {
		t.Fatalf("fetch error lost: %v", err)
	}
}

func TestCaptureStopsRepeatedOffsetPageAsPartial(t *testing.T) {
	cases := []struct {
		name   string
		second string
	}{
		{"same order", `[{"id":1,"name":"First"},{"id":2,"name":"Second"}]`},
		{"different order", `[{"id":2,"name":"Second"},{"id":1,"name":"First"}]`},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			schema := map[string]any{"properties": map[string]any{"offset": map[string]any{}, "limit": map[string]any{}}}
			snap, err := Capture(context.Background(), "profilesSearch", map[string]any{}, schema, 5, func(_ context.Context, input map[string]any) (json.RawMessage, error) {
				calls++
				if calls == 1 {
					return json.RawMessage(`[{"id":1,"name":"First"},{"id":2,"name":"Second"}]`), nil
				}
				if input["offset"] != 2 {
					t.Fatalf("second offset=%v want2", input["offset"])
				}
				return json.RawMessage(tt.second), nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if calls != 2 || snap.Complete || len(snap.Rows) != 2 {
				t.Fatalf("calls=%d complete=%v rows=%d; want2,false,2", calls, snap.Complete, len(snap.Rows))
			}
			if snap.Meta["repeated_page"] != true || !strings.Contains(fmt.Sprint(snap.Meta["completeness_reason"]), "repeated") {
				t.Fatalf("missing repeated-page reason: %#v", snap.Meta)
			}
			if snap.Rows[0]["name"] != "First" || snap.Rows[1]["name"] != "Second" {
				t.Fatalf("original observed rows changed: %#v", snap.Rows)
			}
		})
	}
}

func TestStoreHistoryAndMirror(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "mirror.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 10, 29, 12, 0, 0, 123, time.UTC)
	first := Snapshot{Operation: "postsSearch", Scope: map[string]any{"status": []any{"SCHEDULED"}}, Projection: []string{"id", "status"}, FetchedAt: at, Complete: true, Rows: []map[string]any{{"id": "p1", "status": "SCHEDULED", "profile_id": 12345}}}
	id, err := s.Save(ctx, first)
	if err != nil {
		t.Fatal(err)
	}
	first.ID = id
	if n, skip, err := s.Mirror(ctx, "posts", first); err != nil || n != 1 || skip != 0 {
		t.Fatalf("mirror stored=%d skipped=%d err=%v", n, skip, err)
	}
	second := first
	second.FetchedAt = at.Add(time.Hour)
	second.Rows = []map[string]any{{"id": "p1", "status": "PUBLISHED", "profile_id": 12345}}
	second.Complete = false
	id2, err := s.Save(ctx, second)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Get(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if got.Rows[0]["status"] != "SCHEDULED" || !got.FetchedAt.Equal(at) {
		t.Fatalf("historical row mutated: %#v", got)
	}
	list, err := s.List(ctx, "postsSearch")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].ID != id2 || list[0].Complete {
		t.Fatalf("newest-first retained snapshots=%#v", list)
	}
	bad := first
	bad.Rows = []map[string]any{{"id": "bad", "score": math.NaN()}}
	if _, err := s.Save(ctx, bad); err == nil {
		t.Fatal("unencodable row accepted")
	}
	if list, err = s.List(ctx, "postsSearch"); err != nil || len(list) != 2 {
		t.Fatalf("failed save changed history: %d %v", len(list), err)
	}
	if _, err := s.Get(ctx, 9999); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("missing id should be sql.ErrNoRows: %v", err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := s.Save(canceled, first); err == nil {
		t.Fatal("canceled save committed")
	}
	if list, err = s.List(ctx, "postsSearch"); err != nil || len(list) != 2 {
		t.Fatalf("canceled save changed history: %d %v", len(list), err)
	}
	for _, key := range []string{"access_token", "refresh_token", "api_key", "Authorization", "client_secret", "password", "cookie"} {
		t.Run("reject "+key, func(t *testing.T) {
			bad := first
			bad.Meta = map[string]any{key: "not-a-real-credential"}
			if _, err := s.Save(ctx, bad); err == nil {
				t.Fatal("credential field persisted")
			}
		})
	}
	if _, _, err := s.Mirror(ctx, "reports", Snapshot{Rows: []map[string]any{{"profile_id": 12345, "metric": 12}}, FetchedAt: at}); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	ro, err := OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	defer ro.Close()
	if list, err := ro.List(ctx, "postsSearch"); err != nil || len(list) != 2 {
		t.Fatalf("read-only history=%d %v", len(list), err)
	}
}

func TestStableIDNeverInventsProfileIdentity(t *testing.T) {
	cases := []struct {
		name string
		row  map[string]any
		want string
	}{
		{"numeric id", map[string]any{"id": json.Number("12345")}, "12345"},
		{"inbox id", map[string]any{"inbox_id": "i123", "profile_id": 12}, "i123"},
		{"profile foreign key", map[string]any{"profile_id": 12, "metric": 5}, ""},
		{"missing", map[string]any{"name": "Brand"}, ""},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			if got := StableID(tt.row); got != tt.want {
				t.Fatalf("id=%q want %q", got, tt.want)
			}
		})
	}
}
