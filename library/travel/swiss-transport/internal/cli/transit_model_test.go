// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"testing"
	"time"
)

func TestDurationMinutes(t *testing.T) {
	cases := map[string]int{"00d01:11:00": 71, "00d00:43:00": 43, "01d00:05:00": 1445}
	for in, want := range cases {
		got := durationMinutes(in)
		if got == nil || *got != want {
			t.Fatalf("durationMinutes(%q) = %v, want %d", in, got, want)
		}
	}
	if durationMinutes("") != nil {
		t.Fatal("empty duration should be nil")
	}
}

func TestFlexIntAcceptsStringAndNumber(t *testing.T) {
	var p tPrognosis
	if err := json.Unmarshal([]byte(`{"capacity1st":"-1","capacity2nd":2}`), &p); err != nil {
		t.Fatal(err)
	}
	if p.Capacity1st.ptr() != nil {
		t.Fatal("-1 capacity should read as unknown")
	}
	if v := p.Capacity2nd.ptr(); v == nil || *v != 2 {
		t.Fatalf("capacity2nd = %v, want 2", v)
	}
}

const transferFixture = `{
 "from":{"station":{"id":"1","name":"Lausanne"},"departure":"2026-12-05T10:13:00+0100"},
 "to":{"station":{"id":"3","name":"Zermatt"},"arrival":"2026-12-05T13:17:00+0100"},
 "duration":"00d03:04:00","transfers":2,"products":["IR 95","R","B"],
 "sections":[
  {"journey":{"name":"IR 95","category":"IR","number":"95"},
   "departure":{"station":{"id":"1","name":"Lausanne"},"departure":"2026-12-05T10:13:00+0100"},
   "arrival":{"station":{"id":"2","name":"Visp"},"arrival":"2026-12-05T11:50:00+0100","prognosis":{"arrival":"2026-12-05T11:58:00+0100"}}},
  {"journey":{"name":"R 41","category":"R","number":"41"},
   "departure":{"station":{"id":"2","name":"Visp"},"departure":"2026-12-05T12:00:00+0100"},
   "arrival":{"station":{"id":"4","name":"Täsch"},"arrival":"2026-12-05T12:50:00+0100"}},
  {"journey":null,"walk":{"duration":180},
   "departure":{"station":{"id":"4","name":"Täsch"}},"arrival":{"station":{"id":"5","name":"Täsch, Bahnhof"}}},
  {"journey":{"name":"B 1","category":"B","number":"0001"},
   "departure":{"station":{"id":"5","name":"Täsch, Bahnhof"},"departure":"2026-12-05T12:54:00+0100"},
   "arrival":{"station":{"id":"3","name":"Zermatt"},"arrival":"2026-12-05T13:17:00+0100"}}
 ]}`

func TestAnalyzeTransfersSlackAndRisk(t *testing.T) {
	var conn tConnection
	if err := json.Unmarshal([]byte(transferFixture), &conn); err != nil {
		t.Fatal(err)
	}
	tc := analyzeTransfers(conn, 4)
	if len(tc.Changes) != 2 {
		t.Fatalf("changes = %d, want 2", len(tc.Changes))
	}
	// Visp: real-time arrival 11:58, departure 12:00 -> 2 min slack, tight.
	if s := tc.Changes[0].SlackMin; s == nil || *s != 2 || tc.Changes[0].Status != "tight" {
		t.Fatalf("Visp change = %+v, want 2 min tight", tc.Changes[0])
	}
	// Täsch: 12:50 arrival, 3 min walk, 12:54 departure -> 1 min slack.
	if s := tc.Changes[1].SlackMin; s == nil || *s != 1 || tc.Changes[1].WalkMin != 3 {
		t.Fatalf("Täsch change = %+v, want 1 min slack after 3 min walk", tc.Changes[1])
	}
	if tc.Changes[1].ToRide != "B 1" {
		t.Fatalf("ride label = %q, want leading zeros trimmed", tc.Changes[1].ToRide)
	}
	if tc.Risk != "tight" || tc.WorstSlack == nil || *tc.WorstSlack != 1 {
		t.Fatalf("risk = %s worst = %v, want tight/1", tc.Risk, tc.WorstSlack)
	}
}

func TestSummarizeBoard(t *testing.T) {
	raw := `[
	 {"name":"IC 1","category":"IC","number":"1","to":"Genève","stop":{"departure":"2026-12-05T10:00:00+0100","delay":0}},
	 {"name":"S 3","category":"S","number":"3","to":"Aarau","stop":{"departure":"2026-12-05T10:02:00+0100","delay":7}},
	 {"name":"IR 5","category":"IR","number":"5","to":"Luzern","cancelled":true,"stop":{"departure":"2026-12-05T10:05:00+0100"}},
	 {"name":"B 2","category":"B","number":"2","to":"Wil","stop":{"departure":"2026-12-05T10:06:00+0100"}}
	]`
	var js []boardJourney
	if err := json.Unmarshal([]byte(raw), &js); err != nil {
		t.Fatal(err)
	}
	v := summarizeBoard(js, 3, 5, false)
	if v.Total != 4 || v.OnTime != 1 || v.Late != 1 || v.Cancelled != 1 || v.NoRealtime != 1 {
		t.Fatalf("counts = %+v", v)
	}
	if v.MaxDelayMin != 7 || v.MedianDelayMin != 3.5 {
		t.Fatalf("max %d median %v", v.MaxDelayMin, v.MedianDelayMin)
	}
	if len(v.Worst) != 2 || !v.Worst[0].Cancelled || v.Worst[1].Line != "S 3" {
		t.Fatalf("worst = %+v", v.Worst)
	}
	if only := summarizeBoard(js, 3, 5, true); len(only.Worst) != 1 || !only.Worst[0].Cancelled {
		t.Fatalf("cancelled-only worst = %+v", only.Worst)
	}
}

