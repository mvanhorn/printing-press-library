// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/other/socrata-discovery/internal/store"
)

// fakeScroll serves ids in sorted order after the scroll_id cursor and fails
// if a request uses offset, mirroring the API's 10000-result offset window.
type fakeScroll struct {
	ids   []string
	calls []map[string]string
}

func (f *fakeScroll) Get(_ context.Context, _ string, params map[string]string) (json.RawMessage, error) {
	f.calls = append(f.calls, params)
	if params["offset"] != "" {
		return nil, fmt.Errorf("offset paging used")
	}
	cursor := params["scroll_id"]
	if cursor == "" {
		return nil, fmt.Errorf("empty scroll_id would be dropped by the client")
	}
	var limit int
	fmt.Sscan(params["limit"], &limit)
	var results []map[string]any
	for _, id := range f.ids {
		if id > cursor && len(results) < limit {
			results = append(results, map[string]any{"resource": map[string]any{"id": id}})
		}
	}
	return json.Marshal(map[string]any{"results": results, "resultSetSize": 10000})
}

func scrollIDs(n int) []string {
	ids := make([]string, n)
	for i := range ids {
		ids[i] = fmt.Sprintf("a%03d-%04d", i/10000, i%10000)
	}
	sort.Strings(ids)
	return ids
}

func TestScrollCatalogReadsPastOffsetWindow(t *testing.T) {
	f := &fakeScroll{ids: scrollIDs(10500)}
	got, capped, err := scrollCatalogRaw(context.Background(), f, map[string]string{"q": "health", "offset": "40", "order": "name"}, "", 1000, 0)
	if err != nil || capped || len(got) != 10500 {
		t.Fatalf("got %d results capped=%v err=%v", len(got), capped, err)
	}
	if f.calls[0]["scroll_id"] != scrollStartCursor || f.calls[0]["order"] != "" {
		t.Fatalf("first call params = %v", f.calls[0])
	}
	if f.calls[1]["scroll_id"] != f.ids[999] {
		t.Fatalf("second cursor = %q, want last id of page 1 %q", f.calls[1]["scroll_id"], f.ids[999])
	}
	got, capped, err = scrollCatalogRaw(context.Background(), &fakeScroll{ids: scrollIDs(10500)}, nil, "", 1000, 10200)
	if err != nil || !capped || len(got) != 10200 {
		t.Fatalf("capped read: got %d capped=%v err=%v", len(got), capped, err)
	}
}

func TestLookupStoredAssetsUsesRequestedIDs(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	items := []json.RawMessage{
		json.RawMessage(`{"resource":{"id":"ijzp-q8t2","name":"Crimes"}}`),
		json.RawMessage(`{"resource":{"id":"x2n5-8w5q","name":"Year to date"}}`),
	}
	if _, _, err := db.UpsertBatch("assets", items); err != nil {
		t.Fatal(err)
	}
	found, missing, err := lookupStoredAssets(db, []string{"x2n5-8w5q", "zzzz-0000", "ijzp-q8t2"})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 2 || !strings.Contains(string(found[0]), "x2n5-8w5q") || !strings.Contains(string(found[1]), "ijzp-q8t2") {
		t.Fatalf("found = %s", found)
	}
	if len(missing) != 1 || missing[0] != "zzzz-0000" {
		t.Fatalf("missing = %v", missing)
	}
}

func TestFetchCatalogFlagsCappedResultSetAsTruncated(t *testing.T) {
	// resultSetSize is capped at 10000, so reading all 10000 rows is not proof
	// that every match was read.
	f := &fakeCatalog{total: 10000}
	got, total, truncated, err := fetchCatalogSized(context.Background(), f, nil, 10000, 1000)
	if err != nil || len(got) != 10000 || total != 10000 || !truncated {
		t.Fatalf("got %d total=%d truncated=%v err=%v", len(got), total, truncated, err)
	}
	if !totalIsLowerBound(10000) || totalIsLowerBound(9999) || totalLabel(10000) != "10000+" {
		t.Fatal("lower-bound helpers wrong")
	}
	if !strings.Contains(moreHint(10000), "at most 10000") {
		t.Fatalf("moreHint(10000) = %q", moreHint(10000))
	}
}

func TestEmitRowsHonorsFormatFlags(t *testing.T) {
	rows := []map[string]any{{"id": "ijzp-q8t2", "name": "Crimes"}}
	run := func(flags *rootFlags) (bool, string) {
		var buf bytes.Buffer
		cmd := &cobra.Command{}
		cmd.SetOut(&buf)
		handled, err := emitRows(cmd, flags, rows)
		if err != nil {
			t.Fatal(err)
		}
		return handled, buf.String()
	}
	if handled, out := run(&rootFlags{quiet: true}); !handled || out != "" {
		t.Fatalf("quiet: handled=%v out=%q", handled, out)
	}
	if handled, out := run(&rootFlags{csv: true}); !handled || !strings.Contains(out, "ijzp-q8t2") || strings.Contains(out, "{") {
		t.Fatalf("csv: handled=%v out=%q", handled, out)
	}
	if handled, out := run(&rootFlags{plain: true}); !handled || !strings.Contains(out, "Crimes") {
		t.Fatalf("plain: handled=%v out=%q", handled, out)
	}
	if handled, _ := run(&rootFlags{asJSON: true, csv: true}); handled {
		t.Fatal("--json should win over --csv")
	}
	if handled, _ := run(&rootFlags{}); handled {
		t.Fatal("default output should fall through to JSON/human rendering")
	}
}
