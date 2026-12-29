// Copyright 2026 praburajasekaran and contributors. Licensed under Apache-2.0. See LICENSE.

package meetup

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultEndpoint  = "https://api.meetup.com/gql-ext"
	DefaultUserAgent = "github.com/mvanhorn/printing-press-library/library/social-and-messaging/meetup/0.1 (+https://github.com/mvanhorn/printing-press-library)"
)

// Client talks directly to Meetup's public unauthenticated GraphQL endpoint.
type Client struct {
	Endpoint   string
	HTTPClient *http.Client
	UserAgent  string
}

// NewClient constructs a Client with sensible timeouts.
func NewClient() *Client {
	return NewClientWithTimeout(20 * time.Second)
}

// NewClientWithTimeout constructs a Client using the caller's timeout when positive.
func NewClientWithTimeout(timeout time.Duration) *Client {
	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	return &Client{
		Endpoint: DefaultEndpoint,
		HTTPClient: &http.Client{
			Timeout: timeout,
		},
		UserAgent: DefaultUserAgent,
	}
}

// ParseEventTime parses an RFC3339 event timestamp into a time.Time instant.
func ParseEventTime(raw string) (time.Time, bool) {
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t, true
	}
	if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return t, true
	}
	return time.Time{}, false
}

// CompareEventTime compares two event timestamp strings by parsed instant, falling back to string order.
func CompareEventTime(a, b string) int {
	ta, oka := ParseEventTime(a)
	tb, okb := ParseEventTime(b)
	if oka && okb {
		if ta.Before(tb) {
			return -1
		}
		if ta.After(tb) {
			return 1
		}
		return 0
	}
	return strings.Compare(a, b)
}

// SortEventsByTime sorts events chronologically by parsed timestamp instant.
func SortEventsByTime(events []Event) {
	sort.Slice(events, func(i, j int) bool {
		if cmp := CompareEventTime(events[i].DateTime, events[j].DateTime); cmp != 0 {
			return cmp < 0
		}
		return events[i].ID < events[j].ID
	})
}

type Venue struct {
	Name    string  `json:"name"`
	Address string  `json:"address"`
	City    string  `json:"city"`
	State   string  `json:"state"`
	Country string  `json:"country"`
	Lat     float64 `json:"lat"`
	Lon     float64 `json:"lon"`
}

type FeeSettings struct {
	Amount   float64 `json:"amount"`
	Currency string  `json:"currency"`
	Accepts  string  `json:"accepts"`
}

type TopicCategory struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	URLKey string `json:"urlkey"`
}

type Group struct {
	ID            string         `json:"id"`
	Name          string         `json:"name"`
	URLName       string         `json:"urlname"`
	City          string         `json:"city"`
	Country       string         `json:"country"`
	Description   string         `json:"description,omitempty"`
	FoundedDate   string         `json:"foundedDate,omitempty"`
	TopicCategory *TopicCategory `json:"topicCategory,omitempty"`
	URL           string         `json:"url,omitempty"`
}

type Event struct {
	ID          string       `json:"id"`
	Title       string       `json:"title"`
	Description string       `json:"description,omitempty"`
	DateTime    string       `json:"dateTime"`
	EndTime     string       `json:"endTime,omitempty"`
	EventURL    string       `json:"eventUrl"`
	EventType   string       `json:"eventType"`
	Status      string       `json:"status"`
	FeeSettings *FeeSettings `json:"feeSettings,omitempty"`
	Venue       *Venue       `json:"venue,omitempty"`
	Venues      []Venue      `json:"venues,omitempty"`
	Group       *Group       `json:"group,omitempty"`
	SourceQuery string       `json:"sourceQuery,omitempty"`
}

// PrimaryVenue returns the first populated venue for an event.
func (e Event) PrimaryVenue() *Venue {
	if e.Venue != nil && (e.Venue.Name != "" || e.Venue.Address != "" || e.Venue.City != "") {
		return e.Venue
	}
	for i := range e.Venues {
		v := &e.Venues[i]
		if v.Name != "" || v.Address != "" || v.City != "" {
			return v
		}
	}
	return nil
}

