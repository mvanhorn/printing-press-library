// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"reflect"
	"testing"
)

func TestClassifyIdentifier(t *testing.T) {
	cases := []struct {
		in, kind, norm string
	}{
		{"a74b1b7f-71a5-4011-9441-d0b5e4122711", "mbid", "a74b1b7f-71a5-4011-9441-d0b5e4122711"},
		{"A74B1B7F-71A5-4011-9441-D0B5E4122711", "mbid", "a74b1b7f-71a5-4011-9441-d0b5e4122711"},
		{"GBAYE9701376", "isrc", "GBAYE9701376"},
		{"gb-aye-97-01376", "isrc", "GBAYE9701376"},
		{"T-010.257.771-8", "iswc", "T-010.257.771-8"},
		{"T0102577718", "iswc", "T-010.257.771-8"},
		{"3xTotO45b24DM2BjEPnoMVN7crI-", "discid", "3xTotO45b24DM2BjEPnoMVN7crI-"},
		{"https://open.spotify.com/artist/4Z8W4fKeB5YxbusRsdQVPb?si=abc", "url", "https://open.spotify.com/artist/4Z8W4fKeB5YxbusRsdQVPb"},
		{"https://radiohead.com/", "url", "https://radiohead.com/"},
		{"radiohead", "unknown", "radiohead"},
	}
	for _, tc := range cases {
		kind, norm := classifyIdentifier(tc.in)
		if kind != tc.kind || norm != tc.norm {
			t.Errorf("classifyIdentifier(%q) = (%q, %q), want (%q, %q)", tc.in, kind, norm, tc.kind, tc.norm)
		}
	}
}

