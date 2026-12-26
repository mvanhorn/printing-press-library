// Copyright 2026 Damien Stevens and contributors. Licensed under Apache-2.0. See LICENSE.

package granola

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// Every id, name, address and sentence below is invented.
const (
	planningDoc  = "11111111-2222-4333-8444-555555555555"
	planningNote = "not_PlanningNote01"
	reviewDoc    = "66666666-7777-4888-9999-aaaaaaaaaaaa"
	reviewNote   = "not_ReviewNote0001"

	planningRevision = "2026-07-01T16:05:00Z"
)

// planningAPINote is the public API's view of the planning meeting: the only
// place the two ids appear together is web_url.
func planningAPINote(t *testing.T) APINote {
	t.Helper()
	n := decodeNote(t, noteDetailWithTranscriptJSON)
	n.ID = planningNote
	n.WebURL = "https://notes.granola.ai/d/" + planningDoc
	return n
}

// syncPlanningSession writes what `sync` stores for the planning meeting when
// it reads it through the CLI's own session: fields the public API does not
// have, and a transcript without speaker identity.
func syncPlanningSession(t *testing.T, db *sql.DB, segments int) SyncResult {
	t.Helper()
	cache := cacheWithTranscript(planningDoc, segments)
	for i := range cache.Transcripts[planningDoc] {
		cache.Transcripts[planningDoc][i].DocumentID = planningDoc // recording evidence needs it
	}
	cache.Documents[planningDoc] = Document{
		ID: planningDoc, Title: "Quarterly planning sync",
		CreatedAt: "2026-07-01T15:00:00Z", UpdatedAt: "2026-07-01T16:01:00Z",
		WorkspaceID: "ws_planning", CreationSource: "macOS",
		NotesMarkdown: "## Follow-up\n\nSend the milestone sheet.",
		NotesPlain:    "Owner follow-up: send the milestone sheet.",
		People: &DocPeople{
			Creator:   &DocPerson{Name: "Ada Placeholder", Email: "ada@example.com"},
			Attendees: []DocPerson{{Email: "bo@example.com", ResponseStatus: "accepted"}},
		},
	}
	cache.DocumentLists = map[string][]string{"list-internal": {planningDoc}}
	cache.DocumentListsMetadata = map[string]DocumentListMetadata{"list-internal": {ID: "list-internal", Title: "Roadmap"}}
	res, err := SyncFromCacheWithOptions(context.Background(), db, cache, SyncOptions{
		Degraded:              true,
		TranscriptOwner:       RowSourceSession,
		TranscriptAttempts:    map[string]int{planningDoc: segments},
		DocumentSetWatermarks: map[string]string{planningDoc: planningRevision},
	})
	if err != nil {
		t.Fatalf("session sync: %v", err)
	}
	return res
}

func syncNotes(t *testing.T, db *sql.DB, notes ...APINote) APISyncResult {
	t.Helper()
	res, err := SyncFromAPI(context.Background(), db, notes)
	if err != nil {
		t.Fatalf("SyncFromAPI: %v", err)
	}
	return res
}

// dumpStore renders everything the read commands can see about meetings, so
// two stores can be compared as a whole.
func dumpStore(t *testing.T, db *sql.DB) string {
	t.Helper()
	var out strings.Builder
	for _, q := range []string{
		`SELECT id,title,created_at,updated_at,started_at,ended_at,workspace_id,calendar_event_id,deleted_at,notes_markdown,notes_plain,summary_markdown,summary_plain,transcript_available,valid_meeting,creation_source,recording_json FROM meetings ORDER BY id`,
		`SELECT meeting_id,email,name,response_status FROM attendees ORDER BY meeting_id,email`,
		`SELECT folder_id,meeting_id FROM folder_memberships ORDER BY folder_id,meeting_id`,
		`SELECT meeting_id,idx,source,text,speaker_name,diarization_label,attribution FROM transcript_segments ORDER BY meeting_id,idx`,
	} {
		rows, err := db.Query(q)
		if err != nil {
			t.Fatalf("dump: %v", err)
		}
		cols, _ := rows.Columns()
		for rows.Next() {
			cells := make([]sql.NullString, len(cols))
			dest := make([]any, len(cols))
			for i := range cells {
				dest[i] = &cells[i]
			}
			if err := rows.Scan(dest...); err != nil {
				t.Fatalf("dump: %v", err)
			}
			for i, c := range cells {
				fmt.Fprintf(&out, "%s=%q ", cols[i], c.String)
			}
			out.WriteString("\n")
		}
		if err := rows.Close(); err != nil {
			t.Fatalf("dump: %v", err)
		}
	}
	return out.String()
}

