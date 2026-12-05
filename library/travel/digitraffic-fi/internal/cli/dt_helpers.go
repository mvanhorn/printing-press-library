// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

// Hand-written helpers shared by the Digitraffic novel commands (board,
// train, road-weather near, road, vessel, port, disruptions).

package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mvanhorn/printing-press-library/library/travel/digitraffic-fi/internal/client"
)

const (
	dtRailBase   = "https://rata.digitraffic.fi"
	dtRoadBase   = "https://tie.digitraffic.fi"
	dtMarineBase = "https://meri.digitraffic.fi"
	// Public weathercam image host documented by Digitraffic.
	dtWeathercamImageBase = "https://weathercam.digitraffic.fi/"
)

// dtGet fetches a Digitraffic URL and decodes the JSON body into out.
func dtGet(ctx context.Context, c *client.Client, url string, params map[string]string, out any) error {
	return dtDecode(c.Get(ctx, url, params))(url, out)
}

// dtGetLive bypasses the response cache for live feeds (live trains, train
// and vessel positions) so boards and positions are never minutes stale.
func dtGetLive(ctx context.Context, c *client.Client, url string, params map[string]string, out any) error {
	return dtDecode(c.GetWithHeadersNoCache(ctx, url, params, nil))(url, out)
}

func dtDecode(raw json.RawMessage, err error) func(url string, out any) error {
	return func(url string, out any) error {
		if err != nil {
			return err
		}
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("decoding %s: %w", url, err)
		}
		return nil
	}
}

// fetchFailure records a non-fatal sub-request failure in a joined view.
type fetchFailure struct {
	Source string `json:"source"`
	Error  string `json:"error"`
}

// ---------- rail stations ----------

type railStation struct {
	Name             string  `json:"stationName"`
	ShortCode        string  `json:"stationShortCode"`
	PassengerTraffic bool    `json:"passengerTraffic"`
	Type             string  `json:"type"`
	Latitude         float64 `json:"latitude"`
	Longitude        float64 `json:"longitude"`
}

func fetchRailStations(ctx context.Context, c *client.Client) ([]railStation, error) {
	var stations []railStation
	if err := dtGet(ctx, c, dtRailBase+"/api/v1/metadata/stations", nil, &stations); err != nil {
		return nil, fmt.Errorf("fetching rail stations: %w", err)
	}
	return stations, nil
}

// resolveRailStation turns a short code ("HKI") or a name ("Helsinki",
// "tampere") into a station. Exact short-code matches win, then exact names
// (with or without the " asema" suffix), then prefix matches, then substring
// matches. Passenger stations are preferred at every tier.
func resolveRailStation(stations []railStation, input string) (railStation, error) {
	q := strings.TrimSpace(input)
	if q == "" {
		return railStation{}, fmt.Errorf("station is empty")
	}
	lq := strings.ToLower(q)
	for _, s := range stations {
		if strings.EqualFold(s.ShortCode, q) {
			return s, nil
		}
	}
	tiers := []func(name string) bool{
		func(n string) bool { return n == lq || n == lq+" asema" },
		func(n string) bool { return strings.HasPrefix(n, lq) },
		func(n string) bool { return strings.Contains(n, lq) },
	}
	for _, match := range tiers {
		var hits []railStation
		for _, s := range stations {
			if match(strings.ToLower(s.Name)) {
				hits = append(hits, s)
			}
		}
		if len(hits) == 0 {
			continue
		}
		sort.SliceStable(hits, func(i, j int) bool {
			if hits[i].PassengerTraffic != hits[j].PassengerTraffic {
				return hits[i].PassengerTraffic
			}
			return len(hits[i].Name) < len(hits[j].Name)
		})
		return hits[0], nil
	}
	return railStation{}, fmt.Errorf("no rail station matches %q; list codes with: digitraffic-fi-pp-cli metadata stations --json --select stationName,stationShortCode", input)
}

func stationNameMap(stations []railStation) map[string]string {
	m := make(map[string]string, len(stations))
	for _, s := range stations {
		m[s.ShortCode] = s.Name
	}
	return m
}

