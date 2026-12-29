// Copyright 2026 Greg Ceccarelli and contributors. Licensed under Apache-2.0. See LICENSE.
package cli

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestTakeInputBeforeNetwork(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Errorf("unexpected request %s", r.URL) }))
	defer s.Close()
	flags := lessonTestFlags(t, s)
	for _, data := range []string{
		`[{"id":"a","text":" " }]`,
		`[{"id":"a","text":"Hello"},{"id":"a","text":"Hello again"}]`,
		`{"cam":[{"id":"a","text":"hello"}],"vo":[{"id":"a","text":"goodbye"}]}`,
		`[{"id":"a","text":"hello"}]` + strings.Repeat(" ", 1<<20),
		`[{"id":"","text":"hello"}]`,
	} {
		file := recipeFile(t, data)
		for _, name := range []string{"match", "verify-script"} {
			if _, err := runLessonCommand(newNovelLessonsCmd(flags), name, "v", "--scripts", file); err == nil {
				t.Errorf("accepted invalid %d byte file", len(data))
			}
		}
	}
	f := recipeFile(t, `[{"id":"y","text":"Hello"},{"id":"x","text":"Goodbye"}]`)
	got, err := (scriptInput{file: f, ids: []string{"x", "y"}}).read()
	if err != nil || len(got) != 2 || got[0].ID != "y" {
		t.Fatal(got, err)
	}
	if _, err = (scriptInput{file: f, ids: []string{"z"}}).read(); err == nil {
		t.Fatal("unknown ID accepted")
	}
}

func TestVerifyEndingWithoutTake(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.RawQuery != "" {
			t.Errorf("unexpected %s %s", r.Method, r.URL)
		}
		switch r.URL.Path {
		case "/v1/videos/v/clips/b/transcript":
			fmt.Fprint(w, `{"words":[{"index":8,"text":"until"}]}`)
		case "/v1/videos/v/clips/c/transcript":
			fmt.Fprint(w, `{"words":[]}`)
		default:
			t.Errorf("unexpected %s", r.URL)
		}
	}))
	defer s.Close()
	flags := lessonTestFlags(t, s)
	flags.asJSON = true
	script := recipeFile(t, `[{"id":"a","text":"Open the folder."}]`)
	plan := recipeFile(t, `{"video_id":"v","fingerprint":"test","takes":[{"id":"a","status":"missing"}],"unfinished_endings":[{"clip_id":"b","first_index":8,"last_index":8},{"clip_id":"c","first_index":4,"last_index":6}]}`)
	out, err := runLessonCommand(newNovelLessonsCmd(flags), "verify-script", "v", "--scripts", script, "--plan", plan)
	var report struct {
		Endings []struct {
			Playback string
			Audible  bool
		} `json:"unfinished_endings"`
	}
	if err != nil || json.Unmarshal([]byte(out), &report) != nil || len(report.Endings) != 2 || !report.Endings[0].Audible || report.Endings[0].Playback != "until" || report.Endings[1].Audible {
		t.Fatal(out, err)
	}
}

func TestTakeUnfinishedOnlySplit(t *testing.T) {
	clip := recorded("Open the project folder and select the")
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /v1/videos/v/timeline":
			fmt.Fprint(w, `{"video":{"id":"v","durationMs":5000},"clips":[{"id":"clip","timelineStartMs":0,"durationMs":5000}]}`)
		case "GET /v1/videos/v/clips/clip/transcript":
			json.NewEncoder(w).Encode(map[string]any{"words": clip.Words})
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL)
			http.NotFound(w, r)
		}
	}))
	defer s.Close()
	flags := lessonTestFlags(t, s)
	flags.asJSON = true
	script := recipeFile(t, `[{"id":"a","text":"Open the project folder and select the blue template from the sidebar"}]`)
	plan := filepath.Join(t.TempDir(), "plan.json")
	if _, err := runLessonCommand(newNovelLessonsCmd(flags), "match", "v", "--scripts", script, "--save-plan", plan); err != nil {
		t.Fatal(err)
	}
	p, err := loadTakePlan(plan, "v")
	if err != nil || len(p.Takes) != 1 || len(p.Takes[0].Attempts) != 1 {
		t.Fatal(p, err)
	}
	take := p.Takes[0]
	if take.Status != "partial" || take.Best != nil || !take.Attempts[0].PlaybackUnfinished || take.Attempts[0].PlaybackCoverage != 7.0/12 {
		t.Errorf("unfinished match: %+v", take)
	}
	out, err := runLessonCommand(newNovelLessonsCmd(flags), "split-takes", "v", "--plan", plan)
	var preview struct {
		Videos  []splitTake
		Partial []string
	}
	if err != nil || json.Unmarshal([]byte(out), &preview) != nil || len(preview.Videos) != 0 || len(preview.Partial) != 1 || preview.Partial[0] != "a" {
		t.Fatal(out, err)
	}
}