func TestMeetingSyncedByBothPathsIsStoredOnce(t *testing.T) {
	orders := map[string]string{
		"session then API":           "SA",
		"API then session":           "AS",
		"alternating, session first": "SASA",
		"alternating, API first":     "ASAS",
		"API last again":             "ASA",
		"each path twice":            "AASS",
	}
	var reference string
	for _, name := range []string{"session then API", "API then session", "alternating, session first", "alternating, API first", "API last again", "each path twice"} {
		t.Run(name, func(t *testing.T) {
			db := openTestDB(t)
			for _, path := range orders[name] {
				if path == 'S' {
					syncPlanningSession(t, db, 3)
				} else {
					syncNotes(t, db, planningAPINote(t))
				}
			}

			assertCount(t, db, `SELECT COUNT(*) FROM meetings`, 1, "the meeting is stored more than once")
			assertCount(t, db, `SELECT COUNT(*) FROM meetings WHERE id='`+planningDoc+`'`, 1, "the row is not under the document id")
			assertCount(t, db, `SELECT COUNT(*) FROM transcript_segments`, 3, "transcript segments")
			assertCount(t, db, `SELECT COUNT(*) FROM transcript_segments WHERE speaker_name='Bo Sample'`, 1, "the API's speaker identity was lost")
			assertCount(t, db, `SELECT COUNT(*) FROM attendees`, 3, "attendees")
			assertCount(t, db, `SELECT COUNT(*) FROM attendees WHERE email='bo@example.com' AND name='Bo Sample' AND response_status='accepted'`, 1, "attendee fields from the two paths were not combined")
			assertCount(t, db, `SELECT COUNT(*) FROM folder_memberships`, 3, "folder memberships from the two paths")
			assertCount(t, db, `SELECT COUNT(*) FROM meetings WHERE workspace_id='ws_planning' AND summary_plain<>'' AND notes_plain<>'' AND calendar_event_id='evt_alpha_001' AND json_extract(recording_json,'$.recorder_email')='ada@example.com'`, 1, "a field only one path carries was lost")

			got := dumpStore(t, db)
			if reference == "" {
				reference = got
			}
			if got != reference {
				t.Errorf("the stored meeting depends on the sync order:\n%s\nwant:\n%s", got, reference)
			}
		})
	}
}

func TestAttendeeThePublicAPIDropsStaysWhenTheDocumentHasIt(t *testing.T) {
	db := openTestDB(t)
	syncNotes(t, db, planningAPINote(t))
	syncPlanningSession(t, db, 3)
	note := planningAPINote(t)
	note.Attendees, note.CalendarEvent = nil, nil

	syncNotes(t, db, note)

	if got := queryString(t, db, `SELECT group_concat(email || ' ' || response_status) FROM attendees`); got != "bo@example.com accepted" {
		t.Errorf("attendees = %q, want only the one the document has", got)
	}
}

