// Copyright 2026 fellowship-dev and contributors. Licensed under Apache-2.0.
package cli

import (
	"bytes"
	"context"
	"crypto/rand"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/facebook/internal/client"
)

//go:embed reader/*
var reader embed.FS

// Tests replace this loopback endpoint with a local fake.
var readerChrome = "http://127.0.0.1:9223"

type browserTransport struct{}

func init() {
	registerClientHook(func(c *client.Client) error {
		c.NoCache = true
		// Press supplies its own temporary HTTP server for the offline verify matrix.
		// Keep the generated transport for that loopback origin, without starting Chrome.
		if os.Getenv("PRINTING_PRESS_VERIFY") == "1" {
			endpoint, err := url.Parse(c.RequestBaseURL())
			if err == nil && endpoint.Scheme == "http" && endpoint.Hostname() == "127.0.0.1" && endpoint.Port() != "" {
				return nil
			}
		}
		c.HTTPClient.Transport = browserTransport{}
		return nil
	})
}

// These paths describe the embedded adapter. Never forward a request to the network.
func browserArgs(req *http.Request) ([]string, error) {
	if req.Method != "GET" || req.URL.Scheme != "https" || req.URL.Host != "www.facebook.com" || req.URL.User != nil {
		return nil, errors.New("only signed-in facebook read commands are supported")
	}
	var args []string
	key := ""
	switch req.URL.Path {
	case "/groups/find":
		args = []string{"groups", "search"}
		key = "query"
	case "/groups/info":
		args = []string{"groups", "info"}
		key = "group"
	case "/groups/feed":
		args = []string{"groups", "feed"}
		key = "group"
	case "/posts/find":
		args = []string{"posts", "search"}
		key = "query"
	case "/posts/thread":
		args = []string{"posts", "get"}
		key = "post"
	case "/watchlist/list":
		args = []string{"groups", "search", "wordpress"}
		key = ""
	default:
		return nil, errors.New("unsupported facebook read command")
	}
	if key != "" {
		value := strings.TrimSpace(req.URL.Query().Get(key))
		if value == "" || strings.HasPrefix(value, "-") {
			return nil, fmt.Errorf("missing or invalid %s", key)
		}
		args = append(args, value)
	}
	if req.URL.Path == "/posts/thread" {
		args = append(args, "--comments")
		if req.URL.Query().Get("expand") == "true" {
			args = append(args, "--expand")
		}
	}
	return args, nil
}

func (browserTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	args, err := browserArgs(req)
	if err != nil {
		return nil, client.TerminalError(err)
	}
	body, err := readTab(req.Context(), args)
	if err != nil {
		return nil, client.TerminalError(err)
	}
	if req.URL.Path == "/watchlist/list" {
		body, err = indexPage(body)
		if err != nil {
			return nil, client.TerminalError(err)
		}
	}
	return &http.Response{StatusCode: 200, Status: "200 OK", Request: req, Header: http.Header{"Content-Type": {"application/json"}, "Cache-Control": {"no-store"}}, Body: io.NopCloser(bytes.NewReader(body)), ContentLength: int64(len(body))}, nil
}

func chromeRequest(ctx context.Context, method, path string, out any) (int, error) {
	req, err := http.NewRequestWithContext(ctx, method, readerChrome+path, nil)
	if err != nil {
		return 0, err
	}
	res, err := (&http.Client{Transport: &http.Transport{DisableKeepAlives: true}}).Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return res.StatusCode, fmt.Errorf("agent Chrome returned %d", res.StatusCode)
	}
	if out != nil {
		err = json.NewDecoder(res.Body).Decode(out)
	}
	return res.StatusCode, err
}

type readerTarget struct {
	ID  string `json:"id"`
	URL string `json:"url"`
}

// Go owns the tab, so killing Node cannot lose its ID. Opening and closing have
// their own short deadlines because the caller's may already have expired.
func openReaderTab(parent context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), 5*time.Second)
	defer cancel()
	blank := "about:blank#reader-" + rand.Text()
	var tab readerTarget
	_, err := chromeRequest(ctx, "PUT", "/json/new?"+url.QueryEscape(blank), &tab)
	if err == nil && tab.ID != "" {
		return tab.ID, nil
	}
	if err == nil {
		err = errors.New("agent Chrome returned no tab ID")
	}
	// Chrome may have opened the tab before the reply was lost. Only the random
	// marker identifies it. Never guess from a tab's position or a shared URL.
	find, stop := context.WithTimeout(context.WithoutCancel(parent), 5*time.Second)
	defer stop()
	var tabs []readerTarget
	if _, listErr := chromeRequest(find, "GET", "/json/list", &tabs); listErr != nil {
		return "", err
	}
	for _, found := range tabs {
		if found.URL == blank && found.ID != "" {
			err = errors.Join(err, closeReaderTab(parent, found.ID))
		}
	}
	return "", err
}

func closeReaderTab(parent context.Context, id string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), 5*time.Second)
	defer cancel()
	status, err := chromeRequest(ctx, "GET", "/json/close/"+url.PathEscape(id), nil)
	// The tab may already have been closed manually.
	if err == nil || status == http.StatusNotFound {
		return nil
	}
	return fmt.Errorf("could not close reader tab %s: %w", id, err)
}

func readTab(parent context.Context, args []string) (body []byte, err error) {
	limit := 55 * time.Second
	if len(args) > 0 && args[len(args)-1] == "--expand" {
		limit = 3 * time.Minute
	}
	ctx, cancel := context.WithTimeout(parent, limit)
	defer cancel()
	dir, err := os.MkdirTemp("", "facebook-reader-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	entries, err := reader.ReadDir("reader")
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		data, err := reader.ReadFile("reader/" + entry.Name())
		if err != nil {
			return nil, err
		}
		if err = os.WriteFile(filepath.Join(dir, entry.Name()), data, 0600); err != nil {
			return nil, err
		}
	}
	cmd := exec.CommandContext(ctx, "node", append([]string{filepath.Join(dir, "facebook.mjs")}, args...)...)
	// A child holding the output pipe must not delay closing the tab.
	cmd.WaitDelay = 2 * time.Second
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	id, err := openReaderTab(ctx)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := closeReaderTab(parent, id); closeErr != nil {
			body, err = nil, errors.Join(err, closeErr)
		}
	}()
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "READER_TAB_ID=" + id}
	data, err := cmd.Output()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if e, ok := err.(*exec.ExitError); ok {
		return nil, fmt.Errorf("facebook reader: %s", strings.TrimSpace(string(e.Stderr)))
	}
	return data, err
}
