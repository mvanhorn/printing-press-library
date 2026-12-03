package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/marketing/pinclicks/internal/livewire"
)

// ProbeGetRaw performs a single uncached GET request and returns the raw
// response body alongside its HTTP status code. Used by browser-session
// validation so the CLI can extract a verified account identity when present.
func (c *Client) ProbeGetRaw(ctx context.Context, path string) ([]byte, int, error) {
	return c.doInternal(ctx, "GET", path, nil, nil, map[string]string{HTMLResponseHeader: "true"}, true, false)
}

func (c *Client) LivewireCall(ctx context.Context, pagePath string, params map[string]string, updates map[string]any, calls []livewire.Call) (json.RawMessage, error) {
	if c.DryRun {
		b, _ := json.Marshal(map[string]any{"dry_run": true, "method": "POST", "path": "/livewire/update", "page": pagePath})
		return b, nil
	}
	page, _, err := c.doInternal(ctx, "GET", pagePath, params, nil, map[string]string{HTMLResponseHeader: "true"}, true, false)
	if err != nil {
		return nil, err
	}
	csrf, err := livewire.ExtractCSRF(page)
	if err != nil {
		return nil, fmt.Errorf("livewire: extract csrf: %w", err)
	}
	want := ""
	if pagePath == "/pins" {
		want = "top-pins"
	}
	match := func(name string) bool { return strings.HasPrefix(name, "app.domains.") || (want != "" && name == want) }
	snapshot, err := livewire.ExtractSnapshotFor(page, match)
	if err != nil {
		return nil, fmt.Errorf("livewire: extract snapshot: %w", err)
	}
	body, err := livewire.BuildUpdateBody(csrf, snapshot, updates, calls)
	if err != nil {
		return nil, fmt.Errorf("livewire: build update: %w", err)
	}
	origin := "https://app.pinclicks.com"
	referer := strings.TrimRight(c.BaseURL, "/") + pagePath
	if len(params) > 0 {
		q := url.Values{}
		for k, v := range params {
			q.Set(k, v)
		}
		referer += "?" + q.Encode()
	}
	headers := map[string]string{"Content-Type": "application/json", "X-Livewire": "true", "X-CSRF-TOKEN": csrf, "Referer": referer, "Origin": origin, HTMLResponseHeader: "true"}
	resp, _, err := c.doRead(ctx, http.MethodPost, "/livewire/update", nil, json.RawMessage(body), headers)
	if err != nil {
		return nil, err
	}
	return livewire.ConvertUpdateResponseFor(resp, match)
}

// LivewireFollowInits loads a page and runs the wire:init methods it (and each
// following response) declares, in order, carrying the returned snapshot into
// the next call. Some PinClicks pages load in stages (e.g. account pages run
// loadEntryViewAccount before refreshPerformance is accepted), so calling a
// later stage directly is rejected with HTTP 419.
func (c *Client) LivewireFollowInits(ctx context.Context, pagePath string, params map[string]string) (json.RawMessage, error) {
	if c.DryRun {
		b, _ := json.Marshal(map[string]any{"dry_run": true, "method": "POST", "path": "/livewire/update", "page": pagePath})
		return b, nil
	}
	page, _, err := c.doInternal(ctx, "GET", pagePath, params, nil, map[string]string{HTMLResponseHeader: "true"}, true, false)
	if err != nil {
		return nil, err
	}
	csrf, err := livewire.ExtractCSRF(page)
	if err != nil {
		return nil, fmt.Errorf("livewire: extract csrf: %w", err)
	}
	match := livewire.IsPageComponent
	referer := strings.TrimRight(c.BaseURL, "/") + pagePath
	if len(params) > 0 {
		q := url.Values{}
		for k, v := range params {
			q.Set(k, v)
		}
		referer += "?" + q.Encode()
	}
	headers := map[string]string{"Content-Type": "application/json", "X-Livewire": "true", "X-CSRF-TOKEN": csrf, "Referer": referer, "Origin": "https://app.pinclicks.com", HTMLResponseHeader: "true"}
	called := map[string]bool{}
	for step := 0; step < 4; step++ {
		pending := []livewire.Call{}
		for _, m := range livewire.ExtractInits(page) {
			if !called[m] {
				called[m] = true
				pending = append(pending, livewire.Call{Method: m, Params: []any{}})
			}
		}
		if len(pending) == 0 {
			break
		}
		snapshot, err := livewire.ExtractSnapshotFor(page, match)
		if err != nil {
			return nil, fmt.Errorf("livewire: extract snapshot: %w", err)
		}
		body, err := livewire.BuildUpdateBody(csrf, snapshot, nil, pending)
		if err != nil {
			return nil, fmt.Errorf("livewire: build update: %w", err)
		}
		resp, _, err := c.doRead(ctx, http.MethodPost, "/livewire/update", nil, json.RawMessage(body), headers)
		if err != nil {
			return nil, err
		}
		if page, err = livewire.UpdateResponsePage(resp, match); err != nil {
			return nil, err
		}
	}
	return livewire.ConvertFor(page, match)
}
