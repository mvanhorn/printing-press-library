// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written readsb trace decoding shared by whois and flight-legs.

package cli

import (
	"encoding/json"
	"fmt"
	"math"
	"time"
)

type adsbTraceFile struct {
	ICAO      string            `json:"icao"`
	Reg       string            `json:"r"`
	Type      string            `json:"t"`
	Desc      string            `json:"desc"`
	Owner     string            `json:"ownOp"`
	Year      string            `json:"year"`
	DBFlags   int               `json:"dbFlags"`
	Timestamp float64           `json:"timestamp"`
	Trace     []json.RawMessage `json:"trace"`
}

// tracePoint is one decoded readsb trace row.
type tracePoint struct {
	Time   time.Time
	Lat    float64
	Lon    float64
	AltFt  float64
	HasAlt bool
	Ground bool
	NewLeg bool
	HasFix bool
}

func parseTrace(data json.RawMessage) (adsbTraceFile, []tracePoint, error) {
	var tf adsbTraceFile
	if err := json.Unmarshal(data, &tf); err != nil {
		return tf, nil, fmt.Errorf("decoding trace: %w", err)
	}
	tf.ICAO = cleanRemote(tf.ICAO)
	tf.Reg = cleanRemote(tf.Reg)
	tf.Type = cleanRemote(tf.Type)
	tf.Desc = cleanRemote(tf.Desc)
	tf.Owner = cleanRemote(tf.Owner)
	tf.Year = cleanRemote(tf.Year)
	points := make([]tracePoint, 0, len(tf.Trace))
	for _, raw := range tf.Trace {
		var row []any
		if err := json.Unmarshal(raw, &row); err != nil || len(row) < 4 {
			continue
		}
		offset, ok1 := row[0].(float64)
		lat, ok2 := row[1].(float64)
		lon, ok3 := row[2].(float64)
		if !ok1 || !ok2 || !ok3 {
			continue
		}
		p := tracePoint{Lat: lat, Lon: lon, HasFix: true}
		sec, frac := math.Modf(tf.Timestamp + offset)
		p.Time = time.Unix(int64(sec), int64(frac*1e9)).UTC()
		if alt, ground, ok := altitudeFeet(row[3]); ok {
			p.AltFt, p.Ground, p.HasAlt = alt, ground, true
		}
		if len(row) > 6 {
			if f, ok := row[6].(float64); ok && int(f)&2 != 0 {
				p.NewLeg = true
			}
		}
		points = append(points, p)
	}
	return tf, points, nil
}

type traceSummary struct {
	Points      int     `json:"points"`
	FirstSeen   string  `json:"first_seen,omitempty"`
	LastSeen    string  `json:"last_seen,omitempty"`
	SpanMinutes float64 `json:"span_minutes"`
	MinAltFt    float64 `json:"min_alt_ft"`
	MaxAltFt    float64 `json:"max_alt_ft"`
	DistanceNM  float64 `json:"distance_nm"`
	LastLat     float64 `json:"last_lat"`
	LastLon     float64 `json:"last_lon"`
	OnGround    bool    `json:"on_ground_at_last_fix"`
}

func summarizeTrace(points []tracePoint) traceSummary {
	s := traceSummary{Points: len(points)}
	if len(points) == 0 {
		return s
	}
	first, last := points[0], points[len(points)-1]
	s.FirstSeen = first.Time.Format(time.RFC3339)
	s.LastSeen = last.Time.Format(time.RFC3339)
	s.SpanMinutes = round1(last.Time.Sub(first.Time).Minutes())
	s.LastLat, s.LastLon, s.OnGround = last.Lat, last.Lon, last.Ground
	haveAlt := false
	for i, p := range points {
		if p.HasAlt {
			if !haveAlt || p.AltFt < s.MinAltFt {
				s.MinAltFt = p.AltFt
			}
			if !haveAlt || p.AltFt > s.MaxAltFt {
				s.MaxAltFt = p.AltFt
			}
			haveAlt = true
		}
		if i > 0 {
			s.DistanceNM += haversineNM(points[i-1].Lat, points[i-1].Lon, p.Lat, p.Lon)
		}
	}
	s.DistanceNM = round1(s.DistanceNM)
	return s
}

type flightLeg struct {
	Leg         int     `json:"leg"`
	Start       string  `json:"start"`
	End         string  `json:"end"`
	DurationMin float64 `json:"duration_min"`
	StartLat    float64 `json:"start_lat"`
	StartLon    float64 `json:"start_lon"`
	EndLat      float64 `json:"end_lat"`
	EndLon      float64 `json:"end_lon"`
	MaxAltFt    float64 `json:"max_alt_ft"`
	DistanceNM  float64 `json:"distance_nm"`
	Points      int     `json:"points"`
}

// splitLegs splits a trace into legs at readsb "new leg" flags, at a time gap
// longer than gap, and after a ground stop. Ground-only segments are dropped.
func splitLegs(points []tracePoint, gap time.Duration) []flightLeg {
	legs := make([]flightLeg, 0)
	var cur []tracePoint
	inFlight := false
	var departure *tracePoint // last ground point seen while parked
	flush := func() {
		if len(cur) >= 2 {
			sum := summarizeTrace(cur)
			first, last := cur[0], cur[len(cur)-1]
			legs = append(legs, flightLeg{
				Leg: len(legs) + 1, Start: sum.FirstSeen, End: sum.LastSeen,
				DurationMin: round1(last.Time.Sub(first.Time).Minutes()),
				StartLat:    first.Lat, StartLon: first.Lon, EndLat: last.Lat, EndLon: last.Lon,
				MaxAltFt: sum.MaxAltFt, DistanceNM: sum.DistanceNM, Points: len(cur),
			})
		}
		cur = nil
		inFlight = false
	}
	for i, p := range points {
		if i > 0 && (p.NewLeg || p.Time.Sub(points[i-1].Time) > gap) {
			// A readsb new-leg marker or a long silence breaks any continuity:
			// close the open leg and forget the parked departure point.
			if inFlight {
				flush()
			}
			departure = nil
		}
		if p.Ground {
			if inFlight {
				// Touchdown ends the leg; parking time after it belongs to no leg.
				cur = append(cur, p)
				flush()
			}
			pp := p
			departure = &pp
			continue
		}
		if !inFlight {
			// Takeoff: the leg starts at the last ground point, not the whole
			// taxi or parking period before it.
			cur = nil
			if departure != nil {
				cur = append(cur, *departure)
			}
			inFlight = true
		}
		cur = append(cur, p)
	}
	if inFlight {
		flush()
	}
	return legs
}