// ---------- trains ----------

type ttCause struct {
	CategoryCode         string `json:"categoryCode"`
	DetailedCategoryCode string `json:"detailedCategoryCode"`
}

type ttRow struct {
	StationShortCode    string    `json:"stationShortCode"`
	Type                string    `json:"type"`
	TrainStopping       bool      `json:"trainStopping"`
	CommercialStop      *bool     `json:"commercialStop"`
	CommercialTrack     string    `json:"commercialTrack"`
	Cancelled           bool      `json:"cancelled"`
	ScheduledTime       string    `json:"scheduledTime"`
	LiveEstimateTime    string    `json:"liveEstimateTime"`
	ActualTime          string    `json:"actualTime"`
	DifferenceInMinutes *int      `json:"differenceInMinutes"`
	Causes              []ttCause `json:"causes"`
}

type railTrain struct {
	TrainNumber       int     `json:"trainNumber"`
	DepartureDate     string  `json:"departureDate"`
	OperatorShortCode string  `json:"operatorShortCode"`
	TrainType         string  `json:"trainType"`
	TrainCategory     string  `json:"trainCategory"`
	CommuterLineID    string  `json:"commuterLineID"`
	RunningCurrently  bool    `json:"runningCurrently"`
	Cancelled         bool    `json:"cancelled"`
	TimeTableRows     []ttRow `json:"timeTableRows"`
}

// label renders "IC 27" or "R (9561)" for commuter trains.
func (t railTrain) label() string {
	if t.CommuterLineID != "" {
		return fmt.Sprintf("%s (%d)", t.CommuterLineID, t.TrainNumber)
	}
	return strings.TrimSpace(fmt.Sprintf("%s %d", t.TrainType, t.TrainNumber))
}

func (t railTrain) origin() string {
	if len(t.TimeTableRows) == 0 {
		return ""
	}
	return t.TimeTableRows[0].StationShortCode
}

func (t railTrain) destination() string {
	if len(t.TimeTableRows) == 0 {
		return ""
	}
	return t.TimeTableRows[len(t.TimeTableRows)-1].StationShortCode
}

// rowDelay returns the best-known delay in minutes for a timetable row:
// the API's differenceInMinutes when present, otherwise computed from
// actual or live estimate vs scheduled time.
func rowDelay(r ttRow) *int {
	if r.DifferenceInMinutes != nil {
		v := *r.DifferenceInMinutes
		return &v
	}
	sched, err := time.Parse(time.RFC3339, r.ScheduledTime)
	if err != nil {
		return nil
	}
	ref := r.ActualTime
	if ref == "" {
		ref = r.LiveEstimateTime
	}
	if ref == "" {
		return nil
	}
	t, err := time.Parse(time.RFC3339, ref)
	if err != nil {
		return nil
	}
	v := int(math.Round(t.Sub(sched).Minutes()))
	return &v
}

// findRow returns the first stopping row of the given type at a station.
func findRow(t railTrain, station, rowType string) (ttRow, bool) {
	return findRowWhere(t, station, rowType, false)
}

// findUpcomingRow is findRow for station boards: commercial stops only, and
// for trains calling twice (ring trains at Pasila/Helsinki) the first call
// that has not happened yet, falling back to the last call.
func findUpcomingRow(t railTrain, station, rowType string) (ttRow, bool) {
	return findRowWhere(t, station, rowType, true)
}

func findRowWhere(t railTrain, station, rowType string, upcoming bool) (ttRow, bool) {
	var last ttRow
	found := false
	for _, r := range t.TimeTableRows {
		if r.StationShortCode != station || r.Type != rowType || !r.TrainStopping {
			continue
		}
		if upcoming && r.CommercialStop != nil && !*r.CommercialStop {
			continue
		}
		if !upcoming || r.ActualTime == "" {
			return r, true
		}
		last, found = r, true
	}
	return last, found
}

// ---------- geometry ----------

