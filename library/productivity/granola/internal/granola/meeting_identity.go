// Copyright 2026 Damien Stevens and contributors. Licensed under Apache-2.0. See LICENSE.

package granola

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// Granola names one meeting in two ways. The desktop cache and the internal
// API use the document's UUID; the public API uses a "not_…" note id. The only
// place both appear is web_url in the public API's note detail, which ends in
// /d/<document UUID>. Title, start time and calendar event are not a substitute:
// two different meetings can share all three.
//
// The store keeps a meeting under its document id whenever it is known, and
// meeting_aliases remembers the note id. A note whose detail has no document
// id is recorded as an alias of itself, so it is not looked up again.

var documentPath = regexp.MustCompile(`^/d/([0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12})$`)

// IsPublicNoteID reports whether id is a public API note id, which the
// internal API rejects.
func IsPublicNoteID(id string) bool { return strings.HasPrefix(id, "not_") }

// DocumentID returns the UUID of the document behind the note, or "" when
// web_url does not name one.
func (n *APINote) DocumentID() string {
	u, err := url.Parse(n.WebURL)
	if err != nil {
		return ""
	}
	if m := documentPath.FindStringSubmatch(strings.ToLower(u.Path)); m != nil {
		return m[1]
	}
	return ""
}

type rowQuerier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// ResolveMeetingID returns the id the store keeps a meeting under. An id with
// no alias is returned unchanged.
func ResolveMeetingID(ctx context.Context, q rowQuerier, id string) (string, error) {
	return lookupID(ctx, q, `SELECT meeting_id FROM meeting_aliases WHERE alias_id = ?`, id)
}

// PublicNoteID returns the public API's id for a stored meeting. An id with no
// known note is returned unchanged.
func PublicNoteID(ctx context.Context, q rowQuerier, id string) (string, error) {
	return lookupID(ctx, q, `SELECT alias_id FROM meeting_aliases WHERE meeting_id = ? ORDER BY alias_id LIMIT 1`, id)
}

// PublicNoteIDs returns every public note id linked to a stored meeting. More
// than one note can point at the same document.
func PublicNoteIDs(ctx context.Context, db *sql.DB, id string) ([]string, error) {
	rows, err := db.QueryContext(ctx, `SELECT alias_id FROM meeting_aliases WHERE meeting_id = ? ORDER BY alias_id`, id)
	if err != nil {
		return nil, fmt.Errorf("list note ids of %s: %w", id, err)
	}
	defer rows.Close()
	var notes []string
	for rows.Next() {
		var note string
		if err := rows.Scan(&note); err != nil {
			return nil, fmt.Errorf("list note ids of %s: %w", id, err)
		}
		notes = append(notes, note)
	}
	return notes, rows.Err()
}

func lookupID(ctx context.Context, q rowQuerier, query, id string) (string, error) {
	other := id
	err := q.QueryRowContext(ctx, query, id).Scan(&other)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return id, fmt.Errorf("resolve meeting id %s: %w", id, err)
	}
	return other, nil
}

