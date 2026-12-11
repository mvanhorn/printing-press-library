// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/xkcd/internal/cliutil/testenv"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/xkcd/internal/mcp/cobratree"
)

// Overlapping writers must never leave a truncated image or a stray temp file.
func TestWriteMirrorFileConcurrentWritersLeaveCompleteImage(t *testing.T) {
	dir := t.TempDir()
	payloads := make([][]byte, 8)
	for i := range payloads {
		payloads[i] = bytes.Repeat([]byte{byte('a' + i)}, 256*1024)
	}
	var wg sync.WaitGroup
	errs := make(chan error, len(payloads))
	for _, p := range payloads {
		wg.Add(1)
		go func(p []byte) {
			defer wg.Done()
			errs <- writeMirrorFile(dir, "0001-barrel.jpg", p)
		}(p)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("writeMirrorFile: %v", err)
		}
	}
	got, err := os.ReadFile(filepath.Join(dir, "0001-barrel.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	complete := false
	for _, p := range payloads {
		if bytes.Equal(got, p) {
			complete = true
		}
	}
	if !complete {
		t.Fatalf("final image (%d bytes) is not one complete payload", len(got))
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Fatalf("expected only the final image, found %v", names)
	}
}

// mirror needs an operator-chosen --dir that MCP callers cannot supply, so it
// must not be advertised as an MCP tool.
func TestMirrorHiddenFromMCP(t *testing.T) {
	testenv.Isolate(t)
	root := RootCmd()
	cmd := cobratree.CommandAtPath(root, []string{"mirror"})
	if cmd == nil {
		t.Fatal("mirror command not found")
	}
	if cobratree.CommandExposableOverMCP(cmd) {
		t.Fatal("mirror is exposed over MCP; it should be mcp:hidden")
	}
}

// A live `comics latest` read must land in xkcd_comics so local search and the
// offline latest fallback can see it on a fresh install.
func TestComicsLatestLiveReadArchivesComic(t *testing.T) {
	testenv.Isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/info.0.json" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"month":"12","num":3333,"link":"","year":"2026","news":"","safe_title":"Test Comic","transcript":"","alt":"alt text","img":"https://imgs.xkcd.com/comics/test.png","title":"Test Comic","day":"4"}`)
	}))
	defer srv.Close()
	t.Setenv("XKCD_BASE_URL", srv.URL)

	run := func(args ...string) string {
		root := RootCmd()
		var out, errb bytes.Buffer
		root.SetOut(&out)
		root.SetErr(&errb)
		root.SetArgs(args)
		if err := root.Execute(); err != nil {
			t.Fatalf("%v: %v\nstderr: %s", args, err, errb.String())
		}
		return out.String()
	}
	run("comics", "latest", "--json")

	rec, ok, err := latestLocalComic(context.Background(), "")
	if err != nil || !ok {
		t.Fatalf("latestLocalComic ok=%v err=%v", ok, err)
	}
	if rec.Num != 3333 || rec.Title != "Test Comic" {
		t.Fatalf("archived comic = %+v", rec)
	}
	if out := run("comics", "latest", "--json", "--data-source", "local"); !strings.Contains(out, "3333") {
		t.Fatalf("local latest did not return archived comic:\n%s", out)
	}
}

// XKCD_NO_LOCAL_DATA=1 must block the archive write.
func TestArchiveLiveComicRespectsNoLocalData(t *testing.T) {
	testenv.Isolate(t)
	t.Setenv(noLocalDataEnvVar, "1")
	archiveLiveComic(context.Background(), "", []byte(`{"num":1,"title":"Barrel","safe_title":"Barrel","year":"2006","month":"1","day":"1","img":"https://imgs.xkcd.com/comics/barrel_cropped_(1).jpg"}`))
	if _, err := os.Stat(xkcdDBPath("")); !os.IsNotExist(err) {
		t.Fatalf("store was created with %s=1 (stat err %v)", noLocalDataEnvVar, err)
	}
}
