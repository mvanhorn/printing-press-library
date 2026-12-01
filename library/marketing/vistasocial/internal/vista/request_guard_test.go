package vista

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestRequestGuardValidatesRESTThumbnailsWithoutSending(t *testing.T) {
	for _, tc := range []struct{ path, body string }{
		{"/v2/media/create", `{"type":"video","media_url":"https://example.org/video.mp4","thumbnail_url":"https://example.org/cover.jpg","thumb_offset":0}`},
		{"/v2/media/update", `{"media_id":"synthetic","thumbnail_url":"file:///tmp/cover.jpg"}`},
		{"/v2/posts/save", `{"thumbnail_media_url":"https://example.org/cover.jpg","customization":{"video_processing":false}}`},
	} {
		t.Run(tc.path, func(t *testing.T) {
			calls := 0
			g := &RequestGuard{Base: roundTripFunc(func(r *http.Request) (*http.Response, error) { calls++; return nil, nil })}
			req, _ := http.NewRequest("POST", "https://api.vistasocial.com"+tc.path, strings.NewReader(tc.body))
			req.Header.Set("x-api-key", "synthetic-key")
			if _, err := g.RoundTrip(req); err == nil {
				t.Fatal("invalid thumbnail request accepted")
			}
			if calls != 0 {
				t.Fatalf("invalid request dispatched %d times", calls)
			}
		})
	}
}

func TestRequestGuardRefusesHarnessWritesAndPreservesReadBody(t *testing.T) {
	for _, harness := range []string{"PRINTING_PRESS_VERIFY", "PRINTING_PRESS_DOGFOOD"} {
		t.Run(harness, func(t *testing.T) {
			t.Setenv(harness, "1")
			calls := 0
			g := &RequestGuard{Base: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				calls++
				b, _ := io.ReadAll(r.Body)
				if string(b) != `{"profile_ids":[9007199254740993]}` {
					t.Errorf("body changed: %s", b)
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"ok":true}`)), Header: make(http.Header)}, nil
			})}
			for _, path := range []string{"/v2/posts/delete", "/unknown-write"} {
				req, _ := http.NewRequest("POST", "https://api.vistasocial.com"+path, strings.NewReader(`{}`))
				if _, err := g.RoundTrip(req); err == nil {
					t.Fatal("harness write accepted")
				}
			}
			req, _ := http.NewRequest("POST", "https://api.vistasocial.com/v2/posts/search", strings.NewReader(`{"profile_ids":[9007199254740993]}`))
			res, err := g.RoundTrip(req)
			if err != nil {
				t.Fatal(err)
			}
			_ = res.Body.Close()
			if calls != 1 {
				t.Fatalf("calls=%d want1", calls)
			}
		})
	}
}
