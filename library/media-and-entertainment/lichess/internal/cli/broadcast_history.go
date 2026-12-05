// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/lichess/internal/client"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/lichess/internal/platform"
)

// /api/broadcast/top pages through history under past.currentPageResults and
// advances with past.nextPage. Lichess serves only the most recent history
// pages: past that window it answers HTTP 400 "resource too old" even though
// the previous page still advertised a nextPage.
const (
	broadcastTopHistoryPath  = "past.currentPageResults"
	broadcastTopNextPagePath = "past.nextPage"
)

// isLichessHistoryCapError reports the 400 Lichess returns for a history page
// beyond the window it serves.
func isLichessHistoryCapError(err error) bool {
	var apiErr *client.APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusBadRequest {
		return false
	}
	return strings.Contains(strings.ToLower(apiErr.Body+" "+apiErr.RawBody), "too old")
}

// broadcastHistoryClient ends the --all walk with an empty last page when
// Lichess stops serving older history, and records that the result is capped.
type broadcastHistoryClient struct {
	c      *client.Client
	capped *bool
}

func (h broadcastHistoryClient) IsDryRun() bool { return h.c.IsDryRun() }

func (h broadcastHistoryClient) GetWithHeaders(ctx context.Context, path string, params map[string]string, headers map[string]string) (json.RawMessage, error) {
	data, err := h.c.GetWithHeaders(ctx, path, params, headers)
	if err != nil && params["page"] != "" && params["page"] != "1" && isLichessHistoryCapError(err) {
		*h.capped = true
		return json.RawMessage(`{"past":{"currentPageResults":[],"nextPage":null}}`), nil
	}
	return data, err
}

func emitBroadcastHistoryCapped(ctx context.Context, w io.Writer) {
	platform.MarkContextTruncated(ctx, platform.TruncationReason{Kind: "lichess_history_window", MoreAvailable: true})
	if humanFriendly {
		fmt.Fprintln(w, "warning: Lichess stopped serving older broadcast history (HTTP 400 resource too old); returning the pages it served.")
	} else {
		fmt.Fprintln(w, `{"event":"truncated","reason":"lichess_history_window","message":"Lichess stopped serving older broadcast history; returning the pages it served"}`)
	}
}

// resolveBroadcastHistoryAll is the --all read for broadcast top. It keeps the
// shared data-source contract: local reads the store only, live never touches
// the store, and auto saves successful reads and falls back to the store on
// network errors.
func resolveBroadcastHistoryAll(ctx context.Context, c *client.Client, flags *rootFlags, path string, params map[string]string, hintWriter io.Writer) (json.RawMessage, DataProvenance, error) {
	if flags.dryRun || flags.dataSource == "local" {
		return resolvePaginatedReadWithStrategy(ctx, c, flags, "auto", "broadcast", path, params, nil, true, "page", "page", "", 0, broadcastTopNextPagePath, "", broadcastTopHistoryPath, hintWriter)
	}
	capped := false
	data, err := paginatedGetWithResponsePath(ctx, broadcastHistoryClient{c: c, capped: &capped}, path, params, nil, true, "page", "page", "", 0, broadcastTopNextPagePath, "", broadcastTopHistoryPath)
	if err != nil {
		if flags.dataSource == "live" || !isNetworkError(err) {
			return nil, DataProvenance{}, err
		}
		fallbackData, fallbackProv, fallbackErr := resolveLocal(ctx, flags, hintWriter, "broadcast", true, path, params, networkFallbackReason)
		if fallbackErr != nil {
			return nil, DataProvenance{}, localFallbackError(err, fallbackErr)
		}
		return fallbackData, attachFreshness(fallbackProv, flags), nil
	}
	if err := assertLiveJSONBody(data); err != nil {
		return nil, DataProvenance{}, err
	}
	if capped {
		emitBroadcastHistoryCapped(ctx, hintWriter)
	}
	if flags.dataSource != "live" {
		writeThroughCache(ctx, "broadcast", data)
	}
	return data, attachFreshness(DataProvenance{Source: "live"}, flags), nil
}
