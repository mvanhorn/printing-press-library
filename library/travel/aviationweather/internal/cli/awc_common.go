// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written shared helpers for the aviationweather novel commands.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/spf13/cobra"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/travel/aviationweather/internal/client"
)

// awcNotice is attached to every computed result: AWC data is advisory.
const awcNotice = "Not for flight-critical use. Get an official weather briefing before flight."

// flexFloat decodes AWC numeric fields that arrive as numbers, numeric
// strings ("39.29"), or visibility strings with a "+" suffix ("10+").
type flexFloat struct {
	Value float64
	Valid bool
	Plus  bool
	Minus bool // reported as below the value, e.g. "M1/4"
}

func (f *flexFloat) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	if s == "null" || s == "" {
		return nil
	}
	if strings.HasPrefix(s, `"`) {
		var str string
		if err := json.Unmarshal(b, &str); err != nil {
			return nil
		}
		s = strings.TrimSpace(str)
	}
	if strings.HasPrefix(s, "M") || strings.HasPrefix(s, "P") {
		f.Minus = s[0] == 'M'
		f.Plus = s[0] == 'P'
		s = s[1:]
	}
	if strings.HasSuffix(s, "+") {
		f.Plus = true
		s = strings.TrimSuffix(s, "+")
	}
	if v, ok := parseFraction(s); ok {
		f.Value, f.Valid = v, true
	}
	return nil
}

// parseFraction parses "10", "1.5", "1/2" and "1 1/2".
func parseFraction(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	if v, err := strconv.ParseFloat(s, 64); err == nil {
		return v, true
	}
	total := 0.0
	for _, part := range strings.Fields(s) {
		if num, den, ok := strings.Cut(part, "/"); ok {
			n, err1 := strconv.ParseFloat(num, 64)
			d, err2 := strconv.ParseFloat(den, 64)
			if err1 != nil || err2 != nil || d == 0 {
				return 0, false
			}
			total += n / d
			continue
		}
		v, err := strconv.ParseFloat(part, 64)
		if err != nil {
			return 0, false
		}
		total += v
	}
	return total, true
}

// windDir decodes wdir, which is a number of degrees true or "VRB".
type windDir struct {
	Degrees  float64
	Valid    bool
	Variable bool
}

func (w *windDir) UnmarshalJSON(b []byte) error {
	s := strings.Trim(strings.TrimSpace(string(b)), `"`)
	if s == "null" || s == "" {
		return nil
	}
	if strings.EqualFold(s, "VRB") {
		w.Variable, w.Valid = true, true
		return nil
	}
	if v, err := strconv.ParseFloat(s, 64); err == nil {
		w.Degrees, w.Valid = v, true
	}
	return nil
}

type awcCloud struct {
	Cover string    `json:"cover"`
	Base  flexFloat `json:"base"`
}

type awcMetar struct {
	IcaoID     string     `json:"icaoId"`
	Name       string     `json:"name"`
	ObsTime    int64      `json:"obsTime"`
	ReportTime string     `json:"reportTime"`
	Temp       flexFloat  `json:"temp"`
	Dewp       flexFloat  `json:"dewp"`
	Wdir       windDir    `json:"wdir"`
	Wspd       flexFloat  `json:"wspd"`
	Wgst       flexFloat  `json:"wgst"`
	Visib      flexFloat  `json:"visib"`
	Altim      flexFloat  `json:"altim"`
	VertVis    flexFloat  `json:"vertVis"`
	FltCat     string     `json:"fltCat"`
	RawOb      string     `json:"rawOb"`
	Lat        flexFloat  `json:"lat"`
	Lon        flexFloat  `json:"lon"`
	Clouds     []awcCloud `json:"clouds"`
}

type awcRunway struct {
	ID        string    `json:"id"`
	Dimension string    `json:"dimension"`
	Surface   string    `json:"surface"`
	Alignment flexFloat `json:"alignment"`
}

type awcAirport struct {
	IcaoID  string      `json:"icaoId"`
	Name    string      `json:"name"`
	State   string      `json:"state"`
	Country string      `json:"country"`
	Lat     flexFloat   `json:"lat"`
	Lon     flexFloat   `json:"lon"`
	Elev    flexFloat   `json:"elev"`
	Magdec  string      `json:"magdec"`
	Runways []awcRunway `json:"runways"`
}

type awcPoint struct {
	Lat flexFloat `json:"lat"`
	Lon flexFloat `json:"lon"`
}

// awcPolygons decodes advisory coords, which are either one polygon
// ([{lat,lon},...]) or several ([[{lat,lon},...],...]) for multi-area SIGMETs.
type awcPolygons [][]awcPoint

