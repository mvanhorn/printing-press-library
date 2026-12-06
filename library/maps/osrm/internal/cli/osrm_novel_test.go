// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/maps/osrm/internal/cliutil/testenv"
)

func osrmF(v float64) *float64 { return &v }

func TestParseOSRMCoord(t *testing.T) {
	cases := []struct {
		in  string
		ok  bool
		lon float64
		lat float64
	}{
		{"13.388860,52.517037", true, 13.38886, 52.517037},
		{" -122.67 , 45.52 ", true, -122.67, 45.52},
		{"52.5,200", false, 0, 0},
		{"190,10", false, 0, 0},
		{"13.3", false, 0, 0},
		{"abc,1", false, 0, 0},
	}
	for _, tc := range cases {
		c, err := parseOSRMCoord(tc.in)
		if tc.ok != (err == nil) {
			t.Fatalf("parseOSRMCoord(%q) err=%v, want ok=%v", tc.in, err, tc.ok)
		}
		if tc.ok && (c.Lon != tc.lon || c.Lat != tc.lat) {
			t.Fatalf("parseOSRMCoord(%q) = %v,%v", tc.in, c.Lon, c.Lat)
		}
	}
	list, err := parseOSRMCoords([]string{"1,2;3,4", "5,6"})
	if err != nil || len(list) != 3 || osrmCoordList(list) != "1,2;3,4;5,6" {
		t.Fatalf("parseOSRMCoords = %v %v", list, err)
	}
}

func TestHumanFormats(t *testing.T) {
	if got := humanDuration(3725); got != "1h 2m" {
		t.Fatalf("humanDuration(3725) = %q", got)
	}
	if got := humanDuration(75); got != "1m 15s" {
		t.Fatalf("humanDuration(75) = %q", got)
	}
	if got := humanDistance(850); got != "850 m" {
		t.Fatalf("humanDistance(850) = %q", got)
	}
	if got := humanDistance(12400); got != "12.4 km" {
		t.Fatalf("humanDistance(12400) = %q", got)
	}
	if got := cleanRemoteText("Main\x1b[31m St‮"); got != "Main[31m St" {
		t.Fatalf("cleanRemoteText = %q", got)
	}
}

func TestRankClosest(t *testing.T) {
	cands, _ := parseOSRMCoords([]string{"1,1;2,2;3,3"})
	tbl := osrmTable{
		Durations: [][]*float64{{osrmF(600), osrmF(120), nil}},
		Distances: [][]*float64{{osrmF(5000), osrmF(9000), nil}},
	}
	rows := rankClosest(tbl, cands, "duration", 0, 0)
	if len(rows) != 2 || rows[0].Index != 2 || rows[1].Index != 1 || rows[0].Rank != 1 {
		t.Fatalf("by duration rows = %+v", rows)
	}
	rows = rankClosest(tbl, cands, "distance", 0, 0)
	if rows[0].Index != 1 {
		t.Fatalf("by distance rows = %+v", rows)
	}
	rows = rankClosest(tbl, cands, "duration", 300, 0)
	if len(rows) != 1 || rows[0].Index != 2 {
		t.Fatalf("within rows = %+v", rows)
	}
	rows = rankClosest(tbl, cands, "duration", 0, 1)
	if len(rows) != 1 {
		t.Fatalf("limit rows = %+v", rows)
	}
}

func TestComputeAssign(t *testing.T) {
	depots, _ := parseOSRMCoords([]string{"0,0;10,10"})
	jobs, _ := parseOSRMCoords([]string{"1,1;9,9;5,5"})
	tbl := osrmTable{
		Durations: [][]*float64{{osrmF(60), osrmF(900), nil}, {osrmF(800), osrmF(30), nil}},
		Distances: [][]*float64{{osrmF(1000), osrmF(9000), nil}, {osrmF(8000), osrmF(500), nil}},
	}
	res := computeAssign(tbl, depots, jobs, "duration")
	if res.Assignments[0].Depot != 1 || res.Assignments[1].Depot != 2 || res.Assignments[2].Reachable {
		t.Fatalf("assignments = %+v", res.Assignments)
	}
	if res.Depots[0].Jobs != 1 || res.Depots[1].Jobs != 1 || res.Depots[0].TotalS != 60 {
		t.Fatalf("depots = %+v", res.Depots)
	}
}

