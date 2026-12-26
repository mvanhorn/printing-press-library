// Copyright 2026 Damien Stevens and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/mvanhorn/printing-press-library/library/productivity/granola/internal/granola"
)

// documentID returns the id the internal API knows a meeting by. That API
// answers a public note id with a bare HTTP 500, so one that cannot be turned
// into a document id fails here with a way forward. A UUID needs no lookup.
func documentID(ctx context.Context, flags *rootFlags, id string) (string, error) {
	if !granola.IsPublicNoteID(id) {
		return id, nil
	}
	s, err := openGranolaStoreRead(ctx)
	if err != nil {
		return "", err
	}
	if s != nil {
		stored, err := granola.ResolveMeetingID(ctx, s.DB(), id)
		s.Close()
		if err != nil {
			return "", err
		}
		if !granola.IsPublicNoteID(stored) {
			return stored, nil
		}
	}
	if flags.dataSource != "local" && apiKeyConfigured(flags) {
		c, err := flags.newClient()
		if err != nil {
			return "", err
		}
		note, err := granola.GetNoteContext(ctx, c, id, false)
		if errors.Is(err, granola.ErrNoteNotFound) {
			return "", notFoundErr(fmt.Errorf("meeting %s not found", id))
		}
		if err != nil {
			return "", hydrateError(err, flags)
		}
		if doc := note.DocumentID(); doc != "" {
			return doc, nil
		}
	}
	return "", notFoundErr(fmt.Errorf("no document id is known for note %s, and this command needs one: run `granola-pp-cli sync-api` to link the note to its meeting, or pass the meeting's UUID", id))
}

// publicNoteID returns the id the public API knows a meeting by, or id itself
// when the store has no note for it.
func publicNoteID(ctx context.Context, id string) string {
	if granola.IsPublicNoteID(id) {
		return id
	}
	s, err := openGranolaStoreRead(ctx)
	if err != nil || s == nil {
		return id
	}
	defer s.Close()
	note, err := granola.PublicNoteID(ctx, s.DB(), id)
	if err != nil {
		return id
	}
	return note
}