func (p *awcPolygons) UnmarshalJSON(b []byte) error {
	var one []awcPoint
	if err := json.Unmarshal(b, &one); err == nil {
		if len(one) > 0 {
			*p = awcPolygons{one}
		}
		return nil
	}
	var many [][]awcPoint
	if err := json.Unmarshal(b, &many); err == nil {
		*p = many
	}
	return nil
}

// touchesRoute reports whether any polygon touches the route corridor.
func (p awcPolygons) touchesRoute(samples [][2]float64, corridorNM float64) bool {
	for _, poly := range p {
		if polygonTouchesRoute(poly, samples, corridorNM) {
			return true
		}
	}
	return false
}

// awcGetJSON issues one GET with format=json and decodes into out.
func awcGetJSON(ctx context.Context, c *client.Client, path string, params map[string]string, out any) error {
	p := map[string]string{"format": "json"}
	for k, v := range params {
		p[k] = v
	}
	data, err := c.Get(ctx, path, p)
	if err != nil {
		return err
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		data = json.RawMessage("[]")
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("decoding %s response: %w", path, err)
	}
	return nil
}

// normalizeIDs upper-cases and comma-joins station identifiers.
func normalizeIDs(args []string) []string {
	var out []string
	for _, a := range args {
		for _, part := range strings.Split(a, ",") {
			part = strings.ToUpper(strings.TrimSpace(part))
			if part != "" {
				out = append(out, part)
			}
		}
	}
	return out
}

// ceilingFt returns the lowest broken, overcast or obscured layer base, or the
// vertical visibility when the sky is obscured.
func ceilingFt(clouds []awcCloud, vertVis flexFloat) (float64, bool) {
	best, ok := 0.0, false
	for _, cl := range clouds {
		switch strings.ToUpper(cl.Cover) {
		case "BKN", "OVC", "OVX":
			if cl.Base.Valid && (!ok || cl.Base.Value < best) {
				best, ok = cl.Base.Value, true
			}
		}
	}
	if vertVis.Valid {
		vv := vertVis.Value
		if vv < 100 { // reported in hundreds of feet
			vv *= 100
		}
		if !ok || vv < best {
			best, ok = vv, true
		}
	}
	return best, ok
}

// flightCategory applies the FAA ceiling/visibility thresholds.
func flightCategory(ceil float64, hasCeil bool, vis float64, hasVis bool) string {
	if !hasCeil && !hasVis {
		return ""
	}
	switch {
	case (hasCeil && ceil < 500) || (hasVis && vis < 1):
		return "LIFR"
	case (hasCeil && ceil < 1000) || (hasVis && vis < 3):
		return "IFR"
	case (hasCeil && ceil <= 3000) || (hasVis && vis <= 5):
		return "MVFR"
	default:
		return "VFR"
	}
}

// categoryRank orders categories worst (0) to best (3); unknown sorts last.
func categoryRank(cat string) int {
	switch strings.ToUpper(cat) {
	case "LIFR":
		return 0
	case "IFR":
		return 1
	case "MVFR":
		return 2
	case "VFR":
		return 3
	}
	return 4
}

func validCategory(cat string) bool { return categoryRank(cat) < 4 }

// metarCategory prefers AWC's own fltCat and falls back to computing it.
func metarCategory(m awcMetar) string {
	if validCategory(m.FltCat) {
		return strings.ToUpper(m.FltCat)
	}
	ceil, hasCeil := ceilingFt(m.Clouds, m.VertVis)
	return flightCategory(ceil, hasCeil, m.Visib.Value, m.Visib.Valid)
}

func optFloat(f flexFloat) *float64 {
	if !f.Valid {
		return nil
	}
	v := f.Value
	return &v
}

func optCeiling(clouds []awcCloud, vv flexFloat) *float64 {
	if c, ok := ceilingFt(clouds, vv); ok {
		return &c
	}
	return nil
}

func windText(dir windDir, spd, gst flexFloat) string {
	if !spd.Valid {
		return ""
	}
	if spd.Value == 0 {
		return "calm"
	}
	d := "VRB"
	if !dir.Variable && dir.Valid {
		d = fmt.Sprintf("%03.0f", dir.Degrees)
	}
	s := fmt.Sprintf("%s@%.0fkt", d, spd.Value)
	if gst.Valid && gst.Value > 0 {
		s += fmt.Sprintf(" G%.0f", gst.Value)
	}
	return s
}

const earthRadiusNM = 3440.065

func haversineNM(lat1, lon1, lat2, lon2 float64) float64 {
	r := math.Pi / 180
	dLat := (lat2 - lat1) * r
	dLon := (lon2 - lon1) * r
	a := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Cos(lat1*r)*math.Cos(lat2*r)*math.Sin(dLon/2)*math.Sin(dLon/2)
	return 2 * earthRadiusNM * math.Asin(math.Min(1, math.Sqrt(a)))
}

