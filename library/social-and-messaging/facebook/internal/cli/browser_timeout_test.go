// Copyright 2026 fellowship-dev and contributors. Licensed under Apache-2.0.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeReader supplies Chrome's tab endpoints and a shell script in place of Node.
type fakeReader struct {
	sync.Mutex
	tabs        map[string]string
	closed      []string
	loseReply   bool
	refuseClose bool
}

func newFakeReader(t *testing.T, script string) *fakeReader {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the Node stand-in is a shell script")
	}
	f := &fakeReader{tabs: map[string]string{
		"operator": "https://www.upwork.com/messages/", "blank": "about:blank",
		"other-reader": "about:blank#reader-OTHER",
	}}
	server := httptest.NewServer(f)
	previous := readerChrome
	readerChrome = server.URL
	t.Cleanup(func() { readerChrome = previous; server.Close() })
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "node"), []byte("#!/bin/sh\n"+script+"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return f
}

func (f *fakeReader) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.Lock()
	defer f.Unlock()
	switch {
	case r.Method == "PUT" && r.URL.Path == "/json/new":
		address, err := url.QueryUnescape(r.URL.RawQuery)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		f.tabs["owned"] = address
		if f.loseReply {
			http.Error(w, "lost", 500)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"id": "owned", "url": address})
	case r.URL.Path == "/json/list":
		list := []map[string]string{}
		for id, address := range f.tabs {
			list = append(list, map[string]string{"id": id, "url": address})
		}
		_ = json.NewEncoder(w).Encode(list)
	case strings.HasPrefix(r.URL.Path, "/json/close/"):
		id := strings.TrimPrefix(r.URL.Path, "/json/close/")
		f.closed = append(f.closed, id)
		if f.refuseClose {
			http.Error(w, "refused", 500)
			return
		}
		if _, ok := f.tabs[id]; !ok {
			http.NotFound(w, r)
			return
		}
		delete(f.tabs, id)
	default:
		http.NotFound(w, r)
	}
}

func (f *fakeReader) assertOnlyOwnedClosed(t *testing.T) {
	t.Helper()
	f.Lock()
	defer f.Unlock()
	if !reflect.DeepEqual(f.closed, []string{"owned"}) {
		t.Errorf("closed tabs %v, want only the owned tab", f.closed)
	}
	if _, ok := f.tabs["owned"]; ok || len(f.tabs) != 3 {
		t.Errorf("remaining tabs %v, want the three unrelated tabs", f.tabs)
	}
}

func TestReadTabClosesOwnedTabWhenNodeIsKilled(t *testing.T) {
	// exec makes the sleeping process the one Go kills, so no cleanup can run in it.
	f := newFakeReader(t, "exec sleep 30")
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := readTab(ctx, []string{"search", "x"}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error = %v, want deadline exceeded", err)
	}
	if time.Since(start) > 10*time.Second {
		t.Error("timeout did not stop the reader promptly")
	}
	f.assertOnlyOwnedClosed(t)
}

func TestReadTabHandsNodeTheOwnedTab(t *testing.T) {
	f := newFakeReader(t, `printf '{"tab":"%s"}' "$READER_TAB_ID"`)
	body, err := readTab(context.Background(), []string{"search", "x"})
	if err != nil || string(body) != `{"tab":"owned"}` {
		t.Fatalf("body = %s, error = %v", body, err)
	}
	f.assertOnlyOwnedClosed(t)
}

func TestReadTabClosesOwnedTabAfterNodeFails(t *testing.T) {
	f := newFakeReader(t, "echo 'page changed' >&2; exit 1")
	if _, err := readTab(context.Background(), nil); err == nil || !strings.Contains(err.Error(), "page changed") {
		t.Fatalf("error = %v, want the reader's message", err)
	}
	f.assertOnlyOwnedClosed(t)
}

func TestReadTabFindsOwnedTabWhenOpenReplyIsLost(t *testing.T) {
	f := newFakeReader(t, "echo '{}'")
	f.loseReply = true
	if _, err := readTab(context.Background(), nil); err == nil {
		t.Fatal("expected an error when Chrome's reply is lost")
	}
	f.assertOnlyOwnedClosed(t)
}

func TestReadTabReportsFailedClose(t *testing.T) {
	f := newFakeReader(t, "echo '{}'")
	f.refuseClose = true
	body, err := readTab(context.Background(), nil)
	if body != nil || err == nil || !strings.Contains(err.Error(), "could not close reader tab owned") {
		t.Fatalf("body = %s, error = %v", body, err)
	}
}

func TestReadTabOpensNothingAfterCancellation(t *testing.T) {
	f := newFakeReader(t, "echo '{}'")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := readTab(ctx, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want canceled", err)
	}
	if len(f.closed) != 0 || len(f.tabs) != 3 {
		t.Fatalf("canceled read touched tabs: closed %v, tabs %v", f.closed, f.tabs)
	}
}

func TestCloseReaderTabAcceptsAlreadyClosed(t *testing.T) {
	newFakeReader(t, "")
	if err := closeReaderTab(context.Background(), "gone"); err != nil {
		t.Fatal(err)
	}
}
