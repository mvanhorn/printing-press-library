// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"encoding/json"
	"io"
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/travel/citybikes/internal/store"
)

func TestHaversineMeters(t *testing.T) {
	// Barcelona Placa de Catalunya to Sagrada Familia is about 1.9 km.
	got := haversineMeters(41.3870, 2.1701, 41.4036, 2.1744)
	if math.Abs(got-1880) > 150 {
		t.Fatalf("haversine = %.0f m, want about 1880 m", got)
	}
	if d := haversineMeters(10, 10, 10, 10); d != 0 {
		t.Fatalf("same point distance = %f, want 0", d)
	}
}

func TestNormalizeCBTimestamp(t *testing.T) {
	cases := map[string]string{
		"2026-12-05T10:20:42.456107+00:00Z": "2026-12-05T10:20:42Z",
		"2026-12-05T11:20:42+01:00Z":        "2026-12-05T10:20:42Z",
		"2026-12-05T10:20:42Z":              "2026-12-05T10:20:42Z",
		"2026-12-05T10:03:48":               "2026-12-05T10:03:48Z",
		"":                                  "",
		"garbage":                           "",
	}
	for in, want := range cases {
		if got := normalizeCBTimestamp(in); got != want {
			t.Errorf("normalizeCBTimestamp(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNetworkCompanyShapes(t *testing.T) {
	var n cbNetwork
	if err := json.Unmarshal([]byte(`{"id":"a","company":"JCDecaux","location":{"city":"Paris","country":"FR"}}`), &n); err != nil {
		t.Fatal(err)
	}
	if len(n.Company) != 1 || n.Company[0] != "JCDecaux" || n.Location.City != "Paris" {
		t.Fatalf("string company parsed as %+v", n)
	}
	if err := json.Unmarshal([]byte(`{"id":"b","company":["A","B"]}`), &n); err != nil {
		t.Fatal(err)
	}
	if len(n.Company) != 2 {
		t.Fatalf("list company parsed as %+v", n.Company)
	}
}

func TestNetworksByDistanceAndMedian(t *testing.T) {
	nets := []cbNetwork{
		{ID: "far", Location: cbLocation{Latitude: 48.85, Longitude: 2.35}},
		{ID: "near", Location: cbLocation{Latitude: 41.39, Longitude: 2.17}},
	}
	if got := networksByDistance(nets, 41.38, 2.17)[0].ID; got != "near" {
		t.Fatalf("closest network = %q, want near", got)
	}
	if m := median([]int{3, 1, 2}); m != 2 {
		t.Fatalf("median odd = %v", m)
	}
	if m := median([]int{4, 1, 2, 3}); m != 2.5 {
		t.Fatalf("median even = %v", m)
	}
}

func TestFlexStringNumericID(t *testing.T) {
	var st cbStation
	if err := json.Unmarshal([]byte(`{"id":42,"name":"x","free_bikes":3}`), &st); err != nil {
		t.Fatal(err)
	}
	if st.ID != "42" || st.FreeBikes != 3 || st.docks() != 0 {
		t.Fatalf("numeric id parsed as %+v", st)
	}
}

func TestValidNetworkID(t *testing.T) {
	for _, ok := range []string{"bicing", "citi-bike-nyc", "velo_v.2"} {
		if err := validNetworkID(ok); err != nil {
			t.Errorf("validNetworkID(%q) = %v, want nil", ok, err)
		}
	}
	for _, bad := range []string{"", "../networks", "a/b", "a?b=1", "a b"} {
		if err := validNetworkID(bad); err == nil {
			t.Errorf("validNetworkID(%q) = nil, want error", bad)
		}
	}
}

func TestStationOnlineAndLastUpdated(t *testing.T) {
	var st []cbStation
	raw := `[
	 {"id":"a","timestamp":"2026-12-05T10:00:00+00:00Z","extra":{"last_updated":1764928800}},
	 {"id":"b","timestamp":"2026-12-05T10:00:00+00:00Z","extra":{"last_updated":"1764928800000","online":false}},
	 {"id":"c","timestamp":"2026-12-05T10:00:00+00:00Z","extra":{"status":"CLOSED"}},
	 {"id":"d","timestamp":"2026-12-05T10:00:00+00:00Z"}
	]`
	if err := json.Unmarshal([]byte(raw), &st); err != nil {
		t.Fatal(err)
	}
	want := time.Unix(1764928800, 0).UTC()
	if got := st[0].lastUpdated(); !got.Equal(want) {
		t.Errorf("epoch seconds last_updated = %v, want %v", got, want)
	}
	if got := st[1].lastUpdated(); !got.Equal(want) {
		t.Errorf("epoch ms string last_updated = %v, want %v", got, want)
	}
	if got := st[3].lastUpdated(); got.Format(time.RFC3339) != "2026-12-05T10:00:00Z" {
		t.Errorf("fallback timestamp = %v", got)
	}
	if !st[0].online() || st[1].online() || st[2].online() || !st[3].online() {
		t.Errorf("online flags wrong: %v %v %v %v", st[0].online(), st[1].online(), st[2].online(), st[3].online())
	}
}

func isolateDataDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_DATA_HOME", dir)
	t.Setenv("XDG_STATE_HOME", dir)
	path := defaultDBPath("citybikes-pp-cli")
	if !strings.HasPrefix(path, dir) {
		t.Skipf("data dir %s is not isolated under %s", path, dir)
	}
	return path
}

func TestRecordStationSnapshots(t *testing.T) {
	path := isolateDataDir(t)
	docks := 4
	d := &cbNetworkDetail{cbNetwork: cbNetwork{ID: "bicing"}, Stations: []cbStation{
		{ID: "1", Name: "one", Timestamp: time.Now().UTC().Format("2006-01-02T15:04:05") + "+00:00Z", FreeBikes: 2, EmptySlots: &docks},
		{ID: "3", Name: "too old", Timestamp: time.Now().UTC().Add(-2 * snapshotRetention).Format(time.RFC3339), FreeBikes: 5},
		{ID: "2", Name: "no timestamp", FreeBikes: 1},
	}}

	t.Setenv(noLocalDataEnvVar, "1")
	recordStationSnapshots(context.Background(), d, io.Discard)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("snapshot store written with %s=1", noLocalDataEnvVar)
	}

	t.Setenv(noLocalDataEnvVar, "")
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // a cancelled read must still record what it fetched
	recordStationSnapshots(ctx, d, io.Discard)
	db, err := store.OpenReadOnlyContext(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var n int
	if err := db.DB().QueryRow(`SELECT COUNT(*) FROM station_snapshots WHERE network_id = 'bicing'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	// The old row is pruned and the station with no timestamp is skipped.
	if n != 1 {
		t.Fatalf("snapshot rows = %d, want 1", n)
	}
}
