package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/health/clinical-trials/internal/store"
)

type groupByRow struct {
	Value string `json:"value"`
	Count int    `json:"count"`
}

func newGroupByStore(t *testing.T, records []map[string]any) *store.Store {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "groupby.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	for i, rec := range records {
		raw, err := json.Marshal(rec)
		if err != nil {
			t.Fatal(err)
		}
		if err := db.Upsert("groupby", fmt.Sprintf("id%d", i), raw); err != nil {
			t.Fatal(err)
		}
	}
	return db
}

func phaseRecords(values ...string) []map[string]any {
	recs := make([]map[string]any, 0, len(values))
	for _, v := range values {
		recs = append(recs, map[string]any{"phase": v})
	}
	return recs
}

func groupByOrder(t *testing.T, db *store.Store, field string, limit int) string {
	t.Helper()
	var buf bytes.Buffer
	if err := runGroupBy(&buf, db, "groupby", field, limit, &rootFlags{asJSON: true}); err != nil {
		t.Fatal(err)
	}
	var rows []groupByRow
	if err := json.Unmarshal(buf.Bytes(), &rows); err != nil {
		t.Fatal(err)
	}
	parts := make([]string, 0, len(rows))
	for _, r := range rows {
		parts = append(parts, fmt.Sprintf("%s:%d", r.Value, r.Count))
	}
	return strings.Join(parts, ",")
}

func TestResolvedGroupValueFallsBackToIDSuffix(t *testing.T) {
	obj := map[string]any{"sponsor_id": "s1", "phase": "P2"}
	if v, ok := resolvedGroupValue(obj, "sponsor"); !ok || v != "s1" {
		t.Errorf("sponsor should resolve through sponsor_id, got %v, %v", v, ok)
	}
	if v, ok := resolvedGroupValue(obj, "phase"); !ok || v != "P2" {
		t.Errorf("an exact key must resolve, got %v, %v", v, ok)
	}
	both := map[string]any{"sponsor": "exact", "sponsor_id": "alias"}
	if v, _ := resolvedGroupValue(both, "sponsor"); v != "exact" {
		t.Errorf("the exact key must win over the _id alias, got %v", v)
	}
	if _, ok := resolvedGroupValue(map[string]any{"sponsor_id_id": 1}, "sponsor_id"); ok {
		t.Error("a field already ending in _id must not get a second _id suffix")
	}
	if v, ok := resolvedGroupValue(obj, "missing"); ok || v != nil {
		t.Errorf("a missing field must report not found, got %v, %v", v, ok)
	}
}

func TestFormatGroupByFieldsListsAliases(t *testing.T) {
	cases := []struct {
		name   string
		fields map[string]struct{}
		want   string
	}{
		{"empty", map[string]struct{}{}, "none"},
		{"plain", map[string]struct{}{"phase": {}, "status": {}}, "phase, status"},
		{"alias", map[string]struct{}{"sponsor_id": {}, "phase": {}}, "phase, sponsor_id (aliases: sponsor)"},
		{"alias hidden when plain name exists", map[string]struct{}{"sponsor_id": {}, "sponsor": {}}, "sponsor, sponsor_id"},
	}
	for _, c := range cases {
		if got := formatGroupByFields(c.fields); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestRunGroupByResolvesIDAlias(t *testing.T) {
	db := newGroupByStore(t, []map[string]any{
		{"sponsor_id": "s1"}, {"sponsor_id": "s1"}, {"sponsor_id": "s2"},
	})
	if got, want := groupByOrder(t, db, "sponsor", 0), "s1:2,s2:1"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestRunGroupByTieOrderIsStable(t *testing.T) {
	db := newGroupByStore(t, phaseRecords("Z", "Z", "Z", "A", "A", "B", "B", "C", "C", "D", "D"))
	want := "Z:3,A:2,B:2,C:2,D:2"
	for i := 0; i < 60; i++ {
		if got := groupByOrder(t, db, "phase", 0); got != want {
			t.Fatalf("run %d: got %q, want %q", i, got, want)
		}
	}
}

func TestRunGroupByLimitKeepsTopAfterTieBreak(t *testing.T) {
	db := newGroupByStore(t, phaseRecords("Z", "Z", "Z", "A", "A", "B", "B", "C", "C", "D", "D"))
	want := "Z:3,A:2"
	for i := 0; i < 60; i++ {
		if got := groupByOrder(t, db, "phase", 2); got != want {
			t.Fatalf("run %d: got %q, want %q", i, got, want)
		}
	}
}

func TestRunGroupByMissingFieldGoesToNilBucket(t *testing.T) {
	db := newGroupByStore(t, []map[string]any{
		{"phase": "A"}, {"phase": "A"}, {"other": 1},
	})
	if got, want := groupByOrder(t, db, "phase", 0), "A:2,<nil>:1"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestRunGroupByUnknownFieldNamesValidFields(t *testing.T) {
	db := newGroupByStore(t, []map[string]any{{"sponsor_id": "s1"}})
	var buf bytes.Buffer
	err := runGroupBy(&buf, db, "groupby", "nope", 0, &rootFlags{asJSON: true})
	if err == nil {
		t.Fatal("an unknown group-by field must be an error")
	}
	if !strings.Contains(err.Error(), "valid group-by fields: sponsor_id (aliases: sponsor)") {
		t.Errorf("error must list the valid fields with aliases, got %q", err.Error())
	}
}