// seedDuplicate writes the two unrelated-looking rows an older version left
// for the planning meeting. It bypasses the sync functions on purpose: they
// can no longer produce this state.
func seedDuplicate(t *testing.T, db *sql.DB, sessionSegments, noteSegments int) {
	t.Helper()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	exec(`INSERT INTO meetings(id,title,created_at,updated_at,started_at,ended_at,workspace_id,notes_markdown,notes_plain,recording_json,row_source)
		VALUES (?,'Quarterly planning sync','2026-07-01T15:00:00Z','2026-07-01T16:01:00Z','2026-07-01T15:00:00Z','2026-07-01T16:00:00Z','ws_planning','typed by hand','typed by hand','null','cache')`, planningDoc)
	exec(`INSERT INTO meetings(id,title,created_at,updated_at,started_at,ended_at,notes_markdown,notes_plain,summary_markdown,summary_plain,calendar_event_id,transcript_available,valid_meeting,row_source)
		VALUES (?,'Quarterly planning sync','2026-07-01T15:00:00Z',?,'2026-07-01T15:00:00Z','2026-07-01T16:00:00Z','old generated text','old generated text','old generated text','old generated text','evt_alpha_001',1,1,'api')`, planningNote, planningRevision)
	exec(`INSERT INTO attendees(meeting_id,email,name,response_status,row_source) VALUES
		(?,'bo@example.com','','accepted','cache'),(?,'dee@example.com','Dee Example','declined','cache'),(?,'bo@example.com','Bo Sample','','api')`,
		planningDoc, planningDoc, planningNote)
	exec(`INSERT INTO folder_memberships(folder_id,meeting_id,row_source) VALUES ('list-internal',?,'cache'),('folder_roadmap',?,'api')`, planningDoc, planningNote)
	for i := 0; i < sessionSegments; i++ {
		exec(`INSERT INTO transcript_segments(meeting_id,idx,source,text,row_source) VALUES (?,?,'microphone',?,'api')`, planningDoc, i, fmt.Sprintf("session line %d", i))
	}
	for i := 0; i < noteSegments; i++ {
		exec(`INSERT INTO transcript_segments(meeting_id,idx,source,text,speaker_name,row_source) VALUES (?,?,'microphone',?,'Ada Placeholder','api')`, planningNote, i, fmt.Sprintf("note line %d", i))
	}
}

func TestNoteWithoutCalendarEventKeepsTheDocumentsMeetingTimes(t *testing.T) {
	const start, end = "2026-07-01T15:00:00Z", "2026-07-01T16:00:00Z"
	editedLater := planningAPINote(t)
	editedLater.CalendarEvent = nil
	editedLater.CreatedAt, editedLater.UpdatedAt = "2026-07-01T14:55:00Z", "2026-07-04T09:00:00Z"

	for _, order := range []string{"SA", "ASA"} {
		t.Run(order, func(t *testing.T) {
			db := openTestDB(t)
			for _, path := range order {
				if path == 'A' {
					syncNotes(t, db, editedLater)
					continue
				}
				cache := cacheWithTranscript(planningDoc, 3)
				cache.Documents[planningDoc] = Document{
					ID: planningDoc, Title: "Quarterly planning sync",
					CreatedAt: "2026-07-01T14:55:00Z", UpdatedAt: "2026-07-01T16:01:00Z",
					GoogleCalendarEvent: &GoogleCalendarEvent{
						Start: json.RawMessage(`{"dateTime":"` + start + `"}`),
						End:   json.RawMessage(`{"dateTime":"` + end + `"}`),
					},
				}
				if _, err := SyncFromCache(context.Background(), db, cache); err != nil {
					t.Fatalf("cache sync: %v", err)
				}
			}
			assertCount(t, db, `SELECT COUNT(*) FROM meetings WHERE started_at='`+start+`' AND ended_at='`+end+`'`, 1, "a later edit of the note changed the meeting's times")

			startOnly := editedLater
			startOnly.CalendarEvent = &APICalendarEvent{ScheduledStartTime: "2026-07-02T15:00:00Z"}
			syncNotes(t, db, startOnly)
			assertCount(t, db, `SELECT COUNT(*) FROM meetings WHERE started_at='`+start+`' AND ended_at='`+end+`'`, 1, "half a calendar window was mixed with the document's")

			moved := editedLater
			moved.CalendarEvent = &APICalendarEvent{ScheduledStartTime: "2026-07-02T15:00:00Z", ScheduledEndTime: "2026-07-02T15:30:00Z"}
			syncNotes(t, db, moved)
			assertCount(t, db, `SELECT COUNT(*) FROM meetings WHERE started_at='2026-07-02T15:00:00Z' AND ended_at='2026-07-02T15:30:00Z'`, 1, "a rescheduled calendar event was ignored")
		})
	}
}

