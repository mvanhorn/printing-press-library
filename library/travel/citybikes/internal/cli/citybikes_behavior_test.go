// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/travel/citybikes/internal/cliutil/testenv"
	"github.com/mvanhorn/printing-press-library/library/travel/citybikes/internal/store"
)

func runCLIForTest(t *testing.T, args ...string) (string, string, error) {
	t.Helper()
	cmd := RootCmd()
	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return stdout.String(), stderr.String(), err
}

func TestIncompleteCatalogAfterNetworksGetDoesNotHideOtherNetworks(t *testing.T) {
	testenv.Isolate(t)

	var catalogHits atomic.Int32
	nowTS := time.Now().UTC().Format("2006-01-02T15:04:05") + "+00:00Z"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v2/networks":
			catalogHits.Add(1)
			_, _ = w.Write([]byte(`{"networks":[
				{"id":"divvy","name":"Divvy","company":["Lyft"],"location":{"city":"Chicago, IL","country":"US","latitude":41.8781,"longitude":-87.6298}},
				{"id":"bicing","name":"Bicing","company":["Pedal"],"location":{"city":"Barcelona","country":"ES","latitude":41.3851,"longitude":2.1734},"ebikes":true}
			]}`))
		case "/v2/networks/divvy":
			_, _ = w.Write([]byte(`{"network":{"id":"divvy","name":"Divvy","location":{"city":"Chicago, IL","country":"US","latitude":41.8781,"longitude":-87.6298},"stations":[
				{"id":"d1","name":"Millennium Park","latitude":41.8826,"longitude":-87.6226,"free_bikes":4,"empty_slots":6,"timestamp":"` + nowTS + `"}
			]}}`))
		case "/v2/networks/bicing":
			_, _ = w.Write([]byte(`{"network":{"id":"bicing","name":"Bicing","location":{"city":"Barcelona","country":"ES","latitude":41.3851,"longitude":2.1734},"stations":[
				{"id":"b1","name":"Placa Catalunya","latitude":41.3870,"longitude":2.1701,"free_bikes":6,"empty_slots":8,"timestamp":"` + nowTS + `"},
				{"id":"b2","name":"Sagrada Familia","latitude":41.4036,"longitude":2.1744,"free_bikes":2,"empty_slots":5,"timestamp":"` + nowTS + `"}
			]}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	t.Setenv("CITYBIKES_BASE_URL", srv.URL)

	// Step 1: Single-network lookup writes only "divvy" through writeThroughCache.
	if _, _, err := runCLIForTest(t, "networks", "get", "divvy", "--json"); err != nil {
		t.Fatalf("networks get divvy failed: %v", err)
	}

	// Verify divvy really landed in the store (confirming the exact pre-fix trap).
	db, err := store.OpenReadOnlyContext(context.Background(), defaultDBPath("citybikes-pp-cli"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	rows, err := db.List("networks", 0)
	_ = db.Close()
	if err != nil || len(rows) != 1 {
		t.Fatalf("expected 1 write-through network row in store, got %d (err=%v)", len(rows), err)
	}

	// Step 2: networks find --city Barcelona must not treat the single saved row as complete.
	out, _, err := runCLIForTest(t, "networks", "find", "--city", "Barcelona", "--json")
	if err != nil {
		t.Fatalf("networks find failed: %v", err)
	}
	var findView networkFindView
	if err := json.Unmarshal([]byte(out), &findView); err != nil {
		t.Fatalf("unmarshal networks find: %v\noutput: %s", err, out)
	}
	if findView.Source != "live" || findView.Matched != 1 || len(findView.Networks) != 1 || findView.Networks[0].ID != "bicing" {
		t.Fatalf("networks find got %+v, want source=live matched=1 bicing", findView)
	}
	if catalogHits.Load() < 1 {
		t.Fatalf("expected /v2/networks to be fetched live, hits=%d", catalogHits.Load())
	}

	// Step 3: nearest in Barcelona must select bicing, not divvy.
	out, _, err = runCLIForTest(t, "nearest", "--lat", "41.3851", "--lng", "2.1734", "--json")
	if err != nil {
		t.Fatalf("nearest failed: %v", err)
	}
	var nearView nearestView
	if err := json.Unmarshal([]byte(out), &nearView); err != nil {
		t.Fatalf("unmarshal nearest: %v\noutput: %s", err, out)
	}
	if nearView.Network != "bicing" {
		t.Fatalf("nearest chose network %q, want bicing", nearView.Network)
	}

	// Step 4: trip in Barcelona must also select bicing, not divvy.
	out, _, err = runCLIForTest(t, "trip", "--from-lat", "41.3851", "--from-lng", "2.1734", "--to-lat", "41.4036", "--to-lng", "2.1744", "--json")
	if err != nil {
		t.Fatalf("trip failed: %v", err)
	}
	var tv tripView
	if err := json.Unmarshal([]byte(out), &tv); err != nil {
		t.Fatalf("unmarshal trip: %v\noutput: %s", err, out)
	}
	if tv.Network != "bicing" || tv.Pickup == nil || tv.Dropoff == nil {
		t.Fatalf("trip got %+v, want network=bicing with pickup and dropoff", tv)
	}

	// Step 5: --data-source local must fail closed when only a partial store exists.
	hitsBefore := catalogHits.Load()
	_, _, err = runCLIForTest(t, "networks", "find", "--city", "Barcelona", "--data-source", "local", "--json")
	if err == nil {
		t.Fatalf("expected error for --data-source local with incomplete catalog, got nil")
	}
	if catalogHits.Load() != hitsBefore {
		t.Fatalf("--data-source local hit the network (hits %d -> %d)", hitsBefore, catalogHits.Load())
	}
}

func TestCompleteSyncedCatalogReusedLocallyAndIncompleteSyncRejected(t *testing.T) {
	testenv.Isolate(t)

	// Populate a complete synced catalog in SQLite.
	db, err := store.OpenWithContext(context.Background(), defaultDBPath("citybikes-pp-cli"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	items := []json.RawMessage{
		json.RawMessage(`{"id":"divvy","name":"Divvy","location":{"city":"Chicago, IL","country":"US","latitude":41.8781,"longitude":-87.6298}}`),
		json.RawMessage(`{"id":"bicing","name":"Bicing","location":{"city":"Barcelona","country":"ES","latitude":41.3851,"longitude":2.1734}}`),
	}
	if _, _, err := db.UpsertBatch("networks", items); err != nil {
		_ = db.Close()
		t.Fatalf("upsert networks: %v", err)
	}
	if err := db.SaveSyncState("networks", "", len(items)); err != nil {
		_ = db.Close()
		t.Fatalf("SaveSyncState: %v", err)
	}
	_ = db.Close()

	var catalogHits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		catalogHits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"networks":[
			{"id":"bicing","name":"Bicing","location":{"city":"Barcelona","country":"ES","latitude":41.3851,"longitude":2.1734}}
		]}`))
	}))
	defer srv.Close()
	t.Setenv("CITYBIKES_BASE_URL", srv.URL)

	// Complete catalog: auto mode reads locally without hitting the network.
	out, _, err := runCLIForTest(t, "networks", "find", "--city", "Barcelona", "--json")
	if err != nil {
		t.Fatalf("networks find with complete store failed: %v", err)
	}
	var view networkFindView
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if view.Source != "local" || view.Matched != 1 || view.Networks[0].ID != "bicing" {
		t.Fatalf("got %+v, want source=local matched=1 bicing", view)
	}
	if catalogHits.Load() != 0 {
		t.Fatalf("expected 0 live hits for complete synced catalog, got %d", catalogHits.Load())
	}

	// Mark the latest sync attempt incomplete (last_attempt_complete = 0).
	db, err = store.OpenWithContext(context.Background(), defaultDBPath("citybikes-pp-cli"))
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	if err := db.SaveSyncProgress("networks", "", 1); err != nil {
		_ = db.Close()
		t.Fatalf("SaveSyncProgress: %v", err)
	}
	_ = db.Close()

	// Local mode must refuse an incomplete sync.
	if _, _, err := runCLIForTest(t, "networks", "find", "--city", "Barcelona", "--data-source", "local", "--json"); err == nil {
		t.Fatalf("expected error for --data-source local after incomplete sync")
	}
	if catalogHits.Load() != 0 {
		t.Fatalf("--data-source local must not call network, got %d hits", catalogHits.Load())
	}

	// Auto mode must fall back to live /v2/networks.
	out, _, err = runCLIForTest(t, "networks", "find", "--city", "Barcelona", "--json")
	if err != nil {
		t.Fatalf("networks find after incomplete sync failed: %v", err)
	}
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if view.Source != "live" || catalogHits.Load() != 1 {
		t.Fatalf("expected live fallback after incomplete sync, got source=%q hits=%d", view.Source, catalogHits.Load())
	}
}

