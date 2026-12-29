// Copyright 2026 Roberto Bissanti and contributors. Licensed under Apache-2.0. See LICENSE.

package ondata

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/parquet-go/parquet-go"
	"github.com/twpayne/go-geom"
	"github.com/twpayne/go-geom/encoding/wkb"
)

func ptr[T any](v T) *T { return &v }

func ring(coords ...float64) []geom.Coord {
	var out []geom.Coord
	for i := 0; i < len(coords); i += 2 {
		out = append(out, geom.Coord{coords[i], coords[i+1]})
	}
	return out
}

func square(x, y, size float64) []geom.Coord {
	return ring(x, y, x+size, y, x+size, y+size, x, y+size, x, y)
}

func wkbBytes(t *testing.T, g geom.T) []byte {
	t.Helper()
	b, err := wkb.Marshal(g, wkb.NDR)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func parquetBytes[T any](t *testing.T, rows []T, opts ...parquet.WriterOption) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := parquet.Write(&buf, rows, opts...); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestDecodeGeometryPointIsInside(t *testing.T) {
	concave := geom.NewPolygon(geom.XY).MustSetCoords([][]geom.Coord{
		ring(0, 0, 10, 0, 10, 10, 9, 10, 9, 1, 1, 1, 1, 10, 0, 10, 0, 0),
	})
	_, lon, lat, err := decodeGeometry(wkbBytes(t, concave))
	if err != nil {
		t.Fatal(err)
	}
	if lat <= 1 || !(lon > 0 && lon < 1 || lon > 9 && lon < 10) {
		t.Errorf("concave: point (%v, %v) is outside the U shape", lon, lat)
	}

	holed := geom.NewPolygon(geom.XY).MustSetCoords([][]geom.Coord{square(0, 0, 10), square(2, 2, 6)})
	_, lon, lat, err = decodeGeometry(wkbBytes(t, holed))
	if err != nil {
		t.Fatal(err)
	}
	if lon > 2 && lon < 8 && lat > 2 && lat < 8 {
		t.Errorf("holed: point (%v, %v) is inside the hole", lon, lat)
	}

	multi := geom.NewMultiPolygon(geom.XY).MustSetCoords([][][]geom.Coord{{square(0, 0, 1)}, {square(20, 20, 4)}})
	g, lon, lat, err := decodeGeometry(wkbBytes(t, multi))
	if err != nil {
		t.Fatal(err)
	}
	if g.Type != "MultiPolygon" || lon != 22 || lat != 22 {
		t.Errorf("multi: got %s (%v, %v), want MultiPolygon (22, 22)", g.Type, lon, lat)
	}

	for name, raw := range map[string][]byte{
		"garbage": []byte("nope"),
		"point":   wkbBytes(t, geom.NewPointFlat(geom.XY, []float64{1, 2})),
	} {
		if _, _, _, err := decodeGeometry(raw); err == nil {
			t.Errorf("%s geometry accepted", name)
		}
	}
}

// dataset serves an index and one parcel file, whose release can be changed.
type dataset struct {
	*httptest.Server
	release   string
	downloads int
	notMod    int
	badWKB    bool
}

func newDataset(t *testing.T) *dataset {
	t.Helper()
	d := &dataset{release: "2026-09-23"}
	d.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/"+IndexFileName) {
			day, _ := time.Parse(time.DateOnly, d.release)
			rel := ptr(int32(day.Unix() / 86400))
			_, _ = w.Write(parquetBytes(t, []IndexEntry{
				{Comune: "A001", CODISTAT: "001001", NomeISTAT: "Prova", NomeCatasto: ptr("PROVA"), Rilascio: rel, URL: ptr(d.URL + "/rilascio=" + d.release + "/A001_particelle.parquet")},
				{Comune: "A116", NomeISTAT: "Ala", Nota: ptr("assente dalla fonte")},
				{Comune: "M267", NomeISTAT: "Zapponeta", Nota: ptr("nel file di Manfredonia"), CercaIn: ptr("E885")},
				{Comune: "X999", NomeISTAT: "Altrove", URL: ptr("https://example.com/X999_particelle.parquet")},
			}))
			return
		}
		if r.Header.Get("If-Modified-Since") != "" {
			d.notMod++
			w.WriteHeader(http.StatusNotModified)
			return
		}
		d.downloads++
		row := func(sezione *string, x float64) ParcelRow {
			return ParcelRow{
				parcelKey: parcelKey{InspireID: "id", Sezione: sezione, Foglio: "0002", Particella: "7"},
				Geometry:  wkbBytes(t, geom.NewPolygon(geom.XY).MustSetCoords([][]geom.Coord{square(x, 40, 2)})),
			}
		}
		if d.badWKB {
			bad := row(nil, 1)
			bad.Geometry = []byte("not WKB")
			_, _ = w.Write(parquetBytes(t, []ParcelRow{row(nil, 1), bad}, parquet.KeyValueMetadata("rilascio", d.release)))
			return
		}
		other := row(ptr("A"), 1)
		other.Particella = "8"
		_, _ = w.Write(parquetBytes(t, []ParcelRow{other, row(ptr("A"), 10), row(ptr("B"), 14)},
			parquet.KeyValueMetadata("rilascio", d.release)))
	}))
	t.Cleanup(d.Close)
	return d
}