func TestDuplicateFromOlderVersionIsRepairedBySync(t *testing.T) {
	for _, tc := range []struct {
		name                 string
		session, note, fresh int
		want                 int
		wantText             string
	}{
		{"session transcript is longer", 7, 2, 3, 7, "session line 0"},
		{"API transcript is longer", 2, 5, 5, 5, "api line 0"},
		{"same length", 4, 4, 4, 4, "api line 0"},
		{"only the session has one", 4, 0, 0, 4, "session line 0"},
		{"only the note has one", 0, 4, 4, 4, "api line 0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := openTestDB(t)
			seedDuplicate(t, db, tc.session, tc.note)
			note := planningAPINote(t)
			note.Transcript = apiNoteWithTranscript(planningNote, tc.fresh).Transcript

			syncNotes(t, db, note)
			repaired := dumpStore(t, db)

			assertCount(t, db, `SELECT COUNT(*) FROM meetings`, 1, "the duplicate is still there")
			for _, table := range []string{"attendees", "folder_memberships", "transcript_segments"} {
				assertCount(t, db, `SELECT COUNT(*) FROM `+table+` WHERE meeting_id<>'`+planningDoc+`'`, 0, table+" rows left under the note id")
			}
			assertCount(t, db, `SELECT COUNT(*) FROM transcript_segments`, tc.want, "transcript segments")
			if got := queryString(t, db, `SELECT text FROM transcript_segments WHERE idx=0`); got != tc.wantText {
				t.Errorf("first segment = %q, want %q", got, tc.wantText)
			}
			assertCount(t, db, `SELECT COUNT(*) FROM attendees WHERE email='dee@example.com' AND response_status='declined'`, 1, "an attendee only the session knew was lost")
			assertCount(t, db, `SELECT COUNT(*) FROM attendees WHERE email='bo@example.com' AND name='Bo Sample' AND response_status='accepted'`, 1, "attendee fields were not combined")
			assertCount(t, db, `SELECT COUNT(*) FROM folder_memberships WHERE folder_id IN ('list-internal','folder_roadmap')`, 2, "a folder membership was lost")
			assertCount(t, db, `SELECT COUNT(*) FROM meetings WHERE workspace_id='ws_planning' AND calendar_event_id='evt_alpha_001' AND summary_plain<>''`, 1, "a field only one row carried was lost")
			assertCount(t, db, `SELECT COUNT(*) FROM meetings_fts WHERE meetings_fts MATCH 'planning'`, 1, "the search index still has the duplicate")

			syncNotes(t, db, note)
			if again := dumpStore(t, db); again != repaired {
				t.Errorf("a second sync changed the repaired store:\n%s\nwant:\n%s", again, repaired)
			}
		})
	}
}

