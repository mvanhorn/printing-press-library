// Copyright 2026 dhilip-subramanian. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEnrichAdTrackingFieldsAllFormats(t *testing.T) {
	input := json.RawMessage(`[
		{
			"id": "ad-1",
			"name": "Advantage+ Video",
			"status": "ACTIVE",
			"effective_status": "ACTIVE",
			"creative": {
				"id": "cr-1",
				"url_tags": "utm_source=meta&utm_medium=paid",
				"asset_feed_spec": {
					"link_urls": [
						{"website_url": "https://shop.example.com/product/a/", "display_url": "shop.example.com"},
						{"website_url": "https://shop.example.com/product/b/"}
					]
				}
			}
		},
		{
			"id": "ad-2",
			"name": "Carousel Link",
			"status": "ACTIVE",
			"effective_status": "ACTIVE",
			"creative": {
				"id": "cr-2",
				"url_tags": "utm_source=fb&utm_campaign=q4",
				"object_story_spec": {
					"link_data": {
						"link": "https://example.com/landing",
						"child_attachments": [
							{"link": "https://example.com/card-1"},
							{"link": "https://example.com/landing"}
						]
					}
				}
			}
		},
		{
			"id": "ad-3",
			"name": "Video CTA",
			"status": "PAUSED",
			"effective_status": "PAUSED",
			"creative": {
				"id": "cr-3",
				"object_story_spec": {
					"video_data": {
						"call_to_action": {
							"value": {"link": "https://example.com/video-cta"}
						}
					}
				}
			}
		}
	]`)

	enriched := enrichAdTrackingFields(input)
	var rows []map[string]any
	if err := json.Unmarshal(enriched, &rows); err != nil {
		t.Fatalf("unmarshal enriched: %v", err)
	}
	if len(rows) != 3 {
		t.Fatalf("got %d rows, want 3", len(rows))
	}

	if rows[0]["creative_id"] != "cr-1" {
		t.Fatalf("row 0 creative_id=%v, want cr-1", rows[0]["creative_id"])
	}
	if rows[0]["url_tags"] != "utm_source=meta&utm_medium=paid" {
		t.Fatalf("row 0 url_tags=%v", rows[0]["url_tags"])
	}
	if rows[0]["destination_url"] != "https://shop.example.com/product/a/" {
		t.Fatalf("row 0 destination_url=%v", rows[0]["destination_url"])
	}
	if urls, ok := rows[0]["destination_urls"].([]any); !ok || len(urls) != 2 {
		t.Fatalf("row 0 destination_urls=%v, want 2 URLs (ignoring bare display_url)", rows[0]["destination_urls"])
	}

	if rows[1]["destination_url"] != "https://example.com/landing" {
		t.Fatalf("row 1 destination_url=%v", rows[1]["destination_url"])
	}
	if urls, ok := rows[1]["destination_urls"].([]any); !ok || len(urls) != 2 {
		t.Fatalf("row 1 destination_urls=%v, want 2 deduplicated URLs", rows[1]["destination_urls"])
	}

	if rows[2]["destination_url"] != "https://example.com/video-cta" {
		t.Fatalf("row 2 destination_url=%v", rows[2]["destination_url"])
	}
	if _, exists := rows[2]["url_tags"]; exists {
		t.Fatalf("row 2 should not invent empty url_tags: %v", rows[2]["url_tags"])
	}
}

