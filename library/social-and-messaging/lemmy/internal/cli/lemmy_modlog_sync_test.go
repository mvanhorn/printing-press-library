// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/lemmy/internal/store"
)

type fakeModlogClient struct{ calls []string }

func (f *fakeModlogClient) Get(_ context.Context, path string, params map[string]string) (json.RawMessage, error) {
	f.calls = append(f.calls, params["page"])
	if params["page"] == "" || params["page"] == "1" {
		rows := make([]string, 0, 20)
		for i := 1; i <= 20; i++ {
			rows = append(rows, fmt.Sprintf(`{"mod_ban":{"id":%d,"when_":"2026-12-0%dT00:00:00Z"}}`, i, 1+i%9))
		}
		return json.RawMessage(`{"banned":[` + strings.Join(rows, ",") + `],"removed_posts":[{"mod_remove_post":{"id":5,"when_":"2026-12-01T00:00:00Z"}}]}`), nil
	}
	return json.RawMessage(`{"banned":[],"removed_posts":[],"locked_posts":[]}`), nil
}

func (f *fakeModlogClient) RateLimit() float64 { return 0 }

func TestSyncModlogStopsOnEmptyPage(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "d.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	fc := &fakeModlogClient{}
	res := syncResource(context.Background(), fc, db, "modlog", "", true, 0, false, false, nil, io.Discard)
	if res.Err != nil {
		t.Fatalf("sync error: %v", res.Err)
	}
	n, err := db.Count("modlog")
	if err != nil {
		t.Fatal(err)
	}
	if n != 21 {
		t.Fatalf("stored %d modlog rows, want 21 (no fake row for the empty page); calls=%v", n, fc.calls)
	}
	if len(fc.calls) != 2 {
		t.Fatalf("expected 2 page requests, got %v", fc.calls)
	}
}
