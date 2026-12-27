// Copyright 2026 praburajasekaran and contributors. Licensed under Apache-2.0. See LICENSE.

package meetup

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestIsLikelyOnline(t *testing.T) {
	cases := []struct {
		name string
		ev   Event
		want bool
	}{
		{
			name: "real physical event",
			ev: Event{
				Title:     "Founders Connect - Third Edition",
				EventType: "PHYSICAL",
				Venue:     &Venue{Name: "Makers Tribe", City: "Chennai"},
			},
			want: false,
		},
		{
			name: "tagged online",
			ev: Event{
				Title:     "AI Builder Roundtable",
				EventType: "ONLINE",
			},
			want: true,
		},
		{
			name: "fake physical with online in title",
			ev: Event{
				Title:     "Primewise Founders Club - Chennai (Online)",
				EventType: "PHYSICAL",
			},
			want: true,
		},
		{
			name: "fake physical with zoom venue",
			ev: Event{
				Title:     "Startup Pitch Night",
				EventType: "PHYSICAL",
				Venue:     &Venue{Name: "https://zoom.us/j/12345"},
			},
			want: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsLikelyOnline(tc.ev); got != tc.want {
				t.Fatalf("IsLikelyOnline() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestMatchesExclude(t *testing.T) {
	ev := Event{
		Title: "Chennaipy Python Workshop",
		Group: &Group{Name: "Chennai Python Group"},
	}
	if !MatchesExclude(ev, []string{"kubernetes", "python"}) {
		t.Fatal("expected python exclude to match")
	}
	if MatchesExclude(ev, []string{"kubernetes", "women-only"}) {
		t.Fatal("expected non-matching excludes to return false")
	}
}

func TestMatchesQueryStrictAndCategories(t *testing.T) {
	founders := Event{
		Title: "Founders Connect - Third Edition",
		Group: &Group{
			Name:          "Makers Tribe",
			TopicCategory: &TopicCategory{ID: "405", Name: "Career & Business", URLKey: "career-business"},
		},
	}
	poker := Event{
		Title: "Texas Holdem",
		Group: &Group{
			Name:          "Chennai Poker House Game",
			TopicCategory: &TopicCategory{ID: "535", Name: "Games", URLKey: "games"},
		},
	}

	if !MatchesQueryStrict(founders, "founders") {
		t.Fatal("expected founders event to match strict query")
	}
	if MatchesQueryStrict(poker, "founders") {
		t.Fatal("expected poker backfill event to fail strict query")
	}
	if !MatchesCategories(founders, []string{"Career & Business", "Technology"}) {
		t.Fatal("expected Career & Business category to match")
	}
	if MatchesCategories(poker, []string{"Career & Business", "Technology"}) {
		t.Fatal("expected Games category not to match Career & Business")
	}
}

func TestEventStoreSyncAndWatch(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "meetup.db")
	st, err := OpenEventStore(dbPath)
	if err != nil {
		t.Fatalf("OpenEventStore: %v", err)
	}
	defer st.Close()

	ctx := context.Background()
	ev1 := Event{
		ID:        "317929582",
		Title:     "Founders Connect - Third Edition",
		DateTime:  "2027-01-08T18:30:00+05:30",
		EndTime:   "2027-01-08T20:00:00+05:30",
		EventURL:  "https://www.meetup.com/makers-tribe/events/317929582/",
		EventType: "PHYSICAL",
		Status:    "ACTIVE",
		Venue:     &Venue{Name: "Makers Tribe", City: "Chennai"},
		Group:     &Group{ID: "31607356", Name: "Makers Tribe", URLName: "makers-tribe"},
	}

	sum1, err := st.UpsertEvents(ctx, []Event{ev1}, "Chennai", "founders")
	if err != nil {
		t.Fatalf("first UpsertEvents: %v", err)
	}
	if sum1.NewCount != 1 || sum1.RescheduledCount != 0 {
		t.Fatalf("unexpected first sync summary: %+v", sum1)
	}

	// Second sync reschedules ev1 and adds ev2
	ev1Moved := ev1
	ev1Moved.DateTime = "2027-01-09T18:30:00+05:30"
	ev2 := Event{
		ID:        "317930265",
		Title:     "Freelancers Get Together",
		DateTime:  "2027-01-09T18:00:00+05:30",
		EventURL:  "https://www.meetup.com/makers-tribe/events/317930265/",
		EventType: "PHYSICAL",
		Status:    "ACTIVE",
		Venue:     &Venue{Name: "Takaro Turf", City: "Chennai"},
	}

	sum2, err := st.UpsertEvents(ctx, []Event{ev1Moved, ev2}, "Chennai", "founders")
	if err != nil {
		t.Fatalf("second UpsertEvents: %v", err)
	}
	if sum2.NewCount != 1 || sum2.RescheduledCount != 1 {
		t.Fatalf("unexpected second sync summary: %+v", sum2)
	}

	rep, err := st.Watch(ctx)
	if err != nil {
		t.Fatalf("Watch: %v", err)
	}
	if len(rep.NewEvents) != 1 || rep.NewEvents[0].ID != "317930265" {
		t.Fatalf("unexpected Watch new events: %+v", rep.NewEvents)
	}
	if len(rep.Rescheduled) != 1 || rep.Rescheduled[0].ID != "317929582" {
		t.Fatalf("unexpected Watch rescheduled events: %+v", rep.Rescheduled)
	}

	// Third sync with unchanged time B must clear prev_date_time so Watch does not repeat A -> B.
	sum3, err := st.UpsertEvents(ctx, []Event{ev1Moved, ev2}, "Chennai", "founders")
	if err != nil {
		t.Fatalf("third UpsertEvents: %v", err)
	}
	if sum3.NewCount != 0 || sum3.RescheduledCount != 0 {
		t.Fatalf("unexpected third sync summary: %+v", sum3)
	}
	rep3, err := st.Watch(ctx)
	if err != nil {
		t.Fatalf("Watch after unchanged sync: %v", err)
	}
	if len(rep3.Rescheduled) != 0 {
		t.Fatalf("expected 0 rescheduled events after unchanged sync, got %+v", rep3.Rescheduled)
	}
}

func TestDoGraphQLErrorAndNullData(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":null,"errors":[{"message":"service unavailable"}]}`))
	}))
	defer srv.Close()

	c := NewClient()
	c.Endpoint = srv.URL
	var out map[string]any
	err := c.doGraphQL(context.Background(), "query { event(id: \"1\") { id } }", nil, &out)
	if err == nil || !strings.Contains(err.Error(), "service unavailable") {
		t.Fatalf("expected graphql error for null data + errors, got %v", err)
	}
}

