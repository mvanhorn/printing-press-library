// Copyright 2026 Roberto Bissanti and contributors. Licensed under Apache-2.0. See LICENSE.

package ondata

import (
	"fmt"
	"math"
	"sort"

	"github.com/twpayne/go-geom"
	"github.com/twpayne/go-geom/encoding/wkb"
)

// Geometry is a GeoJSON Polygon or MultiPolygon, longitude first.
type Geometry struct {
	Type        string `json:"type"`
	Coordinates any    `json:"coordinates"`
}

// decodeGeometry parses a WKB Polygon or MultiPolygon and returns it as
// GeoJSON together with a representative point guaranteed to fall inside it.
func decodeGeometry(raw []byte) (*Geometry, float64, float64, error) {
	out, polygons, err := parseGeometry(raw)
	if err != nil {
		return nil, 0, 0, err
	}
	var lon, lat, width float64
	for _, p := range polygons {
		if x, y, w := pointOnSurface(p); w > width {
			lon, lat, width = x, y, w
		}
	}
	if width <= 0 {
		return nil, 0, 0, fmt.Errorf("parcel geometry has no interior")
	}
	// The source has 8 decimals (about 1mm); drop interpolation noise beyond that.
	return out, math.Round(lon*1e8) / 1e8, math.Round(lat*1e8) / 1e8, nil
}

// parseGeometry parses a WKB Polygon or MultiPolygon as GeoJSON and as a list
// of polygons.
func parseGeometry(raw []byte) (*Geometry, [][][]geom.Coord, error) {
	g, err := wkb.Unmarshal(raw)
	if err != nil {
		return nil, nil, fmt.Errorf("decode parcel geometry: %w", err)
	}
	switch g := g.(type) {
	case *geom.Polygon:
		c := g.Coords()
		return &Geometry{Type: "Polygon", Coordinates: c}, [][][]geom.Coord{c}, nil
	case *geom.MultiPolygon:
		c := g.Coords()
		return &Geometry{Type: "MultiPolygon", Coordinates: c}, c, nil
	default:
		return nil, nil, fmt.Errorf("unsupported parcel geometry %T", g)
	}
}

// pointOnSurface returns the midpoint of the widest interior span along a
// horizontal line near the middle of the polygon, and that span's width.
// Unlike a centroid it never falls outside concave parcels or inside holes.
// The previous ondata dataset published its points with the same method, so
// coordinates of unchanged parcels stay the same.
func pointOnSurface(rings [][]geom.Coord) (x, y, width float64) {
	if len(rings) == 0 {
		return 0, 0, 0
	}
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, c := range rings[0] {
		lo, hi = math.Min(lo, c[1]), math.Max(hi, c[1])
	}
	// Scan halfway between the vertices closest to the middle, so the line
	// never passes through a vertex.
	mid, below, above := (lo+hi)/2, lo, hi
	for _, ring := range rings {
		for _, c := range ring {
			if c[1] <= mid {
				below = math.Max(below, c[1])
			} else {
				above = math.Min(above, c[1])
			}
		}
	}
	y = (below + above) / 2
	var xs []float64
	for _, ring := range rings {
		for i := 0; i+1 < len(ring); i++ {
			p, q := ring[i], ring[i+1]
			if (p[1] > y) != (q[1] > y) {
				xs = append(xs, p[0]+(y-p[1])/(q[1]-p[1])*(q[0]-p[0]))
			}
		}
	}
	sort.Float64s(xs)
	for i := 0; i+1 < len(xs); i += 2 {
		if w := xs[i+1] - xs[i]; w > width {
			x, width = (xs[i]+xs[i+1])/2, w
		}
	}
	return x, y, width
}
