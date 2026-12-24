// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"testing"
	"time"
)

func TestParseStatusRef(t *testing.T) {
	cases := []struct {
		in, id, host string
		wantErr      bool
	}{
		{"117424335791768954", "117424335791768954", "", false},
		{"https://mastodon.social/@Gargron/117424335791768954", "117424335791768954", "mastodon.social", false},
		{"https://fosstodon.org/@someone@mastodon.social/123", "123", "fosstodon.org", false},
		{"https://mastodon.social/users/Gargron/statuses/42", "42", "mastodon.social", false},
		{"abc", "", "", true},
		{"https://mastodon.social/about", "", "", true},
	}
	for _, c := range cases {
		id, host, err := parseStatusRef(c.in)
		if (err != nil) != c.wantErr || id != c.id || host != c.host {
			t.Errorf("parseStatusRef(%q) = %q,%q,%v; want %q,%q,err=%v", c.in, id, host, err, c.id, c.host, c.wantErr)
		}
	}
}

func TestNormalizeInstance(t *testing.T) {
	if got, err := normalizeInstance("Fosstodon.org/"); err != nil || got != "https://fosstodon.org" {
		t.Fatalf("normalizeInstance = %q, %v", got, err)
	}
	if _, err := normalizeInstance("http://example.org"); err == nil {
		t.Fatal("expected http to be rejected")
	}
}

func TestStripHTML(t *testing.T) {
	got := stripHTML(`<p>Hello &amp; <a href="x">world</a></p><p>two</p>`)
	if got != "Hello & world\ntwo" {
		t.Fatalf("stripHTML = %q", got)
	}
}

func TestNextLinkURL(t *testing.T) {
	h := `<https://mastodon.social/api/v1/statuses/1/favourited_by?limit=80&max_id=999>; rel="next", <https://mastodon.social/api/v1/statuses/1/favourited_by?since_id=5>; rel="prev"`
	if got := nextLinkURL(h, "https://mastodon.social"); got != "https://mastodon.social/api/v1/statuses/1/favourited_by?limit=80&max_id=999" {
		t.Fatalf("nextLinkURL = %q", got)
	}
	if got := nextLinkURL(h, "https://fosstodon.org"); got != "" {
		t.Fatalf("cross-host next link must be ignored, got %q", got)
	}
	if got := nextLinkURL("", "https://mastodon.social"); got != "" {
		t.Fatalf("empty header = %q", got)
	}
}

func TestBuildThread(t *testing.T) {
	anc := []mStatus{{ID: "1", Account: mAccount{Acct: "a"}}}
	focus := mStatus{ID: "2", InReplyToID: "1", Account: mAccount{Acct: "b"}}
	desc := []mStatus{{ID: "3", InReplyToID: "2"}, {ID: "4", InReplyToID: "1"}}
	nodes := buildThread(anc, focus, desc)
	want := []struct {
		id    string
		depth int
	}{{"1", 0}, {"2", 1}, {"3", 2}, {"4", 1}}
	if len(nodes) != len(want) {
		t.Fatalf("got %d nodes", len(nodes))
	}
	for i, w := range want {
		if nodes[i].ID != w.id || nodes[i].Depth != w.depth {
			t.Errorf("node %d = %s/%d, want %s/%d", i, nodes[i].ID, nodes[i].Depth, w.id, w.depth)
		}
	}
	if !nodes[1].Focus {
		t.Error("focus not marked")
	}
}

func TestMergeTrends(t *testing.T) {
	per := map[string][]trendItem{
		"a": {{key: "x"}, {key: "y"}},
		"b": {{key: "y"}, {key: "z"}},
	}
	rows := mergeTrends(per, []string{"a", "b"})
	if len(rows) != 3 || rows[0].Key != "y" || !rows[0].Shared || rows[0].BestRank != 1 {
		t.Fatalf("unexpected merge: %+v", rows)
	}
	for _, r := range rows[1:] {
		if r.Shared || r.OnlyOnHost == "" {
			t.Errorf("row %s should be unique to one host", r.Key)
		}
	}
}

