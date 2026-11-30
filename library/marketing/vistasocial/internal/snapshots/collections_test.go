package snapshots

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/store"
	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/vista"
)

func officialReadExample(t *testing.T, name string) json.RawMessage {
	t.Helper()
	raw, err := os.ReadFile("../vista/openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	var spec map[string]any
	if err = json.Unmarshal(raw, &spec); err != nil {
		t.Fatal(err)
	}
	op, ok := vista.Lookup(name)
	if !ok {
		t.Fatal(name)
	}
	response := spec["paths"].(map[string]any)[op.Path].(map[string]any)["post"].(map[string]any)["responses"].(map[string]any)["200"].(map[string]any)["content"].(map[string]any)["application/json"].(map[string]any)["example"]
	raw, err = json.Marshal(response)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestOfficialCollectionsBecomeSearchableRecords(t *testing.T) {
	for _, name := range []string{"automationsSearch", "ideasSearch", "projectsList", "tasksSearch", "sharedCalendarsList", "tagsSearch", "knowledgeList", "macrosList", "networksList", "queuesList", "trendListenersList", "mediaSearch", "devicesList", "tasksMy", "trendsSearch", "trendListenersMatches", "boostsList", "usersGroupsList"} {
		t.Run(name, func(t *testing.T) {
			page, err := NormalizeOperation(name, officialReadExample(t, name))
			if err != nil {
				t.Fatal(err)
			}
			if len(page.Rows) == 0 {
				t.Fatal("official collection lost its rows")
			}
			path := filepath.Join(t.TempDir(), "mirror.db")
			db, err := Open(path)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			snap := Snapshot{ID: 1, Operation: name, FetchedAt: time.Now(), Scope: map[string]any{}, Rows: page.Rows, Meta: page.Meta}
			stored, skipped, err := db.Mirror(context.Background(), name, snap)
			if err != nil || skipped != 0 || stored != len(page.Rows) {
				t.Fatalf("stored=%d skipped=%d rows=%d err=%v", stored, skipped, len(page.Rows), err)
			}
			ro, err := store.OpenReadOnly(path)
			if err != nil {
				t.Fatal(err)
			}
			defer ro.Close()
			for _, row := range page.Rows {
				id := StableID(row)
				if _, err := ro.Get(name, id); err != nil {
					t.Fatalf("documented record was not mirrored: %v", err)
				}
			}
		})
	}
}

func TestOperationExtractionPreservesMetadataAndReportStructure(t *testing.T) {
	page, err := NormalizeOperation("ideasSearch", officialReadExample(t, "ideasSearch"))
	if err != nil {
		t.Fatal(err)
	}
	if page.Meta["has_next_page"] != false || page.Meta["folders"] == nil || page.Meta["response_envelope"] == nil {
		t.Fatal("folder/pagination metadata lost")
	}
	if len(page.Rows) != 1 || page.Rows[0]["message"] == nil {
		t.Fatal("folder rows leaked into primary idea collection")
	}
	page, err = NormalizeOperation("reportsIndustryBenchmark", officialReadExample(t, "reportsIndustryBenchmark"))
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Rows) != 1 || page.Rows[0]["reports"] == nil || page.Meta["single_object"] != true {
		t.Fatal("nested report arrays were flattened")
	}
	page, err = NormalizeOperation("reportsProfileMetrics", officialReadExample(t, "reportsProfileMetrics"))
	if err != nil {
		t.Fatal(err)
	}
	if page.Meta["summary"] == nil {
		t.Fatal("columnar report summary was dropped")
	}
	page, err = NormalizeOperation("trendListenersMatches", officialReadExample(t, "trendListenersMatches"))
	if err != nil {
		t.Fatal(err)
	}
	if page.Meta["listener"] == nil || page.Meta["count"] == nil || page.Rows[0]["trend_id"] == nil {
		t.Fatal("nested collection context was lost")
	}
}

func TestDocumentedPageWalkBoundariesAndRepetition(t *testing.T) {
	for _, tc := range []struct {
		name, operation, path string
		start, max            int
		repeat                bool
		wantCalls, wantRows   int
		complete              bool
	}{
		{"automations complete", "automationsSearch", "", 0, 3, false, 2, 2, true},
		{"ideas complete", "ideasSearch", "", 0, 3, false, 2, 2, true},
		{"library complete", "mediaSearch", "library", 0, 3, false, 2, 2, true},
		{"bounded", "automationsSearch", "", 0, 1, false, 1, 1, false},
		{"noninitial", "automationsSearch", "", 1, 3, false, 2, 2, false},
		{"repeat stops", "automationsSearch", "", 0, 5, true, 2, 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			op, _ := vista.Lookup(tc.operation)
			input := map[string]any{"page": tc.start}
			if tc.path != "" {
				input["path"] = tc.path
			}
			calls := 0
			snap, err := Capture(context.Background(), tc.operation, input, op.Schema, tc.max, func(_ context.Context, request map[string]any) (json.RawMessage, error) {
				page, _ := integer(request["page"])
				if page != tc.start+calls {
					t.Fatalf("page skipped or duplicated: %d", page)
				}
				calls++
				id := calls
				if tc.repeat {
					id = 1
				}
				key, marker := "automations", "hasNextPage"
				if tc.operation == "ideasSearch" {
					key, marker = "ideas", "has_next_page"
				}
				if tc.operation == "mediaSearch" {
					key = "data"
				}
				return json.RawMessage(fmt.Sprintf(`{"ok":true,"data":{"%s":[{"id":"%d"}],"%s":%v,"page":%d}}`, key, id, marker, calls < 2 || tc.repeat, page)), nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if calls != tc.wantCalls || len(snap.Rows) != tc.wantRows || snap.Complete != tc.complete {
				t.Fatalf("calls=%d rows=%d complete=%v", calls, len(snap.Rows), snap.Complete)
			}
			if tc.repeat && snap.Meta["repeated_page"] != true {
				t.Fatal("missing repetition evidence")
			}
		})
	}
}

func TestUnsupportedTraversalAndContradictoryCountsStayPartial(t *testing.T) {
	for _, tc := range []struct {
		name          string
		schema, input map[string]any
		raw           string
	}{
		{"unknown page", map[string]any{"properties": map[string]any{"page": map[string]any{}}}, map[string]any{"page": 2}, `{"items":[{"id":"x"}],"has_more":false}`},
		{"more beats total", map[string]any{"properties": map[string]any{"skip": map[string]any{}}}, map[string]any{}, `{"items":[{"id":"x"}],"total":1,"has_more":true}`},
		{"empty with more", map[string]any{"properties": map[string]any{"skip": map[string]any{}}}, map[string]any{}, `{"items":[],"has_more":true}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, err := Capture(context.Background(), "testRead", tc.input, tc.schema, 1, func(context.Context, map[string]any) (json.RawMessage, error) { return json.RawMessage(tc.raw), nil })
			if err != nil {
				t.Fatal(err)
			}
			if s.Complete {
				t.Fatal("unwalked selection became complete")
			}
		})
	}
}

func TestSnapshotMirrorNeverCertifiesGlobalReconciliation(t *testing.T) {
	for _, complete := range []bool{false, true} {
		t.Run(fmt.Sprint(complete), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "mirror.db")
			db, err := Open(path)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			snap := Snapshot{Operation: "profilesSearch", FetchedAt: time.Now(), Complete: complete, Scope: map[string]any{"q": "selected"}, Rows: []map[string]any{{"id": "x", "name": "selected"}}, Meta: map[string]any{"auth_scope": "synthetic-scope"}}
			snap.ID, err = db.Save(context.Background(), snap)
			if err != nil {
				t.Fatal(err)
			}
			if _, _, err = db.Mirror(context.Background(), "profiles", snap); err != nil {
				t.Fatal(err)
			}
			ro, err := store.OpenReadOnly(path)
			if err != nil {
				t.Fatal(err)
			}
			defer ro.Close()
			var done int
			var watermark *string
			if err = ro.DB().QueryRow(`SELECT last_attempt_complete,last_synced_at FROM sync_state WHERE resource_type='profiles'`).Scan(&done, &watermark); err != nil {
				t.Fatal(err)
			}
			if done != 0 || watermark != nil {
				t.Fatal("merging a snapshot incorrectly completed global cache")
			}
			retained, err := db.Get(context.Background(), snap.ID)
			if err != nil {
				t.Fatal(err)
			}
			if retained.Complete != complete || retained.Scope["q"] != "selected" || retained.Meta["auth_scope"] != "synthetic-scope" {
				t.Fatal("snapshot scope/completeness was lost")
			}
		})
	}
}

func TestCursorTraversalRequiresInitialSelectionAndExhaustion(t *testing.T) {
	for _, tc := range []struct {
		name, cursor string
		max          int
		repeat       bool
		calls        int
		complete     bool
	}{
		{"complete", "", 3, false, 2, true}, {"bounded", "", 1, false, 1, false},
		{"resumed", "previous", 3, false, 2, false}, {"cursor repeated", "", 3, true, 2, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			op, _ := vista.Lookup("auditLogList")
			input := map[string]any{}
			if tc.cursor != "" {
				input["cursor"] = tc.cursor
			}
			calls := 0
			s, err := Capture(context.Background(), op.OperationID, input, op.Schema, tc.max, func(_ context.Context, request map[string]any) (json.RawMessage, error) {
				if calls > 0 && request["cursor"] != "next" {
					t.Fatal("opaque upstream cursor was lost")
				}
				calls++
				more := calls == 1 || tc.repeat
				next := ""
				if more {
					next = "next"
				}
				return json.RawMessage(fmt.Sprintf(`{"items":[{"id":"%d"}],"has_more":%v,"next_cursor":%q}`, calls, more, next)), nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if calls != tc.calls || s.Complete != tc.complete {
				t.Fatalf("calls=%d complete=%v", calls, s.Complete)
			}
			if tc.repeat && s.Meta["repeated_cursor"] != true {
				t.Fatal("missing repeated cursor warning")
			}
		})
	}
}
