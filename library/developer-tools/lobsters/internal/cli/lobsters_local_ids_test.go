// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/lobsters/internal/cliutil/testenv"
	"github.com/mvanhorn/printing-press-library/library/developer-tools/lobsters/internal/store"
)

const fixtureStory = `{"short_id":"abc123","short_id_url":"https://lobste.rs/s/abc123","created_at":"2026-12-01T10:00:00Z","title":"Saved story","url":"https://example.com/post","score":12,"comment_count":2,"comments_url":"https://lobste.rs/s/abc123/saved_story","submitter_user":"alice","tags":["go"],"description":"<p>long html</p>","description_plain":"long html","flags":0,"user_is_author":false,
"comments":[
 {"short_id":"c1","created_at":"2026-12-01T11:00:00Z","depth":0,"parent_comment":null,"commenting_user":"bob","score":3,"comment_plain":"Top-level reply","comment":"<p>Top-level reply</p>","url":"https://lobste.rs/c/c1","short_id_url":"https://lobste.rs/c/c1","flags":0,"is_deleted":false,"is_moderated":false,"last_edited_at":"2026-12-01T11:00:00Z"},
 {"short_id":"c2","created_at":"2026-12-01T12:00:00Z","depth":1,"parent_comment":"c1","commenting_user":"carol","score":1,"comment_plain":"Nested answer","comment":"<p>Nested answer</p>","url":"https://lobste.rs/c/c2","short_id_url":"https://lobste.rs/c/c2","flags":0,"is_deleted":false,"is_moderated":false,"last_edited_at":"2026-12-01T12:00:00Z"}
]}`

func seedStoryStore(t *testing.T) {
	t.Helper()
	dbPath := defaultDBPath("lobsters-pp-cli")
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	db, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()
	if err := upsertSingleObject(db, "stories", json.RawMessage(fixtureStory)); err != nil {
		t.Fatalf("seed story: %v", err)
	}
}

func runLobsters(t *testing.T, args ...string) (string, error) {
	t.Helper()
	cmd := RootCmd()
	cmd.SetArgs(args)
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	err := cmd.Execute()
	return out.String(), err
}

func TestLocalResourceIDFromPath(t *testing.T) {
	cases := []struct {
		path, id string
		ok       bool
	}{
		{"/s/abc123.json", "abc123", true},
		{"/~alice.json", "alice", true},
		{"/categories/languages.json", "languages", true},
		{"/page/2.json", "", false},
		{"/t/go/page/1.json", "", false},
	}
	for _, c := range cases {
		id, ok := localResourceIDFromPath(c.path)
		if id != c.id || ok != c.ok {
			t.Errorf("localResourceIDFromPath(%q) = %q,%v want %q,%v", c.path, id, ok, c.id, c.ok)
		}
	}
}

func TestStoriesGetLocalFindsSavedStory(t *testing.T) {
	testenv.Isolate(t)
	seedStoryStore(t)
	out, err := runLobsters(t, "stories", "get", "abc123", "--data-source", "local", "--json")
	if err != nil {
		t.Fatalf("stories get local: %v\n%s", err, out)
	}
	if !strings.Contains(out, "Saved story") || !strings.Contains(out, `"source": "local"`) && !strings.Contains(out, `"source":"local"`) {
		t.Fatalf("expected saved story from local store, got:\n%s", out)
	}
}

func TestStoriesGetAgentKeepsDiscussion(t *testing.T) {
	testenv.Isolate(t)
	seedStoryStore(t)
	out, err := runLobsters(t, "stories", "get", "abc123", "--data-source", "local", "--agent")
	if err != nil {
		t.Fatalf("stories get --agent: %v\n%s", err, out)
	}
	for _, want := range []string{"Saved story", "Top-level reply", "Nested answer", `"parent_comment"`, `"commenting_user"`, "carol", `"depth"`} {
		if !strings.Contains(out, want) {
			t.Fatalf("--agent output missing %q:\n%s", want, out)
		}
	}
	for _, drop := range []string{"<p>long html</p>", "<p>Nested answer</p>"} {
		if strings.Contains(out, drop) {
			t.Fatalf("--agent output should compact %q:\n%s", drop, out)
		}
	}
}
