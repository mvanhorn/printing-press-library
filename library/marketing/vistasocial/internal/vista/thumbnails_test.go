package vista

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
)

func TestThumbnailValidationChoicesAndExplicitProcessing(t *testing.T) {
	cases := []struct {
		name, operation, input string
		valid                  bool
		want                   string
	}{
		{"upload_custom_image", "mediaCreate", `{"type":"video","media_url":["https://assets.example.com/video.mp4"],"thumbnail_url":"https://assets.example.com/cover.jpg"}`, true, ""},
		{"upload_frame_at_zero_seconds", "mediaCreate", `{"type":"video","media_url":["https://assets.example.com/video.mp4"],"thumb_offset":0}`, true, ""},
		{"upload_conflict", "mediaCreate", `{"type":"video","thumbnail_url":"https://assets.example.com/cover.jpg","thumb_offset":0}`, false, "not both"},
		{"upload_wrong_type", "mediaCreate", `{"type":"image","thumbnail_url":"https://assets.example.com/cover.jpg"}`, false, "type must be video"},
		{"folder_does_not_silently_ignore_thumbnail", "mediaCreate", `{"type":"folder","thumb_offset":0}`, false, "type must be video"},
		{"negative_offset", "mediaCreate", `{"type":"video","thumb_offset":-1}`, false, "at least"},
		{"library_image_url_update", "mediaUpdate", `{"media_id":"observed-library-video","thumbnail_url":"https://library.example.com/images/observed-cover.jpg"}`, true, ""},
		{"update_frame_at_zero", "mediaUpdate", `{"media_id":"observed-library-video","thumb_offset":0}`, true, ""},
		{"update_conflict_not_silent_precedence", "mediaUpdate", `{"media_id":"observed-library-video","thumbnail_url":"https://library.example.com/cover.jpg","thumb_offset":2}`, false, "not both"},
		{"post_custom_image_processing_on", "postsSave", `{"profile_id":123,"media_url":["https://assets.example.com/video.mp4"],"thumbnail_media_url":"https://assets.example.com/cover.jpg","customization":{"video_processing":true}}`, true, ""},
		{"post_frame_at_zero", "postsSave", `{"thumbnail_media_offset":0,"customization":{"video_processing":true}}`, true, ""},
		{"post_processing_preference_unspecified", "postsSave", `{"thumbnail_media_url":"https://assets.example.com/cover.jpg"}`, true, ""},
		{"post_processing_off", "postsSave", `{"thumbnail_media_url":"https://assets.example.com/cover.jpg","customization":{"video_processing":false}}`, false, "video_processing must be true"},
		{"post_frame_processing_off", "postsSave", `{"thumbnail_media_offset":0,"customization":{"video_processing":false}}`, false, "video_processing must be true"},
		{"processing_off_no_thumbnail_remains_valid", "postsSave", `{"customization":{"video_processing":false}}`, true, ""},
		{"file_url", "mediaCreate", `{"type":"video","thumbnail_url":"file:///tmp/cover.jpg"}`, false, "public HTTP(S)"},
		{"local_path", "postsSave", `{"thumbnail_media_url":"/tmp/cover.jpg"}`, false, "public HTTP(S)"},
		{"private_ip", "mediaUpdate", `{"media_id":"observed-library-video","thumbnail_url":"http://127.0.0.1/cover.jpg"}`, false, "public"},
		{"post_conflict", "postsSave", `{"thumbnail_media_url":"https://assets.example.com/cover.jpg","thumbnail_media_offset":1}`, false, "not both"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			op, ok := Lookup(tc.operation)
			if !ok {
				t.Fatal("operation missing")
			}
			var in map[string]any
			decoder := json.NewDecoder(strings.NewReader(tc.input))
			decoder.UseNumber()
			if err := decoder.Decode(&in); err != nil {
				t.Fatal(err)
			}
			before, _ := json.Marshal(in)
			err := ValidateInput(op, in)
			after, _ := json.Marshal(in)
			if !bytes.Equal(before, after) {
				t.Fatal("validation changed the user's thumbnail or processing preference")
			}
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%v,error=%v", tc.valid, err)
			}
			if err != nil && !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error=%q,want%q", err, tc.want)
			}
		})
	}
}