func TestTakeWorkflow(t *testing.T) {
	clip := recorded("Testing.", "Press Command and Space to open Spotlight.", "More chatter.")
	clip.Words[2].Cut = true
	clip.Words[2].Start = nil
	clip.Words[2].End = nil
	var stale, edited atomic.Bool
	var writes, readbacks atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != "GET" {
			writes.Add(1)
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /v1/videos/v/timeline":
			cut := 122
			if stale.Load() {
				cut++
			}
			fmt.Fprintf(w, `{"video":{"id":"v","durationMs":12000},"clips":[{"id":"skip","timelineStartMs":0,"durationMs":3000},{"id":"a","timelineStartMs":3000,"durationMs":9000,"contents":{"cuts":1}}],"details":{"clips":[{"clipId":"a","cuts":[{"startTimeMs":%d,"durationMs":250}]}]}}`, cut)
		case "GET /v1/videos/v/clips/a/transcript":
			words := append([]takeWord(nil), clip.Words...)
			if edited.Load() {
				words[3].Text = "or"
			}
			if r.URL.Query().Get("includeCut") != "true" {
				words = append(words[:2], words[3:len(words)-3]...)
			}
			json.NewEncoder(w).Encode(map[string]any{"words": words})
		case "POST /v1/videos/v/duplicate":
			var body struct {
				Name string
				Trim takeTrim
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Name != "id Day 1" || body.Trim != (takeTrim{4.57, 6.68}) {
				t.Errorf("bad duplicate body %+v, %v", body, err)
			}
			fmt.Fprint(w, `{"video":{"id":"copy"}}`)
		case "GET /v1/videos/copy/timeline":
			fmt.Fprint(w, `{"video":{"id":"copy"},"clips":[{"id":"b","durationMs":2110,"timelineStartMs":0}]}`)
		case "GET /v1/videos/copy/clips/b/transcript":
			readbacks.Add(1)
			fmt.Fprint(w, `{"words":[{"index":11,"text":"Press"}]}`)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
			http.NotFound(w, r)
		}
	}))
	defer s.Close()
	flags := lessonTestFlags(t, s)
	flags.asJSON = true
	file := recipeFile(t, `{"vo":[{"id":"id","where":"Day\n1","text":"Press Command and Space to open Spotlight."},{"id":"skip","text":"Skip this."}]}`)
	plan := filepath.Join(t.TempDir(), "plan.json")
	out, err := runLessonCommand(newNovelLessonsCmd(flags), "match", "v", "--clip", "a", "--scripts", file, "--set", "vo", "--take", "id", "--save-plan", plan)
	if err != nil {
		t.Fatal(err, out)
	}
	p, err := loadTakePlan(plan, "v")
	if err != nil || len(p.Takes) != 1 || p.Takes[0].Best == nil || p.Takes[0].Best.Coverage != 1 || len(p.Warnings) != 1 || p.Takes[0].Best.First != 11 {
		t.Fatal(p, err)
	}
	out, err = runLessonCommand(newNovelLessonsCmd(flags), "verify-script", "v", "--scripts", file, "--set", "vo", "--take", "id", "--plan", plan)
	if err != nil || !strings.Contains(out, "missing") || !strings.Contains(out, "command") || !strings.Contains(out, `"unfinished": true`) {
		t.Fatal(err, out)
	}
	split := func(extra ...string) (string, error) {
		return runLessonCommand(newNovelLessonsCmd(flags), append([]string{"split-takes", "v", "--plan", plan}, extra...)...)
	}
	if out, err = split(); err != nil || !strings.Contains(out, "4.57") {
		t.Fatal(err, out)
	}
	for _, change := range []*atomic.Bool{&stale, &edited} {
		change.Store(true)
		if _, err = split("--apply"); err == nil || !strings.Contains(err.Error(), "stale") {
			t.Fatal(err)
		}
		change.Store(false)
	}
	flags.dryRun = true
	if _, err = split("--apply"); err != nil {
		t.Fatal(err)
	}
	flags.dryRun = false
	if writes.Load() != 0 {
		t.Fatal("unexpected write")
	}
	if out, err = split("--apply"); err != nil || !strings.Contains(out, "Press") || readbacks.Load() != 1 {
		t.Fatal(err, out)
	}
	if _, err = split("--apply"); err == nil || writes.Load() != 1 {
		t.Fatal("repeat", writes.Load(), err)
	}
	for _, name := range []string{plan, plan + ".split.jsonl"} {
		info, err := os.Stat(name)
		if err != nil || info.Mode().Perm() != 0600 {
			t.Fatal(info, err)
		}
	}
	data, err := os.ReadFile(plan + ".split.jsonl")
	if err != nil || !strings.Contains(string(data), `"created_video_id":"copy"`) {
		t.Fatal(string(data), err)
	}
}

func TestTakePadding(t *testing.T) {
	c := recorded("Before short take after")
	a := takeAttempt{takeWindow: c.window(1, 2)}
	take := matchedTake{takeScript: takeScript{ID: "id", Where: strings.Repeat("界", 260)}, Best: &a}
	if _, err := trimTake(take, c); err == nil {
		t.Fatal("borrowed adjacent speech")
	}
	c = recorded("short take")
	a.takeWindow = c.window(0, 1)
	out, err := trimTake(take, c)
	if err != nil || out.Trim.End-out.Trim.Start < 1 || len([]rune(out.Name)) != 255 {
		t.Fatal(out, err)
	}
}
