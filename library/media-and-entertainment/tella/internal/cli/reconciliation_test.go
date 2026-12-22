// Copyright 2026 Greg Ceccarelli and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestUploadFileSourceKindsAndCredentialIsolation(t *testing.T) {
	for _, tc := range []struct {
		kind     string
		flags    []string
		metadata map[string]any
	}{
		{"video", []string{"--width", "1920", "--height", "1080", "--duration", "2"}, map[string]any{"width": float64(1920), "height": float64(1080), "duration": float64(2)}},
		{"audio", []string{"--duration", "2"}, map[string]any{"duration": float64(2)}},
		{"image", []string{"--width", "1920", "--height", "1080"}, map[string]any{"width": float64(1920), "height": float64(1080)}},
		{"lut", nil, map[string]any{}},
		{"font", nil, map[string]any{}},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			payload := []byte("fixture media bytes")
			uploads, creates := 0, 0
			upload := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				uploads++
				if req.Method != "PUT" || req.URL.Path != "/signed" || req.Header.Get("Authorization") != "" || req.Header.Get("Cookie") != "" || req.Header.Get("Idempotency-Key") != "" {
					t.Errorf("upload method/path/auth = %s %s, authorization present=%t, cookie present=%t", req.Method, req.URL.Path, req.Header.Get("Authorization") != "", req.Header.Get("Cookie") != "")
				}
				got, err := io.ReadAll(req.Body)
				if err != nil || !bytes.Equal(got, payload) {
					t.Errorf("upload bytes=%q error=%v", got, err)
				}
				w.WriteHeader(http.StatusNoContent)
			}))
			defer upload.Close()
			api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				creates++
				if req.Method != "POST" || req.URL.Path != "/v1/sources" || req.Header.Get("Authorization") != "Bearer fixture" {
					t.Errorf("source create request = %s %s", req.Method, req.URL.Path)
				}
				want := map[string]any{"kind": tc.kind}
				for k, v := range tc.metadata {
					want[k] = v
				}
				if got := decodeFixtureBody(t, req); !reflect.DeepEqual(got, want) {
					t.Errorf("source body = %#v, want %#v", got, want)
				}
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprintf(w, `{"sourceId":"source_fixture","uploadUrl":%q}`, upload.URL+"/signed")
			}))
			defer api.Close()
			flags := transcriptReadFlags(t, api)
			t.Setenv("TELLA_SESSION_COOKIE", "session=must-stay-private")
			file := filepath.Join(t.TempDir(), "media.bin")
			if err := os.WriteFile(file, payload, 0600); err != nil {
				t.Fatal(err)
			}
			cmd := newSourcesUploadFileCmd(flags)
			var out bytes.Buffer
			cmd.SetOut(&out)
			cmd.SetErr(&out)
			args := append([]string{file, "--kind", tc.kind}, tc.flags...)
			cmd.SetArgs(args)
			if err := cmd.Execute(); err != nil {
				t.Fatal(err)
			}
			var result struct {
				SourceID     string `json:"sourceId"`
				Success      bool   `json:"success"`
				UploadStatus int    `json:"upload_status"`
			}
			if err := json.Unmarshal(out.Bytes(), &result); err != nil || !result.Success || result.SourceID != "source_fixture" || result.UploadStatus != 204 || creates != 1 || uploads != 1 {
				t.Fatalf("result=%s error=%v creates=%d uploads=%d", out.String(), err, creates, uploads)
			}
		})
	}
}

func TestReprintCompatibilityFlagsSendCurrentPayloads(t *testing.T) {
	for _, tc := range []struct {
		name, path, body string
		args             []string
	}{
		{"time ranges", "/cut", `{"cuts":[{"fromMs":100,"toMs":200}]}`, []string{"cut", "--range", "100:200"}},
		{"word ranges", "/cut-by-transcript", `{"wordRanges":[{"fromWordIndex":1,"toWordIndex":3}]}`, []string{"cut-by-transcript", "--word-range", "1:3"}},
		{"blur objects", "/blurs", `{"dimensions":{"heightPct":0.4,"widthPct":0.3},"point":{"xPct":0.2,"yPct":0.5},"startTimeMs":0,"durationMs":100}`, []string{"add-blur", "--dimensions", `{"widthPct":0.3,"heightPct":0.4}`, "--point", `{"xPct":0.2,"yPct":0.5}`, "--start-time-ms", "0", "--duration-ms", "100"}},
		{"zoom focus", "/zooms", `{"focusPoint":{"xPct":0.5,"yPct":0.6},"startTimeMs":0,"durationMs":100,"scale":2,"type":"trackingZoom"}`, []string{"add-zoom", "--focus-point", `{"xPct":0.5,"yPct":0.6}`, "--start-time-ms", "0", "--duration-ms", "100", "--scale", "2", "--type", "trackingZoom"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				calls++
				if req.Method != "POST" || req.URL.Path != "/v1/videos/video/clips/clip"+tc.path {
					t.Errorf("request = %s %s", req.Method, req.URL.Path)
				}
				var want map[string]any
				if err := json.Unmarshal([]byte(tc.body), &want); err != nil {
					t.Fatal(err)
				}
				if got := decodeFixtureBody(t, req); !reflect.DeepEqual(got, want) {
					t.Errorf("body = %#v, want %#v", got, want)
				}
				fmt.Fprint(w, `{}`)
			}))
			defer api.Close()
			flags := transcriptReadFlags(t, api)
			cmd := newRootCmd(flags)
			args := []string{"videos", "clips", tc.args[0], "video", "clip"}
			args = append(args, tc.args[1:]...)
			args = append(args, "--json", "--no-learn", "--config", flags.configPath)
			var output bytes.Buffer
			cmd.SetOut(&output)
			cmd.SetErr(&output)
			cmd.SetArgs(args)
			if err := cmd.Execute(); err != nil || calls != 1 {
				t.Fatalf("error=%v calls=%d output=%s", err, calls, output.String())
			}
		})
	}
}

