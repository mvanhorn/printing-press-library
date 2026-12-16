package airbnb

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestStaySearchAcrossPages(t *testing.T) {
	var calls []string
	client := &Client{robots: map[string]bool{"/s/Paris/homes": true}}
	client.http = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		q := req.URL.Query()
		if got := strings.Join(q["amenities[]"], ","); got != "47,4" {
			t.Fatalf("amenities=%q", got)
		}
		cursor := q.Get("cursor")
		calls = append(calls, cursor)
		if len(calls) > 3 {
			t.Fatal("repeated cursor")
		}
		body := fmt.Sprintf(`<script id="data-deferred-state-0">{"pageCursors":["p1","p2","p2","p3"],"searchResults":[
 {"id":"same","eyebrowLocation":"Paris"},
 {"id":"other","eyebrowLocation":"Berlin"},
 {"id":"missing"},
 {"id":"card%s","eyebrowLocation":"Paris","structuredDisplayPrice":{"primaryLine":{"discountedPrice":"$1,400 COP","qualifier":"for 7 nights"}}}
 ]}</script>`, cursor)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}
	params := SearchParams{Slug: "Paris", City: "paris", Amenities: []int{47, 4}, All: true}
	cards, p, err := client.Search(t.Context(), params)
	if err != nil {
		t.Fatal(err)
	}
	if len(cards) != 4 || p.Next != "" || strings.Join(calls, ",") != ",p2,p3" {
		t.Fatalf("cards=%v, pagination=%v, calls=%q", cards, p, calls)
	}
	card := cards[1]
	if card.PriceTotal != 1400 || card.PerNightPrice != 200 || card.PriceBreakdown.Currency != "COP" || card.PriceBreakdown.Total != 1400 || card.PriceBreakdown.PerNight != 200 {
		t.Fatalf("card=%+v", card)
	}
	calls = nil
	params.Cursor = "p2"
	params.All = false
	_, p, err = client.Search(t.Context(), params)
	if err != nil || p.Next != "p3" || len(calls) != 1 {
		t.Fatalf("pagination=%v, calls=%q, err=%v", p, calls, err)
	}
}

func TestStayNodeDetail(t *testing.T) {
	var root any
	err := json.Unmarshal([]byte(`{"node":{"__typename":"DemandStayListing","description":{"name":{"localizedStringWithTranslationPreference":"Sunny studio"}},
 "location":{"coordinate":{"latitude":7.2,"longitude":-73.1}},
 "pdpPresentation":{"localizedLocation":"Paris",
 "descriptions":{"longDescriptionHtml":{"localizedStringWithTranslationPreference":"Bright"}},
 "amenities":{"seeAllAmenitiesGroups":[{"amenities":[{"title":"Desk","available":true},{"title":"TV","available":false}]}]},
 "mediaTour":{"stops":[{"name":"Study","items":[{"image":{"uri":"https://example.org/desk"}}]}]}},
 "contextualizedMedia":{"edges":[{"node":{"uri":"https://example.org/desk"}}]}}}`), &root)
	if err != nil {
		t.Fatal(err)
	}
	l := listingFromPDPSections(root, "123")
	if l.Name != "Sunny studio" || l.Description != "Bright" || l.City != "Paris" || l.Coordinate == nil || l.Coordinate.Latitude != 7.2 || strings.Join(l.Amenities, ",") != "Desk" || len(l.Photos) != 1 || strings.Join(l.PhotosByRoom["Study"], ",") != "https://example.org/desk" {
		t.Fatalf("listing=%+v", l)
	}
}