func haversineKm(lat1, lon1, lat2, lon2 float64) float64 {
	const r = 6371.0
	toRad := func(d float64) float64 { return d * math.Pi / 180 }
	dLat := toRad(lat2 - lat1)
	dLon := toRad(lon2 - lon1)
	a := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Cos(toRad(lat1))*math.Cos(toRad(lat2))*math.Sin(dLon/2)*math.Sin(dLon/2)
	return 2 * r * math.Asin(math.Sqrt(a))
}

// parseLatLon parses "60.17,24.94" (latitude first).
func parseLatLon(s string) (lat, lon float64, ok bool) {
	parts := strings.Split(strings.TrimSpace(s), ",")
	if len(parts) != 2 {
		return 0, 0, false
	}
	la, err1 := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	lo, err2 := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	if err1 != nil || err2 != nil || la < -90 || la > 90 || lo < -180 || lo > 180 {
		return 0, 0, false
	}
	return la, lo, true
}

// geoPoint is a resolved place: either explicit coordinates or a rail station.
type geoPoint struct {
	Label   string  `json:"label"`
	Lat     float64 `json:"lat"`
	Lon     float64 `json:"lon"`
	Station string  `json:"station,omitempty"`
}

// resolvePlace accepts "lat,lon" or a rail station name/code.
func resolvePlace(ctx context.Context, c *client.Client, input string) (geoPoint, []railStation, error) {
	if lat, lon, ok := parseLatLon(input); ok {
		return geoPoint{Label: input, Lat: lat, Lon: lon}, nil, nil
	}
	stations, err := fetchRailStations(ctx, c)
	if err != nil {
		return geoPoint{}, nil, classifyAPIErrorOnly(fmt.Errorf("fetching rail stations to resolve %q: %w", input, err))
	}
	s, err := resolveRailStation(stations, input)
	if err != nil {
		return geoPoint{}, stations, notFoundErr(err)
	}
	return geoPoint{Label: s.Name, Lat: s.Latitude, Lon: s.Longitude, Station: s.ShortCode}, stations, nil
}

// geoJSONGeometry is a loose GeoJSON geometry with raw coordinates.
type geoJSONGeometry struct {
	Type        string          `json:"type"`
	Coordinates json.RawMessage `json:"coordinates"`
}

// minDistanceKm walks any nesting of [lon,lat,...] coordinate arrays and
// returns the minimum distance to the point. ok is false when no coordinate
// pair was found.
func minDistanceKm(coords json.RawMessage, lat, lon float64) (float64, bool) {
	var v any
	if len(coords) == 0 || json.Unmarshal(coords, &v) != nil {
		return 0, false
	}
	best := math.Inf(1)
	var walk func(x any)
	walk = func(x any) {
		if obj, isObj := x.(map[string]any); isObj {
			walk(geoObjectCoords(obj))
			return
		}
		arr, ok := x.([]any)
		if !ok || len(arr) == 0 {
			return
		}
		if f0, ok0 := arr[0].(float64); ok0 && len(arr) >= 2 {
			if f1, ok1 := arr[1].(float64); ok1 {
				if d := haversineKm(lat, lon, f1, f0); d < best {
					best = d
				}
				return
			}
		}
		for _, e := range arr {
			walk(e)
		}
	}
	walk(v)
	if math.IsInf(best, 1) {
		return 0, false
	}
	return best, true
}

func round1(f float64) float64 { return math.Round(f*10) / 10 }

// ---------- road traffic messages ----------

type roadAddressPoint struct {
	Municipality string `json:"municipality"`
	RoadName     string `json:"roadName"`
	RoadAddress  struct {
		Road int `json:"road"`
	} `json:"roadAddress"`
}

type trafficAnnouncement struct {
	Language string `json:"language"`
	Title    string `json:"title"`
	Location struct {
		Description string `json:"description"`
	} `json:"location"`
	LocationDetails struct {
		RoadAddressLocation *struct {
			PrimaryPoint   *roadAddressPoint `json:"primaryPoint"`
			SecondaryPoint *roadAddressPoint `json:"secondaryPoint"`
		} `json:"roadAddressLocation"`
	} `json:"locationDetails"`
	TimeAndDuration struct {
		StartTime string `json:"startTime"`
		EndTime   string `json:"endTime"`
	} `json:"timeAndDuration"`
}