func TestSortEventsByTimeCrossTimezone(t *testing.T) {
	events := []Event{
		{ID: "utc", DateTime: "2027-01-09T09:00:00Z"},
		{ID: "ist", DateTime: "2027-01-09T10:00:00+05:30"}, // 04:30Z — earlier than 09:00Z
	}
	SortEventsByTime(events)
	if events[0].ID != "ist" || events[1].ID != "utc" {
		t.Fatalf("expected IST instant before UTC instant, got %+v", events)
	}
}

func TestDefaultDBPathRespectsDataDir(t *testing.T) {
	tmp := filepath.Join(t.TempDir(), "nested-data")
	t.Setenv("MEETUP_DATA_DIR", tmp)
	p, err := DefaultDBPath()
	if err != nil {
		t.Fatalf("DefaultDBPath: %v", err)
	}
	want := filepath.Join(tmp, "data-meetup.db")
	if p != want {
		t.Fatalf("DefaultDBPath() = %q, want %q", p, want)
	}
	if _, err := os.Stat(tmp); !os.IsNotExist(err) {
		t.Fatalf("DefaultDBPath must not create directory on disk, stat err = %v", err)
	}
}

func TestFormatICSMultiByteUTF8Truncation(t *testing.T) {
	// 399 ASCII bytes followed by multi-byte 'é' (2 bytes) and '₹' (3 bytes) + extra runes > 400
	desc := strings.Repeat("a", 399) + "é₹" + strings.Repeat("b", 20)
	ics := FormatICS([]Event{
		{
			ID:          "utf8-test",
			Title:       "UTF-8 Truncation Check",
			Description: desc,
			DateTime:    "2027-01-08T18:30:00+05:30",
		},
	}, "Cal")
	if !utf8.ValidString(ics) {
		t.Fatal("FormatICS produced invalid UTF-8 when truncating multi-byte runes")
	}
	if !strings.Contains(ics, "é...") {
		t.Fatalf("expected truncation at 400th rune ('é...'), got:\n%s", ics)
	}
}

func TestFormatICS(t *testing.T) {
	ics := FormatICS([]Event{
		{
			ID:        "317929582",
			Title:     "Founders Connect, Edition 3",
			DateTime:  "2027-01-08T18:30:00+05:30",
			EndTime:   "2027-01-08T20:00:00+05:30",
			EventURL:  "https://www.meetup.com/makers-tribe/events/317929582/",
			EventType: "PHYSICAL",
			Venue:     &Venue{Name: "Makers Tribe", City: "Chennai"},
		},
	}, "Chennai Meetups")

	for _, want := range []string{
		"BEGIN:VCALENDAR",
		"UID:meetup-317929582@meetup-pp-cli",
		"SUMMARY:Founders Connect\\, Edition 3",
		"LOCATION:Makers Tribe\\, Chennai",
		"END:VCALENDAR",
	} {
		if !strings.Contains(ics, want) {
			t.Fatalf("ICS missing %q:\n%s", want, ics)
		}
	}
}
