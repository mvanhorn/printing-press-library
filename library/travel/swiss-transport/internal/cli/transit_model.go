// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/travel/swiss-transport/internal/client"
)

// Typed views over the transport.opendata.ch /v1 objects. Only the fields the
// hand-written commands read are declared; JSON null decodes to the zero value.

type tStation struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// flexInt accepts a JSON number, a numeric string ("-1"), or null. The API
// documents capacity values as strings but serves numbers.
type flexInt struct {
	Value int
	Valid bool
}

func (f *flexInt) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if s == "" || s == "null" {
		*f = flexInt{}
		return nil
	}
	n, err := strconv.ParseFloat(s, 64)
	if err != nil {
		*f = flexInt{}
		return nil
	}
	*f = flexInt{Value: int(n), Valid: true}
	return nil
}

func (f flexInt) ptr() *int {
	if !f.Valid || f.Value < 0 {
		return nil
	}
	v := f.Value
	return &v
}

type tPrognosis struct {
	Platform    string  `json:"platform"`
	Arrival     string  `json:"arrival"`
	Departure   string  `json:"departure"`
	Capacity1st flexInt `json:"capacity1st"`
	Capacity2nd flexInt `json:"capacity2nd"`
}

type tStop struct {
	Station   tStation   `json:"station"`
	Arrival   string     `json:"arrival"`
	Departure string     `json:"departure"`
	Delay     *int       `json:"delay"`
	Platform  string     `json:"platform"`
	Prognosis tPrognosis `json:"prognosis"`
}

type tTripRef struct {
	ID   string `json:"id"`
	Date string `json:"date"`
}

type tJourney struct {
	Name         string    `json:"name"`
	Category     string    `json:"category"`
	CategoryCode *int      `json:"categoryCode"`
	Number       string    `json:"number"`
	Operator     string    `json:"operator"`
	To           string    `json:"to"`
	PassList     []tStop   `json:"passList"`
	Capacity1st  flexInt   `json:"capacity1st"`
	Capacity2nd  flexInt   `json:"capacity2nd"`
	Trip         *tTripRef `json:"trip"`
	Cancelled    *bool     `json:"cancelled"`
}

type tWalk struct {
	// The API documents duration as seconds, sent as a number or a numeric string.
	Duration flexInt `json:"duration"`
}

type tSection struct {
	Journey   *tJourney `json:"journey"`
	Walk      *tWalk    `json:"walk"`
	Departure tStop     `json:"departure"`
	Arrival   tStop     `json:"arrival"`
}

type tConnection struct {
	From        tStop      `json:"from"`
	To          tStop      `json:"to"`
	Duration    string     `json:"duration"`
	Transfers   *int       `json:"transfers"`
	Products    []string   `json:"products"`
	Capacity1st flexInt    `json:"capacity1st"`
	Capacity2nd flexInt    `json:"capacity2nd"`
	Sections    []tSection `json:"sections"`
}

const apiTimeLayout = "2006-01-02T15:04:05-0700"

