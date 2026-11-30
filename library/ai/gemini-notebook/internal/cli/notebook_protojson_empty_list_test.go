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

	t.Run("paginated list preserves nextPageToken on omitted array", func(t *testing.T) {
		wrapped := responsePathPaginatedClient{
			client:       stubResponsePathClient{body: json.RawMessage(`{"nextPageToken":"tok-2"}`)},
			responsePath: "notebooks",
		}
		got, err := wrapped.GetWithHeaders(context.Background(), "/v1/notebooks", nil, nil)
		if err != nil {
			t.Fatalf("expected nextPageToken-only envelope to succeed, got %v", err)
		}
		var parsed map[string]json.RawMessage
		if err := json.Unmarshal(got, &parsed); err != nil {
			t.Fatalf("unmarshal wrapped envelope: %v", err)
		}
		if string(parsed["notebooks"]) != "[]" {
			t.Fatalf("expected notebooks=[], got %s", string(parsed["notebooks"]))
		}
		if string(parsed["nextPageToken"]) != `"tok-2"` {
			t.Fatalf("expected nextPageToken preserved, got %s", string(parsed["nextPageToken"]))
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