func TestNetworksGetBypassesResponseCacheWhileListCaches(t *testing.T) {
	testenv.Isolate(t)

	var detailHits atomic.Int32
	var listHits atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v2/networks/velib":
			n := detailHits.Add(1)
			bikes := 5
			if n >= 2 {
				bikes = 0
			}
			body, _ := json.Marshal(map[string]any{
				"network": map[string]any{
					"id":   "velib",
					"name": "Velib",
					"location": map[string]any{
						"city":      "Paris",
						"country":   "FR",
						"latitude":  48.8566,
						"longitude": 2.3522,
					},
					"stations": []map[string]any{
						{
							"id":          "s1",
							"name":        "Chatelet",
							"free_bikes":  bikes,
							"empty_slots": 10 - bikes,
							"latitude":    48.8584,
							"longitude":   2.3470,
							"timestamp":   "2026-12-05T10:00:00Z",
						},
					},
				},
			})
			_, _ = w.Write(body)
		case "/v2/networks":
			listHits.Add(1)
			_, _ = w.Write([]byte(`{"networks":[{"id":"velib","name":"Velib","location":{"city":"Paris","country":"FR","latitude":48.8566,"longitude":2.3522}}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	t.Setenv("CITYBIKES_BASE_URL", srv.URL)

	// Two consecutive `networks get velib` calls must both hit the server and observe updated counts.
	out1, _, err := runCLIForTest(t, "networks", "get", "velib", "--json")
	if err != nil {
		t.Fatalf("first networks get velib failed: %v", err)
	}
	out2, _, err := runCLIForTest(t, "networks", "get", "velib", "--json")
	if err != nil {
		t.Fatalf("second networks get velib failed: %v", err)
	}
	if detailHits.Load() != 2 {
		t.Fatalf("networks get velib hit server %d times, want 2 (must bypass response cache)", detailHits.Load())
	}

	type getEnv struct {
		Results struct {
			Stations []struct {
				FreeBikes int `json:"free_bikes"`
			} `json:"stations"`
		} `json:"results"`
		Meta struct {
			Source string `json:"source"`
		} `json:"meta"`
	}
	var r1, r2 getEnv
	if err := json.Unmarshal([]byte(out1), &r1); err != nil {
		t.Fatalf("unmarshal out1: %v\n%s", err, out1)
	}
	if err := json.Unmarshal([]byte(out2), &r2); err != nil {
		t.Fatalf("unmarshal out2: %v\n%s", err, out2)
	}
	if r1.Meta.Source != "live" || r2.Meta.Source != "live" {
		t.Fatalf("expected source=live for both calls, got %q and %q", r1.Meta.Source, r2.Meta.Source)
	}
	if len(r1.Results.Stations) != 1 || r1.Results.Stations[0].FreeBikes != 5 {
		t.Fatalf("first call free_bikes = %+v, want 5", r1.Results.Stations)
	}
	if len(r2.Results.Stations) != 1 || r2.Results.Stations[0].FreeBikes != 0 {
		t.Fatalf("second call free_bikes = %+v, want 0", r2.Results.Stations)
	}

	// Catalog listing (`networks list`) must keep response caching.
	if _, _, err := runCLIForTest(t, "networks", "list", "--json"); err != nil {
		t.Fatalf("first networks list failed: %v", err)
	}
	if _, _, err := runCLIForTest(t, "networks", "list", "--json"); err != nil {
		t.Fatalf("second networks list failed: %v", err)
	}
	if listHits.Load() != 1 {
		t.Fatalf("networks list hit server %d times, want 1 (catalog should stay cached)", listHits.Load())
	}
}

func TestDryRunValidatesInputsBeforePreview(t *testing.T) {
	testenv.Isolate(t)

	invalidCases := [][]string{
		{"networks", "find", "--near-lat", "41.38", "--dry-run"},
		{"networks", "find", "--limit", "-1", "--dry-run"},
		{"stations", "--dry-run"},
		{"stations", "../evil", "--dry-run"},
		{"stations", "bicing", "--sort", "bogus", "--dry-run"},
		{"nearest", "--lat", "999", "--lng", "2.17", "--dry-run"},
		{"nearest", "--lat", "41.38", "--lng", "2.17", "--dock", "--ebike", "--dry-run"},
		{"nearest", "--lat", "41.38", "--lng", "2.17", "--network", "../evil", "--dry-run"},
		{"summary", "--dry-run"},
		{"summary", "../evil", "--dry-run"},
		{"summary", "bicing", "--stale-after", "-1h", "--dry-run"},
		{"trip", "--from-lat", "41.38", "--dry-run"},
		{"trip", "--from-lat", "41.38", "--from-lng", "2.17", "--to-lat", "41.40", "--to-lng", "2.17", "--min-bikes", "0", "--dry-run"},
		{"history", "--dry-run"},
		{"history", "../evil", "--dry-run"},
		{"history", "bicing", "--since", "-1h", "--dry-run"},
	}
	for _, args := range invalidCases {
		_, _, err := runCLIForTest(t, args...)
		if err == nil {
			t.Errorf("args %v unexpectedly succeeded under --dry-run", args)
		}
	}

	validCases := [][]string{
		{"networks", "find", "--country", "ES", "--dry-run", "--json"},
		{"stations", "bicing", "--dry-run", "--json"},
		{"nearest", "--lat", "41.3851", "--lng", "2.1734", "--network", "bicing", "--dry-run", "--json"},
		{"summary", "bicing", "--dry-run", "--json"},
		{"trip", "--from-lat", "41.3851", "--from-lng", "2.1734", "--to-lat", "41.4036", "--to-lng", "2.1744", "--network", "bicing", "--dry-run", "--json"},
		{"history", "bicing", "--dry-run", "--json"},
	}
	for _, args := range validCases {
		out, _, err := runCLIForTest(t, args...)
		if err != nil {
			t.Errorf("valid dry-run args %v failed: %v", args, err)
			continue
		}
		var res dryRunResult
		if err := json.Unmarshal([]byte(out), &res); err != nil || !res.DryRun || !res.Success {
			t.Errorf("valid dry-run args %v returned %q, want dry_run=true success=true", args, out)
		}
	}
}

func TestNovelCommandsBehaviorAndOutputModes(t *testing.T) {
	testenv.Isolate(t)

	now := time.Now().UTC()
	freshTS := now.Add(-10*time.Minute).Format("2006-01-02T15:04:05") + "+00:00Z"
	staleTS := now.Add(-3*time.Hour).Format("2006-01-02T15:04:05") + "+00:00Z"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v2/networks":
			_, _ = w.Write([]byte(`{"networks":[
				{"id":"bicing","name":"Bicing","location":{"city":"Barcelona","country":"ES","latitude":41.3851,"longitude":2.1734}}
			]}`))
		case "/v2/networks/bicing":
			_, _ = w.Write([]byte(`{"network":{"id":"bicing","name":"Bicing","location":{"city":"Barcelona","country":"ES","latitude":41.3851,"longitude":2.1734},"stations":[
				{"id":"s1","name":"Placa Catalunya","latitude":41.3870,"longitude":2.1701,"free_bikes":7,"empty_slots":3,"extra":{"ebikes":2},"timestamp":"` + freshTS + `"},
				{"id":"s2","name":"Sagrada Familia","latitude":41.4036,"longitude":2.1744,"free_bikes":0,"empty_slots":10,"timestamp":"` + staleTS + `"}
			]}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	t.Setenv("CITYBIKES_BASE_URL", srv.URL)

	// stations records snapshots and respects --min-bikes and --json.
	out, _, err := runCLIForTest(t, "stations", "bicing", "--min-bikes", "1", "--json")
	if err != nil {
		t.Fatalf("stations failed: %v", err)
	}
	var sv stationsView
	if err := json.Unmarshal([]byte(out), &sv); err != nil {
		t.Fatalf("unmarshal stations: %v\n%s", err, out)
	}
	if sv.TotalStations != 2 || sv.Matched != 1 || sv.Stations[0].ID != "s1" || sv.Stations[0].EBikes != 2 {
		t.Fatalf("unexpected stations view: %+v", sv)
	}

	// summary computes health totals accurately.
	out, _, err = runCLIForTest(t, "summary", "bicing", "--stale-after", "1h", "--json")
	if err != nil {
		t.Fatalf("summary failed: %v", err)
	}
	var sum summaryView
	if err := json.Unmarshal([]byte(out), &sum); err != nil {
		t.Fatalf("unmarshal summary: %v\n%s", err, out)
	}
	if sum.Stations != 2 || sum.FreeBikes != 7 || sum.EmptySlots != 13 || sum.EmptyStations != 1 || sum.StaleStations != 1 {
		t.Fatalf("unexpected summary view: %+v", sum)
	}

	// history reads the snapshots recorded by stations/summary, including --by-hour and --csv.
	out, _, err = runCLIForTest(t, "history", "bicing", "--by-hour", "--json")
	if err != nil {
		t.Fatalf("history --by-hour failed: %v", err)
	}
	var hv historyView
	if err := json.Unmarshal([]byte(out), &hv); err != nil {
		t.Fatalf("unmarshal history: %v\n%s", err, out)
	}
	if hv.Samples != 2 || len(hv.ByHour) == 0 {
		t.Fatalf("unexpected history view: %+v", hv)
	}

	csvOut, _, err := runCLIForTest(t, "stations", "bicing", "--csv")
	if err != nil {
		t.Fatalf("stations --csv failed: %v", err)
	}
	if !strings.Contains(csvOut, "Placa Catalunya") {
		t.Fatalf("stations --csv missing station name:\n%s", csvOut)
	}

	agentOut, _, err := runCLIForTest(t, "nearest", "--lat", "41.3851", "--lng", "2.1734", "--network", "bicing", "--agent")
	if err != nil {
		t.Fatalf("nearest --agent failed: %v", err)
	}
	if !strings.Contains(agentOut, `"bicing"`) {
		t.Fatalf("nearest --agent missing network:\n%s", agentOut)
	}

	// Unknown network in history exits with not-found error.
	if _, _, err := runCLIForTest(t, "history", "does-not-exist", "--json"); err == nil {
		t.Fatalf("expected error for unknown network in history")
	}

	// validLatLng rejects NaN/Inf and haversineMeters handles antipodal points.
	if err := validLatLng(math.NaN(), 0); err == nil {
		t.Errorf("validLatLng(NaN, 0) = nil, want error")
	}
	if err := validLatLng(0, math.Inf(1)); err == nil {
		t.Errorf("validLatLng(0, +Inf) = nil, want error")
	}
	if d := haversineMeters(0, 0, 0, 180); math.IsNaN(d) || d <= 0 {
		t.Errorf("haversineMeters antipodal = %v, want positive finite number", d)
	}
}
