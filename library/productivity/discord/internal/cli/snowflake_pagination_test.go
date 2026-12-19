package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"testing"
)

// fakeSnowflakeAPI serves ids 1..total, `limit` at a time, honouring Discord's
// before/after semantics. Pages come back newest-first, like channel messages,
// so the pager cannot rely on element order. Without a cursor the first page
// is the newest one (messages) or, with oldestFirst, starts at id 1 (members,
// bans). wrap shapes each item.
type fakeSnowflakeAPI struct {
	total        int
	oldestFirst  bool
	ignoreCursor bool
	wrap         func(id int) map[string]any
	calls        []map[string]string
}

func (f *fakeSnowflakeAPI) GetWithHeaders(_ context.Context, _ string, params map[string]string, _ map[string]string) (json.RawMessage, error) {
	copied := map[string]string{}
	for k, v := range params {
		copied[k] = v
	}
	f.calls = append(f.calls, copied)

	limit, _ := strconv.Atoi(params["limit"])
	if limit <= 0 {
		limit = 50
	}
	var ids []int
	switch {
	case f.ignoreCursor:
		for id := 1; id <= f.total && len(ids) < limit; id++ {
			ids = append(ids, id)
		}
	case params["before"] != "":
		before, _ := strconv.Atoi(params["before"])
		for id := before - 1; id >= 1 && len(ids) < limit; id-- {
			ids = append(ids, id)
		}
	case params["after"] != "":
		after, _ := strconv.Atoi(params["after"])
		for id := after + 1; id <= f.total && len(ids) < limit; id++ {
			ids = append(ids, id)
		}
		// Reverse to newest-first.
		for i, j := 0, len(ids)-1; i < j; i, j = i+1, j-1 {
			ids[i], ids[j] = ids[j], ids[i]
		}
	case f.oldestFirst:
		for id := 1; id <= f.total && len(ids) < limit; id++ {
			ids = append(ids, id)
		}
	default:
		for id := f.total; id >= 1 && len(ids) < limit; id-- {
			ids = append(ids, id)
		}
	}
	items := make([]map[string]any, 0, len(ids))
	for _, id := range ids {
		items = append(items, f.wrap(id))
	}
	return json.Marshal(items)
}

func messageItem(id int) map[string]any { return map[string]any{"id": strconv.Itoa(id)} }

func memberItem(id int) map[string]any {
	return map[string]any{"nick": nil, "user": map[string]any{"id": strconv.Itoa(id)}}
}

func decodeIDs(t *testing.T, data json.RawMessage, idPath string) map[string]bool {
	t.Helper()
	var items []map[string]json.RawMessage
	if err := json.Unmarshal(data, &items); err != nil {
		t.Fatalf("decode result: %v", err)
	}
	got := map[string]bool{}
	for _, item := range items {
		raw, ok := rawAtPath(item, idPath)
		if !ok {
			t.Fatalf("item without %s: %v", idPath, item)
		}
		var id string
		_ = json.Unmarshal(raw, &id)
		if got[id] {
			t.Fatalf("duplicate id %s", id)
		}
		got[id] = true
	}
	return got
}

func TestSnowflakePaginationWalksMessagesBackwardFromNewest(t *testing.T) {
	api := &fakeSnowflakeAPI{total: 250, wrap: messageItem}
	data, err := paginatedGet(context.Background(), api, "/channels/1/messages", map[string]string{"limit": ""}, nil, true, "before", paginationTypeSnowflake, "limit", 100, "id", "")
	if err != nil {
		t.Fatalf("paginatedGet: %v", err)
	}
	if got := decodeIDs(t, data, "id"); len(got) != 250 {
		t.Fatalf("got %d messages, want 250", len(got))
	}
	if len(api.calls) != 3 {
		t.Fatalf("got %d requests, want 3", len(api.calls))
	}
	if api.calls[1]["before"] != "151" || api.calls[2]["before"] != "51" {
		t.Fatalf("before cursors = %q, %q; want 151, 51", api.calls[1]["before"], api.calls[2]["before"])
	}
}