func TestThumbnailFieldsAndSecondsReachMCPToolsCallUnchanged(t *testing.T) {
	cases := []struct {
		name, operation, field string
		value                  any
		customization          bool
	}{
		{"create_image", "mediaCreate", "thumbnail_url", "https://assets.example.com/cover.jpg", false},
		{"create_frame_zero", "mediaCreate", "thumb_offset", json.Number("0"), false},
		{"update_library_image", "mediaUpdate", "thumbnail_url", "https://library.example.com/images/observed-cover.jpg", false},
		{"update_frame_seconds", "mediaUpdate", "thumb_offset", json.Number("2.75"), false},
		{"post_image", "postsSave", "thumbnail_media_url", "https://assets.example.com/cover.jpg", true},
		{"post_frame_zero", "postsSave", "thumbnail_media_offset", json.Number("0"), true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			op, _ := Lookup(tc.operation)
			var calls atomic.Int32
			observed := make(chan map[string]any, 1)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				var r rpcRequest
				decoder := json.NewDecoder(req.Body)
				decoder.UseNumber()
				if err := decoder.Decode(&r); err != nil {
					t.Error(err)
					return
				}
				switch r.Method {
				case "initialize":
					respondRPC(w, r, map[string]any{"protocolVersion": "2025-03-26"}, false)
				case "notifications/initialized":
					w.WriteHeader(202)
				case "tools/list":
					respondRPC(w, r, map[string]any{"tools": []any{map[string]any{"name": op.Tool, "inputSchema": map[string]any{"type": "object", "additionalProperties": true}}}}, false)
				case "tools/call":
					calls.Add(1)
					if r.Params["name"] != op.Tool {
						t.Errorf("tool=%v,want%s", r.Params["name"], op.Tool)
					}
					observed <- r.Params["arguments"].(map[string]any)
					respondRPC(w, r, map[string]any{"structuredContent": map[string]any{"accepted": true}}, false)
				default:
					t.Errorf("unexpected MCP method %s", r.Method)
				}
			}))
			defer srv.Close()
			input := map[string]any{tc.field: tc.value}
			switch tc.operation {
			case "mediaCreate":
				input["type"] = "video"
				input["media_url"] = []string{"https://assets.example.com/video.mp4"}
			case "mediaUpdate":
				input["media_id"] = "observed-library-video"
			case "postsSave":
				input["profile_id"] = 123
				input["media_url"] = []string{"https://assets.example.com/video.mp4"}
			}
			if tc.customization {
				input["customization"] = map[string]any{"video_processing": true}
			}
			body, _ := json.Marshal(input)
			req, _ := http.NewRequest(http.MethodPost, "https://api.vistasocial.com"+op.Path, bytes.NewReader(body))
			tr := &Transport{Runtime: runtimeForServer(srv)}
			res, err := tr.RoundTrip(req)
			if err != nil {
				t.Fatal(err)
			}
			raw, _ := io.ReadAll(res.Body)
			_ = res.Body.Close()
			if res.StatusCode != 200 || !strings.Contains(string(raw), `"accepted":true`) {
				t.Fatalf("mock call failed:%s", raw)
			}
			if calls.Load() != 1 {
				t.Fatalf("tools/call count=%d", calls.Load())
			}
			got := <-observed
			if !reflect.DeepEqual(got[tc.field], tc.value) {
				t.Fatalf("thumbnail changed in actual tools/call: field%s got%#v,want%#v", tc.field, got[tc.field], tc.value)
			}
			if tc.customization && got["customization"].(map[string]any)["video_processing"] != true {
				t.Fatal("video_processing=true was dropped")
			}
			if tc.operation == "mediaCreate" && got["type"] != "video" {
				t.Fatal("video type was dropped")
			}
		})
	}
}

func TestInvalidThumbnailTransportMakesNoNetworkRequests(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		requests.Add(1)
		http.Error(w, "must not be called", 500)
	}))
	defer srv.Close()
	for _, tc := range []struct{ operation, input string }{
		{"mediaCreate", `{"type":"video","thumbnail_url":"https://assets.example.com/cover.jpg","thumb_offset":0}`},
		{"mediaCreate", `{"type":"image","thumbnail_url":"https://assets.example.com/cover.jpg"}`},
		{"mediaCreate", `{"type":"video","thumbnail_url":"file:///tmp/cover.jpg"}`},
		{"mediaUpdate", `{"media_id":"observed-library-video","thumb_offset":-0.1}`},
		{"postsSave", `{"thumbnail_media_offset":0,"customization":{"video_processing":false}}`},
	} {
		t.Run(tc.operation+tc.input, func(t *testing.T) {
			op, _ := Lookup(tc.operation)
			req, _ := http.NewRequest(http.MethodPost, "https://api.vistasocial.com"+op.Path, strings.NewReader(tc.input))
			tr := &Transport{Runtime: runtimeForServer(srv)}
			if _, err := tr.RoundTrip(req); err == nil {
				t.Fatal("invalid thumbnail reached transport success")
			}
		})
	}
	if got := requests.Load(); got != 0 {
		t.Fatalf("invalid thumbnail sent%d network requests,want0", got)
	}
}

func TestThumbnailURLValidationAllowsSignedImageURLsWithoutGuessingLibraryHost(t *testing.T) {
	for _, s := range []string{"https://cdn.example.com/signed-asset?signature=test", "http://images.example.com/cover.jpg", "https://unfamiliar-provider.example.net/library-image"} {
		if err := validatePublicThumbnailURL(s); err != nil {
			t.Errorf("valid HTTP(S) shape rejected:%v", err)
		}
	}
	for _, s := range []string{"", "file:///tmp/cover.png", "https://user:password@example.com/cover.jpg", "http://localhost/cover.jpg", "http://192.168.1.5/cover.jpg", "data:image/png;base64,AAAA"} {
		if err := validatePublicThumbnailURL(s); err == nil {
			t.Errorf("nonpublic thumbnail accepted:%s", s)
		}
	}
	// An extensionless/signed URL cannot prove MIME, byte size, dimensions or
	// media-library provenance; those remain vendor/asset metadata checks.
}