// parseAPITime parses the API's ISO 8601 timestamps ("2026-12-05T10:04:00+0100").
func parseAPITime(s string) (time.Time, bool) {
	if s == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{apiTimeLayout, time.RFC3339} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// expectedDeparture is the real-time departure when known, else the timetable one.
func (s tStop) expectedDeparture() (time.Time, bool) {
	if t, ok := parseAPITime(s.Prognosis.Departure); ok {
		return t, true
	}
	return parseAPITime(s.Departure)
}

func (s tStop) expectedArrival() (time.Time, bool) {
	if t, ok := parseAPITime(s.Prognosis.Arrival); ok {
		return t, true
	}
	return parseAPITime(s.Arrival)
}

// delayMinutes returns the stop's delay: the API's delay field when present,
// otherwise the prognosis minus the timetable time.
func (s tStop) delayMinutes() *int {
	if s.Delay != nil {
		d := *s.Delay
		return &d
	}
	sched, ok1 := parseAPITime(s.Departure)
	prog, ok2 := parseAPITime(s.Prognosis.Departure)
	if !ok1 || !ok2 {
		sched, ok1 = parseAPITime(s.Arrival)
		prog, ok2 = parseAPITime(s.Prognosis.Arrival)
	}
	if !ok1 || !ok2 {
		return nil
	}
	d := int(math.Round(prog.Sub(sched).Minutes()))
	return &d
}

func (s tStop) platformNow() string {
	if s.Prognosis.Platform != "" {
		return s.Prognosis.Platform
	}
	return s.Platform
}

func clockOf(s string) string {
	if t, ok := parseAPITime(s); ok {
		return t.Format("15:04")
	}
	return ""
}

// durationMinutes converts the API's "00d01:11:00" duration to minutes.
func durationMinutes(s string) *int {
	if s == "" {
		return nil
	}
	days := 0
	rest := s
	if i := strings.Index(s, "d"); i >= 0 {
		days, _ = strconv.Atoi(s[:i])
		rest = s[i+1:]
	}
	parts := strings.Split(rest, ":")
	if len(parts) < 2 {
		return nil
	}
	h, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil {
		return nil
	}
	total := days*24*60 + h*60 + m
	return &total
}

// scheduledMinutes is the timetable travel time between the departure and
// arrival shown in a row, so duration_min always agrees with depart/arrive
// times. Falls back to the API's duration string.
func scheduledMinutes(dep, arr, apiDuration string) *int {
	d, ok1 := parseAPITime(dep)
	a, ok2 := parseAPITime(arr)
	if ok1 && ok2 && !a.Before(d) {
		m := int(math.Round(a.Sub(d).Minutes()))
		return &m
	}
	return durationMinutes(apiDuration)
}

// connectionQuery holds the shared inputs of the A-to-B novel commands.
type connectionQuery struct {
	From            string
	To              string
	Via             string
	Date            string
	Time            string
	IsArrivalTime   bool
	Limit           int
	Page            int
	Transportations string
}

// fetchConnections calls GET /v1/connections and returns typed connections
// plus the raw connection objects (needed verbatim by POST /v1/fare).
func fetchConnections(ctx context.Context, c *client.Client, q connectionQuery) ([]tConnection, []json.RawMessage, error) {
	path := "/v1/connections"
	if q.Via != "" {
		// Split on ";" only: Swiss stop names often contain commas
		// ("Bern, Zytglogge"). A JSON array keeps each name whole.
		vias := []string{}
		for _, v := range strings.Split(q.Via, ";") {
			if v = strings.TrimSpace(v); v != "" {
				vias = append(vias, v)
			}
		}
		if enc, err := json.Marshal(vias); err == nil && len(vias) > 0 {
			path = appendArrayQueryParam(path, "via[]", string(enc), "form", true)
		}
	}
	if q.Transportations != "" {
		path = appendArrayQueryParam(path, "transportations[]", q.Transportations, "form", true)
	}
	params := map[string]string{"from": q.From, "to": q.To}
	if q.Limit > 0 {
		params["limit"] = strconv.Itoa(q.Limit)
	}
	if q.Page != 0 {
		params["page"] = strconv.Itoa(q.Page)
	}
	if q.Date != "" {
		params["date"] = q.Date
	}
	if q.Time != "" {
		params["time"] = q.Time
	}
	if q.IsArrivalTime {
		params["isArrivalTime"] = "1"
	}
	data, err := c.Get(ctx, path, params)
	if err != nil {
		return nil, nil, err
	}
	var env struct {
		Connections []json.RawMessage `json:"connections"`
	}
	if err := json.Unmarshal(data, &env); err != nil {
		return nil, nil, fmt.Errorf("parsing connections response: %w", err)
	}
	conns := make([]tConnection, 0, len(env.Connections))
	raws := make([]json.RawMessage, 0, len(env.Connections))
	for _, raw := range env.Connections {
		var conn tConnection
		if err := json.Unmarshal(raw, &conn); err != nil {
			return nil, nil, fmt.Errorf("parsing connection: %w", err)
		}
		conns = append(conns, conn)
		raws = append(raws, raw)
	}
	return conns, raws, nil
}

// connectionRow is the compact one-line view of a connection shared by
// next, last and price.
type connectionRow struct {
	From         string   `json:"from"`
	To           string   `json:"to"`
	Departure    string   `json:"departure"`
	Arrival      string   `json:"arrival"`
	DepartTime   string   `json:"depart_time"`
	ArriveTime   string   `json:"arrive_time"`
	Platform     string   `json:"platform,omitempty"`
	DelayMin     *int     `json:"delay_min"`
	DurationMin  *int     `json:"duration_min"`
	Transfers    *int     `json:"transfers"`
	Products     []string `json:"products"`
	Capacity1st  *int     `json:"capacity_1st"`
	Capacity2nd  *int     `json:"capacity_2nd"`
	FirstTripID  string   `json:"trip_id,omitempty"`
	FirstTripDay string   `json:"trip_date,omitempty"`
}

func newConnectionRow(c tConnection) connectionRow {
	products := c.Products
	if products == nil {
		products = []string{}
	}
	row := connectionRow{
		From:        c.From.Station.Name,
		To:          c.To.Station.Name,
		Departure:   c.From.Departure,
		Arrival:     c.To.Arrival,
		DepartTime:  clockOf(c.From.Departure),
		ArriveTime:  clockOf(c.To.Arrival),
		Platform:    c.From.platformNow(),
		DelayMin:    c.From.delayMinutes(),
		DurationMin: scheduledMinutes(c.From.Departure, c.To.Arrival, c.Duration),
		Transfers:   c.Transfers,
		Products:    products,
		Capacity1st: c.Capacity1st.ptr(),
		Capacity2nd: c.Capacity2nd.ptr(),
	}
	for _, s := range c.Sections {
		if s.Journey != nil && s.Journey.Trip != nil {
			row.FirstTripID = s.Journey.Trip.ID
			row.FirstTripDay = s.Journey.Trip.Date
			break
		}
	}
	return row
}

func intOr(p *int, fallback int) int {
	if p == nil {
		return fallback
	}
	return *p
}

func median(xs []int) float64 {
	if len(xs) == 0 {
		return 0
	}
	s := append([]int(nil), xs...)
	sort.Ints(s)
	n := len(s)
	if n%2 == 1 {
		return float64(s[n/2])
	}
	return float64(s[n/2-1]+s[n/2]) / 2
}

// twoStationArgs validates the from/to positionals shared by the A-to-B commands.
func twoStationArgs(args []string) (string, string, error) {
	if len(args) < 2 {
		return "", "", usageErr(fmt.Errorf("need two stations: <from> <to> (names like \"Zürich HB\" or ids like 8503000)"))
	}
	if len(args) > 2 {
		return "", "", usageErr(fmt.Errorf("got %d station arguments; quote names with spaces, e.g. \"Zürich HB\" Bern", len(args)))
	}
	from := strings.TrimSpace(args[0])
	to := strings.TrimSpace(args[1])
	if from == "" || to == "" {
		return "", "", usageErr(fmt.Errorf("station names must not be empty"))
	}
	return from, to, nil
}

// emitView prints a table of humanRows on an interactive terminal and the
// full JSON view (honoring --select, --compact, --agent) everywhere else.
func emitView(cmd *cobra.Command, flags *rootFlags, v any, humanRows []map[string]any) error {
	if wantsHumanTable(cmd.OutOrStdout(), flags) && len(humanRows) > 0 {
		return printAutoTable(cmd.OutOrStdout(), humanRows)
	}
	return printJSONFiltered(cmd.OutOrStdout(), v, flags)
}

func rowToMap(row connectionRow) map[string]any {
	m := map[string]any{
		"depart":    row.DepartTime,
		"arrive":    row.ArriveTime,
		"from":      row.From,
		"to":        row.To,
		"platform":  row.Platform,
		"delay":     dashOr(row.DelayMin),
		"minutes":   dashOr(row.DurationMin),
		"changes":   dashOr(row.Transfers),
		"products":  strings.Join(row.Products, ", "),
		"crowd_2nd": crowdLabel(row.Capacity2nd),
	}
	return m
}

func crowdLabel(p *int) string {
	if p == nil {
		return "-"
	}
	switch *p {
	case 1:
		return "low"
	case 2:
		return "medium"
	case 3:
		return "high"
	}
	return "-"
}

// dashOr renders an unknown number as "-" in tables, so a missing delay does
// not read as on time.
func dashOr(p *int) string {
	if p == nil {
		return "-"
	}
	return strconv.Itoa(*p)
}

// isRail reports whether a journey is a train (category codes 0-5 except 4,
// which is a ship, plus 8 for special trains) and so can have a coach formation.
func isRail(j *tJourney) bool {
	return j != nil && j.CategoryCode != nil && (*j.CategoryCode <= 5 && *j.CategoryCode != 4 || *j.CategoryCode == 8)
}

// noConnectionsErr is the exit-3 answer when a route search finds nothing.
func noConnectionsErr(from, to string) error {
	return notFoundErr(fmt.Errorf("no connections from %q to %q; check the names with: swiss-transport-pp-cli locations --query %q", from, to, from))
}
