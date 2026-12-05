// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/other/opendatasoft/internal/store"
)

// fakeODSCatalog serves /catalog/datasets with ODS paging rules: it rejects
// offset+limit beyond window, orders by modified, and honors a
// `modified >= "X"` where clause.
type fakeODSCatalog struct {
	rows      []map[string]any
	window    int
	maxOffset int
}

func (f *fakeODSCatalog) RateLimit() float64 { return 0 }

func (f *fakeODSCatalog) Get(_ context.Context, _ string, params map[string]string) (json.RawMessage, error) {
	offset, _ := strconv.Atoi(params["offset"])
	limit, _ := strconv.Atoi(params["limit"])
	if limit == 0 {
		limit = 100
	}
	if offset+limit > f.window {
		return nil, fmt.Errorf("HTTP 400: offset+limit above %d", f.window)
	}
	if offset > f.maxOffset {
		f.maxOffset = offset
	}
	where := params["where"]
	from := strings.Trim(strings.TrimPrefix(where, "modified >= "), `"`)
	matched := make([]map[string]any, 0)
	for _, r := range f.rows {
		mod, _ := r["metas"].(map[string]any)["default"].(map[string]any)["modified"].(string)
		switch {
		case where == "modified is null":
			if mod == "" {
				matched = append(matched, r)
			}
		case where == "":
			matched = append(matched, r) // nulls sort last, like the live API
		case mod != "" && mod >= from:
			matched = append(matched, r)
		}
	}
	end := min(offset+limit, len(matched))
	page := []map[string]any{}
	if offset < len(matched) {
		page = matched[offset:end]
	}
	return json.Marshal(map[string]any{"total_count": len(matched), "results": page})
}

