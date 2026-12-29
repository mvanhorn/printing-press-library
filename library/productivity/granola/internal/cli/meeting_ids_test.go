// Copyright 2026 Damien Stevens and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/productivity/granola/internal/granola"
	"github.com/mvanhorn/printing-press-library/library/productivity/granola/internal/store"
)

// Every id, name and sentence below is invented.
const (
	planningDoc  = "11111111-2222-4333-8444-555555555555"
	planningNote = "not_PlanningNote01"
)

// noteDetail is GET /v1/notes/{id} for a note whose web_url names doc.
func noteDetail(note, doc, title, start string, segments int) string {
	transcript := make([]map[string]any, segments)
	for i := range transcript {
		transcript[i] = map[string]any{
			"text": fmt.Sprintf("%s line %d", title, i), "start_time": start, "end_time": start,
			"speaker": map[string]any{"source": []string{"microphone", "speaker"}[i%2], "name": "Ada Placeholder"},
		}
	}
	b, _ := json.Marshal(map[string]any{
		"id": note, "object": "note", "title": title, "web_url": "https://notes.granola.ai/d/" + doc,
		"created_at": start, "updated_at": start, "transcript": transcript,
		"attendees":        []map[string]any{{"name": "Bo Sample", "email": "bo@example.com"}},
		"summary_markdown": "Generated text for " + title, "summary_text": "Generated text for " + title,
		"private_notes_markdown": "Typed notes for " + title, "private_notes_text": "Typed notes for " + title,
	})
	return string(b)
}

// publicAPI is a stub of the public API: details by note id, and whichever of
// them a list request should return.
type publicAPI struct {
	mu       sync.Mutex
	details  map[string]string
	status   map[string]int // answers these ids with an error instead
	listed   []string
	requests []string // detail and transcript requests, in order
}

func (a *publicAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	defer a.mu.Unlock()
	path := strings.TrimPrefix(r.URL.Path, "/v1/")
	if path == "folders" {
		_, _ = io.WriteString(w, `{"folders":[],"hasMore":false}`)
		return
	}
	if path == "notes" {
		rows := []map[string]any{}
		for _, id := range a.listed {
			rows = append(rows, map[string]any{"id": id, "object": "note"})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"notes": rows, "hasMore": false})
		return
	}
	a.requests = append(a.requests, strings.TrimSuffix(path+"?"+r.URL.RawQuery, "?"))
	id, transcriptOnly := strings.CutSuffix(strings.TrimPrefix(path, "notes/"), "/transcript")
	detail, ok := a.details[id]
	if status := a.status[id]; status != 0 {
		http.Error(w, `{"error":"stub"}`, status)
		return
	}
	if !ok {
		http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
		return
	}
	var note map[string]any
	_ = json.Unmarshal([]byte(detail), &note)
	if transcriptOnly {
		note = map[string]any{"transcript": note["transcript"], "hasMore": false}
	} else if r.URL.Query().Get("include") != "transcript" {
		note["transcript"] = nil
	}
	_ = json.NewEncoder(w).Encode(note)
}

func (a *publicAPI) takeRequests() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := a.requests
	a.requests = nil
	return out
}

