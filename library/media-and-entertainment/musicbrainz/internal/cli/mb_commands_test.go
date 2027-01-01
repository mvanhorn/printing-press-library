// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/musicbrainz/internal/cliutil/testenv"
)

// fakeMB serves canned MusicBrainz JSON keyed by "path?offset=N" (offset only
// when present) or bare path, and 404s everything else. It records requests.
type fakeMB struct {
	mu       sync.Mutex
	routes   map[string]string
	requests []string
}

func newFakeMB(t *testing.T, routes map[string]string) *fakeMB {
	t.Helper()
	f := &fakeMB{routes: routes}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.URL.Path
		if off := r.URL.Query().Get("offset"); off != "" {
			key += "?offset=" + off
		}
		f.mu.Lock()
		f.requests = append(f.requests, r.URL.Path+"?"+r.URL.RawQuery)
		body, ok := f.routes[key]
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":"Not Found"}`))
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	t.Setenv("MUSICBRAINZ_BASE_URL", srv.URL)
	return f
}

func (f *fakeMB) sawQuery(path, fragment string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, r := range f.requests {
		if strings.HasPrefix(r, path+"?") && strings.Contains(r, fragment) {
			return true
		}
	}
	return false
}

func runMB(t *testing.T, args ...string) (string, error) {
	t.Helper()
	cmd := RootCmd()
	cmd.SetArgs(append(args, "--rate-limit", "0", "--no-cache"))
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	err := cmd.Execute()
	return out.String(), err
}

const (
	rgID   = "11111111-1111-1111-1111-111111111111"
	relOld = "22222222-2222-2222-2222-222222222222"
	relNew = "33333333-3333-3333-3333-333333333333"
)

func TestTracklistPicksEarliestEditionAcrossPages(t *testing.T) {
	testenv.Isolate(t)
	f := newFakeMB(t, map[string]string{
		"/release?offset=0": `{"release-count":2,"releases":[{"id":"` + relNew + `","date":"2001-03-01"}]}`,
		"/release?offset=1": `{"release-count":2,"releases":[{"id":"` + relOld + `","date":"1997-05-21"}]}`,
		"/release/" + relOld: `{"id":"` + relOld + `","title":"Old Edition","date":"1997-05-21","release-group":{"id":"` + rgID + `"},
			"media":[{"position":1,"tracks":[
				{"position":1,"number":"1","title":"Airbag","length":284000,"recording":{"id":"r1","isrcs":["GBAYE9700001"]}},
				{"position":2,"number":"2","title":"Paranoid Android","length":383000,"recording":{"id":"r2"}}]}]}`,
	})
	out, err := runMB(t, "tracklist", rgID, "--json")
	if err != nil {
		t.Fatalf("tracklist error: %v\n%s", err, out)
	}
	if !f.sawQuery("/release", "offset=1") {
		t.Fatalf("second page of release-group editions was never requested: %v", f.requests)
	}
	var view tracklistView
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("decode: %v\n%s", err, out)
	}
	if view.Release["id"] != relOld || view.Resolved != "release-group" || view.ReleaseGroupID != rgID {
		t.Fatalf("picked %v resolved=%s group=%s, want earliest %s", view.Release["id"], view.Resolved, view.ReleaseGroupID, relOld)
	}
	if view.TrackCount != 2 || view.Tracks[1].Title != "Paranoid Android" || view.Tracks[0].ISRCs[0] != "GBAYE9700001" || view.Tracks[0].Length != "4:44" {
		t.Fatalf("unexpected tracks: %+v", view.Tracks)
	}
}

func TestCreditsMergesRecordingAndWorkRelations(t *testing.T) {
	testenv.Isolate(t)
	recID := "44444444-4444-4444-4444-444444444444"
	workID := "55555555-5555-5555-5555-555555555555"
	f := newFakeMB(t, map[string]string{
		"/recording/" + recID: `{"id":"` + recID + `","title":"Karma Police","relations":[
			{"type":"producer","target-type":"artist","artist":{"id":"a1","name":"Nigel Godrich"}},
			{"type":"performance","target-type":"work","work":{"id":"` + workID + `","title":"Karma Police"}}]}`,
		"/work/" + workID: `{"id":"` + workID + `","title":"Karma Police","relations":[
			{"type":"composer","target-type":"artist","artist":{"id":"a2","name":"Thom Yorke"}}]}`,
	})
	out, err := runMB(t, "credits", recID, "--json")
	if err != nil {
		t.Fatalf("credits error: %v\n%s", err, out)
	}
	if !f.sawQuery("/recording/"+recID, "artist-rels") || !f.sawQuery("/work/"+workID, "artist-rels") {
		t.Fatalf("expected recording and work lookups with artist-rels: %v", f.requests)
	}
	for _, want := range []string{"Nigel Godrich", "producer", "Thom Yorke", "composer", `"level": "work"`} {
		if !strings.Contains(out, want) {
			t.Fatalf("credits output missing %q:\n%s", want, out)
		}
	}
}

func TestResolveFindsGenreMBID(t *testing.T) {
	testenv.Isolate(t)
	genreID := "66666666-6666-6666-6666-666666666666"
	newFakeMB(t, map[string]string{
		"/genre/" + genreID: `{"id":"` + genreID + `","name":"trip hop"}`,
	})
	for _, args := range [][]string{{"resolve", genreID, "--json"}, {"resolve", genreID, "--type", "genre", "--json"}} {
		out, err := runMB(t, args...)
		if err != nil {
			t.Fatalf("%v error: %v\n%s", args, err, out)
		}
		if !strings.Contains(out, `"type": "genre"`) || !strings.Contains(out, "trip hop") || !strings.Contains(out, `"found": 1`) {
			t.Fatalf("%v did not resolve the genre:\n%s", args, out)
		}
	}
}

