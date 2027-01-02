// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Behavior tests for Tesseract packed-limit sync pagination and resume.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/other/datausa/internal/store"
)

type fakeSyncTesseract struct {
	total      int
	itemsKey   string
	pageBlock  bool
	popOffset  int
	calls      []string
	failOnCall int
}

func (f *fakeSyncTesseract) RateLimit() float64 { return 0 }

func (f *fakeSyncTesseract) Get(_ context.Context, _ string, params map[string]string) (json.RawMessage, error) {
	if params["filters"] == "[]" {
		return nil, fmt.Errorf("unexpected literal array default filters=[]")
	}
	if params["properties"] == "[]" {
		return nil, fmt.Errorf("unexpected literal array default properties=[]")
	}
	f.calls = append(f.calls, params["limit"])
	if f.failOnCall > 0 && len(f.calls) == f.failOnCall {
		return nil, fmt.Errorf("simulated page %d failure", f.failOnCall)
	}
	size, offset, err := parseTesseractLimit(params["limit"])
	if err != nil {
		return nil, err
	}
	if size == 0 {
		size = 100
	}
	items := []map[string]any{}
	for i := offset; i < f.total && i < offset+size; i++ {
		if f.itemsKey == "members" {
			items = append(items, map[string]any{
				"key":     fmt.Sprintf("05000US48%03d", i),
				"caption": fmt.Sprintf("County %03d, TX", i),
			})
		} else {
			items = append(items, map[string]any{
				"County ID":  fmt.Sprintf("05000US48%03d", i),
				"County":     fmt.Sprintf("County %03d, TX", i),
				"Year":       2023,
				"Population": 10000 + i + f.popOffset,
			})
		}
	}
	body := map[string]any{f.itemsKey: items}
	if f.pageBlock {
		body["page"] = tesseractPage{Limit: size, Offset: offset, Total: f.total}
	}
	return json.Marshal(body)
}

func newTestSyncDataParams(extra ...string) *syncUserParams {
	flags := []string{
		"cube=acs_yg_total_population_5",
		"drilldowns=County,Year",
		"measures=Population",
		"include=State County:04000US48",
	}
	flags = append(flags, extra...)
	up, err := parseSyncUserParams(flags, nil, nil)
	if err != nil {
		panic(err)
	}
	return up
}

func newTestSyncMembersParams(extra ...string) *syncUserParams {
	flags := []string{
		"cube=acs_yg_total_population_5",
		"level=County",
	}
	flags = append(flags, extra...)
	up, err := parseSyncUserParams(flags, nil, nil)
	if err != nil {
		panic(err)
	}
	return up
}

func TestSyncResourceDataWalksAllPackedLimitPages(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()

	fake := &fakeSyncTesseract{total: 254, itemsKey: "data", pageBlock: true}
	var events bytes.Buffer
	res := syncResource(context.Background(), fake, db, "data", "", true, 0, false, false, newTestSyncDataParams(), &events)
	if res.Err != nil || res.Warn != nil {
		t.Fatalf("sync data failed: err=%v warn=%v events=%s", res.Err, res.Warn, events.String())
	}
	if fmt.Sprint(fake.calls) != "[100,0 100,100 100,200]" {
		t.Fatalf("limit sequence = %v, want [100,0 100,100 100,200]", fake.calls)
	}
	count, err := db.Count("data")
	if err != nil || count != 254 {
		t.Fatalf("stored data rows = %d (err=%v), want 254", count, err)
	}
	if strings.Contains(events.String(), "cursor_unavailable") {
		t.Fatalf("unexpected cursor_unavailable event: %s", events.String())
	}
}

func TestSyncResourceDataExactMultipleCompletesWithoutWarning(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()

	fake := &fakeSyncTesseract{total: 100, itemsKey: "data", pageBlock: true}
	var events bytes.Buffer
	res := syncResource(context.Background(), fake, db, "data", "", true, 0, false, false, newTestSyncDataParams(), &events)
	if res.Err != nil || res.Warn != nil {
		t.Fatalf("sync exact multiple failed: err=%v warn=%v events=%s", res.Err, res.Warn, events.String())
	}
	if fmt.Sprint(fake.calls) != "[100,0]" {
		t.Fatalf("limit sequence = %v, want [100,0]", fake.calls)
	}
	if count, err := db.Count("data"); err != nil || count != 100 {
		t.Fatalf("stored rows = %d (err=%v), want 100", count, err)
	}
}

