// Copyright 2026 Felix Banuchi and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	testRide  = "0123456789abcdef0123456789abcdef"
	otherRide = "fedcba9876543210fedcba9876543210"
)

var testSlot = time.Date(2030, 1, 7, 11, 0, 0, 0, time.UTC)

// fakeCalendar stands in for Peloton's gateway and keeps a calendar, so a test
// sees what a caller would: the writes attempted and what is left afterwards.
type fakeCalendar struct {
	t                 *testing.T
	mu                sync.Mutex
	addDelay          time.Duration
	onAdd             func()
	items             []map[string]any
	adds, removes     int
	lists             int
	addReply          func(w http.ResponseWriter, apply func() map[string]any)
	removeReply       func(w http.ResponseWriter, apply func())
	failListsFrom     int
	hideAddedFromList bool
}

func calendarItem(id, ride string, start time.Time, minutes int) map[string]any {
	return map[string]any{"__typename": "ScheduledClass", "id": id, "scheduledStartTime": gatewayTime(start),
		"scheduledEndTime": gatewayTime(start.Add(time.Duration(minutes) * time.Minute)),
		"pelotonClass":     map[string]any{"classId": ride, "title": "Ride " + ride[:4]}}
}

func (f *fakeCalendar) reply(w http.ResponseWriter, field string, value any) {
	_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{field: value}})
}