// Older versions stored the generated summary in the notes columns of API
// rows. The merge must keep what someone typed and never pass that copy off as
// typed.
func TestRepairKeepsOnlyHandWrittenNotes(t *testing.T) {
	empty := ""
	for _, tc := range []struct {
		name          string
		document, row string  // notes stored under each id
		live          *string // what the public API returns now
		want          string
	}{
		{"typed in the document", "typed by hand", "old generated text", nil, "typed by hand"},
		{"only generated text", "", "old generated text", nil, ""},
		{"typed notes only the note row has", "", "typed by hand", nil, "typed by hand"},
		{"generated text from before the summary changed", "", "even older generated text", &empty, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := openTestDB(t)
			seedDuplicate(t, db, 0, 0)
			for id, notes := range map[string]string{planningDoc: tc.document, planningNote: tc.row} {
				if _, err := db.Exec(`UPDATE meetings SET notes_plain=?, notes_markdown=? WHERE id=?`, notes, notes, id); err != nil {
					t.Fatal(err)
				}
			}
			note := planningAPINote(t)
			note.PrivateNotesMarkdown, note.PrivateNotesText = tc.live, tc.live

			syncNotes(t, db, note)

			assertCount(t, db, `SELECT COUNT(*) FROM meetings`, 1, "the duplicate is still there")
			for _, column := range []string{"notes_plain", "notes_markdown"} {
				if got := queryString(t, db, `SELECT `+column+` FROM meetings`); got != tc.want {
					t.Errorf("%s = %q, want %q", column, got, tc.want)
				}
			}
		})
	}
}

// The API returns "" when the note has no private notes for this caller. That
// says nothing about notes `sync` read from the document.
func TestEmptyAPINotesKeepTypedNotesInEitherOrder(t *testing.T) {
	empty := ""
	note := planningAPINote(t)
	note.PrivateNotesMarkdown, note.PrivateNotesText = &empty, &empty
	for _, apiFirst := range []bool{true, false} {
		t.Run(fmt.Sprintf("API first=%v", apiFirst), func(t *testing.T) {
			db := openTestDB(t)
			if apiFirst {
				syncNotes(t, db, note)
			}
			syncPlanningSession(t, db, 3)
			syncNotes(t, db, note)
			if got := queryString(t, db, `SELECT notes_plain FROM meetings`); got == "" {
				t.Error("the typed notes were erased")
			}
		})
	}
}

func TestDistinctMeetingsWithSameTitleAndStartStaySeparate(t *testing.T) {
	db := openTestDB(t)
	twin := planningAPINote(t)
	twin.ID, twin.WebURL = reviewNote, "https://notes.granola.ai/d/"+reviewDoc
	twin.Transcript = twin.Transcript[:1]

	syncPlanningSession(t, db, 3)
	syncNotes(t, db, planningAPINote(t), twin)

	assertCount(t, db, `SELECT COUNT(*) FROM meetings WHERE title='Quarterly planning sync' AND started_at='2026-07-01T15:00:00Z'`, 2, "meetings")
	assertCount(t, db, `SELECT COUNT(*) FROM meetings WHERE id IN ('`+planningDoc+`','`+reviewDoc+`')`, 2, "meetings under their document ids")
	assertCount(t, db, `SELECT COUNT(*) FROM transcript_segments WHERE meeting_id='`+planningDoc+`'`, 3, "planning transcript")
	assertCount(t, db, `SELECT COUNT(*) FROM transcript_segments WHERE meeting_id='`+reviewDoc+`'`, 1, "review transcript")
}

func TestNoteWithoutUsableDocumentLinkKeepsItsOwnRow(t *testing.T) {
	for _, webURL := range []string{
		"",
		"https://notes.granola.ai/t/" + planningDoc,
		"https://notes.granola.ai/d/" + planningDoc + "/extra",
		"https://notes.granola.ai/d/not-a-uuid",
		"https://notes.granola.ai/?next=/d/" + planningDoc,
		"::not a url::",
	} {
		t.Run(webURL, func(t *testing.T) {
			db := openTestDB(t)
			syncPlanningSession(t, db, 3)
			note := planningAPINote(t)
			note.WebURL = webURL

			syncNotes(t, db, note)
			syncNotes(t, db, note)

			assertCount(t, db, `SELECT COUNT(*) FROM meetings WHERE id IN ('`+planningDoc+`','`+planningNote+`')`, 2, "meetings")
			assertCount(t, db, `SELECT COUNT(*) FROM meetings`, 2, "meetings")
		})
	}
}