func TestSnowflakePaginationHonoursExplicitAfter(t *testing.T) {
	api := &fakeSnowflakeAPI{total: 250, wrap: messageItem}
	data, err := paginatedGet(context.Background(), api, "/channels/1/messages", map[string]string{"after": "20"}, nil, true, "before", paginationTypeSnowflake, "limit", 100, "id", "")
	if err != nil {
		t.Fatalf("paginatedGet: %v", err)
	}
	if got := decodeIDs(t, data, "id"); len(got) != 230 || got["20"] || !got["21"] || !got["250"] {
		t.Fatalf("got %d messages, want ids 21..250", len(got))
	}
	for i, call := range api.calls {
		if call["before"] != "" {
			t.Fatalf("request %d sent before=%q while paging forward", i, call["before"])
		}
	}
	if api.calls[1]["after"] != "120" {
		t.Fatalf("second after cursor = %q, want 120", api.calls[1]["after"])
	}
}

func TestSnowflakePaginationReadsNestedUserIDs(t *testing.T) {
	api := &fakeSnowflakeAPI{total: 1500, oldestFirst: true, wrap: memberItem}
	data, err := paginatedGet(context.Background(), api, "/guilds/1/members", map[string]string{"limit": "1000"}, nil, true, "after", paginationTypeSnowflake, "limit", 100, "user.id", "")
	if err != nil {
		t.Fatalf("paginatedGet: %v", err)
	}
	if got := decodeIDs(t, data, "user.id"); len(got) != 1500 {
		t.Fatalf("got %d members, want 1500", len(got))
	}
	if len(api.calls) != 2 || api.calls[1]["after"] != "1000" {
		t.Fatalf("calls = %v, want a second page after=1000", api.calls)
	}
}

func TestSnowflakePaginationSinglePageWithoutAll(t *testing.T) {
	api := &fakeSnowflakeAPI{total: 250, wrap: messageItem}
	data, err := paginatedGet(context.Background(), api, "/channels/1/messages", map[string]string{"limit": "100"}, nil, false, "before", paginationTypeSnowflake, "limit", 100, "id", "")
	if err != nil {
		t.Fatalf("paginatedGet: %v", err)
	}
	if got := decodeIDs(t, data, "id"); len(got) != 100 || len(api.calls) != 1 {
		t.Fatalf("got %d items in %d requests, want 100 in 1", len(got), len(api.calls))
	}
}

func TestSnowflakeEdgeSkipsItemsWithoutIDs(t *testing.T) {
	items := []json.RawMessage{
		json.RawMessage(`{"id":"900"}`),
		json.RawMessage(`{"other":true}`),
		json.RawMessage(fmt.Sprintf(`{"id":"%d"}`, uint64(1)<<62)),
	}
	if got, ok := snowflakeEdge(items, "id", true); !ok || got != strconv.FormatUint(uint64(1)<<62, 10) {
		t.Fatalf("max edge = %q, %v", got, ok)
	}
	if got, ok := snowflakeEdge(items, "id", false); !ok || got != "900" {
		t.Fatalf("min edge = %q, %v", got, ok)
	}
	if _, ok := snowflakeEdge(items[1:2], "id", true); ok {
		t.Fatal("expected no edge when no item has an id")
	}
}

func eventUserIDOnlyItem(id int) map[string]any {
	return map[string]any{"guild_scheduled_event_id": "7", "user_id": strconv.Itoa(id)}
}

func TestSnowflakePaginationSeedsForwardWalksFromZero(t *testing.T) {
	// Scheduled event users may start from the newest ids without a cursor,
	// and may omit the nested user object.
	api := &fakeSnowflakeAPI{total: 250, wrap: eventUserIDOnlyItem}
	data, err := paginatedGet(context.Background(), api, "/guilds/1/scheduled-events/7/users", map[string]string{}, nil, true, "after", paginationTypeSnowflake, "limit", 100, "user.id|user_id", "")
	if err != nil {
		t.Fatalf("paginatedGet: %v", err)
	}
	if got := decodeIDs(t, data, "user_id"); len(got) != 250 {
		t.Fatalf("got %d users, want 250", len(got))
	}
	if api.calls[0]["after"] != "0" {
		t.Fatalf("first request after = %q, want 0", api.calls[0]["after"])
	}
}

