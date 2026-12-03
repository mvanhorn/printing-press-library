// Copyright 2026 dhilip-subramanian. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"strings"
)

const (
	defaultAdsFields = "id,name,status,effective_status,configured_status,adset_id,campaign_id,created_time,updated_time," +
		"creative{id,name,title,body,call_to_action_type,object_type,effective_object_story_id,link_url,object_url,url_tags,object_story_spec,asset_feed_spec}"
	defaultAdcreativesFields = "id,name,title,body,call_to_action_type,object_type,effective_object_story_id," +
		"image_url,thumbnail_url,link_url,object_url,url_tags,object_story_spec,asset_feed_spec"
	defaultAdsetsFields = "id,name,campaign_id,status,effective_status,daily_budget,lifetime_budget," +
		"optimization_goal,bid_strategy,billing_event,targeting,start_time,end_time,created_time,updated_time"
	defaultCampaignsFields = "id,name,status,effective_status,objective,buying_type,daily_budget," +
		"lifetime_budget,budget_remaining,spend_cap,start_time,stop_time,created_time,updated_time"
	defaultCustomAudiencesFields = "id,name,subtype,approximate_count_lower_bound,approximate_count_upper_bound," +
		"delivery_status,operation_status,time_created,time_updated"
	defaultMeFields = "id,account_id,name,account_status,currency,timezone_name,business_name"
)

// enrichAdTrackingFields surfaces url_tags, destination_url, destination_urls,
// and creative_id on ads and adcreatives responses (both Graph {"data":[...]}
// envelopes and flat [...] arrays returned by --all) without removing raw Meta
// fields like creative, object_story_spec, or asset_feed_spec.
func enrichAdTrackingFields(data json.RawMessage) json.RawMessage {
	// Flat array (--all or local list)
	var items []map[string]any
	if err := json.Unmarshal(data, &items); err == nil {
		for _, item := range items {
			enrichSingleAdOrCreative(item)
		}
		if out, err := json.Marshal(items); err == nil {
			return out
		}
		return data
	}

	// Graph envelope {"data": [...], "paging": ...} or single object
	var obj map[string]any
	if err := json.Unmarshal(data, &obj); err != nil {
		return data
	}
	if rawData, ok := obj["data"].([]any); ok {
		for _, elem := range rawData {
			if m, ok := elem.(map[string]any); ok {
				enrichSingleAdOrCreative(m)
			}
		}
		if out, err := json.Marshal(obj); err == nil {
			return out
		}
		return data
	}

	enrichSingleAdOrCreative(obj)
	if out, err := json.Marshal(obj); err == nil {
		return out
	}
	return data
}

func enrichSingleAdOrCreative(item map[string]any) {
	if item == nil {
		return
	}

	// Determine the creative object: either nested under "creative" (ad row)
	// or the item itself (adcreatives row).
	var creative map[string]any
	hasNestedCreative := false
	if nested, ok := item["creative"].(map[string]any); ok {
		creative = nested
		hasNestedCreative = true
		if cid, ok := nested["id"].(string); ok && strings.TrimSpace(cid) != "" {
			if _, exists := item["creative_id"]; !exists {
				item["creative_id"] = strings.TrimSpace(cid)
			}
		}
	} else {
		creative = item
	}

	// Surface url_tags at top level when present on nested creative.
	urlTags := firstNonEmptyString(
		stringField(item, "url_tags"),
		stringField(creative, "url_tags"),
	)
	if urlTags != "" {
		item["url_tags"] = urlTags
	}

	// Collect all destination URLs in deterministic priority order.
	urls := extractCreativeDestinationURLs(creative)
	if hasNestedCreative {
		// Also check top-level link_url/object_url/specs on item in case caller requested custom fields.
		for _, u := range extractCreativeDestinationURLs(item) {
			urls = appendUniqueURL(urls, u)
		}
	}
	if len(urls) > 0 {
		item["destination_url"] = urls[0]
		item["destination_urls"] = urls
	}
}

func extractCreativeDestinationURLs(m map[string]any) []string {
	if m == nil {
		return nil
	}
	var urls []string
	add := func(s string) {
		urls = appendUniqueURL(urls, s)
	}

	// 1. Direct creative fields
	add(stringField(m, "link_url"))
	add(stringField(m, "object_url"))
	add(ctaLink(m["call_to_action"]))

	// 2. object_story_spec
	if oss, ok := m["object_story_spec"].(map[string]any); ok {
		// link_data (standard link/carousel/photo-link ads)
		if ld, ok := oss["link_data"].(map[string]any); ok {
			add(stringField(ld, "link"))
			add(ctaLink(ld["call_to_action"]))
			if children, ok := ld["child_attachments"].([]any); ok {
				for _, child := range children {
					if cm, ok := child.(map[string]any); ok {
						add(stringField(cm, "link"))
						add(ctaLink(cm["call_to_action"]))
					}
				}
			}
		}
		// video_data (video ads)
		if vd, ok := oss["video_data"].(map[string]any); ok {
			add(ctaLink(vd["call_to_action"]))
		}
		// photo_data (photo ads)
		if pd, ok := oss["photo_data"].(map[string]any); ok {
			add(ctaLink(pd["call_to_action"]))
		}
		// template_data (dynamic / catalog ads)
		if td, ok := oss["template_data"].(map[string]any); ok {
			add(stringField(td, "link"))
			add(ctaLink(td["call_to_action"]))
			if children, ok := td["child_attachments"].([]any); ok {
				for _, child := range children {
					if cm, ok := child.(map[string]any); ok {
						add(stringField(cm, "link"))
						add(ctaLink(cm["call_to_action"]))
					}
				}
			}
		}
	}

	// 3. asset_feed_spec (Advantage+ / Dynamic Creative)
	if afs, ok := m["asset_feed_spec"].(map[string]any); ok {
		if linkURLs, ok := afs["link_urls"].([]any); ok {
			for _, lu := range linkURLs {
				if lm, ok := lu.(map[string]any); ok {
					add(stringField(lm, "website_url"))
					add(stringField(lm, "display_url"))
				}
			}
		}
		if ctas, ok := afs["call_to_actions"].([]any); ok {
			for _, cta := range ctas {
				add(ctaLink(cta))
			}
		}
	}

	return urls
}

func ctaLink(v any) string {
	cta, ok := v.(map[string]any)
	if !ok {
		return ""
	}
	if val, ok := cta["value"].(map[string]any); ok {
		if link := stringField(val, "link"); link != "" {
			return link
		}
	}
	return stringField(cta, "link")
}

func stringField(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	s, ok := m[key].(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(s)
}

func firstNonEmptyString(values ...string) string {
	for _, v := range values {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func appendUniqueURL(urls []string, candidate string) []string {
	c := strings.TrimSpace(candidate)
	if c == "" {
		return urls
	}
	// Ignore bare non-URL display placeholders when they have no scheme, unless
	// we want actual web/deep links. Meta display_url can be empty or a bare
	// host like "example.com" when website_url already gave the real URL.
	if !strings.Contains(c, "://") {
		return urls
	}
	for _, existing := range urls {
		if existing == c {
			return urls
		}
	}
	return append(urls, c)
}

// outputFlagsForExplicitFields turns off --compact for the shared output path
// when the caller passed an explicit --fields list, so CSV, plain, and table
// output keep the requested fields the same way the JSON branch does.
func outputFlagsForExplicitFields(flags *rootFlags, explicitFields string) *rootFlags {
	if explicitFields == "" || flags == nil || !flags.compact {
		return flags
	}
	out := *flags
	out.compact = false
	return &out
}