// VenueSummary returns a compact human-readable venue string.
func (e Event) VenueSummary() string {
	v := e.PrimaryVenue()
	if v == nil {
		if strings.EqualFold(e.EventType, "ONLINE") {
			return "Online"
		}
		return ""
	}
	parts := make([]string, 0, 3)
	if v.Name != "" {
		parts = append(parts, v.Name)
	}
	if v.Address != "" && !strings.EqualFold(v.Address, v.Name) {
		parts = append(parts, v.Address)
	}
	if v.City != "" && !strings.Contains(strings.ToLower(strings.Join(parts, " ")), strings.ToLower(v.City)) {
		parts = append(parts, v.City)
	}
	return strings.Join(parts, ", ")
}

// IsLikelyOnline detects online events including ones mistakenly tagged PHYSICAL.
func IsLikelyOnline(e Event) bool {
	if strings.EqualFold(e.EventType, "ONLINE") {
		return true
	}
	titleLow := strings.ToLower(e.Title)
	for _, marker := range []string{"(online)", "[online]", "online event", "webinar", "on zoom", "via zoom", "virtual event"} {
		if strings.Contains(titleLow, marker) {
			return true
		}
	}
	if v := e.PrimaryVenue(); v != nil {
		vLow := strings.ToLower(v.Name + " " + v.Address)
		if strings.Contains(vLow, "online event") || strings.Contains(vLow, "zoom.us") || strings.Contains(vLow, "meet.google.com") {
			return true
		}
	}
	return false
}

// MatchesExclude returns true if any exclude keyword appears in title, description, or group name.
func MatchesExclude(e Event, excludes []string) bool {
	if len(excludes) == 0 {
		return false
	}
	haystack := strings.ToLower(e.Title + " " + e.Description)
	if e.Group != nil {
		haystack += " " + strings.ToLower(e.Group.Name)
	}
	for _, raw := range excludes {
		kw := strings.ToLower(strings.TrimSpace(raw))
		if kw != "" && strings.Contains(haystack, kw) {
			return true
		}
	}
	return false
}

// MatchesQueryStrict returns true if the query (or any token in a multi-word query)
// appears in the event title, description, or hosting group name. This filters out
// Meetup's fuzzy nearby-event backfill when a keyword has few exact hits.
func MatchesQueryStrict(e Event, query string) bool {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return true
	}
	haystack := strings.ToLower(e.Title + " " + e.Description)
	if e.Group != nil {
		haystack += " " + strings.ToLower(e.Group.Name)
		if e.Group.TopicCategory != nil {
			haystack += " " + strings.ToLower(e.Group.TopicCategory.Name)
		}
	}
	if strings.Contains(haystack, q) {
		return true
	}
	for _, tok := range strings.Fields(q) {
		if len(tok) >= 2 && strings.Contains(haystack, tok) {
			return true
		}
	}
	return false
}

// MatchesCategories returns true when categories is empty or the event's group
// topicCategory matches any requested category name/urlkey (case-insensitive substring).
func MatchesCategories(e Event, categories []string) bool {
	if len(categories) == 0 {
		return true
	}
	if e.Group == nil || e.Group.TopicCategory == nil {
		return false
	}
	catName := strings.ToLower(e.Group.TopicCategory.Name)
	catKey := strings.ToLower(e.Group.TopicCategory.URLKey)
	for _, raw := range categories {
		want := strings.ToLower(strings.TrimSpace(raw))
		if want == "" {
			continue
		}
		if strings.Contains(catName, want) || strings.Contains(catKey, want) {
			return true
		}
	}
	return false
}

type gqlRequest struct {
	Query     string         `json:"query"`
	Variables map[string]any `json:"variables,omitempty"`
}

type gqlError struct {
	Message string `json:"message"`
}

type gqlResponse struct {
	Data   json.RawMessage `json:"data"`
	Errors []gqlError      `json:"errors"`
}

