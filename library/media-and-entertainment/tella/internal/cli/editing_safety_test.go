package cli

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestPlaybackCutsShareOneRequestAndUndoPoint(t *testing.T) {
	var posts []string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/videos":
			fmt.Fprint(w, `{"videos":[{"id":"v"}]}`)
		case "/v1/videos/v/clips":
			fmt.Fprint(w, `{"clips":[{"id":"c"}]}`)
		case "/v1/videos/v/clips/c":
			fmt.Fprint(w, `{"clip":{"durationSeconds":8,"cuts":[]}}`)
		case "/v1/videos/v/clips/c/silences":
			fmt.Fprint(w, `{"silences":[{"startTimeMs":0,"endTimeMs":500},{"startTimeMs":7500,"endTimeMs":8000}]}`)
		case "/v1/videos/v/clips/c/cut":
			posts = append(posts, "cut")
			b := decodeFixtureBody(t, r)
			if cuts, ok := b["cuts"].([]any); !ok || len(cuts) != 2 {
				t.Error(b)
			}
			fmt.Fprint(w, `{"clip":{"updatedAt":"v1","cuts":[]},"seams":[{"timeMs":1,"issues":["sound_before"],"wordBefore":"left","wordAfter":"right"}]}`)
		case "/v1/videos/v/clips/c/remove-fillers":
			posts = append(posts, "fillers")
			fmt.Fprint(w, `{"clip":{"updatedAt":"v2","cuts":[{"startTimeMs":5,"durationMs":10}]}}`)
		default:
			t.Error(r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer s.Close()
	flags := lessonTestFlags(t, s)
	flags.asJSON = true
	flags.compact = true
	out, err := runLessonCommand(newClipsEditPassCmd(flags), "--playlist", "p", "--remove-fillers", "--remove-buffers", "--apply")
	if err != nil || !reflect.DeepEqual(posts, []string{"cut", "fillers"}) || !strings.Contains(out, "wordBefore") || !strings.Contains(out, "v1") {
		t.Fatal(err, out, posts)
	}
	path, err := latestCutSnapshotPath("v", "c")
	if err != nil {
		t.Fatal(err)
	}
	snap, err := readCutSnapshot(path)
	if err != nil || len(snap.Cuts.([]any)) != 0 || len(snap.ExpectedCuts.([]any)) != 1 {
		t.Fatal(snap, err)
	}
}
func TestTokenCutsAndCaptionControls(t *testing.T) {
	var v any
	if err := json.Unmarshal([]byte(`{"words":[{"text":"number"},{"text":"minimum"},{"text":"um","cut":true},{"text":"Um,"},{"text":"yes!"}]}`), &v); err != nil {
		t.Fatal(err)
	}
	for term, end := range map[string]int{"um": 3, "UM yes": 4} {
		got := transcriptTermRangesFromValue(v, term)
		if len(got) != 1 || got[0]["fromWordIndex"] != 3 || got[0]["toWordIndex"] != end {
			t.Fatal(got)
		}
	}
	if got := transcriptTermRangesFromValue(v, "!!!"); len(got) != 0 {
		t.Fatal(got)
	}
	cues := extractCues([]byte(`{"words":[{"text":"one","endTimeMs":1,"breakAfter":true,"keepWithNext":true},{"text":"two","hidden":true},{"text":"three","startTimeMs":2,"endTimeMs":3}]}`))
	if len(cues) != 2 || cues[1].Text != "three" {
		t.Fatal(cues)
	}
}
func TestWordEditModes(t *testing.T) {
	if _, err := wordEditBody(`[{"index":0,"breakAfter":true},{"index":1,"keepWithNext":false},{"index":2,"text":"New","hidden":false}]`, "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := wordEditBody(`{"words":[{"index":0,"breakAfter":true}],"languageCode":"es","translationVersion":"v"}`, "", ""); err == nil {
		t.Fatal("translated break")
	}
	words := make([]map[string]any, 100)
	for i := range words {
		words[i] = map[string]any{"index": i, "hidden": true}
	}
	raw, _ := json.Marshal(words)
	if _, err := wordEditBody(string(raw), "es", "v"); err == nil {
		t.Fatal("100 translated edits")
	}
}

func TestReplaceUploadFailureKeepsSpeech(t *testing.T) {
	attempts := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/sources" || r.Method != "POST" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		attempts++
		http.Error(w, "failed", 400)
	}))
	defer s.Close()
	file := t.TempDir() + "/replacement.mp4"
	if err := os.WriteFile(file, []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	_, err := runLessonCommand(newVideosClipsReplaceWordRangesCmd(lessonTestFlags(t, s)), "v", "c", "--word-ranges", `[{"fromWordIndex":0,"toWordIndex":1}]`, "--insert-file", file, "--width", "2", "--height", "2", "--duration", "1", "--apply")
	if err == nil || attempts != 1 {
		t.Fatal(attempts, err)
	}
}