func TestComputeDetour(t *testing.T) {
	stops, _ := parseOSRMCoords([]string{"1,1;2,2"})
	// order: from, stop1, stop2, to
	d := [][]*float64{
		{osrmF(0), osrmF(100), osrmF(300), osrmF(500)},
		{osrmF(100), osrmF(0), osrmF(50), osrmF(450)},
		{osrmF(300), osrmF(50), osrmF(0), osrmF(250)},
		{osrmF(500), osrmF(450), osrmF(250), osrmF(0)},
	}
	res, err := computeDetour(osrmTable{Durations: d, Distances: d}, stops)
	if err != nil {
		t.Fatal(err)
	}
	if res.DirectDurationS != 500 || res.Stops[0].Stop != 1 || res.Stops[0].AddedS != 50 || res.Stops[1].AddedS != 50 {
		t.Fatalf("detour = %+v", res)
	}
	if _, err := computeDetour(osrmTable{Durations: [][]*float64{{nil}}}, stops); err == nil {
		t.Fatal("want error when start/end unreachable")
	}
}

func TestBuildTour(t *testing.T) {
	coords, _ := parseOSRMCoords([]string{"1,1;2,2;3,3"})
	resp := osrmTripResp{
		Trips:     []osrmRouteObj{{Duration: 600, Distance: 6000, Legs: []osrmLeg{{Duration: 100, Distance: 1000}, {Duration: 200, Distance: 2000}, {Duration: 300, Distance: 3000}}}},
		Waypoints: []osrmWaypoint{{WaypointIndex: 0}, {WaypointIndex: 2}, {WaypointIndex: 1}},
	}
	res, err := buildTour(resp, coords, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Stops) != 4 || res.Stops[1].Input != 3 || res.Stops[2].Input != 2 || res.Stops[3].Input != 1 || res.Stops[3].CumulativeS != 600 {
		t.Fatalf("tour = %+v", res.Stops)
	}
	open, _ := buildTour(osrmTripResp{Trips: []osrmRouteObj{{Legs: []osrmLeg{{}, {}}}}, Waypoints: []osrmWaypoint{{}, {WaypointIndex: 1}, {WaypointIndex: 2}}}, coords, false)
	if len(open.Stops) != 3 {
		t.Fatalf("open tour stops = %d", len(open.Stops))
	}
	if _, err := buildTour(osrmTripResp{}, coords, true); err == nil {
		t.Fatal("want error for empty trip")
	}
}

func TestStepInstruction(t *testing.T) {
	mk := func(typ, mod, name string, exit int) osrmStep {
		var s osrmStep
		s.Maneuver.Type, s.Maneuver.Modifier, s.Name, s.Maneuver.Exit = typ, mod, name, exit
		return s
	}
	cases := []struct {
		s    osrmStep
		last bool
		want string
	}{
		{mk("depart", "", "Friedrichstraße", 0), false, "Head out on Friedrichstraße"},
		{mk("turn", "left", "Unter den Linden", 0), false, "Turn left onto Unter den Linden"},
		{mk("turn", "uturn", "", 0), false, "Make a U-turn"},
		{mk("roundabout", "", "Torstraße", 2), false, "At the roundabout take exit 2 onto Torstraße"},
		{mk("arrive", "", "", 0), true, "Arrive at your destination"},
		{mk("arrive", "", "", 0), false, "Arrive at the waypoint"},
		{mk("new name", "straight", "B1", 0), false, "Continue onto B1"},
	}
	for _, tc := range cases {
		if got := stepInstruction(tc.s, tc.last); got != tc.want {
			t.Fatalf("stepInstruction = %q, want %q", got, tc.want)
		}
	}
}

