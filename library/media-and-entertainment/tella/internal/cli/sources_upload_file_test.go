// Copyright 2026 Greg Ceccarelli and contributors. Licensed under Apache-2.0. See LICENSE.
// cli-printing-press: novel-scaffold-test
// Novel command scaffold tests. Keep the wiring smoke test and add behavior cases as needed.

package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/tella/internal/cliutil/testenv"
)

// TestNovelSourcesUploadFileHelpWires smoke-tests that the sources upload-file command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelSourcesUploadFileHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"sources", "upload-file", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("sources upload-file --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "upload-file"} {
		if !strings.Contains(help, want) {
			t.Fatalf("sources upload-file --help missing %q in output:\n%s", want, help)
		}
	}
}

func TestSourceUploadTimeouts(t *testing.T) {
	// Exceed loopback socket buffers so the PUT is still writing while the reader pauses.
	const large = 16 << 20
	const window = 150 * time.Millisecond
	file := filepath.Join(t.TempDir(), "clip.mp4")
	if err := os.WriteFile(file, nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name                   string
		size, limit            int64
		readDelay, headerDelay time.Duration
		want                   error
	}{
		{"slow body", large, large, 2 * window, 0, nil},
		{"slow part", large, large / 2, 2 * window, 0, nil},
		{"stalled headers", 2, 2, 0, 3 * window, nil},
		// Each part fits separately, but both must share the explicit deadline.
		{"overall cap", 2, 1, 0, 2 * window / 3, context.DeadlineExceeded},
		{"caller cancellation", 2, 2, 0, 0, context.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if err := os.Truncate(file, tc.size); err != nil {
				t.Fatal(err)
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/v1/sources":
					url := "http://" + r.Host + "/put"
					if tc.size > tc.limit {
						fmt.Fprintf(w, `{"sourceId":"src","partSize":%d,"parts":[{"partNumber":1,"uploadUrl":%q},{"partNumber":2,"uploadUrl":%q}]}`, tc.limit, url, url)
					} else {
						fmt.Fprintf(w, `{"sourceId":"src","uploadUrl":%q}`, url)
					}
				case "/put":
					time.Sleep(tc.readDelay)
					if n, err := io.Copy(io.Discard, r.Body); err != nil || n != tc.limit {
						t.Errorf("read %d bytes, want %d: %v", n, tc.limit, err)
					}
					if tc.want == context.Canceled {
						cancel()
					}
					time.Sleep(tc.headerDelay)
				case "/v1/sources/src/complete":
					fmt.Fprint(w, "{}")
				default:
					t.Errorf("unexpected request %s", r.URL.Path)
				}
			}))
			defer server.Close()
			c := fixtureClient(server)
			c.HTTPClient.Timeout = window
			c.SetTimeoutExplicit(tc.want == context.DeadlineExceeded)
			_, err := uploadSource(ctx, c, file, sourceCreateBody(16, 16, 1), "video/mp4", tc.limit)
			if tc.headerDelay > window {
				if err == nil || ctx.Err() != nil {
					t.Fatalf("expected header timeout, got %v", err)
				}
			} else if !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
			if c.HTTPClient.Timeout != window {
				t.Fatal("upload changed the API client timeout")
			}
		})
	}
}