type trafficFeature struct {
	Geometry   *geoJSONGeometry `json:"geometry"`
	Properties struct {
		SituationID   string                `json:"situationId"`
		Announcements []trafficAnnouncement `json:"announcements"`
	} `json:"properties"`
}

type trafficCollection struct {
	Features []trafficFeature `json:"features"`
}

// roads returns the road numbers referenced by the feature's announcements.
func (f trafficFeature) roads() []int {
	seen := map[int]bool{}
	var out []int
	for _, a := range f.Properties.Announcements {
		loc := a.LocationDetails.RoadAddressLocation
		if loc == nil {
			continue
		}
		for _, p := range []*roadAddressPoint{loc.PrimaryPoint, loc.SecondaryPoint} {
			if p != nil && p.RoadAddress.Road > 0 && !seen[p.RoadAddress.Road] {
				seen[p.RoadAddress.Road] = true
				out = append(out, p.RoadAddress.Road)
			}
		}
	}
	return out
}

// first returns the English announcement when the feed has one, otherwise
// the first (usually Finnish) announcement.
func (f trafficFeature) first() trafficAnnouncement {
	if len(f.Properties.Announcements) == 0 {
		return trafficAnnouncement{}
	}
	for _, a := range f.Properties.Announcements {
		if a.Language == "en" {
			return a
		}
	}
	return f.Properties.Announcements[0]
}

func (f trafficFeature) municipality() string {
	a := f.first()
	if loc := a.LocationDetails.RoadAddressLocation; loc != nil && loc.PrimaryPoint != nil {
		return loc.PrimaryPoint.Municipality
	}
	return ""
}

// ---------- road weather / cameras ----------

type pointFeature struct {
	ID       any `json:"id"`
	Geometry struct {
		Coordinates []float64 `json:"coordinates"`
	} `json:"geometry"`
	Properties struct {
		ID               any    `json:"id"`
		Name             string `json:"name"`
		CollectionStatus string `json:"collectionStatus"`
		Presets          []struct {
			ID           string `json:"id"`
			InCollection bool   `json:"inCollection"`
		} `json:"presets"`
	} `json:"properties"`
}

func (p pointFeature) latLon() (float64, float64, bool) {
	if len(p.Geometry.Coordinates) < 2 {
		return 0, 0, false
	}
	return p.Geometry.Coordinates[1], p.Geometry.Coordinates[0], true
}

func (p pointFeature) idString() string {
	switch v := p.Properties.ID.(type) {
	case float64:
		return strconv.FormatInt(int64(v), 10)
	case string:
		return v
	}
	switch v := p.ID.(type) {
	case float64:
		return strconv.FormatInt(int64(v), 10)
	case string:
		return v
	}
	return fmt.Sprint(p.ID)
}

func weathercamImageURL(presetID string) string { return dtWeathercamImageBase + presetID + ".jpg" }

// boundedTake returns at most n leading elements.
func boundedTake[T any](xs []T, n int) []T {
	if n > 0 && len(xs) > n {
		return xs[:n]
	}
	return xs
}

func parseRFC3339(ts string) (time.Time, error) { return time.Parse(time.RFC3339, ts) }

func parseDate(s string) (time.Time, error) { return time.Parse("2006-01-02", s) }

// isNotFound reports whether err is an HTTP 404 from the API.
func isNotFound(err error) bool {
	var apiErr *client.APIError
	return errors.As(err, &apiErr) && apiErr.StatusCode == 404
}

// ---------- port calls ----------

