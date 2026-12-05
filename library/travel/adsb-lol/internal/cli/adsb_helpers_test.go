// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

func TestDecodeDBFlags(t *testing.T) {
	cases := map[int][]string{
		0:  {},
		1:  {"military"},
		9:  {"military", "ladd"},
		15: {"military", "interesting", "pia", "ladd"},
	}
	for in, want := range cases {
		if got := decodeDBFlags(in); !reflect.DeepEqual(got, want) {
			t.Errorf("decodeDBFlags(%d) = %v, want %v", in, got, want)
		}
	}
}

func TestDetectAircraftIDKind(t *testing.T) {
	cases := map[string]string{
		"a03235":  "hex",
		"4CA87C":  "hex",
		"N111ZM":  "registration",
		"G-KELS":  "registration",
		"JBU1942": "callsign",
		"AAL10":   "callsign",
	}
	for in, want := range cases {
		if got := detectAircraftIDKind(in); got != want {
			t.Errorf("detectAircraftIDKind(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCleanRemoteStripsControlChars(t *testing.T) {
	if got := cleanRemote("AAL10   "); got != "AAL10" {
		t.Errorf("trim padding: got %q", got)
	}
	if got := cleanRemote("BAD\x1b[31mRED\x07"); got != "BAD[31mRED" {
		t.Errorf("control chars not stripped: got %q", got)
	}
}

func TestPointPathKeepsNegativeFloats(t *testing.T) {
	if got := pointPath("point", 40.64, -73.78, 25); got != "/v2/point/40.64/-73.78/25" {
		t.Errorf("pointPath = %q", got)
	}
}

func TestHaversineNM(t *testing.T) {
	// JFK to LHR is about 2999 nm.
	d := haversineNM(40.6398, -73.7789, 51.4700, -0.4543)
	if d < 2980 || d > 3020 {
		t.Errorf("haversineNM JFK-LHR = %.1f, want about 2999", d)
	}
	if d := haversineNM(10, 10, 10, 10); d != 0 {
		t.Errorf("zero distance = %v", d)
	}
}

func TestSquawkMeaning(t *testing.T) {
	if squawkMeaning("7700") == "" || squawkMeaning("7500") == "" || squawkMeaning("7600") == "" {
		t.Fatal("emergency codes must have meanings")
	}
	if squawkMeaning("1200") != "" {
		t.Fatal("1200 is not an emergency code")
	}
}

func TestParseTraceAndSplitLegs(t *testing.T) {
	raw := json.RawMessage(`{"icao":"a03235","r":"N111ZM","t":"A321","timestamp":1000,
	"trace":[
	  [0,40.0,-73.0,"ground",5,0,0,0,null],
	  [60,40.1,-73.1,3000,250,90,0,1500,null],
	  [120,40.5,-73.5,30000,450,90,0,0,null],
	  [180,41.0,-74.0,"ground",20,90,0,0,null],
	  [4000,41.0,-74.0,"ground",5,90,0,0,null],
	  [4060,41.1,-74.1,5000,250,90,0,0,null],
	  [4120,41.5,-74.5,20000,400,90,0,0,null]
	]}`)
	tf, points, err := parseTrace(raw)
	if err != nil {
		t.Fatal(err)
	}
	if tf.Reg != "N111ZM" || len(points) != 7 {
		t.Fatalf("parsed reg=%q points=%d", tf.Reg, len(points))
	}
	sum := summarizeTrace(points)
	if sum.MaxAltFt != 30000 || sum.Points != 7 || sum.OnGround {
		t.Errorf("summary = %+v", sum)
	}
	legs := splitLegs(points, 10*time.Minute)
	if len(legs) != 2 {
		t.Fatalf("legs = %d, want 2: %+v", len(legs), legs)
	}
	if legs[0].MaxAltFt != 30000 || legs[1].MaxAltFt != 20000 {
		t.Errorf("leg altitudes = %v / %v", legs[0].MaxAltFt, legs[1].MaxAltFt)
	}
	if legs[0].Leg != 1 || legs[1].Leg != 2 {
		t.Errorf("leg numbering = %d, %d", legs[0].Leg, legs[1].Leg)
	}
}

func TestNotableReasons(t *testing.T) {
	a := adsbAircraft{Hex: "ae1234", DBFlags: 1, Squawk: "7700", Type: "c17"}
	got := notableReasons(a, map[string]bool{"C17": true})
	want := []string{"military", "squawk 7700 (general emergency)", "type C17"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("notableReasons = %v, want %v", got, want)
	}
	if r := notableReasons(adsbAircraft{Hex: "a00001", Squawk: "1200", Emergency: "none"}, nil); len(r) != 0 {
		t.Errorf("plain aircraft should have no reasons, got %v", r)
	}
}

func TestSplitLegsShortGroundStopAfterTaxi(t *testing.T) {
	base := time.Unix(1000, 0).UTC()
	mk := func(sec int, ground bool, alt float64) tracePoint {
		return tracePoint{Time: base.Add(time.Duration(sec) * time.Second), Lat: 40, Lon: -73, Ground: ground, HasAlt: true, AltFt: alt, HasFix: true}
	}
	// ground taxi, flight, short ground stop (no gap, no new-leg flag), flight
	points := []tracePoint{mk(0, true, 0), mk(60, false, 5000), mk(120, false, 9000), mk(180, true, 0), mk(240, true, 0), mk(300, false, 4000), mk(360, false, 8000)}
	legs := splitLegs(points, 2*time.Hour)
	if len(legs) != 2 {
		t.Fatalf("legs = %d, want 2: %+v", len(legs), legs)
	}
}

func TestStartsWithThreeLettersAndTableTime(t *testing.T) {
	if !startsWithThreeLetters("ACA123") || startsWithThreeLetters("a03235") {
		t.Fatal("startsWithThreeLetters misclassified")
	}
	if got := tableTime("2026-12-05T11:29:02Z"); got != "2026-12-05 11:29Z" {
		t.Fatalf("tableTime = %q", got)
	}
	if got := cleanRemote("A‮B"); got != "AB" {
		t.Fatalf("format chars not stripped: %q", got)
	}
}

func TestValidateLookupArg(t *testing.T) {
	good := map[string]string{"icao_hex": "a03235", "callsign": "AAL10", "registration": "G-KELS",
		"squawk": "7700", "aircraft_type": "C17", "icao": "KJFK"}
	for k, v := range good {
		if err := validateLookupArg(k, v); err != nil {
			t.Errorf("%s %q rejected: %v", k, v, err)
		}
		if err := validateLookupArg(k, "__printing_press_invalid__"); err == nil {
			t.Errorf("%s accepted garbage", k)
		}
	}
	if validateLookupArg("squawk", "7800") == nil {
		t.Error("8 is not an octal digit")
	}
	if validateLookupArg("icao_hex", "~2a1b3c") != nil {
		t.Error("non-ICAO ~ address rejected")
	}
}

// Regression: ground points after touchdown (parking) must not extend the
// previous leg, and the next leg starts at the last ground point before takeoff.
func TestSplitLegsEndsAtTouchdownNotParking(t *testing.T) {
	base := time.Unix(1000, 0).UTC()
	mk := func(sec int, ground bool, alt float64) tracePoint {
		return tracePoint{Time: base.Add(time.Duration(sec) * time.Second), Lat: 40, Lon: -73, Ground: ground, HasAlt: true, AltFt: alt, HasFix: true}
	}
	points := []tracePoint{
		mk(0, true, 0), mk(300, true, 0), // taxi out
		mk(600, false, 3000), mk(1200, false, 30000), // flight 1
		mk(1800, true, 0),                                       // touchdown
		mk(2100, true, 0), mk(2400, true, 0), mk(2700, true, 0), // parked, each ping inside the gap
		mk(3000, false, 4000), mk(3600, false, 20000), // flight 2
		mk(4200, true, 0), mk(4500, true, 0), // touchdown, then parked
	}
	legs := splitLegs(points, 10*time.Minute)
	if len(legs) != 2 {
		t.Fatalf("legs = %d, want 2: %+v", len(legs), legs)
	}
	want := []struct {
		start, end string
		points     int
	}{
		{base.Add(300 * time.Second).Format(time.RFC3339), base.Add(1800 * time.Second).Format(time.RFC3339), 4},
		{base.Add(2700 * time.Second).Format(time.RFC3339), base.Add(4200 * time.Second).Format(time.RFC3339), 4},
	}
	for i, w := range want {
		if legs[i].Start != w.start || legs[i].End != w.end || legs[i].Points != w.points {
			t.Errorf("leg %d = start %s end %s points %d, want start %s end %s points %d",
				i+1, legs[i].Start, legs[i].End, legs[i].Points, w.start, w.end, w.points)
		}
	}
	if legs[0].DurationMin != 25 {
		t.Errorf("leg 1 duration = %v min, want 25 (departure ground point to touchdown)", legs[0].DurationMin)
	}
}