// bboxAround returns "lat0,lon0,lat1,lon1" covering radiusNM around a point,
// rounded outward to three decimals as AWC requires.
func bboxAround(lat, lon, radiusNM float64) string {
	dLat := radiusNM / 60
	cos := math.Cos(lat * math.Pi / 180)
	if cos < 0.05 {
		cos = 0.05
	}
	dLon := radiusNM / (60 * cos)
	return formatBBox(lat-dLat, lon-dLon, lat+dLat, lon+dLon)
}

func formatBBox(lat0, lon0, lat1, lon1 float64) string {
	clampLat := func(v float64) float64 { return math.Max(-90, math.Min(90, v)) }
	clampLon := func(v float64) float64 { return math.Max(-180, math.Min(180, v)) }
	down := func(v float64) float64 { return math.Floor(v*1000) / 1000 }
	up := func(v float64) float64 { return math.Ceil(v*1000) / 1000 }
	return fmt.Sprintf("%.3f,%.3f,%.3f,%.3f", down(clampLat(lat0)), down(clampLon(lon0)), up(clampLat(lat1)), up(clampLon(lon1)))
}

// routeSamples interpolates points every ~stepNM along the polyline.
func routeSamples(pts [][2]float64, stepNM float64) [][2]float64 {
	if len(pts) <= 1 {
		return pts
	}
	var out [][2]float64
	for i := 0; i < len(pts)-1; i++ {
		a, b := pts[i], pts[i+1]
		d := haversineNM(a[0], a[1], b[0], b[1])
		n := int(math.Ceil(d / stepNM))
		if n < 1 {
			n = 1
		}
		for k := 0; k < n; k++ {
			t := float64(k) / float64(n)
			out = append(out, [2]float64{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t})
		}
	}
	return append(out, pts[len(pts)-1])
}

// pointInPolygon is a ray-cast test on lat/lon vertices.
func pointInPolygon(lat, lon float64, poly []awcPoint) bool {
	in := false
	n := len(poly)
	for i, j := 0, n-1; i < n; j, i = i, i+1 {
		yi, xi := poly[i].Lat.Value, poly[i].Lon.Value
		yj, xj := poly[j].Lat.Value, poly[j].Lon.Value
		if (yi > lat) != (yj > lat) {
			x := (xj-xi)*(lat-yi)/(yj-yi) + xi
			if lon < x {
				in = !in
			}
		}
	}
	return in
}

// polygonTouchesRoute reports whether a hazard polygon contains a route
// point or any polygon edge comes within corridorNM of any route segment.
// Distances use a local flat-earth projection, which is accurate enough at
// corridor scales.
func polygonTouchesRoute(poly []awcPoint, samples [][2]float64, corridorNM float64) bool {
	var valid []awcPoint
	for _, p := range poly {
		if p.Lat.Valid && p.Lon.Valid {
			valid = append(valid, p)
		}
	}
	if len(valid) == 0 {
		return false
	}
	for _, s := range samples {
		if len(valid) >= 3 && pointInPolygon(s[0], s[1], valid) {
			return true
		}
	}
	segs := samples
	if len(segs) == 1 {
		segs = [][2]float64{samples[0], samples[0]}
	}
	for i := 0; i+1 < len(segs); i++ {
		for j := range valid {
			k := (j + 1) % len(valid)
			if len(valid) == 1 {
				k = j
			}
			e1 := [2]float64{valid[j].Lat.Value, valid[j].Lon.Value}
			e2 := [2]float64{valid[k].Lat.Value, valid[k].Lon.Value}
			if segmentDistanceNM(segs[i], segs[i+1], e1, e2) <= corridorNM {
				return true
			}
		}
	}
	return false
}

// segmentDistanceNM is the minimum distance between segments ab and cd
// (lat/lon pairs), zero when they cross.
func segmentDistanceNM(a, b, c, d [2]float64) float64 {
	refLat := (a[0] + b[0] + c[0] + d[0]) / 4 * math.Pi / 180
	proj := func(p [2]float64) [2]float64 {
		return [2]float64{p[1] * 60 * math.Cos(refLat), p[0] * 60}
	}
	pa, pb, pc, pd := proj(a), proj(b), proj(c), proj(d)
	cross := func(o, p, q [2]float64) float64 {
		return (p[0]-o[0])*(q[1]-o[1]) - (p[1]-o[1])*(q[0]-o[0])
	}
	d1, d2 := cross(pc, pd, pa), cross(pc, pd, pb)
	d3, d4 := cross(pa, pb, pc), cross(pa, pb, pd)
	if ((d1 > 0) != (d2 > 0)) && ((d3 > 0) != (d4 > 0)) && d1 != 0 && d2 != 0 && d3 != 0 && d4 != 0 {
		return 0
	}
	return math.Min(math.Min(pointSegNM(pa, pc, pd), pointSegNM(pb, pc, pd)),
		math.Min(pointSegNM(pc, pa, pb), pointSegNM(pd, pa, pb)))
}

