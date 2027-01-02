// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/mastodon/internal/store"
)

func TestTermSafeJSONStripsControlsKeepsOrder(t *testing.T) {
	in := json.RawMessage(`{"z":"a\u001b[2Jb","a":"cw\u009b31m","n":12.50,"lit":"\\u001b","nl":"x\ny\tz\r","c1":"q` + "\u009b" + `r"}`)
	got := string(termSafeJSON(in))
	want := `{"z":"a[2Jb","a":"cw31m","n":12.50,"lit":"\\u001b","nl":"x\ny\tz","c1":"qr"}`
	if got != want {
		t.Fatalf("termSafeJSON =\n%s\nwant\n%s", got, want)
	}
	if !json.Valid([]byte(got)) {
		t.Fatal("output is not valid JSON")
	}
}

func TestTermSafeStripsEscapes(t *testing.T) {
	if got := termSafe("CW\x1b]52;c;aGk=\x07 spoiler\u009b"); got != "CW]52;c;aGk= spoiler" {
		t.Fatalf("termSafe = %q", got)
	}
}

func TestThreadHumanOutputSanitizesSpoiler(t *testing.T) {
	n := threadNode{Acct: "a\x1b[31m", SpoilerText: "cw\x1b[2J", Text: "body"}
	if strings.ContainsRune(termSafe(n.SpoilerText)+termSafe(n.Acct), 0x1b) {
		t.Fatal("escape survived")
	}
}

func TestLinkTrendKey(t *testing.T) {
	cases := []struct{ in, want string }{
		{"HTTPS://Example.ORG/A?x=Y", "https://example.org/A?x=Y"},
		{"https://example.org/a%2Fb", "https://example.org/a%2Fb"},
		{"https://example.org/a/b", "https://example.org/a/b"},
		{"https://example.org/post/", "https://example.org/post"},
		{"https://Example.org:443/p", "https://example.org/p"},
		{"http://example.org:80/p", "http://example.org/p"},
		{"https://example.org:8443/p", "https://example.org:8443/p"},
		{"https://example.org/p?b=2&a=1#frag", "https://example.org/p?b=2&a=1"},
		{"https://example.org/p?a=1&b=2", "https://example.org/p?a=1&b=2"},
		{"https://example.org/caf%C3%A9", "https://example.org/caf%C3%A9"},
		{"https://example.org", "https://example.org"},
	}
	for _, c := range cases {
		if got := linkTrendKey(c.in); got != c.want {
			t.Errorf("linkTrendKey(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	distinct := [][2]string{
		{"https://example.org/a%2Fb", "https://example.org/a/b"},
		{"https://example.org/A", "https://example.org/a"},
		{"https://example.org/p?a=1&b=2", "https://example.org/p?b=2&a=1"},
	}
	for _, d := range distinct {
		if linkTrendKey(d[0]) == linkTrendKey(d[1]) {
			t.Errorf("%q and %q must not merge", d[0], d[1])
		}
	}
}

func TestLastStatusID(t *testing.T) {
	items := []json.RawMessage{json.RawMessage(`{"id":"9"}`), json.RawMessage(`{"id":"7"}`)}
	if got := lastStatusID(items); got != "7" {
		t.Fatalf("lastStatusID = %q", got)
	}
	if effectiveSyncMaxPages("timelines", 0) != timelineDefaultMaxPages || effectiveSyncMaxPages("timelines", 3) != 3 || effectiveSyncMaxPages("trends", 0) != 0 {
		t.Fatal("timeline page cap not applied")
	}
	if p := determinePaginationDefaults("timelines"); p.cursorParam != "max_id" || p.limit > 40 {
		t.Fatalf("timelines paging = %+v", p)
	}
}

func TestStorePathIsPerInstance(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("MASTODON_CONFIG", filepath.Join(dir, "none.toml"))
	t.Setenv("MASTODON_BASE_URL", "https://mastodon.social")
	def := defaultDBPathInDir(dir)
	t.Setenv("MASTODON_BASE_URL", "https://Fosstodon.org")
	foss := defaultDBPathInDir(dir)
	t.Setenv("MASTODON_BASE_URL", "https://hachyderm.io")
	hachy := defaultDBPathInDir(dir)
	if filepath.Base(def) != "data.db" || filepath.Base(foss) != "data-fosstodon.org.db" || foss == hachy {
		t.Fatalf("paths: %s %s %s", def, foss, hachy)
	}

	// Same resource id on two instances lands in two stores and neither overwrites the other.
	ctx := context.Background()
	for _, p := range []struct{ path, name string }{{foss, "fosstodon"}, {hachy, "hachyderm"}} {
		db, err := store.OpenWithContext(ctx, p.path)
		if err != nil {
			t.Fatalf("open %s: %v", p.path, err)
		}
		if err := db.Upsert("directory", "1", json.RawMessage(`{"id":"1","acct":"`+p.name+`"}`)); err != nil {
			t.Fatalf("upsert: %v", err)
		}
		db.Close()
	}
	for _, p := range []struct{ path, name string }{{foss, "fosstodon"}, {hachy, "hachyderm"}} {
		db, err := store.OpenWithContext(ctx, p.path)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := db.Get("directory", "1")
		db.Close()
		if err != nil || !strings.Contains(string(raw), p.name) {
			t.Fatalf("%s lost its row: %s %v", p.path, raw, err)
		}
	}
}

func TestCooccurBeforeFirstSyncDoesNotPanic(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dir)
	t.Setenv("MASTODON_DATA_DIR", dir)
	t.Setenv("MASTODON_BASE_URL", "https://never-synced.example")
	t.Setenv("MASTODON_CONFIG", filepath.Join(dir, "none.toml"))
	if _, err := os.Stat(defaultDBPath("mastodon-pp-cli")); err == nil {
		t.Skip("store unexpectedly exists")
	}
	flags := &rootFlags{asJSON: true}
	cmd := newNovelTagsCooccurCmd(flags)
	var out, errOut strings.Builder
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	cmd.SetArgs([]string{"mastodon"})
	if err := cmd.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("cooccur before sync: %v", err)
	}
	if !strings.Contains(errOut.String(), "run 'mastodon-pp-cli sync") || !strings.Contains(strings.Join(strings.Fields(out.String()), ""), `"matched_statuses":0`) {
		t.Fatalf("stdout=%s stderr=%s", out.String(), errOut.String())
	}
}
