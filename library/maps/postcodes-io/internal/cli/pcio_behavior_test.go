// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Behavior tests for the hand-written postcodes.io commands against a fake API.

package cli

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/maps/postcodes-io/internal/cliutil/testenv"
)

// fakePostcode is one known postcode served by fakePCIO.
type fakePostcode struct {
	lat, lon float64
	district string
}

// fakePCIO is a minimal postcodes.io stand-in: bulk lookup, bulk reverse,
// single lookup and terminated lookups. It records each bulk batch size.
type fakePCIO struct {
	mu         sync.Mutex
	known      map[string]fakePostcode // keyed by canonical "SW1A 2AA"
	batchSizes []int
	gets       []string
}

// synthPostcode returns the i-th synthetic well-formed postcode (ZZ1 0AA..).
func synthPostcode(i int) string {
	return fmt.Sprintf("ZZ1 %d%c%c", i%10, 'A'+rune(i/10%26), 'A')
}

func newFakePCIO() *fakePCIO {
	known := map[string]fakePostcode{
		"SW1A 2AA": {51.503541, -0.12767, "Westminster"},
		"EH1 2NG":  {55.948961, -3.190713, "City of Edinburgh"},
		"LS1 1UR":  {53.79648, -1.54785, "Leeds"},
		"BS1 4DJ":  {51.45523, -2.59665, "Bristol, City of"},
		"M1 1AE":   {53.4808, -2.2426, "Manchester"},
	}
	// Synthetic valid postcodes so batches can exceed the 100-item cap.
	for i := 0; i < 150; i++ {
		known[synthPostcode(i)] = fakePostcode{50 + float64(i)/1000, -1, fmt.Sprintf("D%d", i)}
	}
	return &fakePCIO{known: known}
}

func (f *fakePCIO) record(pc string) map[string]any {
	p, ok := f.known[normalizePostcode(pc)]
	if !ok {
		return nil
	}
	return map[string]any{
		"postcode":       normalizePostcode(pc),
		"latitude":       p.lat,
		"longitude":      p.lon,
		"admin_district": p.district,
		"region":         "Test Region",
	}
}