func TestShorterTranscriptNeverReplacesLongerOneAcrossPaths(t *testing.T) {
	t.Run("API shorter than session", func(t *testing.T) {
		db := openTestDB(t)
		syncPlanningSession(t, db, 6)
		res := syncNotes(t, db, planningAPINote(t))
		assertCount(t, db, `SELECT COUNT(*) FROM transcript_segments`, 6, "transcript segments")
		if res.PreservedTranscripts != 1 {
			t.Errorf("PreservedTranscripts = %d, want 1", res.PreservedTranscripts)
		}
	})
	t.Run("session shorter than API", func(t *testing.T) {
		db := openTestDB(t)
		syncNotes(t, db, planningAPINote(t))
		res := syncPlanningSession(t, db, 2)
		assertCount(t, db, `SELECT COUNT(*) FROM transcript_segments`, 3, "transcript segments")
		if res.PreservedTranscripts != 1 {
			t.Errorf("PreservedTranscripts = %d, want 1", res.PreservedTranscripts)
		}
	})
}

// Granola prunes old transcripts upstream. Only one copy of a meeting's
// transcript is stored, so a path must not treat the rows it owns as its own to
// shorten: the other path may have supplied just as many.
func TestPrunedTranscriptNeverShrinksAMeetingBothPathsKnow(t *testing.T) {
	desktop := func(segments int) *Cache {
		cache := cacheWithTranscript(planningDoc, segments)
		cache.Documents[planningDoc] = Document{ID: planningDoc, Title: "Quarterly planning sync", CreatedAt: "2026-07-01T15:00:00Z"}
		return cache
	}
	for _, tc := range []struct {
		name string
		want int
		seed func(*testing.T, *sql.DB)
	}{
		{"store from an older version", 4, func(t *testing.T, db *sql.DB) { seedDuplicate(t, db, 4, 4) }},
		{"session, then API", 3, func(t *testing.T, db *sql.DB) {
			syncPlanningSession(t, db, 3)
			syncNotes(t, db, planningAPINote(t))
		}},
		{"API, then session", 3, func(t *testing.T, db *sql.DB) {
			syncNotes(t, db, planningAPINote(t))
			syncPlanningSession(t, db, 3)
		}},
		{"desktop cache, then API", 3, func(t *testing.T, db *sql.DB) {
			if _, err := SyncFromCache(context.Background(), db, desktop(3)); err != nil {
				t.Fatal(err)
			}
			syncNotes(t, db, planningAPINote(t))
		}},
		{"API, then a desktop cache that evicts its copy", 4, func(t *testing.T, db *sql.DB) {
			syncNotes(t, db, planningAPINote(t))
			for _, segments := range []int{4, 0} {
				if _, err := SyncFromCache(context.Background(), db, desktop(segments)); err != nil {
					t.Fatal(err)
				}
			}
		}},
	} {
		for _, left := range []int{1, 0} {
			t.Run(fmt.Sprintf("%s, pruned to %d", tc.name, left), func(t *testing.T) {
				db := openTestDB(t)
				tc.seed(t, db)
				pruned := planningAPINote(t)
				pruned.Transcript = apiNoteWithTranscript(planningNote, left).Transcript

				syncNotes(t, db, pruned)

				assertCount(t, db, `SELECT COUNT(*) FROM transcript_segments`, tc.want, "transcript segments")
				assertCount(t, db, `SELECT COUNT(*) FROM meetings WHERE transcript_available=1`, 1, "transcript_available")
			})
		}
	}
}

// The two APIs may write the same instant with a different precision.
func TestRecordingSurvivesAnotherTimestampPrecision(t *testing.T) {
	db := openTestDB(t)
	syncPlanningSession(t, db, 3)
	if _, err := db.Exec(`UPDATE document_set_watermarks SET set_updated_at='2026-07-01T16:05:00.000Z'`); err != nil {
		t.Fatal(err)
	}
	syncNotes(t, db, planningAPINote(t))
	assertCount(t, db, `SELECT COUNT(*) FROM meetings WHERE recording_json IS NOT NULL`, 1, "recording evidence was dropped for an unchanged revision")
}