// newIdentityEnv isolates the CLI and stubs both APIs. The internal one
// behaves like Granola's: a document UUID works, anything else is a bare 500.
// It returns the document ids that API was asked about.
func newIdentityEnv(t *testing.T, api *publicAPI) *[]string {
	t.Helper()
	newHydrateEnv(t, api.ServeHTTP)
	missing := filepath.Join(t.TempDir(), "missing")
	t.Setenv("GRANOLA_SUPPORT_DIR", missing)
	t.Setenv("GRANOLA_CLI_SESSION_PATH", filepath.Join(missing, "session.json"))
	t.Setenv("GRANOLA_NO_AUTO_REFRESH", "1")
	t.Setenv("GRANOLA_WORKOS_TOKEN", "test-token")
	granola.ResetTokenCache()
	t.Cleanup(granola.ResetTokenCache)

	asked := &[]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			DocumentID  string   `json:"document_id"`
			ID          string   `json:"id"`
			DocumentIDs []string `json:"document_ids"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		id := body.DocumentID + body.ID + strings.Join(body.DocumentIDs, "")
		*asked = append(*asked, id)
		if id != planningDoc {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		switch r.URL.Path {
		case "/v1/get-document-panels":
			_, _ = io.WriteString(w, `[{"template_slug":"summary","markdown_output":"Panel text"}]`)
		case "/v1/get-documents-batch":
			_, _ = io.WriteString(w, `{"docs":[{"id":"`+planningDoc+`","title":"Planning"}]}`)
		default:
			_, _ = io.WriteString(w, `{}`)
		}
	}))
	t.Cleanup(srv.Close)
	factory := newMeetingsLiveClient
	newMeetingsLiveClient = func() (*granola.InternalClient, error) {
		ic, err := granola.NewInternalClient()
		if err == nil {
			ic.SetBaseURL(srv.URL)
		}
		return ic, err
	}
	t.Cleanup(func() { newMeetingsLiveClient = factory })
	return asked
}

func runRoot(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var flags rootFlags
	root := newRootCmd(&flags)
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(io.Discard)
	root.SetArgs(args)
	var err error
	direct := captureProcessStdout(t, func() { err = root.Execute() })
	return direct + out.String(), err
}

func mustRunRoot(t *testing.T, args ...string) string {
	t.Helper()
	out, err := runRoot(t, args...)
	if err != nil {
		t.Fatalf("%s: %v", strings.Join(args, " "), err)
	}
	return out
}

// seedOldStore writes what an older version left after `sync` and `sync-api`
// had both stored n meetings: two unrelated rows for each.
func seedOldStore(t *testing.T, api *publicAPI, n int) *sql.DB {
	t.Helper()
	db := openHydratedStore(t)
	api.details = map[string]string{}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	for i := 1; i <= n; i++ {
		doc := fmt.Sprintf("%08d-2222-4333-8444-555555555555", i)
		note := fmt.Sprintf("not_SyntheticNote%02d", i)
		title := fmt.Sprintf("Synthetic meeting %02d", i)
		start := fmt.Sprintf("2026-07-%02dT15:00:00Z", i)
		for _, row := range []struct{ id, owner string }{{doc, "cache"}, {note, "api"}} {
			exec(`INSERT INTO meetings(id,title,created_at,updated_at,started_at,ended_at,workspace_id,calendar_event_id,deleted_at,notes_markdown,notes_plain,summary_markdown,summary_plain,creation_source,transcript_available,valid_meeting,row_source)
				VALUES (?,?,?,?,?,?,'','','','','','','','',1,1,?)`, row.id, title, start, start, start, start, row.owner)
			exec(`INSERT INTO attendees(meeting_id,email,name,response_status,row_source) VALUES (?,'bo@example.com','Bo Sample','',?)`, row.id, row.owner)
			for s := 0; s < 12; s++ {
				exec(`INSERT INTO transcript_segments(meeting_id,idx,source,text,start_ts_ms,end_ts_ms,row_source) VALUES (?,?,?,'words',?,?,'api')`,
					row.id, s, []string{"microphone", "system"}[s%2], 1000*(s+1), 1000*(s+2))
			}
		}
		api.details[note] = noteDetail(note, doc, title, start, 12)
	}
	return db
}

func TestOldStoreCountsEachMeetingOnceAfterSync(t *testing.T) {
	api := &publicAPI{}
	newIdentityEnv(t, api)
	db := seedOldStore(t, api, 3)

	// A windowed run lists nothing: the repair must not depend on the window.
	summary := mustRunRoot(t, "sync-api", "--since", "1d")

	if !strings.Contains(summary, `"merged_duplicates":3`) {
		t.Errorf("sync-api does not report the repair: %s", summary)
	}
	requests := api.takeRequests()
	if len(requests) != 3 || strings.Contains(strings.Join(requests, " "), "transcript") {
		t.Errorf("repair requests = %v, want one per note without transcripts", requests)
	}
	assertQueryCount(t, db, `SELECT COUNT(*) FROM transcript_segments`, 36)

	var listed []meetingRow
	if err := json.Unmarshal([]byte(mustRunRoot(t, "meetings", "list", "--json")), &listed); err != nil {
		t.Fatal(err)
	}
	if len(listed) != 3 {
		t.Errorf("meetings list returns %d rows for 3 meetings", len(listed))
	}
	for _, args := range [][]string{
		{"memo", "queue", "--root", t.TempDir()},
		{"attendee", "timeline", "bo@example.com"},
	} {
		if got := strings.Count(mustRunRoot(t, args...), `"title"`); got != 3 {
			t.Errorf("%s returns %d meetings, want 3", strings.Join(args, " "), got)
		}
	}
	if got := mustRunRoot(t, "stats", "duration", "--json"); !strings.Contains(strings.ReplaceAll(got, " ", ""), `"meeting_count":3`) {
		t.Errorf("stats duration does not count 3 meetings: %s", got)
	}

	mustRunRoot(t, "sync-api", "--since", "1d")
	if again := api.takeRequests(); len(again) != 0 {
		t.Errorf("a repaired store was looked up again: %v", again)
	}
}

// markRefreshed records an earlier auto-refresh, so the next one lists only what
// changed since instead of everything.
func markRefreshed(t *testing.T) {
	t.Helper()
	s, err := store.OpenWithContext(context.Background(), defaultDBPath("granola-pp-cli"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.SaveSyncState(autoRefreshHydrateCheckpoint, "", 0); err != nil {
		t.Fatal(err)
	}
}

func TestDryRunLeavesTheStoreAlone(t *testing.T) {
	for _, refreshed := range []bool{false, true} {
		t.Run(fmt.Sprintf("refreshed before=%v", refreshed), func(t *testing.T) {
			api := &publicAPI{}
			newIdentityEnv(t, api)
			t.Setenv("GRANOLA_NO_AUTO_REFRESH", "")
			db := seedOldStore(t, api, 2)
			if refreshed {
				markRefreshed(t)
			}

			mustRunRoot(t, "meetings", "delete", "abc", "--dry-run")

			assertQueryCount(t, db, `SELECT COUNT(*) FROM meetings WHERE deleted_at=''`, 4)
			assertQueryCount(t, db, `SELECT COUNT(*) FROM attendees`, 4)
			assertQueryCount(t, db, `SELECT COUNT(*) FROM transcript_segments`, 48)
			assertQueryCount(t, db, `SELECT COUNT(*) FROM meeting_aliases`, 0)
		})
	}
}

func TestAutoRefreshRepairsOldStoreInSteps(t *testing.T) {
	api := &publicAPI{}
	newIdentityEnv(t, api)
	db := seedOldStore(t, api, 12)
	markRefreshed(t)

	for _, left := range []int{2, 0} {
		_ = captureProcessStdout(t, func() {
			if _, err := runApiSync(context.Background(), &rootFlags{noCache: true}); err != nil {
				t.Errorf("runApiSync: %v", err)
			}
		})
		assertQueryCount(t, db, `SELECT COUNT(*) FROM meetings WHERE id LIKE 'not%'`, left)
	}
	assertQueryCount(t, db, `SELECT COUNT(*) FROM meetings`, 12)
}

func TestOneUnreadableNoteDoesNotStopTheRepair(t *testing.T) {
	const unreadable = "not_SyntheticNote03"
	for _, tc := range []struct {
		name  string
		spoil func(*publicAPI)
		again int // requests a second run makes
	}{
		{"gone", func(a *publicAPI) { delete(a.details, unreadable) }, 0},
		{"forbidden", func(a *publicAPI) { a.status = map[string]int{unreadable: http.StatusForbidden} }, 0},
		{"rejected", func(a *publicAPI) { a.status = map[string]int{unreadable: http.StatusBadRequest} }, 0},
		{"garbled answer", func(a *publicAPI) { a.details[unreadable] = `{"id":7}` }, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			api := &publicAPI{}
			newIdentityEnv(t, api)
			db := seedOldStore(t, api, 3)
			readable := api.details[unreadable]
			tc.spoil(api)

			mustRunRoot(t, "sync-api", "--since", "1d")
			assertQueryCount(t, db, `SELECT COUNT(*) FROM meetings`, 4)

			api.takeRequests()
			mustRunRoot(t, "sync-api", "--since", "1d")
			if got := api.takeRequests(); len(got) != tc.again {
				t.Errorf("requests of a second run = %v, want %d", got, tc.again)
			}

			api.details[unreadable], api.status, api.listed = readable, nil, []string{unreadable}
			mustRunRoot(t, "sync-api", "--since", "1d")
			assertQueryCount(t, db, `SELECT COUNT(*) FROM meetings`, 3)
		})
	}
}

// The repair gives up after three failures. Notes that fail every time must not
// use those up in every run and keep it from the rest.
func TestNotesThatAlwaysFailDoNotBlockTheRepair(t *testing.T) {
	api := &publicAPI{}
	newIdentityEnv(t, api)
	db := seedOldStore(t, api, 6)
	for _, note := range []string{"not_SyntheticNote04", "not_SyntheticNote05", "not_SyntheticNote06"} {
		api.details[note] = `{"id":"` + note + `","title":0}`
	}
	left := -1
	for run := 0; run < 100 && left != 3; run++ {
		mustRunRoot(t, "sync-api", "--since", "1d")
		if err := db.QueryRow(`SELECT COUNT(*) FROM meetings WHERE id LIKE 'not%'`).Scan(&left); err != nil {
			t.Fatal(err)
		}
	}
	if left != 3 {
		t.Errorf("%d duplicates left, want only the 3 whose notes cannot be read", left)
	}
}

func TestRepairStopsAtARejectedKey(t *testing.T) {
	api := &publicAPI{status: map[string]int{}}
	newIdentityEnv(t, api)
	db := seedOldStore(t, api, 3)
	for id := range api.details {
		api.status[id] = http.StatusUnauthorized
	}
	mustRunRoot(t, "sync-api", "--since", "1d")
	if got := api.takeRequests(); len(got) != 1 {
		t.Errorf("requests = %v, want 1", got)
	}
	api.status = nil
	mustRunRoot(t, "sync-api", "--since", "1d")
	assertQueryCount(t, db, `SELECT COUNT(*) FROM meetings`, 3)
}

// A note deleted upstream before its row was linked can never be merged. Its
// tombstone must keep it out of the totals too.
func TestDeletedDuplicateIsNotCounted(t *testing.T) {
	api := &publicAPI{}
	newIdentityEnv(t, api)
	seedOldStore(t, api, 1)
	mustRunRoot(t, "sync-api") // lists nothing
	for _, args := range [][]string{
		{"stats", "frequency", "--json"},
		{"stats", "duration", "--by", "participant", "--json"},
		{"stats", "duration", "--by", "calendar", "--json"},
		{"stats", "duration", "--by", "template", "--json"},
	} {
		out := strings.ReplaceAll(mustRunRoot(t, args...), " ", "")
		if strings.Count(out, `count":1`) != 1 || strings.Count(out, `count":`) != 1 {
			t.Errorf("%s does not count one meeting: %s", strings.Join(args, " "), out)
		}
	}
}

func TestAttendeeCommandsListAMeetingOncePerMatch(t *testing.T) {
	newIdentityEnv(t, &publicAPI{listed: []string{planningNote}, details: map[string]string{
		planningNote: noteDetail(planningNote, planningDoc, "Planning", "2026-07-01T15:00:00Z", 2),
	}})
	mustRunRoot(t, "sync-api")
	if _, err := openHydratedStore(t).Exec(`INSERT INTO attendees(meeting_id,email,name) VALUES (?,'cy@example.com','Cy Sample')`, planningDoc); err != nil {
		t.Fatal(err)
	}
	for _, command := range []string{"timeline", "brief"} {
		out := mustRunRoot(t, "attendee", command, "example.com", "--data-source", "local")
		if got := strings.Count(out, `"title"`); got != 1 {
			t.Errorf("attendee %s lists the meeting %d times", command, got)
		}
	}
}

func TestPanelGetByEachIDType(t *testing.T) {
	detail := map[string]string{planningNote: noteDetail(planningNote, planningDoc, "Planning", "2026-07-01T15:00:00Z", 2)}

	t.Run("document UUID", func(t *testing.T) {
		newIdentityEnv(t, &publicAPI{})
		if out := mustRunRoot(t, "panel", "get", planningDoc, "--json"); !strings.Contains(out, "Panel text") {
			t.Errorf("output = %q", out)
		}
	})
	t.Run("note id of a synced meeting", func(t *testing.T) {
		api := &publicAPI{details: detail, listed: []string{planningNote}}
		newIdentityEnv(t, api)
		mustRunRoot(t, "sync-api")
		t.Setenv("GRANOLA_API_KEY", "")
		if out := mustRunRoot(t, "panel", "get", planningNote, "--json"); !strings.Contains(out, "Panel text") {
			t.Errorf("output = %q", out)
		}
	})
	t.Run("note id the store does not know", func(t *testing.T) {
		newIdentityEnv(t, &publicAPI{details: detail})
		if out := mustRunRoot(t, "panel", "get", planningNote, "--json"); !strings.Contains(out, "Panel text") {
			t.Errorf("output = %q", out)
		}
	})
	t.Run("note id that cannot be looked up", func(t *testing.T) {
		asked := newIdentityEnv(t, &publicAPI{details: detail})
		t.Setenv("GRANOLA_API_KEY", "")
		_, err := runRoot(t, "panel", "get", planningNote)
		if err == nil || !strings.Contains(err.Error(), "sync-api") || !strings.Contains(err.Error(), "UUID") {
			t.Errorf("error = %v, want one that says how to continue", err)
		}
		if ExitCode(err) != 3 {
			t.Errorf("exit code = %d, want 3 (not found)", ExitCode(err))
		}
		if len(*asked) != 0 {
			t.Errorf("the internal API was called with %v", *asked)
		}
	})
	t.Run("note id that does not exist", func(t *testing.T) {
		newIdentityEnv(t, &publicAPI{})
		if _, err := runRoot(t, "panel", "get", planningNote); err == nil || !strings.Contains(err.Error(), "not found") {
			t.Errorf("error = %v, want not found", err)
		}
	})
}

func TestCommandsAcceptEitherID(t *testing.T) {
	api := &publicAPI{listed: []string{planningNote}, details: map[string]string{
		planningNote: noteDetail(planningNote, planningDoc, "Planning", "2026-07-01T15:00:00Z", 12),
	}}
	newIdentityEnv(t, api)
	mustRunRoot(t, "sync-api")
	db := openHydratedStore(t)
	if _, err := db.Exec(`INSERT INTO chat_threads(id,meeting_id,workspace_id,title,created_at,updated_at) VALUES ('thread-1',?,'','Follow-up','','')`, planningDoc); err != nil {
		t.Fatal(err)
	}

	for _, args := range [][]string{
		{"meetings", "get", "ID", "--json"},
		{"meetings", "fetch-batch", "--ids", "ID", "--json"},
		{"meetings", "delete", "ID"},
		{"meetings", "restore", "ID"},
		{"show", "ID", "--transcript", "--data-source", "local"},
		{"notes-show", "ID"},
		{"notes", "get", "ID", "--json"},
		{"transcript", "get", "ID", "--format", "json"},
		{"transcript", "get", "ID", "--format", "text", "--data-source", "live"},
		{"talktime", "ID", "--json"},
		{"preflight", "ID", "--root", t.TempDir()},
		{"chat", "list", "ID", "--json"},
	} {
		t.Run(strings.Join(args[:2], " "), func(t *testing.T) {
			var outputs []string
			for _, id := range []string{planningDoc, planningNote} {
				call := make([]string, len(args))
				for i, a := range args {
					call[i] = strings.Replace(a, "ID", id, 1)
				}
				out := mustRunRoot(t, call...)
				outputs = append(outputs, strings.ReplaceAll(out, planningNote, planningDoc))
			}
			if outputs[0] != outputs[1] {
				t.Errorf("by UUID:\n%s\nby note id:\n%s", outputs[0], outputs[1])
			}
			if len(strings.TrimSpace(outputs[0])) < 5 {
				t.Errorf("empty output: %q", outputs[0])
			}
		})
	}
}

// Files written before the ids were linked are named after the note id.
func TestFilesNamedAfterEitherIDCountAsDone(t *testing.T) {
	api := &publicAPI{listed: []string{planningNote}, details: map[string]string{
		planningNote: noteDetail(planningNote, planningDoc, "Planning", "2026-07-01T15:00:00Z", 12),
	}}
	newIdentityEnv(t, api)
	mustRunRoot(t, "sync-api")
	dir := t.TempDir()
	if out := mustRunRoot(t, "memo", "queue", "--root", dir); !strings.Contains(out, planningDoc) {
		t.Fatalf("the meeting is not queued to begin with: %q", out)
	}
	for _, prefix := range []string{"full_", "export_"} {
		if err := os.WriteFile(filepath.Join(dir, prefix+planningNote+".md"), []byte("done"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	if out := mustRunRoot(t, "memo", "queue", "--root", dir); out != "" {
		t.Errorf("memo queue lists a meeting that is done: %s", out)
	}
	if out := mustRunRoot(t, "memo", "run", planningDoc, "--to", dir, "--root", t.TempDir()); !strings.Contains(out, `"duplicate"`) || !strings.Contains(out, "full_"+planningNote+".md") {
		t.Errorf("memo run = %s, want a duplicate of the existing file", out)
	}
	if _, err := runRoot(t, "preflight", planningDoc, "--root", dir); ExitCode(err) != 3 {
		t.Errorf("preflight = %v, want the duplicate exit code", err)
	}
	if out := mustRunRoot(t, "export-all", "--out", dir, "--skip-existing"); !strings.Contains(out, `"skipped"`) {
		t.Errorf("export-all = %s, want skipped", out)
	}
}

// Two notes can point at one document. A file named after either of them must
// stop an extract that would write over it.
func TestExtractKeepsAFileNamedAfterAnotherNote(t *testing.T) {
	details := map[string]string{}
	for _, note := range []string{planningNote, "not_SecondNote0001"} {
		details[note] = noteDetail(note, planningDoc, "Planning", "2026-07-01T15:00:00Z", 12)
	}
	newIdentityEnv(t, &publicAPI{listed: []string{planningNote, "not_SecondNote0001"}, details: details})
	mustRunRoot(t, "sync-api")

	for note := range details {
		for _, id := range []string{planningNote, "not_SecondNote0001", planningDoc} {
			t.Run(note+" by "+id, func(t *testing.T) {
				dir := t.TempDir()
				file := filepath.Join(dir, "full_"+note+".md")
				if err := os.WriteFile(file, []byte("earlier run"), 0o600); err != nil {
					t.Fatal(err)
				}
				if _, err := runRoot(t, "extract", id, "--out", dir, "--data-source", "local"); ExitCode(err) != 3 {
					t.Errorf("extract = %v, want the duplicate exit code", err)
				}
				if got, _ := os.ReadFile(file); string(got) != "earlier run" {
					t.Error("the earlier file was overwritten")
				}
			})
		}
	}
}