// UnlinkedNoteIDs lists live meetings stored under a public note id whose
// document id was never looked up. Versions before the alias table left one for
// every meeting `sync` had also stored. limit <= 0 means all of them. The order
// is random because the caller gives up after a few failures: in a fixed order,
// notes that always fail would keep it from ever reaching the others.
func UnlinkedNoteIDs(ctx context.Context, db *sql.DB, limit int) ([]string, error) {
	if limit <= 0 {
		limit = -1
	}
	rows, err := db.QueryContext(ctx, `SELECT id FROM meetings
		WHERE id LIKE 'not\_%' ESCAPE '\' AND COALESCE(deleted_at,'') = ''
		AND id NOT IN (SELECT alias_id FROM meeting_aliases)
		ORDER BY random() LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("list unlinked notes: %w", err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("list unlinked notes: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// MarkNoteUnlinkable records that a note has no document id to link to.
func MarkNoteUnlinkable(ctx context.Context, db execer, noteID string) error {
	if _, err := db.ExecContext(ctx, `INSERT INTO meeting_aliases(alias_id, meeting_id) VALUES (?,?)
		ON CONFLICT(alias_id) DO NOTHING`, noteID, noteID); err != nil {
		return fmt.Errorf("record unlinkable note %s: %w", noteID, err)
	}
	return nil
}

// adoptNote returns the id the note's meeting is stored under. The first time
// a note reveals its document id, anything stored under the note id moves to
// the document id. merged reports that two rows became one.
func adoptNote(ctx context.Context, tx *sql.Tx, n *APINote) (id string, merged bool, err error) {
	doc := n.DocumentID()
	if doc == "" {
		if err := MarkNoteUnlinkable(ctx, tx, n.ID); err != nil {
			return "", false, err
		}
		id, err := ResolveMeetingID(ctx, tx, n.ID)
		return id, false, err
	}
	linked, err := tx.ExecContext(ctx, `INSERT INTO meeting_aliases(alias_id, meeting_id) VALUES (?,?)
		ON CONFLICT(alias_id) DO UPDATE SET meeting_id = excluded.meeting_id WHERE meeting_id <> excluded.meeting_id`, n.ID, doc)
	if err != nil {
		return "", false, fmt.Errorf("link note %s: %w", n.ID, err)
	}
	if isNew, err := linked.RowsAffected(); err != nil || isNew == 0 {
		return doc, false, err
	}
	merged, err = mergeMeeting(ctx, tx, n.ID, doc, n.PrivateNotesMarkdown == nil && n.PrivateNotesText == nil)
	return doc, merged, err
}

// mergeMeeting moves everything stored under a note id to the document id.
// Where both rows have a value the document's wins: the caller writes the
// note's current detail straight afterwards. keepNotes says that detail has no
// private notes to offer, so the stored ones are the only copy.
func mergeMeeting(ctx context.Context, tx *sql.Tx, note, doc string, keepNotes bool) (bool, error) {
	exec := func(query string, args ...any) error {
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			return fmt.Errorf("merge note %s: %w", note, err)
		}
		return nil
	}

	// Older versions labelled session transcripts 'api'. Before a document's
	// first link the public API never wrote under its id, so any such row is one.
	// With a second note linked, the rows can be the first note's own.
	if err := exec(`UPDATE transcript_segments SET row_source = ? WHERE meeting_id = ? AND row_source = ?
		AND (SELECT COUNT(*) FROM meeting_aliases WHERE meeting_id = ?) = 1`,
		RowSourceSession, doc, RowSourceAPI, doc); err != nil {
		return false, err
	}
	noteCopy, err := storedTranscript(ctx, tx, note, "")
	if err != nil {
		return false, err
	}
	docCopy, err := storedTranscript(ctx, tx, doc, "")
	if err != nil {
		return false, err
	}
	discard := note
	if noteCopy.betterThan(docCopy) {
		discard = doc
	}

	for _, s := range []struct {
		query string
		args  []any
	}{
		{`DELETE FROM transcript_segments WHERE meeting_id = ?`, []any{discard}},
		{`UPDATE transcript_segments SET meeting_id = ? WHERE meeting_id = ?`, []any{doc, note}},

		{`INSERT INTO attendees(meeting_id, email, name, response_status, row_source)
			SELECT ?, email, name, response_status, row_source FROM attendees WHERE meeting_id = ?
			ON CONFLICT(meeting_id, email) DO UPDATE SET
				name            = COALESCE(NULLIF(attendees.name,''), excluded.name),
				response_status = COALESCE(NULLIF(attendees.response_status,''), excluded.response_status)`, []any{doc, note}},
		{`DELETE FROM attendees WHERE meeting_id = ?`, []any{note}},

		{`UPDATE OR IGNORE folder_memberships SET meeting_id = ? WHERE meeting_id = ?`, []any{doc, note}},
		{`DELETE FROM folder_memberships WHERE meeting_id = ?`, []any{note}},

		// Without a document row this is the whole move; with one it is ignored.
		{`UPDATE OR IGNORE meetings SET id = ? WHERE id = ?`, []any{doc, note}},
		// Versions before private notes were available stored a copy of the
		// generated summary in the notes columns. That copy is not a note.
		{`UPDATE meetings SET
				title                = COALESCE(NULLIF(meetings.title,''), note.title),
				calendar_event_id    = COALESCE(NULLIF(meetings.calendar_event_id,''), note.calendar_event_id),
				notes_markdown       = COALESCE(NULLIF(meetings.notes_markdown,''), CASE WHEN ? THEN NULLIF(note.notes_markdown, note.summary_markdown) END, ''),
				notes_plain          = COALESCE(NULLIF(meetings.notes_plain,''), CASE WHEN ? THEN NULLIF(note.notes_plain, note.summary_plain) END, ''),
				summary_markdown     = COALESCE(NULLIF(meetings.summary_markdown,''), note.summary_markdown),
				summary_plain        = COALESCE(NULLIF(meetings.summary_plain,''), note.summary_plain),
				transcript_available = MAX(meetings.transcript_available, note.transcript_available)
			FROM meetings AS note WHERE meetings.id = ? AND note.id = ?`, []any{keepNotes, keepNotes, doc, note}},
	} {
		if err := exec(s.query, s.args...); err != nil {
			return false, err
		}
	}
	removed, err := tx.ExecContext(ctx, `DELETE FROM meetings WHERE id = ?`, note)
	if err != nil {
		return false, fmt.Errorf("merge note %s: %w", note, err)
	}
	n, err := removed.RowsAffected()
	return n > 0, err
}

// severalNotes reports whether more than one public note points at a meeting.
// Each note's detail then describes only part of what is stored, so a value it
// lacks is not a removal.
func severalNotes(ctx context.Context, tx *sql.Tx, meetingID string) (bool, error) {
	var several bool
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) > 1 FROM meeting_aliases WHERE meeting_id = ?`, meetingID).Scan(&several); err != nil {
		return false, fmt.Errorf("count notes of %s: %w", meetingID, err)
	}
	return several, nil
}