func TestReconcileKeepsLinkedNotesThatAreStillListed(t *testing.T) {
	db := openTestDB(t)
	review := planningAPINote(t)
	review.ID, review.WebURL = reviewNote, "https://notes.granola.ai/d/"+reviewDoc
	syncNotes(t, db, planningAPINote(t), review)

	deleted, err := ReconcileMissingAPINotes(context.Background(), db, map[string]struct{}{planningNote: {}})
	if err != nil {
		t.Fatalf("ReconcileMissingAPINotes: %v", err)
	}
	if deleted != 1 {
		t.Errorf("deleted = %d, want 1", deleted)
	}
	assertCount(t, db, `SELECT COUNT(*) FROM meetings WHERE id='`+planningDoc+`' AND deleted_at=''`, 1, "a listed note was marked deleted")
	assertCount(t, db, `SELECT COUNT(*) FROM meetings WHERE id='`+reviewDoc+`' AND deleted_at<>''`, 1, "a note missing upstream was kept")
}

// The public API may stop listing a meeting `sync` still has, for example one
// shared only within the workspace. That is not a deletion, whichever of the
// two notices first.
func TestMeetingSyncStillHasIsNotDeletedByReconcile(t *testing.T) {
	session := func(t *testing.T, db *sql.DB) { syncPlanningSession(t, db, 3) }
	desktop := func(t *testing.T, db *sql.DB) {
		cache := cacheWithTranscript(planningDoc, 3)
		cache.Documents[planningDoc] = Document{ID: planningDoc, Title: "Quarterly planning sync"}
		if _, err := SyncFromCache(context.Background(), db, cache); err != nil {
			t.Fatal(err)
		}
	}
	unlist := func(t *testing.T, db *sql.DB) {
		if _, err := ReconcileMissingAPINotes(context.Background(), db, map[string]struct{}{}); err != nil {
			t.Fatalf("ReconcileMissingAPINotes: %v", err)
		}
	}
	for name, steps := range map[string][]func(*testing.T, *sql.DB){
		"session, then unlisted":       {session, unlist},
		"unlisted, then session":       {unlist, session},
		"desktop cache, then unlisted": {desktop, unlist},
		"unlisted, then desktop cache": {unlist, desktop},
	} {
		t.Run(name, func(t *testing.T) {
			db := openTestDB(t)
			syncNotes(t, db, planningAPINote(t))
			for _, step := range steps {
				step(t, db)
			}
			assertCount(t, db, `SELECT COUNT(*) FROM meetings WHERE deleted_at=''`, 1, "the meeting is hidden")
			assertCount(t, db, `SELECT COUNT(*) FROM transcript_segments`, 3, "transcript segments")
		})
	}
}

// Two public notes can point at one document. What one of them lacks is not a
// removal, whichever is fetched last.
func TestTwoNotesOfOneMeetingAreCombined(t *testing.T) {
	full := planningAPINote(t)
	typed := "Owner follow-up: send the milestone sheet."
	full.PrivateNotesText, full.PrivateNotesMarkdown = &typed, &typed
	empty := ""
	bare := APINote{
		ID: reviewNote, WebURL: full.WebURL, Title: full.Title, CreatedAt: full.CreatedAt, UpdatedAt: full.UpdatedAt,
		PrivateNotesText: &empty, PrivateNotesMarkdown: &empty,
		Attendees:        []APIPerson{{Name: "Cy Example", Email: "cy@example.com"}},
		FolderMembership: []APIMembership{{ID: "fol_second_note", Name: "Second folder"}},
		Transcript:       full.Transcript[:1],
	}
	for name, notes := range map[string][]APINote{
		"full note last": {bare, full},
		"bare note last": {full, bare},
	} {
		t.Run(name, func(t *testing.T) {
			db := openTestDB(t)
			for range 2 {
				for _, n := range notes {
					syncNotes(t, db, n)
				}
			}
			assertCount(t, db, `SELECT COUNT(*) FROM meetings WHERE notes_plain='`+typed+`' AND notes_markdown='`+typed+`'`, 1, "typed notes")
			assertCount(t, db, `SELECT COUNT(*) FROM attendees WHERE email IN ('bo@example.com','cy@example.com')`, 2, "attendees of both notes")
			assertCount(t, db, `SELECT COUNT(*) FROM folder_memberships WHERE folder_id='fol_second_note'`, 1, "folder of the second note")
			assertCount(t, db, `SELECT COUNT(*) > 1 FROM folder_memberships`, 1, "folders of the first note")
			assertCount(t, db, `SELECT COUNT(*) FROM transcript_segments`, len(full.Transcript), "the longer transcript")
		})
	}
}

