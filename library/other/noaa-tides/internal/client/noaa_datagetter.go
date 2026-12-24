// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-authored: NOAA CO-OPS datagetter range splitting and error envelopes.

package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// DatagetterPath is the single NOAA CO-OPS Data API endpoint.
const DatagetterPath = "/api/prod/datagetter"

// datagetterDateLayouts are the begin_date/end_date formats NOAA accepts.
var datagetterDateLayouts = []string{"20060102 15:04", "20060102", "01/02/2006 15:04", "01/02/2006"}

// ParseDatagetterDate parses a NOAA begin_date/end_date value. Date-only
// values parse to midnight; callers treat a date-only end as end of day.
func ParseDatagetterDate(s string) (time.Time, bool, error) {
	s = strings.TrimSpace(s)
	for _, layout := range datagetterDateLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t, !strings.Contains(layout, "15:04"), nil
		}
	}
	return time.Time{}, false, fmt.Errorf("invalid date %q: use yyyyMMdd, yyyyMMdd HH:mm, MM/dd/yyyy or MM/dd/yyyy HH:mm", s)
}

// FormatDatagetterDate renders a time in the NOAA "yyyyMMdd HH:mm" form.
func FormatDatagetterDate(t time.Time) string { return t.Format("20060102 15:04") }

// DatagetterMaxSpan returns NOAA's documented per-request range limit for a
// product and interval.
func DatagetterMaxSpan(product, interval string) time.Duration {
	day := 24 * time.Hour
	interval = strings.ToLower(strings.TrimSpace(interval))
	switch product {
	case "one_minute_water_level":
		return 4 * day
	case "hourly_height", "high_low":
		return 365 * day
	case "daily_mean":
		return 3650 * day
	case "monthly_mean":
		return 200 * 365 * day
	case "predictions":
		if interval == "hilo" {
			return 3650 * day
		}
		return 365 * day
	case "currents_predictions":
		if interval == "max_slack" {
			return 365 * day
		}
		return 31 * day
	case "currents", "water_level":
		return 31 * day
	default:
		// Meteorological products: 6-minute data is limited to one month,
		// hourly (interval=h) to one year.
		if interval == "h" {
			return 365 * day
		}
		return 31 * day
	}
}

// DatagetterError reports the error envelope NOAA returns with HTTP 200.
func DatagetterError(body []byte) string {
	var env struct {
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &env) != nil || env.Error == nil {
		return ""
	}
	msg := strings.TrimSpace(env.Error.Message)
	if msg == "" {
		msg = "NOAA returned an error with no message"
	}
	return msg
}

// datagetterNotFound reports whether a lowercased NOAA error message means the
// station or product has no data, as opposed to a malformed request. NOAA
// words this several ways: "No data was found", "No Predictions data was
// found", "<id> is not a valid station", "There is no MLLW for the station".
func datagetterNotFound(lower string) bool {
	return strings.Contains(lower, "data was found") ||
		strings.Contains(lower, "not a valid station") ||
		(strings.HasPrefix(lower, "there is no ") && strings.Contains(lower, "for the station"))
}

// datagetterNoData reports whether an error message means a valid request
// simply returned no rows (a station gap), which is skippable inside a chunked
// range.
func datagetterNoData(lower string) bool {
	return strings.Contains(lower, "data was found")
}

func datagetterAPIError(params map[string]string, msg string) *APIError {
	status := http.StatusBadRequest
	lower := strings.ToLower(msg)
	if datagetterNotFound(lower) {
		status = http.StatusNotFound
	}
	return &APIError{Method: "GET", Path: DatagetterPath + " product=" + params["product"], StatusCode: status, Body: msg, RawBody: msg}
}