func TestSeamReportPreservesPresenceAndVersion(t *testing.T) {
	var r seamReport
	r.add("a", []byte(`{}`))
	r.add("b", []byte(`{"seams":[]}`))
	if len(r) != 1 || r[0].ClipID != "b" || r[0].Seams == nil {
		t.Fatal(r)
	}
	r.add("b", labelSeams([]byte(`{"clip":{"updatedAt":"v1"},"seams":[{"timeMs":8}]}`), "cut"))
	r.add("b", []byte(`{"clip":{"updatedAt":"v2"}}`))
	if len(r[0].Seams) != 1 || !strings.Contains(string(r[0].Seams[0]), `"operation":"cut"`) || !strings.Contains(string(r[0].Seams[0]), `"updatedAt":"v1"`) {
		t.Fatal(r)
	}
}
func TestCutWordsPreservesCombiningMarks(t *testing.T) {
	var transcript any
	if err := json.Unmarshal([]byte(`{"words":[{"text":"का"},{"text":"की"},{"text":"Café!"},{"text":"CAFE\u0301"},{"text":"cafe"}]}`), &transcript); err != nil {
		t.Fatal(err)
	}
	for term, indices := range map[string][]int{
		"का": {0}, "की": {1}, "क": nil,
		"café": {2, 3}, "cafe\u0301": {2, 3}, "cafe": {4},
	} {
		var got []int
		for _, r := range transcriptTermRangesFromValue(transcript, term) {
			got = append(got, r["fromWordIndex"])
		}
		if !reflect.DeepEqual(got, indices) {
			t.Errorf("%q matched %v, want %v", term, got, indices)
		}
	}
}

func TestStoryboardRejectsUnsupportedEffects(t *testing.T) {
	for _, k := range []string{"layouts", "zooms", "blurs", "highlights", "overlays"} {
		if err := validateStoryboard(map[string]any{k: []any{}}); err != nil {
			t.Error(err)
		}
		if err := validateStoryboard(map[string]any{"clips": []any{map[string]any{"id": "c", k: []any{map[string]any{}}}}}); err == nil {
			t.Fatal(k)
		}
	}
}

func TestStoryboardExportToRenamePreview(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		checkTranscriptReadRequest(t, r)
		switch r.URL.Path {
		case "/v1/videos/v":
			fmt.Fprint(w, `{"video":{"id":"v"}}`)
		case "/v1/videos/v/clips":
			fmt.Fprint(w, `{"clips":[{"id":"c"}]}`)
		case "/v1/videos/v/clips/c/blurs", "/v1/videos/v/clips/c/highlights":
			fmt.Fprint(w, `{"masks":[]}`)
		default:
			fmt.Fprintf(w, `{%q:[]}`, strings.TrimPrefix(r.URL.Path, "/v1/videos/v/clips/c/"))
		}
	}))
	defer server.Close()
	flags := transcriptReadFlags(t, server)
	export, err := executeTranscriptRead(newVideosStoryboardCmd(flags), "v")
	if err != nil {
		t.Fatal(err)
	}
	var plan map[string]any
	if err := json.Unmarshal([]byte(export), &plan); err != nil {
		t.Fatal(err)
	}
	clip := plan["clips"].([]any)[0].(map[string]any)
	clip["name"] = "Renamed"
	file := t.TempDir() + "/storyboard.json"
	save := func() {
		b, err := json.Marshal(plan)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	save()
	out, err := executeTranscriptRead(RootCmd(), "videos", "apply-storyboard", "v", "--file", file, "--dry-run", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var preview struct {
		Steps []struct {
			Method, Path string
			Body         map[string]any
		}
	}
	if err := json.Unmarshal([]byte(out), &preview); err != nil || len(preview.Steps) != 1 {
		t.Fatal(err, out)
	}
	step := preview.Steps[0]
	if step.Method != "PATCH" || step.Path != "/v1/videos/v/clips/c" || step.Body["name"] != "Renamed" {
		t.Fatal(out)
	}
	clip["blurs"] = map[string]any{"masks": []any{map[string]any{"id": "mask"}}}
	save()
	if _, err := executeTranscriptRead(newVideosApplyStoryboardCmd(flags), "v", "--file", file, "--apply"); ExitCode(err) != 2 {
		t.Fatalf("expected usage error before rename, got %v", err)
	}
}