// TestClosestAgainstStubServer runs the real command against an httptest OSRM
// stub and checks the request shape and JSON output.
func TestClosestAgainstStubServer(t *testing.T) {
	testenv.Isolate(t)
	var gotPath, gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotQuery = r.URL.EscapedPath(), r.URL.RawQuery
		_, _ = w.Write([]byte(`{"code":"Ok","durations":[[300,60]],"distances":[[3000,900]],"destinations":[{"name":"A"},{"name":"B"}]}`))
	}))
	defer srv.Close()
	t.Setenv("OSRM_BASE_URL", srv.URL)
	cmd := RootCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"closest", "13.38886,52.517037", "13.397634,52.529407", "13.428555,52.523219", "--json"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("closest: %v", err)
	}
	if !strings.HasPrefix(gotPath, "/table/v1/driving/") || !strings.Contains(gotQuery, "sources=0") {
		t.Fatalf("request path=%q query=%q", gotPath, gotQuery)
	}
	var rows []closestRow
	if err := json.Unmarshal(out.Bytes(), &rows); err != nil {
		t.Fatalf("output not JSON rows: %v\n%s", err, out.String())
	}
	if len(rows) != 2 || rows[0].Name != "B" || rows[0].Index != 2 {
		t.Fatalf("rows = %+v", rows)
	}
}