func TestSyncCatalogWalksPastOffsetWindow(t *testing.T) {
	old := odsOffsetWindow
	odsOffsetWindow = 300
	defer func() { odsOffsetWindow = old }()

	base := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	fake := &fakeODSCatalog{window: 300}
	for i := 0; i < 1050; i++ {
		fake.rows = append(fake.rows, map[string]any{
			"dataset_id": fmt.Sprintf("ds-%04d", i),
			"metas":      map[string]any{"default": map[string]any{"modified": base.Add(time.Duration(i) * time.Minute).Format(time.RFC3339)}},
		})
	}
	for i := 0; i < 3; i++ {
		fake.rows = append(fake.rows, map[string]any{
			"dataset_id": fmt.Sprintf("no-modified-%d", i),
			"metas":      map[string]any{"default": map[string]any{}},
		})
	}
	db, err := store.Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	res := syncResource(context.Background(), fake, db, "catalog", "", true, 0, false, false, nil, io.Discard)
	if res.Err != nil {
		t.Fatalf("sync: %v", res.Err)
	}
	var n int
	if err := db.DB().QueryRow(`SELECT COUNT(DISTINCT id) FROM resources WHERE resource_type = 'catalog'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1053 {
		t.Fatalf("synced %d datasets, want 1053 (1050 dated + 3 without modified)", n)
	}
	if fake.maxOffset+100 > 300 {
		t.Fatalf("requested offset %d past the window", fake.maxOffset)
	}
}

func TestODSAdvanceOffsetWindow(t *testing.T) {
	items := []json.RawMessage{json.RawMessage(`{"metas":{"default":{"modified":"2024-01-01T00:00:00Z"}}}`)}
	if next, _, stop := odsAdvanceOffsetWindow("catalog", "9800", 100, items, ""); stop || next != "9800" {
		t.Fatalf("inside window: next=%q stop=%v", next, stop)
	}
	if next, from, stop := odsAdvanceOffsetWindow("catalog", "10000", 100, items, ""); stop || next != "0" || from != "2024-01-01T00:00:00Z" {
		t.Fatalf("catalog switch: next=%q from=%q stop=%v", next, from, stop)
	}
	if _, _, stop := odsAdvanceOffsetWindow("catalog", "10000", 100, items, "2024-01-01T00:00:00Z"); !stop {
		t.Fatal("same keyset should stop")
	}
	if _, _, stop := odsAdvanceOffsetWindow("other", "10000", 100, items, ""); !stop {
		t.Fatal("non-catalog resource should stop at the window")
	}
}

func TestLocalStoreFilePatternMatchesPortalStores(t *testing.T) {
	for _, name := range []string{"data.db", "data.db-wal", "data-abc123.db", "data-portal-633d409abd72.db", "data-portal-633d409abd72.db-wal", "data-portal-633d409abd72.db-shm", "data-portal-633d409abd72.db-journal"} {
		if !localStoreFilePattern.MatchString(name) {
			t.Errorf("%s should be treated as a store file", name)
		}
	}
	for _, name := range []string{"data.json", "notes.db", "data-.db", "data-portal-x.db.bak"} {
		if localStoreFilePattern.MatchString(name) {
			t.Errorf("%s should not be treated as a store file", name)
		}
	}
}

// Regression: when the dated rows are an exact multiple of the page size the
// dated walk ends on an empty page (e.g. 399 rows with a 300-row window: the
// keyset page re-reads the boundary row and fills 100 exactly); the undated
// pass must still run.
func TestSyncCatalogUndatedPassAfterFullLastPage(t *testing.T) {
	old := odsOffsetWindow
	odsOffsetWindow = 300
	defer func() { odsOffsetWindow = old }()

	for _, dated := range []int{399, 699, 600, 1000, 1099} {
		t.Run(strconv.Itoa(dated), func(t *testing.T) {
			base := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
			fake := &fakeODSCatalog{window: 300}
			for i := 0; i < dated; i++ {
				fake.rows = append(fake.rows, map[string]any{
					"dataset_id": fmt.Sprintf("ds-%05d", i),
					"metas":      map[string]any{"default": map[string]any{"modified": base.Add(time.Duration(i) * time.Minute).Format(time.RFC3339)}},
				})
			}
			for i := 0; i < 2; i++ {
				fake.rows = append(fake.rows, map[string]any{
					"dataset_id": fmt.Sprintf("undated-%d", i),
					"metas":      map[string]any{"default": map[string]any{}},
				})
			}
			db, err := store.Open(filepath.Join(t.TempDir(), "data.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			res := syncResource(context.Background(), fake, db, "catalog", "", true, 0, false, false, nil, io.Discard)
			if res.Err != nil {
				t.Fatalf("sync: %v", res.Err)
			}
			var n int
			if err := db.DB().QueryRow(`SELECT COUNT(DISTINCT id) FROM resources WHERE resource_type = 'catalog'`).Scan(&n); err != nil {
				t.Fatal(err)
			}
			if n != dated+2 {
				t.Fatalf("synced %d datasets, want %d (%d dated + 2 undated)", n, dated+2, dated)
			}
		})
	}
}

// Regression: the undated pass is a new walk from offset 0. State from the
// dated walk (last next-cursor, previous page, declared-total proof) must not
// make its first full page look stuck. Uses the real 10000-row window.
func TestSyncCatalogUndatedPassLongerThanOnePage(t *testing.T) {
	cases := []struct{ dated, undated int }{{10099, 101}, {10099, 250}, {10000, 101}, {350, 205}}
	for _, tc := range cases {
		t.Run(fmt.Sprintf("%d+%d", tc.dated, tc.undated), func(t *testing.T) {
			old := odsOffsetWindow
			if tc.dated < 10000 {
				odsOffsetWindow = 300
			}
			defer func() { odsOffsetWindow = old }()
			base := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
			fake := &fakeODSCatalog{window: odsOffsetWindow}
			for i := 0; i < tc.dated; i++ {
				fake.rows = append(fake.rows, map[string]any{
					"dataset_id": fmt.Sprintf("ds-%05d", i),
					"metas":      map[string]any{"default": map[string]any{"modified": base.Add(time.Duration(i) * time.Minute).Format(time.RFC3339)}},
				})
			}
			for i := 0; i < tc.undated; i++ {
				fake.rows = append(fake.rows, map[string]any{
					"dataset_id": fmt.Sprintf("undated-%04d", i),
					"metas":      map[string]any{"default": map[string]any{}},
				})
			}
			db, err := store.Open(filepath.Join(t.TempDir(), "data.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			res := syncResource(context.Background(), fake, db, "catalog", "", true, 0, false, false, nil, io.Discard)
			if res.Err != nil {
				t.Fatalf("sync: %v", res.Err)
			}
			var n, undated int
			if err := db.DB().QueryRow(`SELECT COUNT(DISTINCT id) FROM resources WHERE resource_type = 'catalog'`).Scan(&n); err != nil {
				t.Fatal(err)
			}
			if err := db.DB().QueryRow(`SELECT COUNT(DISTINCT id) FROM resources WHERE resource_type = 'catalog' AND id LIKE 'undated-%'`).Scan(&undated); err != nil {
				t.Fatal(err)
			}
			if n != tc.dated+tc.undated || undated != tc.undated {
				t.Fatalf("synced %d (%d undated), want %d (%d undated)", n, undated, tc.dated+tc.undated, tc.undated)
			}
			if fake.maxOffset+100 > fake.window {
				t.Fatalf("requested offset %d past the %d window", fake.maxOffset, fake.window)
			}
		})
	}
}

func TestODSResumeCursor(t *testing.T) {
	if got := odsResumeCursor("300", "", false); got != "300" {
		t.Fatalf("plain offset walk should persist its cursor, got %q", got)
	}
	if got := odsResumeCursor("300", "2024-01-01T00:00:00Z", false); got != "" {
		t.Fatalf("keyset walk must not persist a bare offset, got %q", got)
	}
	if got := odsResumeCursor("100", "2024-01-01T00:00:00Z", true); got != "" {
		t.Fatalf("undated walk must not persist a bare offset, got %q", got)
	}
}