func TestTranscriptOfAMeetingWithTwoNotesGoesWhenBothAreGone(t *testing.T) {
	db := openTestDB(t)
	second := planningAPINote(t)
	second.ID, second.Transcript = reviewNote, nil
	syncNotes(t, db, planningAPINote(t))
	syncNotes(t, db, second)
	assertCount(t, db, `SELECT COUNT(*) FROM transcript_segments`, 3, "transcript segments")

	if _, err := ReconcileMissingAPINotes(context.Background(), db, map[string]struct{}{}); err != nil {
		t.Fatalf("ReconcileMissingAPINotes: %v", err)
	}
	assertCount(t, db, `SELECT COUNT(*) FROM transcript_segments`, 0, "a removed meeting's transcript is still readable")
}

func TestReconcileNeedsEveryNoteOfAMeetingToBeGone(t *testing.T) {
	db := openTestDB(t)
	second := planningAPINote(t)
	second.ID = reviewNote
	syncNotes(t, db, planningAPINote(t), second)

	for _, tc := range []struct {
		listed map[string]struct{}
		want   int
	}{
		{map[string]struct{}{planningNote: {}}, 0},
		{map[string]struct{}{reviewNote: {}}, 0},
		{map[string]struct{}{}, 1},
	} {
		deleted, err := ReconcileMissingAPINotes(context.Background(), db, tc.listed)
		if err != nil {
			t.Fatalf("ReconcileMissingAPINotes: %v", err)
		}
		if deleted != tc.want {
			t.Errorf("deleted = %d with %d note(s) listed, want %d", deleted, len(tc.listed), tc.want)
		}
	}
}

// `sync` starts by reading the store into the cache. If a note is linked while
// it runs, that copy still carries the note id.
func TestStaleCopyOfALinkedNoteIsNotWrittenBack(t *testing.T) {
	db := openTestDB(t)
	syncNotes(t, db, planningAPINote(t))
	cache := cacheWithTranscript(planningNote, 3)
	cache.Documents[planningNote] = Document{ID: planningNote, Title: "Quarterly planning sync", FromStore: true}

	if _, err := SyncFromCache(context.Background(), db, cache); err != nil {
		t.Fatalf("SyncFromCache: %v", err)
	}
	assertCount(t, db, `SELECT COUNT(*) FROM meetings`, 1, "meetings")
	assertCount(t, db, `SELECT COUNT(*) FROM transcript_segments`, 3, "transcript segments")
}

func TestSessionPathIgnoresWhatOnlyTheAPIStored(t *testing.T) {
	db := openTestDB(t)
	unlinked := planningAPINote(t)
	unlinked.ID, unlinked.WebURL = reviewNote, ""
	syncNotes(t, db, planningAPINote(t), unlinked)

	if versions := loadLocalMeetingUpdatedAt(context.Background(), db); len(versions) != 0 {
		t.Errorf("versions = %v: the session would skip documents it never fetched", versions)
	}
	got := transcriptCandidatesWithStore(context.Background(), db, &Cache{}, nil)
	if len(got) != 1 || got[0] != planningDoc {
		t.Errorf("transcript candidates = %v, want only the document id", got)
	}
}