func TestSnowflakePaginationKeepsExplicitZeroCursor(t *testing.T) {
	api := &fakeSnowflakeAPI{total: 150, wrap: messageItem}
	data, err := paginatedGet(context.Background(), api, "/channels/1/messages", map[string]string{"after": "0"}, nil, true, "before", paginationTypeSnowflake, "limit", 100, "id", "")
	if err != nil {
		t.Fatalf("paginatedGet: %v", err)
	}
	if got := decodeIDs(t, data, "id"); len(got) != 150 {
		t.Fatalf("got %d messages, want 150", len(got))
	}
	if api.calls[0]["after"] != "0" || api.calls[0]["before"] != "" {
		t.Fatalf("first request = %v, want after=0 and no before", api.calls[0])
	}
}

func TestSnowflakePaginationRejectsAroundWithAll(t *testing.T) {
	api := &fakeSnowflakeAPI{total: 10, wrap: messageItem}
	_, err := paginatedGet(context.Background(), api, "/channels/1/messages", map[string]string{"around": "5"}, nil, true, "before", paginationTypeSnowflake, "limit", 100, "id", "")
	if err == nil {
		t.Fatal("expected --around with --all to fail")
	}
	if len(api.calls) != 0 {
		t.Fatalf("made %d requests before rejecting --around", len(api.calls))
	}
}

func TestSnowflakePaginationDropsStalledPage(t *testing.T) {
	api := &fakeSnowflakeAPI{total: 300, oldestFirst: true, ignoreCursor: true, wrap: messageItem}
	data, err := paginatedGet(context.Background(), api, "/users/@me/guilds", map[string]string{}, nil, true, "after", paginationTypeSnowflake, "limit", 100, "id", "")
	if err != nil {
		t.Fatalf("paginatedGet: %v", err)
	}
	if got := decodeIDs(t, data, "id"); len(got) != 100 {
		t.Fatalf("got %d guilds, want the first 100 only", len(got))
	}
	if len(api.calls) != 2 {
		t.Fatalf("got %d requests, want 2", len(api.calls))
	}
}

// dryRunSnowflakeAPI answers like client.Client in dry-run mode: every GET
// returns the dry-run sentinel instead of hitting the API.
type dryRunSnowflakeAPI struct{ calls []map[string]string }

func (d *dryRunSnowflakeAPI) IsDryRun() bool { return true }

func (d *dryRunSnowflakeAPI) GetWithHeaders(_ context.Context, _ string, params map[string]string, _ map[string]string) (json.RawMessage, error) {
	copied := map[string]string{}
	for k, v := range params {
		copied[k] = v
	}
	d.calls = append(d.calls, copied)
	return json.RawMessage(`{"dry_run":true}`), nil
}

func TestSnowflakeDryRunPreviewsFirstRequestOfAll(t *testing.T) {
	api := &dryRunSnowflakeAPI{}
	if _, err := paginatedGet(context.Background(), api, "/guilds/1/scheduled-events/7/users", map[string]string{}, nil, true, "after", paginationTypeSnowflake, "limit", 100, "user.id|user_id", ""); err != nil {
		t.Fatalf("paginatedGet: %v", err)
	}
	if len(api.calls) != 1 || api.calls[0]["after"] != "0" || api.calls[0]["limit"] != "100" {
		t.Fatalf("dry-run calls = %v, want one request with after=0 limit=100", api.calls)
	}
	if _, err := paginatedGet(context.Background(), &dryRunSnowflakeAPI{}, "/channels/1/messages", map[string]string{"around": "5"}, nil, true, "before", paginationTypeSnowflake, "limit", 100, "id", ""); err == nil {
		t.Fatal("dry run accepted --around with --all")
	}
}