// getDatagetter fetches a datagetter product. It never uses the response
// cache (observed data changes and "latest"/"recent" are live), maps NOAA's
// HTTP-200 error envelopes to APIError, and splits begin/end ranges longer
// than the product's per-request limit into sequential requests whose rows
// are concatenated.
func (c *Client) getDatagetter(ctx context.Context, params map[string]string, headers map[string]string) (json.RawMessage, error) {
	chunks, err := datagetterChunks(params)
	if err != nil {
		return nil, &APIError{Method: "GET", Path: DatagetterPath, StatusCode: http.StatusBadRequest, Body: err.Error(), RawBody: err.Error()}
	}
	if len(chunks) <= 1 {
		return c.getDatagetterOnce(ctx, params, headers)
	}
	var merged *datagetterMerge
	var firstErr error
	for _, chunk := range chunks {
		raw, err := c.getDatagetterOnce(ctx, chunk, headers)
		if err != nil {
			// A chunk with no data (station gap) is not fatal while other
			// chunks return rows; any other failure aborts the request.
			if apiErr, ok := err.(*APIError); ok && apiErr.StatusCode == http.StatusNotFound && datagetterNoData(strings.ToLower(apiErr.Body)) {
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
			return nil, err
		}
		if merged == nil {
			merged = &datagetterMerge{rows: []json.RawMessage{}}
		}
		if err := merged.add(raw); err != nil {
			return nil, err
		}
	}
	if merged == nil {
		return nil, firstErr
	}
	return merged.result()
}

func (c *Client) getDatagetterOnce(ctx context.Context, params map[string]string, headers map[string]string) (json.RawMessage, error) {
	result, _, err := c.do(ctx, "GET", DatagetterPath, params, nil, headers)
	if err != nil {
		if apiErr, ok := err.(*APIError); ok {
			body := apiErr.RawBody
			if body == "" {
				body = apiErr.Body
			}
			if msg := DatagetterError([]byte(strings.TrimSpace(body))); msg != "" {
				return nil, datagetterAPIError(params, msg)
			}
		}
		return nil, err
	}
	if msg := DatagetterError(result); msg != "" {
		return nil, datagetterAPIError(params, msg)
	}
	return result, nil
}

// datagetterChunks splits a begin_date/end_date request into per-limit
// windows. Requests without both dates are returned unchanged.
func datagetterChunks(params map[string]string) ([]map[string]string, error) {
	begin, end := params["begin_date"], params["end_date"]
	if begin == "" || end == "" || params["date"] != "" || params["range"] != "" {
		return []map[string]string{params}, nil
	}
	start, _, err := ParseDatagetterDate(begin)
	if err != nil {
		return nil, err
	}
	stop, dateOnly, err := ParseDatagetterDate(end)
	if err != nil {
		return nil, err
	}
	if dateOnly {
		stop = stop.Add(24*time.Hour - time.Minute)
	}
	if stop.Before(start) {
		return nil, fmt.Errorf("end_date %q is before begin_date %q", end, begin)
	}
	span := DatagetterMaxSpan(params["product"], params["interval"])
	if stop.Sub(start) <= span {
		return []map[string]string{params}, nil
	}
	var out []map[string]string
	for cur := start; !cur.After(stop); {
		next := cur.Add(span)
		chunkEnd := next.Add(-time.Minute)
		if chunkEnd.After(stop) {
			chunkEnd = stop
		}
		p := make(map[string]string, len(params))
		for k, v := range params {
			p[k] = v
		}
		p["begin_date"] = FormatDatagetterDate(cur)
		p["end_date"] = FormatDatagetterDate(chunkEnd)
		out = append(out, p)
		cur = next
	}
	return out, nil
}

// datagetterMerge concatenates the row arrays of chunked responses while
// keeping the first response's other keys (metadata, units).
type datagetterMerge struct {
	first map[string]json.RawMessage
	rows  []json.RawMessage
	key   string
	cp    map[string]json.RawMessage
}

func (m *datagetterMerge) add(raw json.RawMessage) error {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return fmt.Errorf("decoding NOAA response: %w", err)
	}
	if m.first == nil {
		m.first = obj
	}
	if inner, ok := obj["current_predictions"]; ok {
		var cp map[string]json.RawMessage
		if err := json.Unmarshal(inner, &cp); err != nil {
			return fmt.Errorf("decoding current_predictions: %w", err)
		}
		if m.cp == nil {
			m.cp = cp
		}
		m.key = "current_predictions.cp"
		return m.appendRows(cp["cp"])
	}
	for _, key := range []string{"data", "predictions"} {
		if rows, ok := obj[key]; ok {
			m.key = key
			return m.appendRows(rows)
		}
	}
	return nil
}

func (m *datagetterMerge) appendRows(raw json.RawMessage) error {
	if len(raw) == 0 {
		return nil
	}
	var rows []json.RawMessage
	if err := json.Unmarshal(raw, &rows); err != nil {
		return fmt.Errorf("decoding NOAA rows: %w", err)
	}
	m.rows = append(m.rows, rows...)
	return nil
}

func (m *datagetterMerge) result() (json.RawMessage, error) {
	rows, err := json.Marshal(m.rows)
	if err != nil {
		return nil, err
	}
	switch m.key {
	case "current_predictions.cp":
		m.cp["cp"] = rows
		inner, err := json.Marshal(m.cp)
		if err != nil {
			return nil, err
		}
		m.first["current_predictions"] = inner
	case "":
	default:
		m.first[m.key] = rows
	}
	return json.Marshal(m.first)
}