func pointSegNM(p, a, b [2]float64) float64 {
	dx, dy := b[0]-a[0], b[1]-a[1]
	t := 0.0
	if l := dx*dx + dy*dy; l > 0 {
		t = math.Max(0, math.Min(1, ((p[0]-a[0])*dx+(p[1]-a[1])*dy)/l))
	}
	return math.Hypot(p[0]-(a[0]+t*dx), p[1]-(a[1]+t*dy))
}

// minDistanceToRouteNM is the shortest great-circle distance from a point to
// the route polyline: the cross-track distance to each segment when the
// point projects onto it, otherwise the distance to the nearer endpoint.
// Measuring to segments (not to sample points) keeps small corridors exact.
func minDistanceToRouteNM(lat, lon float64, route [][2]float64) float64 {
	if len(route) == 0 {
		return math.Inf(1)
	}
	if len(route) == 1 {
		return haversineNM(lat, lon, route[0][0], route[0][1])
	}
	best := math.Inf(1)
	for i := 0; i+1 < len(route); i++ {
		if d := segmentCrossTrackNM(lat, lon, route[i], route[i+1]); d < best {
			best = d
		}
	}
	return best
}

func segmentCrossTrackNM(lat, lon float64, a, b [2]float64) float64 {
	dAP := haversineNM(a[0], a[1], lat, lon)
	dAB := haversineNM(a[0], a[1], b[0], b[1])
	dBP := haversineNM(b[0], b[1], lat, lon)
	endpoint := math.Min(dAP, dBP)
	if dAB < 1e-9 {
		return dAP
	}
	d13 := dAP / earthRadiusNM
	brg := func(p, q [2]float64) float64 {
		r := math.Pi / 180
		y := math.Sin((q[1]-p[1])*r) * math.Cos(q[0]*r)
		x := math.Cos(p[0]*r)*math.Sin(q[0]*r) - math.Sin(p[0]*r)*math.Cos(q[0]*r)*math.Cos((q[1]-p[1])*r)
		return math.Atan2(y, x)
	}
	dTheta := brg(a, [2]float64{lat, lon}) - brg(a, b)
	xt := math.Asin(math.Max(-1, math.Min(1, math.Sin(d13)*math.Sin(dTheta))))
	if math.Cos(dTheta) < 0 {
		return endpoint // projects before the segment start
	}
	along := math.Acos(math.Max(-1, math.Min(1, math.Cos(d13)/math.Cos(xt)))) * earthRadiusNM
	if along > dAB {
		return endpoint // projects past the segment end
	}
	return math.Abs(xt) * earthRadiusNM
}

// runwayLengthFt parses "10007x200" into 10007.
func runwayLengthFt(dim string) float64 {
	l, _, _ := strings.Cut(strings.ToLower(dim), "x")
	v, err := strconv.ParseFloat(strings.TrimSpace(l), 64)
	if err != nil {
		return 0
	}
	return v
}

func longestRunwayFt(a awcAirport) float64 {
	best := 0.0
	for _, r := range a.Runways {
		if l := runwayLengthFt(r.Dimension); l > best {
			best = l
		}
	}
	return best
}

// parseMagdec turns "15E" into +15 and "3W" into -3 degrees.
func parseMagdec(s string) float64 {
	s = strings.ToUpper(strings.TrimSpace(s))
	if s == "" {
		return 0
	}
	sign := 1.0
	if strings.HasSuffix(s, "W") {
		sign = -1
	}
	v, err := strconv.ParseFloat(strings.TrimRight(s, "EW"), 64)
	if err != nil {
		return 0
	}
	return sign * v
}

func sortedKeys(m map[string]int) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// truncateText keeps raw bulletin text bounded in agent output.
func truncateText(s string, n int) string {
	s = strings.TrimSpace(s)
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "..."
}

// awcInputErr reports invalid command input with the usage exit code. Under
// --dry-run --json it also writes the standard {"success": false,
// "dry_run": true, "error": ...} result, so agents previewing a bad call get
// a readable JSON failure instead of empty stdout.
func awcInputErr(cmd *cobra.Command, flags *rootFlags, err error) error {
	return dryRunValidationErr(cmd, flags, usageErr(err))
}
