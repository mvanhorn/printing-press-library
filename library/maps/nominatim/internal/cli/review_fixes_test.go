// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/maps/nominatim/internal/cliutil/testenv"
)

const fakePlaceJSON = `{"place_id":1,"osm_type":"way","osm_id":5,"lat":"48.8584","lon":"2.2945","category":"tourism","type":"attraction","place_rank":30,"importance":0.9,"name":"Eiffel Tower","display_name":"Eiffel Tower, Paris"}`

func fakeNominatim(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/status"):
			_, _ = w.Write([]byte(`{"status":0,"message":"OK","data_updated":"2020-01-01T00:00:00+00:00"}`))
		case strings.HasSuffix(r.URL.Path, "/reverse"):
			_, _ = w.Write([]byte(fakePlaceJSON))
		default:
			_, _ = w.Write([]byte("[" + fakePlaceJSON + "]"))
		}
	}))
	t.Cleanup(srv.Close)
	t.Setenv("NOMINATIM_BASE_URL", srv.URL)
	return srv
}

// --agent compacts output; place results must keep their coordinates.
func TestAgentOutputKeepsCoordinates(t *testing.T) {
	for _, args := range [][]string{
		{"geocode", "--query", "Eiffel Tower", "--agent"},
		{"lookup", "--osm-ids", "W5", "--agent"},
		{"reverse", "--lat", "48.8584", "--lon", "2.2945", "--agent"},
	} {
		t.Run(args[0], func(t *testing.T) {
			testenv.Isolate(t)
			fakeNominatim(t)
			cmd := RootCmd()
			cmd.SetArgs(args)
			var out bytes.Buffer
			cmd.SetOut(&out)
			cmd.SetErr(&bytes.Buffer{})
			if err := cmd.Execute(); err != nil {
				t.Fatalf("%v: %v\n%s", args, err, out.String())
			}
			if !strings.Contains(out.String(), `"lat"`) || !strings.Contains(out.String(), `"lon"`) {
				t.Fatalf("%v --agent dropped coordinates:\n%s", args, out.String())
			}
		})
	}
}

// A stale freshness check still delivers its report before exiting 1.
func TestFreshnessStaleStillDelivers(t *testing.T) {
	testenv.Isolate(t)
	fakeNominatim(t)
	outFile := filepath.Join(t.TempDir(), "report.json")
	cmd := RootCmd()
	cmd.SetArgs([]string{"freshness", "--max-age", "48h", "--json", "--deliver", "file:" + outFile})
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})
	err := cmd.Execute()
	var ce *cliError
	if !errors.As(err, &ce) || ce.code != 1 {
		t.Fatalf("err = %v, want exit 1", err)
	}
	raw, rerr := os.ReadFile(outFile)
	if rerr != nil {
		t.Fatalf("--deliver file not written: %v", rerr)
	}
	var got freshnessView
	if jerr := json.Unmarshal(raw, &got); jerr != nil || !got.Stale {
		t.Fatalf("delivered report = %s (err %v)", raw, jerr)
	}
}
