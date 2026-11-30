package cli

import (
	"context"
	"encoding/json"
	"testing"
)

type stubResponsePathClient struct {
	body json.RawMessage
}

func (s stubResponsePathClient) GetWithHeaders(_ context.Context, _ string, _ map[string]string, _ map[string]string) (json.RawMessage, error) {
	return s.body, nil
}

func TestProtoJSONEmptyListEnvelope(t *testing.T) {
	t.Run("paginated list handles empty object", func(t *testing.T) {
		got, err := paginatedGetWithResponsePath(
			context.Background(),
			stubResponsePathClient{body: json.RawMessage(`{}`)},
			"/v1/notebooks",
			nil,
			nil,
			false,
			"pageToken",
			"page_token",
			"pageSize",
			0,
			"nextPageToken",
			"",
			"notebooks",
		)
		if err != nil {
			t.Fatalf("expected empty ProtoJSON envelope to succeed, got %v", err)
		}
		if string(got) != "[]" {
			t.Fatalf("expected [], got %s", string(got))
		}
	})

	t.Run("paginated list preserves nextPageToken alongside rows without --all", func(t *testing.T) {
		got, err := paginatedGetWithResponsePath(
			context.Background(),
			stubResponsePathClient{body: json.RawMessage(`{"notebooks":[{"name":"notebooks/n1","displayName":"Research"}],"nextPageToken":"tok-2"}`)},
			"/v1/notebooks",
			nil,
			nil,
			false,
			"pageToken",
			"page_token",
			"pageSize",
			0,
			"nextPageToken",
			"",
			"notebooks",
		)
		if err != nil {
			t.Fatalf("expected paginated response with nextPageToken to succeed, got %v", err)
		}

		// Verify --json provenance envelope merges nextPageToken into meta while keeping results as an array.
		wrapped, err := wrapWithProvenance(got, DataProvenance{Source: "live"})
		if err != nil {
			t.Fatalf("wrapWithProvenance: %v", err)
		}
		var out struct {
			Meta    map[string]any   `json:"meta"`
			Results []map[string]any `json:"results"`
		}
		if err := json.Unmarshal(wrapped, &out); err != nil {
			t.Fatalf("unmarshal wrapped output: %v (%s)", err, string(wrapped))
		}
		if out.Meta["nextPageToken"] != "tok-2" {
			t.Fatalf("expected meta.nextPageToken=tok-2, got %#v", out.Meta)
		}
		if len(out.Results) != 1 || out.Results[0]["name"] != "notebooks/n1" {
			t.Fatalf("expected 1 notebook in results, got %#v", out.Results)
		}

		// Verify --compact and --select keep meta.nextPageToken intact.
		compacted := compactFields(got, map[string]bool{"displayName": true, "name": true})
		var compactOut struct {
			Meta    map[string]any   `json:"meta"`
			Results []map[string]any `json:"results"`
		}
		if err := json.Unmarshal(compacted, &compactOut); err != nil {
			t.Fatalf("unmarshal compacted output: %v", err)
		}
		if compactOut.Meta["nextPageToken"] != "tok-2" || len(compactOut.Results) != 1 {
			t.Fatalf("expected compact output to preserve nextPageToken and results, got %s", string(compacted))
		}

		selected, selErr := filterFieldsChecked(got, "name")
		if selErr != nil {
			t.Fatalf("filterFieldsChecked: %v", selErr)
		}
		var selectOut struct {
			Meta    map[string]any   `json:"meta"`
			Results []map[string]any `json:"results"`
		}
		if err := json.Unmarshal(selected, &selectOut); err != nil {
			t.Fatalf("unmarshal selected output: %v", err)
		}
		if selectOut.Meta["nextPageToken"] != "tok-2" || len(selectOut.Results) != 1 || selectOut.Results[0]["name"] != "notebooks/n1" {
			t.Fatalf("expected select output to preserve nextPageToken and selected field, got %s", string(selected))
		}

		// Verify table/csv item extraction still sees the array.
		itemsRaw := collectionItemsForOutput(got, "/v1/notebooks")
		var items []map[string]any
		if err := json.Unmarshal(itemsRaw, &items); err != nil || len(items) != 1 {
			t.Fatalf("expected collectionItemsForOutput to return 1 item array, got %s (err=%v)", string(itemsRaw), err)
		}
	})

	t.Run("paginated list preserves nextPageToken on omitted array", func(t *testing.T) {
		got, err := paginatedGetWithResponsePath(
			context.Background(),
			stubResponsePathClient{body: json.RawMessage(`{"nextPageToken":"tok-2"}`)},
			"/v1/notebooks",
			nil,
			nil,
			false,
			"pageToken",
			"page_token",
			"pageSize",
			0,
			"nextPageToken",
			"",
			"notebooks",
		)
		if err != nil {
			t.Fatalf("expected nextPageToken-only envelope to succeed, got %v", err)
		}
		var out struct {
			Meta    map[string]any   `json:"meta"`
			Results []map[string]any `json:"results"`
		}
		if err := json.Unmarshal(got, &out); err != nil {
			t.Fatalf("unmarshal envelope: %v", err)
		}
		if out.Meta["nextPageToken"] != "tok-2" || len(out.Results) != 0 {
			t.Fatalf("expected empty results with nextPageToken=tok-2, got %s", string(got))
		}
	})

	t.Run("paginated list rejects unexpected non-empty envelope", func(t *testing.T) {
		wrapped := responsePathPaginatedClient{
			client:       stubResponsePathClient{body: json.RawMessage(`{"unexpected":true}`)},
			responsePath: "notebooks",
		}
		if _, err := wrapped.GetWithHeaders(context.Background(), "/v1/notebooks", nil, nil); err == nil {
			t.Fatal("expected error for unexpected non-empty envelope without response_path")
		}
	})

	t.Run("sync treats empty object as empty page", func(t *testing.T) {
		raw := json.RawMessage(`{}`)
		if !isEmptyPageResponse(raw, "notebooks") {
			t.Fatal("expected {} to be treated as an empty page for notebooks")
		}
		items, nextCursor, hasMore := extractPageItemsWithPagination(raw, "pageToken", "nextPageToken", "notebooks")
		if len(items) != 0 || nextCursor != "" || hasMore {
			t.Fatalf("expected 0 items and no cursor, got items=%d next=%q hasMore=%v", len(items), nextCursor, hasMore)
		}
	})

	t.Run("sync strips AIP resource prefix from dependent parent key", func(t *testing.T) {
		got := dependentParentKeyValue("notebooks", "name", "notebooks/550e8400-e29b-41d4-a716-446655440000")
		if got != "550e8400-e29b-41d4-a716-446655440000" {
			t.Fatalf("expected stripped notebook ID, got %q", got)
		}
	})
}