func TestFollowStateRunning(t *testing.T) {
	raw := `{"name":"IC 8","category":"IC","number":"8","to":"Brig","passList":[
	 {"station":{"name":"Bern"},"departure":"2026-12-05T10:00:00+0100"},
	 {"station":{"name":"Thun"},"arrival":"2026-12-05T10:17:00+0100","departure":"2026-12-05T10:18:00+0100","delay":2,"prognosis":{"departure":"2026-12-05T10:20:00+0100"}},
	 {"station":{"name":"Brig"},"arrival":"2026-12-05T11:00:00+0100"}]}`
	var j tJourney
	if err := json.Unmarshal([]byte(raw), &j); err != nil {
		t.Fatal(err)
	}
	now, _ := time.Parse(time.RFC3339, "2026-12-05T10:10:00+01:00")
	ft := followState(j, now)
	if ft.State != "running" || ft.LastPassed == nil || ft.LastPassed.Station != "Bern" || ft.NextStop == nil || ft.NextStop.Station != "Thun" {
		t.Fatalf("follow = %+v", ft)
	}
	if ft.NextStop.Expected != "10:20" || ft.CurrentDelay == nil || *ft.CurrentDelay != 2 || len(ft.RemainingStops) != 2 {
		t.Fatalf("follow next = %+v delay %v remaining %d", ft.NextStop, ft.CurrentDelay, len(ft.RemainingStops))
	}
}

func TestCoachMatches(t *testing.T) {
	want, err := normalizeWant("bike, 1, restaurant")
	if err != nil {
		t.Fatal(err)
	}
	c := fCoach{Type: "restaurant", Classes: []int{1, 2}, Offers: []string{"bicycle"}}
	got := coachMatches(c, want)
	if len(got) != 3 {
		t.Fatalf("matched = %v, want bicycle,1st,restaurant", got)
	}
	if _, err := normalizeWant("jacuzzi"); err == nil {
		t.Fatal("unknown --want value should fail")
	}
}

func TestPickLastOfServiceDay(t *testing.T) {
	loc := time.FixedZone("CET", 3600)
	at := func(day, h, m int) lastCandidate {
		return lastCandidate{dep: time.Date(2026, 12, day, h, m, 0, 0, loc)}
	}
	nextDay := time.Date(2026, 12, 6, 0, 0, 0, 0, loc)
	// Evening service, a 00:16 train, then the overnight pause before 03:45.
	got := pickLastOfServiceDay([]lastCandidate{at(5, 23, 4), at(6, 0, 16), at(5, 22, 34), at(6, 3, 45)}, nextDay)
	if got == nil || got.dep.Hour() != 0 || got.dep.Minute() != 16 {
		t.Fatalf("last = %v, want 00:16", got)
	}
	// A long evening gap before midnight does not end the day.
	got = pickLastOfServiceDay([]lastCandidate{at(5, 20, 0), at(5, 22, 30)}, nextDay)
	if got == nil || got.dep.Hour() != 22 {
		t.Fatalf("last = %v, want 22:30", got)
	}
	if pickLastOfServiceDay(nil, nextDay) != nil {
		t.Fatal("no candidates should give nil")
	}
}

func TestSplitTrainQuery(t *testing.T) {
	cases := []struct{ in, cat, num string }{
		{"707", "", "707"},
		{"IC 707", "IC", "707"},
		{"ir707", "IR", "707"},
		{".ojp-91-61-A.1.TA.44.j26", "", ""},
	}
	for _, c := range cases {
		cat, num := splitTrainQuery(c.in)
		if cat != c.cat || num != c.num {
			t.Fatalf("splitTrainQuery(%q) = %q,%q want %q,%q", c.in, cat, num, c.cat, c.num)
		}
	}
}

func TestScheduledMinutesMatchesShownTimes(t *testing.T) {
	got := scheduledMinutes("2026-12-05T10:22:00+0100", "2026-12-05T10:42:00+0100", "00d00:19:00")
	if got == nil || *got != 20 {
		t.Fatalf("scheduledMinutes = %v, want 20", got)
	}
	if got := scheduledMinutes("", "", "00d00:19:00"); got == nil || *got != 19 {
		t.Fatalf("fallback = %v, want 19", got)
	}
}