func TestLookupParcel(t *testing.T) {
	d := newDataset(t)
	c := &Client{HTTP: d.Client(), CacheDir: t.TempDir(), SourceURL: d.URL, CacheTTL: time.Hour}
	ctx := context.Background()

	res, err := c.LookupParcel(ctx, "a001", "", "2", "7")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Parcels) != 2 || res.Parcels[0].Lon != 11 || res.Parcels[0].Lat != 41 || res.Parcels[1].Lon != 15 {
		t.Fatalf("want both sezioni at lon 11 and 15, got %+v", res.Parcels)
	}
	if res.ComuneName != "PROVA" || res.Release != "2026-09-23" || res.File != "A001_particelle.parquet" {
		t.Errorf("unexpected provenance: %+v", res)
	}

	res, err = c.LookupParcel(ctx, "A001", "b", "0002", "7")
	if err != nil || len(res.Parcels) != 1 || res.Parcels[0].Sezione != "B" || res.Parcels[0].Geometry.Type != "Polygon" {
		t.Fatalf("sezione filter: %+v, %v", res, err)
	}

	for _, tc := range []struct {
		comune, sezione, foglio, particella string
		target                              error
		want                                string
	}{
		{"A001", "C", "2", "7", ErrNotFound, "exists in sezione: A, B"},
		{"A001", "", "9", "7", ErrNotFound, "nearest existing foglio is 0002"},
		{"A001", "", "2", "99", ErrNotFound, "not represented in this geometry dataset"},
		{"A116", "", "1", "1", ErrComuneNoData, "assente dalla fonte"},
		{"M267", "", "1", "1", ErrComuneNoData, "retry with --comune E885"},
		{"Z000", "", "1", "1", ErrComuneNotIndexed, "Z000"},
	} {
		_, err := c.LookupParcel(ctx, tc.comune, tc.sezione, tc.foglio, tc.particella)
		if !errors.Is(err, tc.target) || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%+v: got error %v", tc, err)
		}
	}
	if _, err := c.LookupParcel(ctx, "X999", "", "1", "1"); err == nil || !strings.Contains(err.Error(), "unexpected parcel file URL") {
		t.Errorf("URL outside the dataset followed: %v", err)
	}
}

func TestParcelFileIsRevalidatedAndFollowsReleases(t *testing.T) {
	d := newDataset(t)
	// A tiny TTL makes every lookup revalidate.
	c := &Client{HTTP: d.Client(), CacheDir: t.TempDir(), SourceURL: d.URL, CacheTTL: time.Nanosecond}
	lookup := func(want string) {
		t.Helper()
		res, err := c.LookupParcel(context.Background(), "A001", "A", "2", "7")
		if err != nil {
			t.Fatal(err)
		}
		if res.Release != want {
			t.Fatalf("release = %s, want %s", res.Release, want)
		}
	}
	lookup("2026-09-23")
	lookup("2026-09-23")
	if d.downloads != 1 || d.notMod != 1 {
		t.Fatalf("downloads=%d notModified=%d, want the unchanged file revalidated only", d.downloads, d.notMod)
	}
	d.release = "2027-03-23"
	lookup("2027-03-23")
	if d.downloads != 2 {
		t.Fatalf("downloads=%d, want the new release downloaded in full", d.downloads)
	}
	// Even a fresh copy is replaced once the index names another release.
	c.CacheTTL = time.Hour
	if _, err := c.fetch(context.Background(), d.URL+"/x/A001_particelle.parquet", "2027-09-23"); err != nil || d.downloads != 3 {
		t.Fatalf("downloads=%d err=%v, want a fresh copy of another release replaced", d.downloads, err)
	}
}

func TestRefreshWithBrokenGeometryKeepsCachedParcels(t *testing.T) {
	d := newDataset(t)
	c := &Client{HTTP: d.Client(), CacheDir: t.TempDir(), SourceURL: d.URL, CacheTTL: time.Nanosecond}
	if _, err := c.LookupParcel(context.Background(), "A001", "A", "2", "7"); err != nil {
		t.Fatal(err)
	}
	d.release, d.badWKB = "2027-03-23", true
	res, err := c.LookupParcel(context.Background(), "A001", "A", "2", "7")
	if err != nil || d.downloads != 2 {
		t.Fatalf("downloads=%d err=%v, want the refresh attempted and the cached copy used", d.downloads, err)
	}
	if res.Release != "2026-09-23" || res.Parcels[0].Lon != 11 {
		t.Fatalf("want the previous release, got %s %+v", res.Release, res.Parcels)
	}
}

// Another process can refresh the shared cache in the middle of a lookup.
func TestParcelReadsSurviveCacheReplacement(t *testing.T) {
	path := filepath.Join(t.TempDir(), "A001_particelle.parquet")
	write := func(id string, x float64) {
		t.Helper()
		row := ParcelRow{parcelKey: parcelKey{InspireID: id}, Geometry: wkbBytes(t, geom.NewPolygon(geom.XY).MustSetCoords([][]geom.Coord{square(x, 40, 2)}))}
		if err := os.WriteFile(path+".new", parquetBytes(t, []ParcelRow{row}), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(path+".new", path); err != nil {
			t.Fatal(err)
		}
	}
	write("old", 10)
	f, pf, err := openParquet(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	write("new", 14)
	parcels, err := readParcels(pf, []int64{0})
	if err != nil || parcels[0].InspireID != "old" || parcels[0].Lon != 11 {
		t.Fatalf("got %+v, %v; want the row from the file the lookup opened", parcels, err)
	}
}