func (c *Client) doGraphQL(ctx context.Context, query string, variables map[string]any, out any) error {
	payload, err := json.Marshal(gqlRequest{Query: query, Variables: variables})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Endpoint, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.UserAgent)

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return fmt.Errorf("meetup graphql request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return fmt.Errorf("read meetup response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("meetup graphql HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var env gqlResponse
	if err := json.Unmarshal(body, &env); err != nil {
		return fmt.Errorf("decode meetup response: %w", err)
	}
	if len(env.Errors) > 0 {
		msgs := make([]string, 0, len(env.Errors))
		for _, ge := range env.Errors {
			if ge.Message != "" {
				msgs = append(msgs, ge.Message)
			}
		}
		if len(msgs) == 0 {
			return fmt.Errorf("meetup graphql returned errors")
		}
		return fmt.Errorf("meetup graphql error: %s", strings.Join(msgs, "; "))
	}
	trimmed := bytes.TrimSpace(env.Data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return fmt.Errorf("meetup graphql returned empty data")
	}
	if out != nil {
		if err := json.Unmarshal(trimmed, out); err != nil {
			return fmt.Errorf("decode meetup data: %w", err)
		}
	}
	return nil
}

// GeoPoint represents a resolved city coordinate.
type GeoPoint struct {
	Lat   float64 `json:"lat"`
	Lon   float64 `json:"lon"`
	Label string  `json:"label"`
}

var builtinCities = map[string]GeoPoint{
	"chennai":        {Lat: 13.0827, Lon: 80.2707, Label: "Chennai, Tamil Nadu, India"},
	"chennai, india": {Lat: 13.0827, Lon: 80.2707, Label: "Chennai, Tamil Nadu, India"},
	"bengaluru":      {Lat: 12.9716, Lon: 77.5946, Label: "Bengaluru, Karnataka, India"},
	"bangalore":      {Lat: 12.9716, Lon: 77.5946, Label: "Bengaluru, Karnataka, India"},
	"mumbai":         {Lat: 19.0760, Lon: 72.8777, Label: "Mumbai, Maharashtra, India"},
	"delhi":          {Lat: 28.6139, Lon: 77.2090, Label: "New Delhi, India"},
	"new delhi":      {Lat: 28.6139, Lon: 77.2090, Label: "New Delhi, India"},
	"hyderabad":      {Lat: 17.3850, Lon: 78.4867, Label: "Hyderabad, Telangana, India"},
	"pune":           {Lat: 18.5204, Lon: 73.8567, Label: "Pune, Maharashtra, India"},
	"kolkata":        {Lat: 22.5726, Lon: 88.3639, Label: "Kolkata, West Bengal, India"},
	"san francisco":  {Lat: 37.7749, Lon: -122.4194, Label: "San Francisco, CA, USA"},
	"new york":       {Lat: 40.7128, Lon: -74.0060, Label: "New York, NY, USA"},
	"london":         {Lat: 51.5074, Lon: -0.1278, Label: "London, UK"},
	"singapore":      {Lat: 1.3521, Lon: 103.8198, Label: "Singapore"},
	"austin":         {Lat: 30.2672, Lon: -97.7431, Label: "Austin, TX, USA"},
	"seattle":        {Lat: 47.6062, Lon: -122.3321, Label: "Seattle, WA, USA"},
	"dubai":          {Lat: 25.2048, Lon: 55.2708, Label: "Dubai, UAE"},
	"sydney":         {Lat: -33.8688, Lon: 151.2093, Label: "Sydney, Australia"},
}

// GeocodeCity resolves a city name to lat/lon using the built-in fast table with Nominatim fallback.
func (c *Client) GeocodeCity(ctx context.Context, city string) (GeoPoint, error) {
	key := strings.ToLower(strings.TrimSpace(city))
	if pt, ok := builtinCities[key]; ok {
		return pt, nil
	}
	u := "https://nominatim.openstreetmap.org/search?format=json&limit=1&q=" + url.QueryEscape(city)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return GeoPoint{}, err
	}
	req.Header.Set("User-Agent", c.UserAgent)
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return GeoPoint{}, fmt.Errorf("geocode %q: %w", city, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return GeoPoint{}, fmt.Errorf("geocode %q: HTTP %d", city, resp.StatusCode)
	}
	var results []struct {
		Lat         string `json:"lat"`
		Lon         string `json:"lon"`
		DisplayName string `json:"display_name"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&results); err != nil {
		return GeoPoint{}, fmt.Errorf("decode geocode %q: %w", city, err)
	}
	if len(results) == 0 {
		return GeoPoint{}, fmt.Errorf("city %q not found; pass --lat and --lon directly", city)
	}
	lat, err := strconv.ParseFloat(results[0].Lat, 64)
	if err != nil {
		return GeoPoint{}, err
	}
	lon, err := strconv.ParseFloat(results[0].Lon, 64)
	if err != nil {
		return GeoPoint{}, err
	}
	return GeoPoint{Lat: lat, Lon: lon, Label: results[0].DisplayName}, nil
}

type SearchEventsParams struct {
	Query          string
	City           string
	Lat            float64
	Lon            float64
	Radius         int
	EventType      string // PHYSICAL or ONLINE
	StartDateRange string // RFC3339
	EndDateRange   string // RFC3339
	Limit          int
}

const eventSearchQuery = `
query ($filter: EventSearchFilter!, $first: Int) {
  eventSearch(filter: $filter, first: $first) {
    totalCount
    edges {
      node {
        id
        title
        description
        dateTime
        endTime
        eventUrl
        eventType
        status
        feeSettings { amount currency accepts }
        venues { name address city state country lat lon }
        group { id name urlname city country topicCategory { id name urlkey } }
      }
    }
  }
}
`

// SearchEvents queries Meetup's public eventSearch GraphQL field.
func (c *Client) SearchEvents(ctx context.Context, p SearchEventsParams) ([]Event, GeoPoint, error) {
	lat, lon := p.Lat, p.Lon
	var geo GeoPoint
	if lat == 0 && lon == 0 {
		if strings.TrimSpace(p.City) == "" {
			return nil, geo, fmt.Errorf("either --city or --lat/--lon is required")
		}
		var err error
		geo, err = c.GeocodeCity(ctx, p.City)
		if err != nil {
			return nil, geo, err
		}
		lat, lon = geo.Lat, geo.Lon
	} else {
		geo = GeoPoint{Lat: lat, Lon: lon, Label: fmt.Sprintf("%.4f, %.4f", lat, lon)}
	}

	radius := p.Radius
	if radius <= 0 {
		radius = 25
	}
	limit := p.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 50 {
		limit = 50
	}

	filter := map[string]any{
		"query":  p.Query,
		"lat":    lat,
		"lon":    lon,
		"radius": radius,
	}
	if p.EventType != "" {
		filter["eventType"] = strings.ToUpper(p.EventType)
	}
	if p.StartDateRange != "" {
		filter["startDateRange"] = p.StartDateRange
	}
	if p.EndDateRange != "" {
		filter["endDateRange"] = p.EndDateRange
	}

	var resp struct {
		EventSearch struct {
			TotalCount int `json:"totalCount"`
			Edges      []struct {
				Node Event `json:"node"`
			} `json:"edges"`
		} `json:"eventSearch"`
	}
	if err := c.doGraphQL(ctx, eventSearchQuery, map[string]any{
		"filter": filter,
		"first":  limit,
	}, &resp); err != nil {
		return nil, geo, err
	}

	events := make([]Event, 0, len(resp.EventSearch.Edges))
	for _, edge := range resp.EventSearch.Edges {
		e := edge.Node
		e.SourceQuery = p.Query
		if e.Venue == nil && len(e.Venues) > 0 {
			v := e.Venues[0]
			e.Venue = &v
		}
		events = append(events, e)
	}
	return events, geo, nil
}

const getEventQuery = `
query ($id: ID!) {
  event(id: $id) {
    id
    title
    description
    dateTime
    endTime
    eventUrl
    eventType
    status
    feeSettings { amount currency accepts }
    venues { name address city state country lat lon }
    group { id name urlname city country topicCategory { id name urlkey } }
  }
}
`

// GetEvent fetches full details for a single Meetup event by numeric ID.
func (c *Client) GetEvent(ctx context.Context, eventID string) (*Event, error) {
	var resp struct {
		Event *Event `json:"event"`
	}
	if err := c.doGraphQL(ctx, getEventQuery, map[string]any{"id": eventID}, &resp); err != nil {
		return nil, err
	}
	if resp.Event == nil {
		return nil, fmt.Errorf("event %q not found", eventID)
	}
	if resp.Event.Venue == nil && len(resp.Event.Venues) > 0 {
		v := resp.Event.Venues[0]
		resp.Event.Venue = &v
	}
	return resp.Event, nil
}

type SearchGroupsParams struct {
	Query  string
	City   string
	Lat    float64
	Lon    float64
	Radius int
	Limit  int
}

const groupSearchQuery = `
query ($filter: GroupSearchFilter!, $first: Int) {
  groupSearch(filter: $filter, first: $first) {
    totalCount
    edges {
      node {
        id
        name
        urlname
        city
        country
        description
        foundedDate
        topicCategory { id name urlkey }
      }
    }
  }
}
`

// SearchGroups searches public Meetup groups near a city or coordinate.
func (c *Client) SearchGroups(ctx context.Context, p SearchGroupsParams) ([]Group, GeoPoint, error) {
	lat, lon := p.Lat, p.Lon
	var geo GeoPoint
	if lat == 0 && lon == 0 {
		if strings.TrimSpace(p.City) == "" {
			return nil, geo, fmt.Errorf("either --city or --lat/--lon is required")
		}
		var err error
		geo, err = c.GeocodeCity(ctx, p.City)
		if err != nil {
			return nil, geo, err
		}
		lat, lon = geo.Lat, geo.Lon
	}
	radius := p.Radius
	if radius <= 0 {
		radius = 25
	}
	limit := p.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 50 {
		limit = 50
	}

	var resp struct {
		GroupSearch struct {
			Edges []struct {
				Node Group `json:"node"`
			} `json:"edges"`
		} `json:"groupSearch"`
	}
	if err := c.doGraphQL(ctx, groupSearchQuery, map[string]any{
		"filter": map[string]any{
			"query":  p.Query,
			"lat":    lat,
			"lon":    lon,
			"radius": radius,
		},
		"first": limit,
	}, &resp); err != nil {
		return nil, geo, err
	}

	groups := make([]Group, 0, len(resp.GroupSearch.Edges))
	for _, edge := range resp.GroupSearch.Edges {
		g := edge.Node
		if g.URLName != "" {
			g.URL = "https://www.meetup.com/" + g.URLName + "/"
		}
		groups = append(groups, g)
	}
	return groups, geo, nil
}

const groupByUrlnameQuery = `
query ($urlname: String!, $first: Int, $status: EventStatus) {
  groupByUrlname(urlname: $urlname) {
    id
    name
    urlname
    city
    country
    description
    foundedDate
    topicCategory { id name urlkey }
    events(first: $first, status: $status) {
      edges {
        node {
          id
          title
          description
          dateTime
          endTime
          eventUrl
          eventType
          status
          feeSettings { amount currency accepts }
          venues { name address city state country lat lon }
        }
      }
    }
  }
}
`

// GetGroupWithEvents fetches a Meetup group profile and its upcoming (or past) events.
func (c *Client) GetGroupWithEvents(ctx context.Context, urlname string, past bool, limit int) (*Group, []Event, error) {
	if limit <= 0 {
		limit = 20
	}
	status := "ACTIVE"
	if past {
		status = "PAST"
	}
	var resp struct {
		GroupByUrlname *struct {
			Group
			Events struct {
				Edges []struct {
					Node Event `json:"node"`
				} `json:"edges"`
			} `json:"events"`
		} `json:"groupByUrlname"`
	}
	if err := c.doGraphQL(ctx, groupByUrlnameQuery, map[string]any{
		"urlname": urlname,
		"first":   limit,
		"status":  status,
	}, &resp); err != nil {
		return nil, nil, err
	}
	if resp.GroupByUrlname == nil {
		return nil, nil, fmt.Errorf("group %q not found", urlname)
	}
	g := resp.GroupByUrlname.Group
	if g.URLName != "" {
		g.URL = "https://www.meetup.com/" + g.URLName + "/"
	}
	events := make([]Event, 0, len(resp.GroupByUrlname.Events.Edges))
	for _, edge := range resp.GroupByUrlname.Events.Edges {
		e := edge.Node
		gCopy := Group{ID: g.ID, Name: g.Name, URLName: g.URLName, City: g.City, Country: g.Country, TopicCategory: g.TopicCategory}
		e.Group = &gCopy
		if e.Venue == nil && len(e.Venues) > 0 {
			v := e.Venues[0]
			e.Venue = &v
		}
		events = append(events, e)
	}
	return &g, events, nil
}