func TestLocalDetailReadRefusesMissingIncludes(t *testing.T) {
	testenv.Isolate(t)
	artistID := "77777777-7777-7777-7777-777777777777"
	newFakeMB(t, map[string]string{
		"/artist/" + artistID: `{"id":"` + artistID + `","name":"Portishead","tags":[{"name":"trip hop","count":3}]}`,
	})
	if out, err := runMB(t, "artist", "get", artistID, "--json"); err != nil {
		t.Fatalf("seeding auto read: %v\n%s", err, out)
	}
	if out, err := runMB(t, "artist", "get", artistID, "--data-source", "local", "--json"); err != nil || !strings.Contains(out, "Portishead") {
		t.Fatalf("plain local read should use the saved object: err=%v\n%s", err, out)
	}
	if out, err := runMB(t, "artist", "get", artistID, "--inc", "tags", "--data-source", "local", "--json"); err != nil || !strings.Contains(out, "trip hop") {
		t.Fatalf("local read with a covered include should succeed: err=%v\n%s", err, out)
	}
	out, err := runMB(t, "artist", "get", artistID, "--inc", "artist-rels+aliases", "--data-source", "local", "--json")
	if err == nil {
		t.Fatalf("local read with uncovered includes must fail, got:\n%s", out)
	}
	if !strings.Contains(err.Error(), "inc=artist-rels+aliases") {
		t.Fatalf("error should name the missing includes, got %v", err)
	}
}

func TestLocalMissingIncludes(t *testing.T) {
	item := json.RawMessage(`{"id":"x","aliases":[],"relations":[{"target-type":"release_group"},{"target-type":"url"}]}`)
	cases := map[string]string{
		"":                               "",
		"aliases":                        "",
		"url-rels+release-group-rels":    "",
		"artist-rels":                    "artist-rels",
		"aliases+tags+bogus":             "tags+bogus",
		"recording-level-rels+work-rels": "recording-level-rels+work-rels",
	}
	for inc, want := range cases {
		if got := strings.Join(localMissingIncludes(item, inc), "+"); got != want {
			t.Errorf("localMissingIncludes(%q) = %q, want %q", inc, got, want)
		}
	}
}

func TestMembersSplitsDirectionsAndMergesRelations(t *testing.T) {
	testenv.Isolate(t)
	bandID := "88888888-8888-8888-8888-888888888888"
	newFakeMB(t, map[string]string{
		"/artist/" + bandID: `{"id":"` + bandID + `","name":"Radiohead","type":"Group","relations":[
			{"type":"member of band","direction":"backward","begin":"1985","ended":false,"attributes":["original","guitar"],"artist":{"id":"m1","name":"Jonny Greenwood"}},
			{"type":"member of band","direction":"backward","begin":"1991","ended":false,"attributes":["keyboard"],"artist":{"id":"m1","name":"Jonny Greenwood"}},
			{"type":"member of band","direction":"backward","begin":"1985","end":"1986","ended":true,"artist":{"id":"m2","name":"Former Member"}},
			{"type":"producer","direction":"backward","artist":{"id":"p1","name":"Not A Member"}}]}`,
	})
	out, err := runMB(t, "members", bandID, "--current", "--json")
	if err != nil {
		t.Fatalf("members error: %v\n%s", err, out)
	}
	var view membersView
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("decode: %v\n%s", err, out)
	}
	if len(view.Members) != 1 || view.Members[0].Name != "Jonny Greenwood" || !view.Members[0].Original || len(view.Members[0].Instruments) != 2 {
		t.Fatalf("want one merged current original member with two instruments, got %+v", view.Members)
	}
	if strings.Contains(out, "Not A Member") || strings.Contains(out, "Former Member") {
		t.Fatalf("non-member or ended member leaked into --current output:\n%s", out)
	}
}

func TestDiscographyFiltersSortsAndReportsTruncation(t *testing.T) {
	testenv.Isolate(t)
	artistID := "99999999-9999-9999-9999-999999999999"
	groups := []string{
		`{"id":"g1","title":"Later","primary-type":"Album","first-release-date":"2003-06-09"}`,
		`{"id":"g2","title":"Live Set","primary-type":"Album","secondary-types":["Live"],"first-release-date":"1995"}`,
		`{"id":"g3","title":"Earlier","primary-type":"Album","first-release-date":"1997-05-21"}`,
		`{"id":"g4","title":"Undated","primary-type":"Album"}`,
	}
	for i := len(groups); i < 100; i++ {
		groups = append(groups, `{"id":"pad","title":"Pad","primary-type":"Album","secondary-types":["Compilation"]}`)
	}
	f := newFakeMB(t, map[string]string{
		"/release-group?offset=0": `{"release-group-count":250,"release-groups":[` + strings.Join(groups, ",") + `]}`,
	})
	out, err := runMB(t, "discography", artistID, "--secondary", "none", "--max-pages", "1", "--json")
	if err != nil {
		t.Fatalf("discography error: %v\n%s", err, out)
	}
	if !f.sawQuery("/release-group", "artist="+artistID) {
		t.Fatalf("release groups were not browsed by artist: %v", f.requests)
	}
	var view discographyView
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("decode: %v\n%s", err, out)
	}
	var titles []string
	for _, r := range view.ReleaseGroups {
		titles = append(titles, r.Title)
	}
	if got := strings.Join(titles, ","); got != "Earlier,Later,Undated" {
		t.Fatalf("want secondary-free groups oldest first with undated last, got %s", got)
	}
	if view.TotalUpstream != 250 || !strings.Contains(view.Note, "scanned 100 of 250") {
		t.Fatalf("partial scan must be reported, got total=%d note=%q", view.TotalUpstream, view.Note)
	}
}
