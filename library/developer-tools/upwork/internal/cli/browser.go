// Copyright 2026 fellowship-dev and contributors. Licensed under Apache-2.0.
package cli

import (
	"bytes"
	"context"
	"embed"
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

	"github.com/mvanhorn/printing-press-library/library/developer-tools/upwork/internal/client"
)

//go:embed reader/*
var reader embed.FS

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
	if req.Method != "GET" || req.URL.Scheme != "https" || req.URL.Host != "www.upwork.com" || req.URL.User != nil {
		return nil, errors.New("only signed-in upwork read commands are supported")
	}
	var args []string
	key := ""
	switch req.URL.Path {
	case "/listings/find":
		args = []string{"search"}
		key = "query"
	case "/listings/detail":
		args = []string{"job"}
		key = "id"
	case "/invitations/feed":
		args = []string{"invitations"}
		key = ""
	case "/watchlist/list":
		args = []string{"search", "wordpress"}
		key = ""
	default:
		return nil, errors.New("unsupported upwork read command")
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

func readTab(parent context.Context, args []string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(parent, 55*time.Second)
	defer cancel()
	dir, err := os.MkdirTemp("", "upwork-reader-*")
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
	cmd := exec.CommandContext(ctx, "node", append([]string{filepath.Join(dir, "upwork.mjs")}, args...)...)
	cmd.Env = []string{"PATH=" + os.Getenv("PATH")}
	data, err := cmd.Output()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if e, ok := err.(*exec.ExitError); ok {
		return nil, fmt.Errorf("upwork reader: %s", strings.TrimSpace(string(e.Stderr)))
	}
	return data, err
}