func TestSyncResourceDataMaxPagesSavesAndResumesOffset(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()

	params := newTestSyncDataParams()
	fake1 := &fakeSyncTesseract{total: 254, itemsKey: "data", pageBlock: true}
	var events1 bytes.Buffer
	res1 := syncResource(context.Background(), fake1, db, "data", "", false, 1, false, false, params, &events1)
	if res1.Err != nil {
		t.Fatalf("first capped sync err = %v", res1.Err)
	}
	if fmt.Sprint(fake1.calls) != "[100,0]" {
		t.Fatalf("run 1 calls = %v, want [100,0]", fake1.calls)
	}
	if count, _ := db.Count("data"); count != 100 {
		t.Fatalf("run 1 stored = %d, want 100", count)
	}
	scopeKey := syncCheckpointScope("data", false, params, nil, nil)
	savedCursor, _, _, err := db.ReadSyncScope("data", scopeKey)
	if err != nil || savedCursor != "100" {
		t.Fatalf("saved resume cursor = %q (err=%v), want \"100\"", savedCursor, err)
	}

	// Second run resumes at offset 100 and fetches the remaining 154 rows.
	fake2 := &fakeSyncTesseract{total: 254, itemsKey: "data", pageBlock: true}
	var events2 bytes.Buffer
	res2 := syncResource(context.Background(), fake2, db, "data", "", false, 0, false, false, params, &events2)
	if res2.Err != nil || res2.Warn != nil {
		t.Fatalf("resumed sync failed: err=%v warn=%v events=%s", res2.Err, res2.Warn, events2.String())
	}
	if fmt.Sprint(fake2.calls) != "[100,100 100,200]" {
		t.Fatalf("run 2 calls = %v, want [100,100 100,200]", fake2.calls)
	}
	if count, _ := db.Count("data"); count != 254 {
		t.Fatalf("total stored after resume = %d, want 254", count)
	}
	finalCursor, _, _, err := db.ReadSyncScope("data", scopeKey)
	if err != nil || finalCursor != "" {
		t.Fatalf("final cursor after completion = %q (err=%v), want empty", finalCursor, err)
	}
}

func TestSyncResourceMembersWalksAllPackedLimitPagesAndResumes(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()

	params := newTestSyncMembersParams()
	fake1 := &fakeSyncTesseract{total: 200, itemsKey: "members", pageBlock: false}
	var events1 bytes.Buffer
	res1 := syncResource(context.Background(), fake1, db, "members", "", false, 1, false, false, params, &events1)
	if res1.Err != nil {
		t.Fatalf("members run 1 err = %v", res1.Err)
	}
	if fmt.Sprint(fake1.calls) != "[100,0]" {
		t.Fatalf("members run 1 calls = %v, want [100,0]", fake1.calls)
	}

	fake2 := &fakeSyncTesseract{total: 200, itemsKey: "members", pageBlock: false}
	var events2 bytes.Buffer
	res2 := syncResource(context.Background(), fake2, db, "members", "", false, 0, false, false, params, &events2)
	if res2.Err != nil || res2.Warn != nil {
		t.Fatalf("members run 2 failed: err=%v warn=%v events=%s", res2.Err, res2.Warn, events2.String())
	}
	// Exact multiple without page block: offset 100 returns 100, offset 200 returns [].
	if fmt.Sprint(fake2.calls) != "[100,100 100,200]" {
		t.Fatalf("members run 2 calls = %v, want [100,100 100,200]", fake2.calls)
	}
	if count, _ := db.Count("members"); count != 200 {
		t.Fatalf("stored members = %d, want 200", count)
	}
}

func TestSyncResourceDataRespectsUserLimitPageSizeAndUpdatesRevisions(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()

	params := newTestSyncDataParams("limit=40")
	fake1 := &fakeSyncTesseract{total: 100, itemsKey: "data", pageBlock: true, popOffset: 0}
	res1 := syncResource(context.Background(), fake1, db, "data", "", true, 0, false, false, params, nil)
	if res1.Err != nil || res1.Warn != nil {
		t.Fatalf("sync 1 failed: err=%v warn=%v", res1.Err, res1.Warn)
	}
	if fmt.Sprint(fake1.calls) != "[40,0 40,40 40,80]" {
		t.Fatalf("sync 1 calls = %v, want [40,0 40,40 40,80]", fake1.calls)
	}

	// Re-sync with revised Population values; stored count must remain 100 (no duplicates).
	fake2 := &fakeSyncTesseract{total: 100, itemsKey: "data", pageBlock: true, popOffset: 500}
	res2 := syncResource(context.Background(), fake2, db, "data", "", true, 0, false, false, params, nil)
	if res2.Err != nil || res2.Warn != nil {
		t.Fatalf("sync 2 failed: err=%v warn=%v", res2.Err, res2.Warn)
	}
	if count, _ := db.Count("data"); count != 100 {
		t.Fatalf("stored data rows after revised resync = %d, want 100", count)
	}
}