// knownToBothPaths reports whether `sync` and `sync-api` have each stored this
// meeting.
func knownToBothPaths(ctx context.Context, tx *sql.Tx, meetingID string) (bool, error) {
	var both bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM meetings m
		JOIN meeting_aliases a ON a.meeting_id = m.id AND a.alias_id <> m.id
		WHERE m.id = ? AND (m.row_source <> 'api' OR m.document_synced))`, meetingID).Scan(&both); err != nil {
		return false, fmt.Errorf("look up sync paths of %s: %w", meetingID, err)
	}
	return both, nil
}

type transcriptCopy struct {
	segments int
	speakers bool
}

// betterThan prefers the longer copy, then the one that says who spoke.
func (c transcriptCopy) betterThan(other transcriptCopy) bool {
	if c.segments != other.segments {
		return c.segments > other.segments
	}
	return c.speakers && !other.speakers
}

// storedTranscript describes a meeting's stored segments, leaving out those
// owned by exceptOwner.
func storedTranscript(ctx context.Context, tx *sql.Tx, meetingID, exceptOwner string) (transcriptCopy, error) {
	var c transcriptCopy
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*), COUNT(COALESCE(speaker_name, diarization_label, attribution)) > 0
		FROM transcript_segments WHERE meeting_id = ? AND row_source <> ?`, meetingID, exceptOwner).Scan(&c.segments, &c.speakers); err != nil {
		return c, fmt.Errorf("read stored transcript %s: %w", meetingID, err)
	}
	return c, nil
}