// portCallV1 is one entry of the v1 port-calls feed, which carries the live
// agent and port timestamps (ETA/ATA/ETD/ATD) per port area. Digitraffic
// marks v1 for removal after 2027-07-01; callers fall back to v2 visits.
type portCallV1 struct {
	PortCallID        int64  `json:"portCallId"`
	PortCallTimestamp string `json:"portCallTimestamp"`
	PortToVisit       string `json:"portToVisit"`
	VesselName        string `json:"vesselName"`
	IMO               int64  `json:"imoLloyds"`
	MMSI              int64  `json:"mmsi"`
	VesselTypeCode    int    `json:"vesselTypeCode"`
	PortAreaDetails   []struct {
		ETA       *string `json:"eta"`
		ATA       *string `json:"ata"`
		ETD       *string `json:"etd"`
		ATD       *string `json:"atd"`
		BerthName *string `json:"berthName"`
	} `json:"portAreaDetails"`
}

func strOr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// fetchPortCallsV1 returns port calls updated since `since`, converted to the
// portVisit shape and de-duplicated on (IMO or name, ETA).
//
// The feed's from filter is on portCallTimestamp (last update), and regular
// ferry calls are filed weeks ahead, so callers pass long look-backs. The API
// refuses results over 1000 calls ("too big"); each lookback in lookbackDays
// is tried in turn until one fits.
func fetchPortCallsV1(ctx context.Context, c *client.Client, params map[string]string, lookbackDays ...int) ([]portVisit, error) {
	var resp struct {
		PortCalls []portCallV1 `json:"portCalls"`
	}
	var err error
	for _, days := range lookbackDays {
		p := map[string]string{"from": time.Now().UTC().AddDate(0, 0, -days).Format(time.RFC3339)}
		for k, v := range params {
			p[k] = v
		}
		if err = dtGet(ctx, c, dtMarineBase+"/api/port-call/v1/port-calls", p, &resp); err == nil || !strings.Contains(strings.ToLower(err.Error()), "too big") {
			break
		}
	}
	if err != nil {
		return nil, err
	}
	// Agents file duplicate records for one call; keep the most recently
	// updated record per vessel and ETA. Calls without an ETA are distinct.
	seen := map[string]int{}
	out := make([]portVisit, 0, len(resp.PortCalls))
	for _, pc := range resp.PortCalls {
		v := portVisit{
			VisitID:    strconv.FormatInt(pc.PortCallID, 10),
			VesselName: pc.VesselName,
			PortOfCall: pc.PortToVisit,
			UpdateTime: pc.PortCallTimestamp,
		}
		if pc.IMO > 0 {
			v.VesselID = strconv.FormatInt(pc.IMO, 10)
		}
		if len(pc.PortAreaDetails) > 0 {
			a := pc.PortAreaDetails[0]
			v.ETA, v.ATA, v.ETD, v.ATD = strOr(a.ETA), strOr(a.ATA), strOr(a.ETD), strOr(a.ATD)
			v.Berth = strOr(a.BerthName)
			// Agents file "Ei tiedossa" ("not known") when no berth is assigned;
			// drop it so berth is omitted instead of showing Finnish placeholder text.
			if strings.EqualFold(strings.TrimSpace(v.Berth), "ei tiedossa") {
				v.Berth = ""
			}
		}
		switch {
		case v.ATD != "":
			v.Status = "Departed"
		case v.ATA != "":
			v.Status = "Arrived"
		default:
			v.Status = "Expected to Arrive"
		}
		if v.ETA != "" {
			key := v.VesselID + "|" + strings.ToLower(v.VesselName) + "|" + v.ETA
			if i, dup := seen[key]; dup {
				if newer, ok := tsTime(v.UpdateTime); ok {
					if older, ok2 := tsTime(out[i].UpdateTime); !ok2 || newer.After(older) {
						out[i] = v
					}
				}
				continue
			}
			seen[key] = len(out)
		}
		out = append(out, v)
	}
	return out, nil
}

// cleanUnit blanks the placeholder units ("///", "***", "???", "###") that
// the road weather feed uses for enumerated sensors.
func cleanUnit(u string) string {
	if strings.Trim(u, "/*?#") == "" {
		return ""
	}
	return u
}