func TestParseDurationAndFormatLength(t *testing.T) {
	durations := map[string]float64{"6:23": 383, "383": 383, "383s": 383, "1:02:03": 3723, "": 0}
	for in, want := range durations {
		got, err := parseDuration(in)
		if err != nil || got != want {
			t.Errorf("parseDuration(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	if _, err := parseDuration("six minutes"); err == nil {
		t.Error("parseDuration accepted garbage")
	}
	lengths := map[float64]string{383493: "6:23", 59500: "1:00", 0: "", 5000: "0:05"}
	for in, want := range lengths {
		if got := formatLength(in); got != want {
			t.Errorf("formatLength(%v) = %q, want %q", in, got, want)
		}
	}
}

func TestExternalService(t *testing.T) {
	cases := []struct{ url, service, id string }{
		{"https://www.wikidata.org/wiki/Q44190", "wikidata", "Q44190"},
		{"https://www.discogs.com/artist/3840", "discogs", "3840"},
		{"https://open.spotify.com/artist/4Z8W4fKeB5YxbusRsdQVPb", "spotify", "4Z8W4fKeB5YxbusRsdQVPb"},
		{"https://music.apple.com/gb/artist/657515", "apple_music", "657515"},
		{"https://radiohead.bandcamp.com/", "bandcamp", ""},
		{"https://example.org/x", "", ""},
	}
	for _, tc := range cases {
		s, id := externalService(tc.url)
		if s != tc.service || id != tc.id {
			t.Errorf("externalService(%q) = (%q, %q), want (%q, %q)", tc.url, s, id, tc.service, tc.id)
		}
	}
}

func TestRankRecording(t *testing.T) {
	exact, d := rankRecording(100, 383000, 383, true, 120)
	if d == nil || *d != 0 {
		t.Fatalf("expected zero delta, got %v", d)
	}
	off, _ := rankRecording(100, 420000, 383, true, 120)
	if off >= exact {
		t.Errorf("a 37s mismatch should rank below an exact match: %v >= %v", off, exact)
	}
	oneOff, _ := rankRecording(100, 383000, 383, false, 1)
	if oneOff >= exact {
		t.Errorf("a single unofficial release should rank below a widely released take: %v >= %v", oneOff, exact)
	}
	noLen, delta := rankRecording(100, 0, 383, false, 0)
	if delta != nil || noLen != 70 {
		t.Errorf("missing length with a target should cost 30 points, got %v (delta %v)", noLen, delta)
	}
}

func TestMergeMember(t *testing.T) {
	rows := mergeMember(nil, memberRow{ID: "a", Name: "A", Instruments: []string{"guitar"}, Begin: "1990", End: "1995", Current: false})
	rows = mergeMember(rows, memberRow{ID: "a", Name: "A", Instruments: []string{"vocals", "guitar"}, Begin: "1985", Current: true})
	rows = mergeMember(rows, memberRow{ID: "b", Name: "B", Instruments: []string{"drums"}, Begin: "1991", End: "1993"})
	if len(rows) != 2 {
		t.Fatalf("expected 2 merged members, got %d", len(rows))
	}
	want := memberRow{ID: "a", Name: "A", Instruments: []string{"guitar", "vocals"}, Begin: "1985", Current: true}
	if !reflect.DeepEqual(rows[0], want) {
		t.Errorf("merged row = %+v, want %+v", rows[0], want)
	}
	if rows[1].Current || rows[1].End != "1993" {
		t.Errorf("ended member should stay ended: %+v", rows[1])
	}
}

func TestSplitArtistTitleAndToggleWWW(t *testing.T) {
	if a, ti, ok := splitArtistTitle("Radiohead - OK Computer"); !ok || a != "Radiohead" || ti != "OK Computer" {
		t.Errorf("split = %q %q %v", a, ti, ok)
	}
	if _, _, ok := splitArtistTitle("OK Computer"); ok {
		t.Error("split without separator should report ok=false")
	}
	if got := toggleWWW("https://www.radiohead.com/"); got != "https://radiohead.com/" {
		t.Errorf("toggleWWW strip = %q", got)
	}
	if got := toggleWWW("https://radiohead.com/"); got != "https://www.radiohead.com/" {
		t.Errorf("toggleWWW add = %q", got)
	}
	if !isMBID("a74b1b7f-71a5-4011-9441-d0b5e4122711") || isMBID("radiohead") {
		t.Error("isMBID misclassified")
	}
	if got := luceneEscape(`say "hi"`); got != `say \"hi\"` {
		t.Errorf("luceneEscape = %q", got)
	}
}

func TestBetterRelease(t *testing.T) {
	album := mbObject{"status": "Official", "date": "1997-05-21", "release-group": map[string]any{"primary-type": "Album"}}
	comp := mbObject{"status": "Official", "date": "1997", "release-group": map[string]any{"primary-type": "Album", "secondary-types": []any{"Compilation"}}}
	bootleg := mbObject{"status": "Bootleg", "date": "1990", "release-group": map[string]any{"primary-type": "Album"}}
	yearOnly := mbObject{"status": "Official", "date": "1997", "release-group": map[string]any{"primary-type": "Album"}}
	if !betterRelease(album, comp) || betterRelease(comp, album) {
		t.Error("studio album should beat a same-year compilation")
	}
	if !betterRelease(album, bootleg) {
		t.Error("official should beat bootleg")
	}
	if !betterRelease(album, yearOnly) {
		t.Error("a full date should beat a year-only date in the same year")
	}
}

func TestParseDurationRejectsBadValues(t *testing.T) {
	for _, in := range []string{"-5", "NaN", "Inf", "1:-3"} {
		if _, err := parseDuration(in); err == nil {
			t.Errorf("parseDuration(%q) should fail", in)
		}
	}
}

func TestYouTubeIDs(t *testing.T) {
	cases := map[string]string{
		"https://www.youtube.com/watch?v=abc123":                   "abc123",
		"https://youtu.be/xyz789":                                  "xyz789",
		"https://www.youtube.com/shorts/sh0rt":                     "sh0rt",
		"https://www.youtube.com/channel/UCc4K7bAqpdBP8jh1j9XZAww": "UCc4K7bAqpdBP8jh1j9XZAww",
		"https://www.youtube.com/watch":                            "",
	}
	for in, want := range cases {
		if s, id := externalService(in); s != "youtube" || id != want {
			t.Errorf("externalService(%q) = (%q, %q), want (youtube, %q)", in, s, id, want)
		}
	}
}

func TestRelationTarget(t *testing.T) {
	rg := map[string]any{"id": "rg1"}
	if got := relationTarget(mbObject{"target-type": "release_group", "release_group": rg}); str(got, "id") != "rg1" {
		t.Errorf("underscore key not read: %v", got)
	}
	if got := relationTarget(mbObject{"target-type": "release_group", "release-group": rg}); str(got, "id") != "rg1" {
		t.Errorf("hyphen key not read: %v", got)
	}
}

func TestEarlierDate(t *testing.T) {
	if !earlierDate("1997-05-21", "1997") || earlierDate("1997", "1997-05-21") {
		t.Error("full date should beat a same-year bare year")
	}
	if !earlierDate("1996", "1997-01-01") || !earlierDate("2000", "") {
		t.Error("earlier year first, empty last")
	}
}

func TestSyncScope(t *testing.T) {
	if err := mbCheckSyncScope([]string{"genre"}, &syncUserParams{}); err != nil {
		t.Errorf("genre needs no scope: %v", err)
	}
	if err := mbCheckSyncScope([]string{"artist"}, &syncUserParams{}); err == nil {
		t.Error("unscoped artist sync should be refused")
	}
	p := &syncUserParams{perResource: map[string]map[string]string{"artist": {"query": "radiohead"}}}
	if err := mbCheckSyncScope([]string{"artist"}, p); err != nil {
		t.Errorf("artist with query should pass: %v", err)
	}
	p = &syncUserParams{perResource: map[string]map[string]string{"artist": {"limit": "50"}}}
	if err := mbCheckSyncScope([]string{"artist"}, p); err == nil {
		t.Error("paging keys are not a scope")
	}
}

func TestEarlierDateComparesPartsInOrder(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"1997-01", "1997-12-01", true},
		{"1997-12-01", "1997-01", false},
		{"1997-05-21", "1997", true},
		{"1997", "1997-05-21", false},
		{"1997-05", "1997-05-21", false},
		{"1997-05-21", "1997-05", true},
		{"1997-05-02", "1997-05-21", true},
		{"1996-12", "1997", true},
		{"1997", "", true},
		{"", "1997", false},
		{"1997-05-21", "1997-05-21", false},
	}
	for _, tc := range cases {
		if got := earlierDate(tc.a, tc.b); got != tc.want {
			t.Errorf("earlierDate(%q, %q) = %v, want %v", tc.a, tc.b, got, tc.want)
		}
	}
	jan := mbObject{"status": "Official", "date": "1997-01", "release-group": map[string]any{"primary-type": "Album"}}
	dec := mbObject{"status": "Official", "date": "1997-12-01", "release-group": map[string]any{"primary-type": "Album"}}
	if !betterRelease(jan, dec) || betterRelease(dec, jan) {
		t.Error("betterRelease should prefer the January edition over December")
	}
}