func (f *fakePCIO) handler(t *testing.T) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		f.mu.Lock()
		defer f.mu.Unlock()
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/postcodes":
			var body struct {
				Postcodes    []string `json:"postcodes"`
				Geolocations []struct {
					Latitude  float64 `json:"latitude"`
					Longitude float64 `json:"longitude"`
				} `json:"geolocations"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("fake: bad bulk body: %v", err)
				w.WriteHeader(400)
				return
			}
			results := []map[string]any{}
			if body.Postcodes != nil {
				f.batchSizes = append(f.batchSizes, len(body.Postcodes))
				if len(body.Postcodes) > 100 {
					w.WriteHeader(400)
					_, _ = w.Write([]byte(`{"status":400,"error":"too many"}`))
					return
				}
				for _, q := range body.Postcodes {
					results = append(results, map[string]any{"query": q, "result": f.record(q)})
				}
			} else {
				f.batchSizes = append(f.batchSizes, len(body.Geolocations))
				for _, g := range body.Geolocations {
					var hit []map[string]any
					for pc, p := range f.known {
						if p.lat == g.Latitude && p.lon == g.Longitude {
							hit = append(hit, f.record(pc))
						}
					}
					results = append(results, map[string]any{"query": g, "result": hit})
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"status": 200, "result": results})
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/postcodes/"):
			pc := strings.TrimPrefix(r.URL.Path, "/postcodes/")
			f.gets = append(f.gets, pc)
			rec := f.record(pc)
			if rec == nil {
				w.WriteHeader(404)
				_, _ = w.Write([]byte(`{"status":404,"error":"Postcode not found"}`))
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"status": 200, "result": rec})
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/terminated_postcodes/"):
			if normalizePostcode(strings.TrimPrefix(r.URL.Path, "/terminated_postcodes/")) == "E1W 1UU" {
				_ = json.NewEncoder(w).Encode(map[string]any{"status": 200, "result": map[string]any{"postcode": "E1W 1UU", "year_terminated": 2015}})
				return
			}
			w.WriteHeader(404)
			_, _ = w.Write([]byte(`{"status":404,"error":"Terminated postcode not found"}`))
		default:
			t.Errorf("fake: unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(404)
		}
	})
}

func startFakePCIO(t *testing.T) *fakePCIO {
	t.Helper()
	testenv.Isolate(t)
	fake := newFakePCIO()
	srv := httptest.NewServer(fake.handler(t))
	t.Cleanup(srv.Close)
	t.Setenv("POSTCODES_IO_BASE_URL", srv.URL)
	return fake
}

func runPCIO(t *testing.T, args ...string) (string, string, error) {
	t.Helper()
	cmd := RootCmd()
	cmd.SetArgs(args)
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	err := cmd.Execute()
	return out.String(), errOut.String(), err
}

func TestEnrichBatchesOver100AndPreservesColumns(t *testing.T) {
	fake := startFakePCIO(t)
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	_ = w.Write([]string{"id", "postcode", "note"})
	// 150 synthetic valid postcodes, a duplicate, an unknown, a terminated
	// postcode and a malformed value.
	for i := 0; i < 150; i++ {
		_ = w.Write([]string{fmt.Sprint(i), strings.ToLower(strings.ReplaceAll(synthPostcode(i), " ", "")), fmt.Sprintf("n%d", i)})
	}
	_ = w.Write([]string{"dup", synthPostcode(0), "again"})
	_ = w.Write([]string{"unk", "AB1 2CD", "x"})
	_ = w.Write([]string{"term", "E1W 1UU", "y"})
	_ = w.Write([]string{"bad", "hello", "z"})
	w.Flush()
	path := filepath.Join(t.TempDir(), "in.csv")
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	out, _, err := runPCIO(t, "enrich", path, "--fields", "admin_district,latitude")
	if err != nil {
		t.Fatalf("enrich: %v", err)
	}
	for _, n := range fake.batchSizes {
		if n > 100 {
			t.Fatalf("bulk batch of %d exceeds the 100 cap: %v", n, fake.batchSizes)
		}
	}
	if len(fake.batchSizes) != 2 {
		t.Fatalf("want 2 bulk batches for 151 unique valid inputs, got %v", fake.batchSizes)
	}
	rows, err := csv.NewReader(strings.NewReader(out)).ReadAll()
	if err != nil {
		t.Fatalf("output is not CSV: %v\n%s", err, out)
	}
	if got := strings.Join(rows[0], ","); got != "id,postcode,note,admin_district,latitude,pp_status" {
		t.Fatalf("header = %q", got)
	}
	if len(rows) != 1+154 {
		t.Fatalf("want 154 data rows in input order, got %d", len(rows)-1)
	}
	if r := rows[1]; r[0] != "0" || r[2] != "n0" || r[3] != "D0" || r[5] != "ok" {
		t.Fatalf("first row = %v", r)
	}
	if r := rows[150]; r[0] != "149" || r[3] != "D149" || r[5] != "ok" {
		t.Fatalf("row 150 (second batch) = %v", r)
	}
	if r := rows[151]; r[0] != "dup" || r[3] != "D0" || r[5] != "ok" {
		t.Fatalf("duplicate row = %v", r)
	}
	want := map[string]string{"unk": "not_found", "term": "terminated", "bad": "invalid"}
	for _, r := range rows[152:] {
		if want[r[0]] != r[5] {
			t.Fatalf("row %s status = %q, want %q (row %v)", r[0], r[5], want[r[0]], r)
		}
		if r[3] != "" || r[4] != "" {
			t.Fatalf("row %s should have empty fields, got %v", r[0], r)
		}
	}
}

func TestEnrichReverseUsesLatLonColumns(t *testing.T) {
	startFakePCIO(t)
	path := filepath.Join(t.TempDir(), "stops.csv")
	data := "stop,lat,lon\nA,51.503541,-0.12767\nB,0,0\nC,abc,1\n"
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	out, _, err := runPCIO(t, "enrich", path, "--lat-col", "lat", "--lon-col", "lon", "--fields", "postcode", "--json")
	if err != nil {
		t.Fatalf("enrich reverse: %v", err)
	}
	var got []map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("decode: %v\n%s", err, out)
	}
	if len(got) != 3 {
		t.Fatalf("want 3 rows, got %d: %s", len(got), out)
	}
	if got[0]["postcode"] != "SW1A 2AA" || got[0]["pp_status"] != "ok" || got[0]["stop"] != "A" {
		t.Fatalf("row A = %v", got[0])
	}
	if got[1]["pp_status"] != "not_found" || got[2]["pp_status"] != "invalid" {
		t.Fatalf("rows B/C = %v / %v", got[1], got[2])
	}
}

func TestClosestRanksByDistance(t *testing.T) {
	startFakePCIO(t)
	out, stderr, err := runPCIO(t, "closest", "SW1A2AA", "--sites", "Edinburgh=EH1 2NG,Bristol=BS1 4DJ,Leeds=LS1 1UR,Nowhere=AB1 2CD", "--limit", "0", "--json")
	if err != nil {
		t.Fatalf("closest: %v", err)
	}
	var view closestView
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("decode: %v\n%s", err, out)
	}
	var names []string
	for _, s := range view.Sites {
		names = append(names, s.Name)
	}
	if strings.Join(names, ",") != "Bristol,Leeds,Edinburgh" {
		t.Fatalf("ranking = %v", names)
	}
	if len(view.Unresolved) != 1 || view.Unresolved[0] != "Nowhere" {
		t.Fatalf("unresolved = %v", view.Unresolved)
	}
	if !strings.Contains(stderr, "1 of 4 locations could not be geocoded") {
		t.Fatalf("missing unresolved warning, stderr=%q", stderr)
	}

	out, _, err = runPCIO(t, "closest", "SW1A2AA", "--sites", "Edinburgh=EH1 2NG,Bristol=BS1 4DJ,Leeds=LS1 1UR", "--within", "200km", "--json")
	if err != nil {
		t.Fatalf("closest --within: %v", err)
	}
	view = closestView{}
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatal(err)
	}
	if len(view.Sites) != 1 || view.Sites[0].Name != "Bristol" {
		t.Fatalf("--within 200km sites = %+v", view.Sites)
	}
}

func TestDistanceComputesKmAndSharedAreas(t *testing.T) {
	startFakePCIO(t)
	out, _, err := runPCIO(t, "distance", "sw1a2aa", "EH1 2NG", "--unit", "mi", "--json")
	if err != nil {
		t.Fatalf("distance: %v", err)
	}
	var view distanceView
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("decode: %v\n%s", err, out)
	}
	if view.From != "SW1A 2AA" || view.To != "EH1 2NG" || view.Unit != "mi" {
		t.Fatalf("view = %+v", view)
	}
	if view.Km < 532 || view.Km > 536 || view.Distance != view.Miles {
		t.Fatalf("distance km=%v mi=%v distance=%v", view.Km, view.Miles, view.Distance)
	}
	if view.SharedArea["region"] != "Test Region" {
		t.Fatalf("shared areas = %v", view.SharedArea)
	}
}

// TestPostcodeLookupLocalMatchesSavedSpelling covers the saved-row lookup:
// an auto read saves the API's "SW1A 2AA" spelling, and a later
// --data-source local read must find it whether the caller types the
// compact, lower-case or spaced form.
func TestPostcodeLookupLocalMatchesSavedSpelling(t *testing.T) {
	fake := startFakePCIO(t)
	if _, _, err := runPCIO(t, "postcodes", "lookup", "SW1A2AA", "--json"); err != nil {
		t.Fatalf("auto lookup: %v", err)
	}
	if len(fake.gets) != 1 {
		t.Fatalf("auto lookup should hit the API once, got %v", fake.gets)
	}
	for _, spelling := range []string{"SW1A2AA", "sw1a2aa", "SW1A 2AA"} {
		out, _, err := runPCIO(t, "postcodes", "lookup", spelling, "--data-source", "local", "--json")
		if err != nil {
			t.Fatalf("local lookup %q: %v", spelling, err)
		}
		if !strings.Contains(out, "SW1A 2AA") || !strings.Contains(out, "Westminster") {
			t.Fatalf("local lookup %q output = %s", spelling, out)
		}
	}
	if len(fake.gets) != 1 {
		t.Fatalf("local lookups must not call the API, gets=%v", fake.gets)
	}
}

func TestLocalLookupID(t *testing.T) {
	cases := []struct{ typ, seg, want string }{
		{"postcodes", "SW1A%202AA", "SW1A 2AA"},
		{"postcodes", "sw1a2aa", "SW1A 2AA"},
		{"places", "osgb4000000074553605", "osgb4000000074553605"},
		{"places", "a%2Fb", "a/b"},
	}
	for _, c := range cases {
		if got := localLookupID(c.typ, c.seg); got != c.want {
			t.Errorf("localLookupID(%q, %q) = %q, want %q", c.typ, c.seg, got, c.want)
		}
	}
}