// tsTime parses an RFC3339 timestamp; ok is false for empty or invalid input.
func tsTime(ts string) (time.Time, bool) {
	if ts == "" {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339, ts)
	return t, err == nil
}

// flattenCoords returns every [lon,lat] pair from any GeoJSON coordinate
// nesting, so callers can match many points against one geometry cheaply.
func flattenCoords(coords json.RawMessage) [][2]float64 {
	var v any
	if len(coords) == 0 || json.Unmarshal(coords, &v) != nil {
		return nil
	}
	var out [][2]float64
	var walk func(x any)
	walk = func(x any) {
		if obj, isObj := x.(map[string]any); isObj {
			walk(geoObjectCoords(obj))
			return
		}
		arr, ok := x.([]any)
		if !ok {
			return
		}
		if len(arr) >= 2 {
			lon, ok1 := arr[0].(float64)
			lat, ok2 := arr[1].(float64)
			if ok1 && ok2 {
				out = append(out, [2]float64{lon, lat})
				return
			}
		}
		for _, e := range arr {
			walk(e)
		}
	}
	walk(v)
	return out
}

// dtJob is one GET for dtGetAll.
type dtJob struct {
	URL    string
	Params map[string]string
	Out    any
}

// dtGetAll runs independent GETs concurrently (Digitraffic feeds are slow
// individually) and returns one error per job, in order.
func dtGetAll(ctx context.Context, c *client.Client, jobs []dtJob) []error {
	errs := make([]error, len(jobs))
	var wg sync.WaitGroup
	for i, j := range jobs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = dtGet(ctx, c, j.URL, j.Params, j.Out)
		}()
	}
	wg.Wait()
	return errs
}

// geoObjectCoords returns the coordinate payload of a GeoJSON geometry or
// feature object, so location fields work whether the feed sends a bare
// [lon,lat] array or a geometry object.
func geoObjectCoords(obj map[string]any) any {
	if c, ok := obj["coordinates"]; ok {
		return c
	}
	if g, ok := obj["geometry"].(map[string]any); ok {
		return g["coordinates"]
	}
	return nil
}

// Keep lists for --agent/--compact output. Row structs omit empty optional
// fields, and list compaction drops keys present in fewer than ~80% of rows,
// so a sparse live estimate or track would vanish from agent output without
// these floors.
var (
	boardKeepFields           = []string{"train", "train_number", "destination", "scheduled", "estimate", "actual", "delay_minutes", "track", "cancelled", "line", "arrival_at", "arrival_scheduled"}
	trainKeepFields           = []string{"station", "scheduled", "estimate", "actual", "delay_minutes", "track", "cancelled", "detailed"}
	roadKeepFields            = []string{"road_condition_now", "worst_condition_at", "municipality", "start", "end"}
	roadWeatherNearKeepFields = []string{"unit", "description", "measured_at", "updated_at"}
	portVisitKeepFields       = []string{"portName", "berth", "eta", "etd", "ata", "atd"}
	disruptionKeepFields      = []string{"state", "start", "end", "stations", "distance_km"}
)

// railNoticeActive reports whether a rail traffic restriction or trackwork
// notice is in force at now. Only published states count: SENT for
// restrictions, ACTIVE or SENT for trackwork. DRAFT, REMOVED, REJECTED,
// PASSIVE and FINISHED are not in force. A notice whose start is in the
// future, or whose end has passed (state can lag), is not active either.
func railNoticeActive(n railNotice, now time.Time) bool {
	switch n.State {
	case "SENT", "ACTIVE":
	default:
		return false
	}
	return inActiveWindow(n.StartDate, n.EndDate, now)
}

// inActiveWindow reports whether now falls inside [start, end]. A missing or
// unparseable bound is treated as open, so open-ended incidents stay listed,
// while planned work that has not started and stale entries past their end
// are dropped from "active" results.
func inActiveWindow(start, end string, now time.Time) bool {
	if t, ok := tsTime(start); ok && t.After(now) {
		return false
	}
	if t, ok := tsTime(end); ok && t.Before(now) {
		return false
	}
	return true
}