func TestAdsCommandDefaultFieldsAndCompactPreservesTracking(t *testing.T) {
	var seenFields, seenStatus, seenLimit string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenFields = r.URL.Query().Get("fields")
		seenStatus = r.URL.Query().Get("effective_status")
		seenLimit = r.URL.Query().Get("limit")
		fmt.Fprint(w, `{"data":[
			{"id":"ad-1","name":"Ad 1","status":"ACTIVE","effective_status":"ACTIVE","campaign_id":"c1","adset_id":"as1","creative":{"id":"cr-1","url_tags":"utm_source=meta&utm_medium=paid","asset_feed_spec":{"link_urls":[{"website_url":"https://landing.example.com/offer/"}]}}},
			{"id":"ad-2","name":"Ad 2","status":"ACTIVE","effective_status":"ACTIVE","campaign_id":"c1","adset_id":"as1","creative":{"id":"cr-2"}}
		]}`)
	}))
	defer srv.Close()

	t.Setenv("HOME", t.TempDir())
	t.Setenv("META_ADS_BASE_URL", srv.URL)
	t.Setenv("META_ACCESS_TOKEN", "test-token")

	flags := &rootFlags{asJSON: true, compact: true, noCache: true, dataSource: "live"}
	cmd := newAdsPromotedCmd(flags)
	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs([]string{"act_123", "--all", "--limit", "50", "--effective-status", `["ACTIVE"]`})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("ads execute: %v\nstderr: %s", err, stderr.String())
	}

	if !strings.Contains(seenFields, "url_tags") || !strings.Contains(seenFields, "object_story_spec") || !strings.Contains(seenFields, "asset_feed_spec") {
		t.Fatalf("default fields missing tracking fields: %q", seenFields)
	}
	if seenStatus != `["ACTIVE"]` || seenLimit != "50" {
		t.Fatalf("unexpected query params: status=%q limit=%q", seenStatus, seenLimit)
	}

	var out struct {
		Results []map[string]any `json:"results"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
		t.Fatalf("unmarshal output: %v\n%s", err, stdout.String())
	}
	if len(out.Results) != 2 {
		t.Fatalf("got %d results, want 2", len(out.Results))
	}
	// Even with --compact and only 1/2 rows having url_tags/destination_url,
	// compactListFields must keep url_tags, destination_url, creative_id, effective_status.
	if out.Results[0]["url_tags"] != "utm_source=meta&utm_medium=paid" {
		t.Fatalf("compact stripped url_tags: %#v", out.Results[0])
	}
	if out.Results[0]["destination_url"] != "https://landing.example.com/offer/" {
		t.Fatalf("compact stripped destination_url: %#v", out.Results[0])
	}
	if out.Results[0]["creative_id"] != "cr-1" || out.Results[0]["effective_status"] != "ACTIVE" {
		t.Fatalf("compact stripped identifiers/status: %#v", out.Results[0])
	}
}

func TestAdcreativesCommandExplicitFieldsSkipsCompactStrip(t *testing.T) {
	var seenFields string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenFields = r.URL.Query().Get("fields")
		fmt.Fprint(w, `{"data":[{"id":"cr-1","url_tags":"utm_source=meta","object_story_spec":{"link_data":{"link":"https://example.com/p"}}}]}`)
	}))
	defer srv.Close()

	t.Setenv("HOME", t.TempDir())
	t.Setenv("META_ADS_BASE_URL", srv.URL)
	t.Setenv("META_ACCESS_TOKEN", "test-token")

	flags := &rootFlags{asJSON: true, compact: true, noCache: true, dataSource: "live"}
	cmd := newAdcreativesPromotedCmd(flags)
	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs([]string{"ad_1", "--all", "--fields", "id,url_tags,object_story_spec"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("adcreatives execute: %v", err)
	}
	if seenFields != "id,url_tags,object_story_spec" {
		t.Fatalf("seen fields = %q", seenFields)
	}
	if !strings.Contains(stdout.String(), `"object_story_spec"`) || !strings.Contains(stdout.String(), `"destination_url": "https://example.com/p"`) {
		t.Fatalf("explicit --fields should preserve object_story_spec and destination_url: %s", stdout.String())
	}
}

func TestCompactListFieldsKeepsDestinationURLs(t *testing.T) {
	items := []map[string]any{
		{"id": "ad-1", "destination_url": "https://a.example.com/", "destination_urls": []any{"https://a.example.com/", "https://b.example.com/"}},
		{"id": "ad-2"},
	}
	var rows []map[string]any
	if err := json.Unmarshal(compactListFields(items), &rows); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	urls, ok := rows[0]["destination_urls"].([]any)
	if !ok || len(urls) != 2 {
		t.Fatalf("compact dropped destination_urls: %#v", rows[0])
	}
}

func TestAdsCommandExplicitFieldsSkipsCompactStripInCSV(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"data":[{"id":"ad-1","creative":{"id":"cr-1"}}]}`)
	}))
	defer srv.Close()

	t.Setenv("HOME", t.TempDir())
	t.Setenv("META_ADS_BASE_URL", srv.URL)
	t.Setenv("META_ACCESS_TOKEN", "test-token")

	flags := &rootFlags{csv: true, compact: true, noCache: true, dataSource: "live"}
	cmd := newAdsPromotedCmd(flags)
	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs([]string{"act_123", "--all", "--fields", "id,creative"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("ads execute: %v\nstderr: %s", err, stderr.String())
	}
	if !strings.Contains(stdout.String(), "creative") {
		t.Fatalf("explicit --fields should keep creative in CSV output: %s", stdout.String())
	}
	if !flags.compact {
		t.Fatalf("outputFlagsForExplicitFields must not mutate the shared root flags")
	}
}
