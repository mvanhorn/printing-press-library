// Copyright 2026 Damien Stevens and contributors. Licensed under Apache-2.0.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/productivity/granola/internal/granola"
)

func TestMeetingsListRecorderIsSeparateFromInvitees(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	ctx := context.Background()
	s, err := openGranolaStore(ctx)
	if err != nil {
		t.Fatal(err)
	}
	doc := granola.Document{ID: "call", UpdatedAt: "v1", People: &granola.DocPeople{
		Creator:   &granola.DocPerson{Email: "recorder@example.test"},
		Attendees: []granola.DocPerson{{Email: "guest@partner.test"}},
	}}
	cache := &granola.Cache{Documents: map[string]granola.Document{"call": doc},
		Transcripts: map[string][]granola.TranscriptSegment{"call": {{DocumentID: "call", Source: "microphone"}}}}
	_, err = granola.SyncFromCache(ctx, s.DB(), cache)
	s.Close()
	if err != nil {
		t.Fatal(err)
	}
	rows, err := loadMeetings(ctx, time.Time{}, time.Time{}, "", "", false, 0, 0)
	if err != nil || len(rows) != 1 {
		t.Fatalf("rows=%v err=%v", rows, err)
	}
	if rows[0].Recording == nil || rows[0].Recording.RecorderEmail != "recorder@example.test" || len(rows[0].Attendees) != 1 || rows[0].Attendees[0] != "guest@partner.test" {
		t.Fatalf("row: %+v", rows[0])
	}
	rebuilt := &granola.Cache{}
	if err := backfillDocumentsFromStore(rebuilt); err != nil {
		t.Fatal(err)
	}
	s, err = openGranolaStore(ctx)
	if err != nil {
		t.Fatal(err)
	}
	_, err = granola.SyncFromCache(ctx, s.DB(), rebuilt)
	s.Close()
	if err != nil {
		t.Fatal(err)
	}
	rows, err = loadMeetings(ctx, time.Time{}, time.Time{}, "", "", false, 0, 0)
	if err != nil || len(rows) != 1 || rows[0].Recording == nil || rows[0].Recording.RecorderEmail != "recorder@example.test" {
		t.Fatalf("unchanged reconstructed document lost recorder: %v %v", rows, err)
	}
}

func TestFlattenDocKeepsPrivateNotesAndSummarySeparate(t *testing.T) {
	out := flattenDocForJSON(nil, &granola.Document{
		ID:              "note_1",
		NotesMarkdown:   "## Private",
		SummaryMarkdown: "## Generated",
	})
	if out["notes_markdown"] != "## Private" || out["summary_markdown"] != "## Generated" {
		t.Fatalf("flattened document = %#v", out)
	}
}

func TestMeetingsListDataSourceLiveFiltersAndBypassesSQLite(t *testing.T) {
	// Point HOME & XDG_DATA_HOME at an empty temp dir with NO SQLite data.db so any
	// accidental fall-through to local SQLite would fail immediately.
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("XDG_DATA_HOME", filepath.Join(tmpHome, ".local", "share"))
	t.Setenv("GRANOLA_WORKOS_TOKEN", "test-token")
	granola.ResetTokenCache()
	t.Cleanup(granola.ResetTokenCache)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/get-documents" {
			http.Error(w, "unexpected path", http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"docs": []map[string]any{
				{
					"id":         "live-dec11",
					"title":      "Yieldmo / Esper Labs Intro",
					"created_at": "2026-12-11T18:00:00Z",
					"updated_at": "2026-12-11T18:30:00Z",
					"people": map[string]any{
						"attendees": []map[string]any{{"email": "alex@yieldmo.example", "name": "Alex"}},
					},
				},
				{
					"id":         "live-dec08",
					"title":      "Older Call",
					"created_at": "2026-12-08T18:00:00Z",
					"updated_at": "2026-12-08T18:30:00Z",
					"people": map[string]any{
						"attendees": []map[string]any{{"email": "bob@other.example", "name": "Bob"}},
					},
				},
			},
		})
	}))
	defer srv.Close()

	origFactory := newMeetingsLiveClient
	newMeetingsLiveClient = func() (*granola.InternalClient, error) {
		ic, err := granola.NewInternalClient()
		if err != nil {
			return nil, err
		}
		ic.SetBaseURL(srv.URL)
		return ic, nil
	}
	t.Cleanup(func() { newMeetingsLiveClient = origFactory })

	var flags rootFlags
	root := newRootCmd(&flags)
	var buf bytes.Buffer
	root.SetOut(&buf)
	root.SetErr(&buf)
	root.SetArgs([]string{
		"meetings", "list",
		"--data-source", "live",
		"--no-refresh",
		"--since", "2026-12-10",
		"--participant", "yieldmo.example",
		"--json",
	})
	if err := root.Execute(); err != nil {
		t.Fatalf("meetings list --data-source live: %v", err)
	}
	var got []meetingRow
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal output %q: %v", buf.String(), err)
	}
	if len(got) != 1 || got[0].ID != "live-dec11" {
		t.Fatalf("got %+v, want single live-dec11 row", got)
	}
}