func TestMultipartRefreshOnlyMissingParts(t *testing.T) {
	var calls []string
	var url string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		switch r.URL.Path {
		case "/v1/sources":
			if decodeFixtureBody(t, r)["byteSize"] != float64(7) {
				t.Error("missing byteSize")
			}
			fmt.Fprintf(w, `{"sourceId":"src","partSize":3,"parts":[{"partNumber":1,"uploadUrl":%q},{"partNumber":2,"uploadUrl":%q},{"partNumber":3,"uploadUrl":%q}]}`, url+"/abc", url+"/expired", url+"/old")
		case "/v1/sources/src/upload-parts":
			fmt.Fprintf(w, `{"sourceId":"src","partSize":3,"parts":[{"partNumber":3,"uploadUrl":%q},{"partNumber":2,"uploadUrl":%q}]}`, url+"/g", url+"/def")
		case "/v1/sources/src/complete":
			fmt.Fprint(w, `{}`)
		case "/expired":
			w.WriteHeader(403)
		default:
			b, _ := io.ReadAll(r.Body)
			if "/"+string(b) != r.URL.Path || r.ContentLength != int64(len(b)) || r.Header.Get("Authorization") != "" {
				t.Errorf("bad PUT %s", r.URL.Path)
			}
		}
	}))
	defer server.Close()
	url = server.URL
	file := filepath.Join(t.TempDir(), "video")
	if err := os.WriteFile(file, []byte("abcdefg"), 0600); err != nil {
		t.Fatal(err)
	}
	_, err := uploadSource(t.Context(), fixtureClient(server), file, sourceCreateBody(16, 16, 1), "video/mp4", 6)
	want := []string{"POST /v1/sources", "PUT /abc", "PUT /expired", "GET /v1/sources/src/upload-parts", "PUT /g", "PUT /def", "POST /v1/sources/src/complete"}
	if err != nil || !reflect.DeepEqual(calls, want) {
		t.Fatal(err, calls)
	}
}

func TestVideoDefaultsPlaybackRate(t *testing.T) {
	var bodies []map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "PATCH" || r.URL.Path != "/v1/account/video-defaults" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		bodies = append(bodies, decodeFixtureBody(t, r))
		fmt.Fprint(w, "{}")
	}))
	defer server.Close()
	flags := transcriptReadFlags(t, server)
	for _, args := range [][]string{{"--default-playback-rate", "1.5"}, {"--comments-enabled=false"}} {
		if _, err := executeTranscriptRead(newAccountUpdateVideoDefaultsCmd(flags), args...); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"--default-playback-rate", "1.25"}, {"--default-playback-rate", "0"}, {"--body-json", `{"defaultPlaybackRate":"1.5"}`}} {
		if _, err := executeTranscriptRead(newAccountUpdateVideoDefaultsCmd(flags), args...); ExitCode(err) != 2 {
			t.Errorf("expected usage error for %v, got %v", args, err)
		}
	}
	want := []map[string]any{{"defaultPlaybackRate": 1.5}, {"commentsEnabled": false}}
	if !reflect.DeepEqual(bodies, want) {
		t.Fatalf("got %#v, want %#v", bodies, want)
	}
}

func TestLibraryCreateInputAlternatives(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("unexpected request", r.URL.Path)
	}))
	defer server.Close()
	transcriptReadFlags(t, server)
	if _, err := executeTranscriptRead(RootCmd(), "library", "create-item", "--agent", "--name", "empty"); ExitCode(err) != 2 {
		t.Fatalf("missing input: %v", err)
	}
	for _, flag := range []string{"--item-id", "--source-id", "--preset-id"} {
		if _, err := executeTranscriptRead(RootCmd(), "library", "create-item", "--agent", "--dry-run", flag, "fixture"); err != nil {
			t.Errorf("%s: %v", flag, err)
		}
	}
}