func TestOSRMErrorCodeSurfaces(t *testing.T) {
	testenv.Isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"code":"NoRoute","message":"Impossible route\u001b[31m between points"}`))
	}))
	defer srv.Close()
	t.Setenv("OSRM_BASE_URL", srv.URL)
	cmd := RootCmd()
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"directions", "1,1", "2,2", "--json"})
	err := cmd.Execute()
	if err == nil || !strings.Contains(err.Error(), "OSRM route returned NoRoute: Impossible route[31m between points") {
		t.Fatalf("want sanitized NoRoute error, got %v", err)
	}
	if code := ExitCode(err); code != 5 {
		t.Fatalf("exit code = %d, want 5", code)
	}
}

func TestTourRejectsSplitTrips(t *testing.T) {
	coords := []osrmCoord{{Input: "a"}, {Input: "b"}}
	resp := osrmTripResp{
		Trips:     []osrmRouteObj{{}, {}},
		Waypoints: []osrmWaypoint{{WaypointIndex: 0}, {WaypointIndex: 0, TripsIndex: 1}},
	}
	if _, err := buildTour(resp, coords, true); err == nil {
		t.Fatal("want error for split trips")
	}
	resp = osrmTripResp{Trips: []osrmRouteObj{{}}, Waypoints: []osrmWaypoint{{WaypointIndex: 0}, {WaypointIndex: 0}}}
	if _, err := buildTour(resp, coords, true); err == nil {
		t.Fatal("want error for duplicate waypoint_index")
	}
}

func TestDetourSignedAndMissingDistance(t *testing.T) {
	stops := []osrmCoord{{Input: "s"}}
	tbl := osrmTable{
		Durations: [][]*float64{{osrmF(0), osrmF(50), osrmF(100)}, {osrmF(50), osrmF(0), osrmF(40)}, {osrmF(100), osrmF(40), osrmF(0)}},
		Distances: [][]*float64{{osrmF(0), nil, osrmF(1000)}, {nil, osrmF(0), osrmF(400)}, {osrmF(1000), osrmF(400), osrmF(0)}},
	}
	res, err := computeDetour(tbl, stops)
	if err != nil {
		t.Fatal(err)
	}
	r := res.Stops[0]
	if r.Added != "-10s" || r.AddedM != -1 || r.AddedDist != "-" {
		t.Fatalf("row = %+v", r)
	}
}

func TestCleanRemoteTextSeparators(t *testing.T) {
	if got := cleanRemoteText("a b c‮d"); got != "abcd" {
		t.Fatalf("got %q", got)
	}
}

// Regression: a missing direct distance was reported as 0 m.
func TestDetourUnknownDirectDistance(t *testing.T) {
	stops := []osrmCoord{{Input: "s"}}
	tbl := osrmTable{
		Durations: [][]*float64{{osrmF(0), osrmF(50), osrmF(100)}, {osrmF(50), osrmF(0), osrmF(70)}, {osrmF(100), osrmF(70), osrmF(0)}},
		Distances: [][]*float64{{osrmF(0), osrmF(300), nil}, {osrmF(300), osrmF(0), osrmF(400)}, {nil, osrmF(400), osrmF(0)}},
	}
	res, err := computeDetour(tbl, stops)
	if err != nil {
		t.Fatal(err)
	}
	if res.DirectDistanceM != nil {
		t.Fatalf("direct distance = %v, want nil", *res.DirectDistanceM)
	}
	if r := res.Stops[0]; r.AddedM != -1 || r.AddedDist != "-" {
		t.Fatalf("row = %+v, want unknown added distance", r)
	}
	b, _ := json.Marshal(res)
	if !strings.Contains(string(b), `"direct_distance_m":null`) {
		t.Fatalf("json = %s", b)
	}
	if directDistanceText(nil) != "-" {
		t.Fatal("human text for unknown distance")
	}
}

// Regression: directions A B C visits A -> B -> C, so C is the destination (to)
// and B is the intermediate waypoint (via) in both JSON and terminal output.
func TestDirectionsWithViaAgainstStubServer(t *testing.T) {
	testenv.Isolate(t)
	t.Cleanup(func() { humanFriendly = false })
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_, _ = w.Write([]byte(`{"code":"Ok","routes":[{"duration":300,"distance":2500,"legs":[` +
			`{"duration":120,"distance":1000,"steps":[{"distance":1000,"duration":120,"name":"First Rd","maneuver":{"type":"depart"}},{"distance":0,"duration":0,"name":"First Rd","maneuver":{"type":"arrive"}}]},` +
			`{"duration":180,"distance":1500,"steps":[{"distance":1500,"duration":180,"name":"Second Rd","maneuver":{"type":"depart"}},{"distance":0,"duration":0,"name":"Second Rd","maneuver":{"type":"arrive"}}]}]}]}`))
	}))
	defer srv.Close()
	t.Setenv("OSRM_BASE_URL", srv.URL)

	run := func(args ...string) string {
		t.Helper()
		cmd := RootCmd()
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&bytes.Buffer{})
		cmd.SetArgs(args)
		if err := cmd.Execute(); err != nil {
			t.Fatalf("directions %v: %v", args, err)
		}
		return out.String()
	}

	raw := run("directions", "13.38,52.51", "13.39,52.52", "13.40,52.53", "--json")
	if !strings.HasSuffix(gotPath, "/route/v1/driving/13.38,52.51;13.39,52.52;13.4,52.53") {
		t.Fatalf("request path = %q, want A;B;C visiting order", gotPath)
	}
	var res directionsResult
	if err := json.Unmarshal([]byte(raw), &res); err != nil {
		t.Fatalf("directions json: %v\n%s", err, raw)
	}
	if res.From != "13.38,52.51" || res.To != "13.40,52.53" || len(res.Via) != 1 || res.Via[0] != "13.39,52.52" {
		t.Fatalf("got from=%q to=%q via=%v, want from=A to=C via=[B]", res.From, res.To, res.Via)
	}

	human := run("directions", "13.38,52.51", "13.39,52.52", "13.40,52.53", "--human-friendly")
	if !strings.HasPrefix(human, "From 13.38,52.51 to 13.40,52.53 (via 13.39,52.52)\n") {
		t.Fatalf("human heading = %q", human)
	}

	// Two-point drive keeps via empty and uses the simple heading.
	rawTwo := run("directions", "13.38,52.51", "13.40,52.53", "--json")
	var resTwo directionsResult
	if err := json.Unmarshal([]byte(rawTwo), &resTwo); err != nil {
		t.Fatalf("2-point directions json: %v\n%s", err, rawTwo)
	}
	if resTwo.From != "13.38,52.51" || resTwo.To != "13.40,52.53" || len(resTwo.Via) != 0 {
		t.Fatalf("2-point got from=%q to=%q via=%v", resTwo.From, resTwo.To, resTwo.Via)
	}
	humanTwo := run("directions", "13.38,52.51", "13.40,52.53", "--human-friendly")
	if !strings.HasPrefix(humanTwo, "From 13.38,52.51 to 13.40,52.53\n") {
		t.Fatalf("2-point human heading = %q", humanTwo)
	}
}