func (f *fakeCalendar) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if got := r.Header.Get("Authorization"); got != "Bearer test-token" {
		f.t.Errorf("Authorization = %q", got)
	}
	if r.Header.Get("Cookie") != "" {
		f.t.Error("a cookie was sent to the schedule gateway")
	}
	if r.Header.Get("Peloton-Platform") != "web" {
		f.t.Error("Peloton-Platform header missing")
	}
	var body struct {
		OperationName string            `json:"operationName"`
		Variables     map[string]string `json:"variables"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		f.t.Errorf("request body: %v", err)
	}
	if body.OperationName == "AddClassToSchedule" {
		if f.onAdd != nil {
			f.onAdd()
		}
		time.Sleep(f.addDelay)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	switch body.OperationName {
	case "YourScheduleItems":
		f.lists++
		if f.failListsFrom > 0 && f.lists >= f.failListsFrom {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		items := []map[string]any{}
		for _, item := range f.items {
			// Like Peloton, return only what falls inside the requested window.
			if at, ok := item["scheduledStartTime"].(string); ok && (at < body.Variables["startTime"] || at > body.Variables["endTime"]) {
				continue
			}
			if f.hideAddedFromList && strings.HasPrefix(fmt.Sprint(item["id"]), "bmV3") {
				continue
			}
			items = append(items, item)
		}
		f.reply(w, "userScheduledItemsList", map[string]any{"__typename": "YourScheduleItemList", "yourScheduleItems": items})
	case "AddClassToSchedule":
		f.adds++
		apply := func() map[string]any {
			raw, err := base64.StdEncoding.DecodeString(body.Variables["id"])
			var id map[string]any
			if err != nil || json.Unmarshal(raw, &id) != nil || id["type"] != "on_demand" {
				f.t.Errorf("add id is not the gateway's on-demand form: %q", raw)
				return nil
			}
			start, _ := time.Parse(time.RFC3339, body.Variables["startTime"])
			item := calendarItem(fmt.Sprintf("bmV3%d=", f.adds), fmt.Sprint(id["ride_id"]), start, 30)
			f.items = append(f.items, item)
			return item
		}
		if f.addReply != nil {
			f.addReply(w, apply)
			return
		}
		f.reply(w, "addClassToSchedule", apply())
	case "RemoveClassFromSchedule":
		f.removes++
		apply := func() {
			kept := f.items[:0:0]
			for _, item := range f.items {
				if item["id"] != body.Variables["id"] {
					kept = append(kept, item)
				}
			}
			f.items = kept
		}
		if f.removeReply != nil {
			f.removeReply(w, apply)
			return
		}
		apply()
		f.reply(w, "removeClassFromSchedule", map[string]any{"__typename": "ScheduledClass", "id": body.Variables["id"]})
	default:
		f.t.Errorf("unexpected operation %q", body.OperationName)
	}
}

func startFakeCalendar(t *testing.T, items ...map[string]any) *fakeCalendar {
	t.Helper()
	f := &fakeCalendar{t: t, items: items}
	srv := httptest.NewServer(f)
	oldGateway, oldNow, oldPause := newScheduleGateway, scheduleNow, scheduleReadBackPause
	oldLockPath, oldLockWait := scheduleLockPath, scheduleLockWait
	lock := filepath.Join(t.TempDir(), "state", "add.lock")
	scheduleLockPath = func() (string, error) { return lock, nil }
	newScheduleGateway = func(*rootFlags) (*scheduleGateway, error) {
		return &scheduleGateway{url: srv.URL, token: "test-token", client: srv.Client()}, nil
	}
	scheduleNow = func() time.Time { return testSlot.Add(-7 * 24 * time.Hour) }
	scheduleReadBackPause = 0
	t.Setenv("PRINTING_PRESS_VERIFY", "")
	t.Setenv(ScheduleWritesEnvVar, "1")
	t.Cleanup(func() {
		srv.Close()
		newScheduleGateway, scheduleNow, scheduleReadBackPause = oldGateway, oldNow, oldPause
		scheduleLockPath, scheduleLockWait = oldLockPath, oldLockWait
	})
	return f
}

func runSchedule(t *testing.T, args ...string) (map[string]any, error) {
	t.Helper()
	root := RootCmd()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&bytes.Buffer{})
	root.SetArgs(append(append([]string{"schedule"}, args...), "--json"))
	if err := root.Execute(); err != nil {
		return nil, err
	}
	var got map[string]any
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out.String())
	}
	return got, nil
}

func wantField(t *testing.T, got map[string]any, key string, want any) {
	t.Helper()
	if got[key] != want {
		t.Errorf("%s = %v, want %v (full: %v)", key, got[key], want, got)
	}
}

func TestScheduleListShowsClassesAndUnknownKinds(t *testing.T) {
	startFakeCalendar(t, calendarItem("YQ==", testRide, testSlot, 30), map[string]any{"__typename": "SomethingNew"})
	got, err := runSchedule(t, "list")
	if err != nil {
		t.Fatal(err)
	}
	items := got["items"].([]any)
	if len(items) != 2 || got["count"] != float64(2) {
		t.Fatalf("got %v", got)
	}
	first := items[0].(map[string]any)
	wantField(t, first, "scheduled_id", "YQ==")
	wantField(t, first, "class_id", testRide)
	wantField(t, first, "start_time", "2030-01-07T11:00:00.000Z")
	wantField(t, items[1].(map[string]any), "kind", "SomethingNew")
}

func TestScheduleAgentOutputKeepsScheduledID(t *testing.T) {
	startFakeCalendar(t, calendarItem("YQ==", testRide, testSlot, 30))
	got, err := runSchedule(t, "list", "--agent")
	if err != nil {
		t.Fatal(err)
	}
	if raw, _ := json.Marshal(got); !strings.Contains(string(raw), `"scheduled_id":"YQ=="`) {
		t.Fatalf("--agent dropped scheduled_id: %s", raw)
	}
}

func TestScheduleAddConvertsOffsetAndConfirms(t *testing.T) {
	f := startFakeCalendar(t)
	got, err := runSchedule(t, "add", testRide, "--at", "2030-01-07T06:00:00-05:00")
	if err != nil {
		t.Fatal(err)
	}
	wantField(t, got, "status", "scheduled")
	wantField(t, got, "verified", true)
	wantField(t, got["item"].(map[string]any), "start_time", "2030-01-07T11:00:00.000Z")
	if f.adds != 1 {
		t.Errorf("adds = %d", f.adds)
	}
}

func TestScheduleAddExactDuplicate(t *testing.T) {
	f := startFakeCalendar(t, calendarItem("YQ==", testRide, testSlot, 30))
	got, err := runSchedule(t, "add", testRide, "--at", "2030-01-07T11:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	wantField(t, got, "status", "already_scheduled")
	wantField(t, got["item"].(map[string]any), "scheduled_id", "YQ==")
	if f.adds != 0 {
		t.Errorf("a duplicate was sent")
	}
	got, err = runSchedule(t, "add", testRide, "--at", "2030-01-07T11:00:00Z", "--allow-duplicate")
	if err != nil {
		t.Fatal(err)
	}
	wantField(t, got, "status", "scheduled")
	wantField(t, got["item"].(map[string]any), "scheduled_id", "bmV31=")
	if f.adds != 1 || len(f.items) != 2 {
		t.Errorf("adds = %d, items = %d", f.adds, len(f.items))
	}
}

func TestScheduleAddReportsButAllowsOverlapAndOtherTimes(t *testing.T) {
	startFakeCalendar(t,
		calendarItem("YQ==", testRide, testSlot.Add(24*time.Hour), 30),
		calendarItem("Yg==", otherRide, testSlot.Add(-15*time.Minute), 30),
		calendarItem("Yw==", otherRide, testSlot.Add(30*time.Minute), 30)) // starts as ours ends
	got, err := runSchedule(t, "add", testRide, "--at", "2030-01-07T11:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	wantField(t, got, "status", "scheduled")
	same, overlap := got["same_class_other_times"].([]any), got["overlapping"].([]any)
	if len(same) != 1 || len(overlap) != 1 {
		t.Fatalf("same = %v, overlapping = %v", same, overlap)
	}
	wantField(t, overlap[0].(map[string]any), "scheduled_id", "Yg==")
}

func TestScheduleAddUnclearReply(t *testing.T) {
	t.Run("applied", func(t *testing.T) {
		f := startFakeCalendar(t)
		f.addReply = func(w http.ResponseWriter, apply func() map[string]any) {
			apply()
			w.WriteHeader(http.StatusGatewayTimeout)
		}
		got, err := runSchedule(t, "add", testRide, "--at", "2030-01-07T11:00:00Z")
		if err != nil {
			t.Fatal(err)
		}
		wantField(t, got, "status", "scheduled")
		wantField(t, got, "verified", true)
		if f.adds != 1 {
			t.Errorf("the add was replayed: %d", f.adds)
		}
	})
	t.Run("not applied", func(t *testing.T) {
		f := startFakeCalendar(t)
		f.addReply = func(w http.ResponseWriter, _ func() map[string]any) { w.WriteHeader(http.StatusGatewayTimeout) }
		_, err := runSchedule(t, "add", testRide, "--at", "2030-01-07T11:00:00Z")
		if err == nil || !strings.Contains(err.Error(), "does not show on the calendar") || f.adds != 1 {
			t.Fatalf("err = %v, adds = %d", err, f.adds)
		}
	})
	t.Run("read back fails too", func(t *testing.T) {
		f := startFakeCalendar(t)
		f.failListsFrom = 2
		f.addReply = func(w http.ResponseWriter, _ func() map[string]any) { w.WriteHeader(http.StatusGatewayTimeout) }
		_, err := runSchedule(t, "add", testRide, "--at", "2030-01-07T11:00:00Z")
		if err == nil || !strings.Contains(err.Error(), "not known whether") {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestScheduleAddAcceptedButNotConfirmed(t *testing.T) {
	f := startFakeCalendar(t)
	f.hideAddedFromList = true
	got, err := runSchedule(t, "add", testRide, "--at", "2030-01-07T11:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	wantField(t, got, "verified", false)
	wantField(t, got["item"].(map[string]any), "scheduled_id", "bmV31=")
}

func TestScheduleAddRefusedByPeloton(t *testing.T) {
	f := startFakeCalendar(t)
	f.addReply = func(w http.ResponseWriter, _ func() map[string]any) {
		f.reply(w, "addClassToSchedule", map[string]any{"__typename": "CannotScheduleClassError", "message": "too far ahead"})
	}
	_, err := runSchedule(t, "add", testRide, "--at", "2030-01-07T11:00:00Z")
	if err == nil || !strings.Contains(err.Error(), "too far ahead") || f.lists != 1 {
		t.Fatalf("err = %v, lists = %d", err, f.lists)
	}
}

func TestScheduleAddStopsWhenCalendarCannotBeRead(t *testing.T) {
	f := startFakeCalendar(t)
	f.failListsFrom = 1
	_, err := runSchedule(t, "add", testRide, "--at", "2030-01-07T11:00:00Z")
	if err == nil || !strings.Contains(err.Error(), "nothing was added") || f.adds != 0 {
		t.Fatalf("err = %v, adds = %d", err, f.adds)
	}
}

func TestScheduleRejectsBadInput(t *testing.T) {
	f := startFakeCalendar(t)
	for _, args := range [][]string{
		{"add", "not-a-ride", "--at", "2030-01-07T11:00:00Z"},
		{"add", testRide, "--at", "2030-01-07T11:00:00"},
		{"add", testRide, "--at", "2020-01-07T11:00:00Z"},
		{"add", testRide},
		{"remove", testRide},
		{"list", "--days", "32"},
		{"list", "--data-source", "local"},
	} {
		if _, err := runSchedule(t, args...); err == nil {
			t.Errorf("%v was accepted", args)
		}
	}
	if f.lists+f.adds+f.removes != 0 {
		t.Error("bad input reached Peloton")
	}
}

func TestScheduleRemove(t *testing.T) {
	f := startFakeCalendar(t, calendarItem("YQ==", testRide, testSlot, 30), calendarItem("Yg==", otherRide, testSlot, 30))
	got, err := runSchedule(t, "remove", "YQ==")
	if err != nil {
		t.Fatal(err)
	}
	wantField(t, got, "status", "removed")
	wantField(t, got, "verified", true)
	wantField(t, got["item"].(map[string]any), "class_id", testRide)
	if len(f.items) != 1 || f.items[0]["id"] != "Yg==" {
		t.Errorf("left: %v", f.items)
	}
	got, err = runSchedule(t, "remove", "YQ==")
	if err != nil {
		t.Fatal(err)
	}
	wantField(t, got, "status", "not_scheduled")
	wantField(t, got, "verified", false)
	if f.removes != 1 {
		t.Errorf("removes = %d", f.removes)
	}
}

func TestScheduleRemoveUnclearReply(t *testing.T) {
	f := startFakeCalendar(t, calendarItem("YQ==", testRide, testSlot, 30))
	f.removeReply = func(w http.ResponseWriter, _ func()) { w.WriteHeader(http.StatusBadGateway) }
	if _, err := runSchedule(t, "remove", "YQ=="); err == nil {
		t.Fatal("an unapplied removal was reported as done")
	}
	f.removeReply = func(w http.ResponseWriter, apply func()) { apply(); w.WriteHeader(http.StatusBadGateway) }
	got, err := runSchedule(t, "remove", "YQ==")
	if err != nil {
		t.Fatal(err)
	}
	wantField(t, got, "status", "removed")
}

func TestScheduleWritesAreOffByDefaultAndDryRunSendsNothing(t *testing.T) {
	f := startFakeCalendar(t, calendarItem("YQ==", testRide, testSlot, 30))
	got, err := runSchedule(t, "add", testRide, "--at", "2030-01-07T11:00:00Z", "--dry-run")
	if err != nil {
		t.Fatal(err)
	}
	wantField(t, got, "status", "dry_run")
	for _, value := range []string{"", "0", "false", "${user_config.writes}"} {
		t.Setenv(ScheduleWritesEnvVar, value)
		for _, args := range [][]string{{"add", otherRide, "--at", "2030-01-07T11:00:00Z"}, {"remove", "YQ=="}} {
			if _, err := runSchedule(t, args...); err == nil || !strings.Contains(err.Error(), ScheduleWritesEnvVar) {
				t.Errorf("%q %v: err = %v", value, args, err)
			}
		}
	}
	if f.lists+f.adds+f.removes != 0 {
		t.Error("a disabled or dry-run write reached Peloton")
	}
	if _, err := runSchedule(t, "list"); err != nil {
		t.Errorf("list must work with writes off: %v", err)
	}
}

// The app shows today plus 13 days. The test clock is 2029-12-31 11:00 UTC, so
// January 13 is the last visible day and the caller's offset decides the edge.
func TestScheduleAddNotesStartsTheAppMayNotShow(t *testing.T) {
	for at, want := range map[string]bool{
		"2030-01-13T23:30:00Z":      false,
		"2030-01-14T00:00:00Z":      true,
		"2030-01-13T23:30:00-05:00": false, // already January 14 in UTC
		"2030-01-14T00:00:00-05:00": true,
	} {
		startFakeCalendar(t)
		got, err := runSchedule(t, "add", testRide, "--at", at)
		if err != nil {
			t.Fatal(err)
		}
		wantField(t, got, "status", "scheduled")
		notes, _ := json.Marshal(got["notes"])
		if has := strings.Contains(string(notes), "may not show it yet"); has != want {
			t.Errorf("%s: note shown = %v, want %v (%s)", at, has, want, notes)
		}
	}
}

func TestScheduleAddExplainsOnlyDistantRefusals(t *testing.T) {
	for at, want := range map[string]bool{"2030-01-07T11:00:00Z": false, "2030-03-01T11:00:00Z": true} {
		f := startFakeCalendar(t)
		f.addReply = func(w http.ResponseWriter, _ func() map[string]any) {
			f.reply(w, "addClassToSchedule", map[string]any{"__typename": "CannotScheduleClassError", "message": "Cannot schedule an ineligible class type"})
		}
		_, err := runSchedule(t, "add", testRide, "--at", at)
		if err == nil || !strings.Contains(err.Error(), "ineligible class type") {
			t.Fatalf("%s: err = %v", at, err)
		}
		if has := strings.Contains(err.Error(), "too far ahead"); has != want {
			t.Errorf("%s: explained = %v, want %v: %v", at, has, want, err)
		}
		if ExitCode(err) != 5 {
			t.Errorf("%s: exit code = %d, want 5", at, ExitCode(err))
		}
	}
}

// A retry that starts while the first add is still in flight must find the
// first one's class instead of booking a second.
func TestScheduleSimultaneousAddsBookOnce(t *testing.T) {
	f := startFakeCalendar(t)
	f.addDelay = 100 * time.Millisecond
	statuses := make(chan string, 4)
	for i := 0; i < cap(statuses); i++ {
		go func() {
			g, _ := newScheduleGateway(nil)
			r, err := addToSchedule(t.Context(), g, testRide, testSlot, false)
			if err != nil {
				statuses <- err.Error()
				return
			}
			statuses <- r.Status
		}()
	}
	counts := map[string]int{}
	for i := 0; i < cap(statuses); i++ {
		counts[<-statuses]++
	}
	if f.adds != 1 || counts["scheduled"] != 1 || counts["already_scheduled"] != 3 {
		t.Fatalf("adds = %d, statuses = %v", f.adds, counts)
	}
}

func TestScheduleAddGivesUpWhenAnotherAddHoldsTheLock(t *testing.T) {
	f := startFakeCalendar(t)
	release, err := lockScheduleAdds(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	scheduleLockWait = 10 * time.Millisecond
	if _, err := runSchedule(t, "add", testRide, "--at", "2030-01-07T11:00:00Z"); err == nil || !strings.Contains(err.Error(), "nothing was added") {
		t.Fatalf("err = %v", err)
	}
	if f.lists+f.adds != 0 {
		t.Error("Peloton was contacted without the lock")
	}
	release()
	if _, err := runSchedule(t, "add", testRide, "--at", "2030-01-07T11:00:00Z"); err != nil {
		t.Fatalf("after release: %v", err)
	}
}

func TestScheduleRemoveOnlyClaimsTheDatesItChecked(t *testing.T) {
	f := startFakeCalendar(t, calendarItem("YQ==", testRide, testSlot.Add(60*24*time.Hour), 30))
	got, err := runSchedule(t, "remove", "YQ==")
	if err != nil {
		t.Fatal(err)
	}
	wantField(t, got, "status", "not_scheduled")
	wantField(t, got, "verified", false)
	if f.removes != 0 || len(f.items) != 1 {
		t.Fatalf("removes = %d, items = %v", f.removes, f.items)
	}
	got, err = runSchedule(t, "remove", "YQ==", "--from", "2030-03-01T00:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	wantField(t, got, "status", "removed")
	wantField(t, got, "verified", true)
	if len(f.items) != 0 {
		t.Fatalf("still on the calendar: %v", f.items)
	}
}

// A caller that gives up mid-write must not stop the write being confirmed, and
// one that gives up earlier must not cause a write.
func TestScheduleAddAfterCancellation(t *testing.T) {
	f := startFakeCalendar(t)
	g, _ := newScheduleGateway(nil)
	ctx, cancel := context.WithCancel(t.Context())
	f.addDelay, f.onAdd = 50*time.Millisecond, cancel
	got, err := addToSchedule(ctx, g, testRide, testSlot, false)
	if err != nil || got.Status != "scheduled" || !got.Verified {
		t.Fatalf("canceled during the write: %+v, %v", got, err)
	}
	if _, err := addToSchedule(ctx, g, otherRide, testSlot, false); err == nil {
		t.Fatal("a caller that had already canceled got no error")
	}
	if _, err := startWrite(ctx); err == nil {
		t.Fatal("startWrite let a canceled caller write")
	}
	if f.adds != 1 {
		t.Fatalf("adds = %d, want 1", f.adds)
	}
}