func TestComputePulse(t *testing.T) {
	hist := []mTagHistory{{Day: "1700172800", Uses: "30", Accounts: "10"}, {Day: "1700086400", Uses: "20", Accounts: "8"}, {Day: "1700000000", Uses: "10", Accounts: "5"}}
	r := computePulse("go", "h", hist)
	if r.TotalUses != 60 || r.TotalAccounts != 23 || r.Today != 30 || r.Slope != 10 || r.PeakUses != 30 || r.DailyMean != 20 {
		t.Fatalf("unexpected pulse: %+v", r)
	}
	if r.PeakDay != time.Unix(1700172800, 0).UTC().Format("2006-01-02") {
		t.Fatalf("peak day = %s", r.PeakDay)
	}
}

func TestDigestStatuses(t *testing.T) {
	now := time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC)
	acct := mAccount{Acct: "u", CreatedAt: "2026-01-01T00:00:00Z"}
	sts := []mStatus{
		{CreatedAt: "2026-01-09T00:00:00Z", Tags: []mTagRef{{Name: "Go"}}, Language: "en", SpoilerText: "cw"},
		{CreatedAt: "2026-01-08T00:00:00Z", InReplyToID: "9", Language: "en"},
		{CreatedAt: "2026-01-07T00:00:00Z", Reblog: &mStatus{}},
	}
	d := digestStatuses(acct, sts, now)
	if d.Original != 1 || d.Replies != 1 || d.Boosts != 1 || d.ContentWarnings != 1 || d.AccountAgeDays != 9 || d.PostsPerDay != 1.5 {
		t.Fatalf("unexpected digest: %+v", d)
	}
	if len(d.TopTags) != 1 || d.TopTags[0].Key != "go" {
		t.Fatalf("top tags = %+v", d.TopTags)
	}
}

func TestSummarizeSpreadAndCooccur(t *testing.T) {
	inst, amps := summarizeSpread("mastodon.social",
		[]mAccount{{Acct: "a", FollowersCount: 5}, {Acct: "b@fosstodon.org", FollowersCount: 9}},
		[]mAccount{{Acct: "a", FollowersCount: 5}})
	if len(inst) != 2 || inst[0].Instance != "fosstodon.org" && inst[0].Accounts != 1 {
		t.Fatalf("instances = %+v", inst)
	}
	if amps[0].Acct != "b@fosstodon.org" {
		t.Fatalf("amplifiers = %+v", amps)
	}
	for _, i := range inst {
		if i.Instance == "mastodon.social" && (i.Accounts != 1 || i.Boosts != 1 || i.Favourites != 1) {
			t.Fatalf("mastodon.social = %+v", i)
		}
	}
	rep := cooccur("#Go", []mStatus{
		{URI: "u1", Tags: []mTagRef{{Name: "go"}, {Name: "rust"}}, Account: mAccount{Acct: "x@h.org"}},
		{URI: "u1", Tags: []mTagRef{{Name: "go"}}},
		{URI: "u2", Tags: []mTagRef{{Name: "python"}}},
	}, 5)
	if rep.MatchedStatuses != 1 || len(rep.RelatedTags) != 1 || rep.RelatedTags[0].Key != "rust" || rep.TopInstances[0].Key != "h.org" {
		t.Fatalf("cooccur = %+v", rep)
	}
}

func TestSecurityGuards(t *testing.T) {
	for _, h := range []string{"localhost", "127.0.0.1", "10.0.0.5", "[::1]", "169.254.169.254"} {
		if _, err := normalizeInstance(h); err == nil {
			t.Errorf("normalizeInstance(%q) should be rejected", h)
		}
	}
	if got := stripHTML("a&#27;[31mb"); got != "a[31mb" {
		t.Errorf("control chars not stripped: %q", got)
	}
	if _, _, err := parseStatusRef("http://mastodon.social/@a/1"); err == nil {
		t.Error("http status URL should be rejected")
	}
	if _, err := requireInstances([]string{"a.org", "A.org"}); err == nil {
		t.Error("duplicate instances should not satisfy the two-instance minimum")
	}
}
