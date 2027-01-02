// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/maps/geo-api-gouv/internal/store"
)

// Finding 1: a missing code is "unknown" only against a complete mirror.
func TestClassifyInseeCodesIncompleteMirrorIsUnverified(t *testing.T) {
	res := classifyInseeCodes([]string{"75056", "99999"}, map[string]geoCommune{}, map[string]auditFormer{}, false)
	if res.Summary.Unverified != 2 || res.Summary.Unknown != 0 || res.Codes[0].Status != "unverified" {
		t.Fatalf("incomplete mirror must not report unknown: %+v", res)
	}
	res = classifyInseeCodes([]string{"99999"}, map[string]geoCommune{}, map[string]auditFormer{}, true)
	if res.Codes[0].Status != "unknown" {
		t.Fatalf("complete mirror should report unknown: %+v", res)
	}
}

func TestGeoMirrorComplete(t *testing.T) {
	ctx := context.Background()
	db, err := store.OpenWithContext(ctx, filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if ok, err := geoMirrorComplete(ctx, db, "communes"); err != nil || ok {
		t.Fatalf("no sync state must be incomplete: %v %v", ok, err)
	}
	// Only regions synced: communes still incomplete (the Greptile repro).
	if err := db.SaveSyncState("regions", "", 18); err != nil {
		t.Fatal(err)
	}
	if ok, _ := geoMirrorComplete(ctx, db, "communes"); ok {
		t.Fatal("regions sync must not make communes complete")
	}
	// An interrupted walk leaves last_attempt_complete = 0.
	if err := db.SaveSyncCursor("communes", "page-2"); err != nil {
		t.Fatal(err)
	}
	if ok, _ := geoMirrorComplete(ctx, db, "communes"); ok {
		t.Fatal("interrupted sync must be incomplete")
	}
	if err := db.SaveSyncState("communes", "", 34969); err != nil {
		t.Fatal(err)
	}
	if ok, err := geoMirrorComplete(ctx, db, "communes"); err != nil || !ok {
		t.Fatalf("finished sync must be complete: %v %v", ok, err)
	}
}

// Finding 2: array params go out as one csv value (collectionFormat: csv).
func TestArrayQueryParamIsCSV(t *testing.T) {
	got := appendArrayQueryParam("/communes", "fields", "nom,code", "form", false)
	u, err := url.Parse(got)
	if err != nil {
		t.Fatal(err)
	}
	if vals := u.Query()["fields"]; len(vals) != 1 || vals[0] != "nom,code" {
		t.Fatalf("want fields=nom,code, got %q", got)
	}
}

func TestNoExplodedFormArraysInGeneratedCallers(t *testing.T) {
	exploded := regexp.MustCompile(`"form", true\)|QueryStyle: "form", QueryExplode: true`)
	files, _ := filepath.Glob("*.go")
	files = append(files, filepath.Join("..", "mcp", "tools.go"))
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if exploded.Match(b) {
			t.Errorf("%s sends an exploded form array; the API Géo spec uses collectionFormat: csv", f)
		}
	}
}

// Finding 3: local reads strip the appended query and apply fields.
func TestSplitLocalReadPath(t *testing.T) {
	path, params, fields, unsupported := splitLocalReadPath("/communes/75056?fields=nom%2Ccode", map[string]string{"format": "json"})
	if path != "/communes/75056" || params["format"] != "json" || len(unsupported) != 0 {
		t.Fatalf("bad split: %q %v %v", path, params, unsupported)
	}
	if _, ok := params["fields"]; ok || strings.Join(fields, ",") != "nom,code" {
		t.Fatalf("fields must be lifted out as a projection: %v %v", params, fields)
	}
	_, _, _, unsupported = splitLocalReadPath("/communes?type=arrondissement-municipal", nil)
	if len(unsupported) != 1 || unsupported[0] != "type" {
		t.Fatalf("type must be rejected locally: %v", unsupported)
	}
}

func TestProjectLocalFields(t *testing.T) {
	got := projectLocalFields(json.RawMessage(`{"nom":"Paris","code":"75056","population":1}`), []string{"nom"})
	if string(got) != `{"nom":"Paris"}` {
		t.Fatalf("projection wrong: %s", got)
	}
}

// Finding 4: sort on full precision, round only for display.
func TestNearestCommunesSortsOnFullPrecision(t *testing.T) {
	// Both centres round to the same 0.01 km distance; code "A" sorts first
	// on ties, but "B" is a few metres nearer and must win --limit 1.
	communes := []geoCommune{
		{Code: "A", Nom: "Farther", Population: 1, Centre: &geoPoint{Coordinates: []float64{0, 0.009}}},
		{Code: "B", Nom: "Nearer", Population: 1, Centre: &geoPoint{Coordinates: []float64{0, 0.00895}}},
	}
	rows := nearestCommunes(communes, 0, 0, 0, 0, 1)
	if len(rows) != 1 || rows[0].Code != "B" {
		t.Fatalf("nearest must be B, got %+v", rows)
	}
	if rows[0].DistanceKm != 1.0 {
		t.Fatalf("display distance should still be rounded, got %v", rows[0].DistanceKm)
	}
}
