package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/marketing/pinclicks/internal/client"
	"github.com/mvanhorn/printing-press-library/library/marketing/pinclicks/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/marketing/pinclicks/internal/livewire"
	"github.com/mvanhorn/printing-press-library/library/marketing/pinclicks/internal/store"
	"github.com/spf13/cobra"
)

func decodeMap(raw json.RawMessage) map[string]any {
	m := map[string]any{}
	_ = json.Unmarshal(raw, &m)
	return m
}
func nestedMap(m map[string]any, key string) map[string]any {
	v, _ := m[key].(map[string]any)
	if v == nil {
		return map[string]any{}
	}
	return v
}
func maps(v any) []map[string]any {
	a, _ := v.([]any)
	out := []map[string]any{}
	for _, x := range a {
		if m, ok := x.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}
func fetchTopPins(ctx context.Context, c *client.Client, keyword string, resolve bool) ([]map[string]any, map[string]any, error) {
	raw, err := c.Get(ctx, "/pins", map[string]string{"search": keyword})
	if err != nil {
		return nil, nil, err
	}
	root := decodeMap(raw)
	data := nestedMap(root, "data")
	pins := maps(data["pins"])
	metrics := nestedMap(data, "metrics")
	for n := 0; resolve && n < 3 && pinsNeedResolve(pins); n++ {
		raw, err = c.LivewireCall(ctx, "/pins", map[string]string{"search": keyword}, nil, []livewire.Call{{Method: "refreshPinData", Params: []any{}}})
		if err != nil {
			return nil, nil, err
		}
		data = nestedMap(decodeMap(raw), "data")
		pins = maps(data["pins"])
		if m := nestedMap(data, "metrics"); len(m) > 0 {
			metrics = m
		}
	}
	return pins, metrics, nil
}
func pinsNeedResolve(pins []map[string]any) bool {
	for _, p := range pins {
		if s, _ := p["resolve_status"].(string); s == "loading" || s == "unresolved" {
			return true
		}
	}
	return false
}
func fetchKeywordMetric(ctx context.Context, c *client.Client, keyword string) (store.KeywordMetric, []map[string]any, error) {
	raw, e := c.Get(ctx, "/keyword-explorer", map[string]string{"search": keyword})
	if e != nil {
		return store.KeywordMetric{}, nil, e
	}
	d := nestedMap(decodeMap(raw), "data")
	m := nestedMap(d, "metrics")
	out := store.KeywordMetric{Keyword: keyword}
	out.InterestID = idString(m["interest_id"])
	out.SearchVolume = number(m["search_volume"])
	out.FollowerCount = number(m["follower_count"])
	return out, maps(decodeMap(raw)["rows"]), nil
}
func idString(v any) string {
	switch n := v.(type) {
	case string:
		return n
	case float64:
		return strconv.FormatFloat(n, 'f', -1, 64)
	case json.Number:
		return n.String()
	case nil:
		return ""
	}
	return ""
}
func number(v any) *int64 {
	switch n := v.(type) {
	case float64:
		i := int64(n)
		return &i
	case int64:
		return &n
	case json.Number:
		i, err := n.Int64()
		if err == nil {
			return &i
		}
	}
	return nil
}
func fetchRankings(ctx context.Context, c *client.Client) ([]map[string]any, error) {
	r, e := c.LivewireCall(ctx, "/rankings", nil, map[string]any{"data.tables.default.records_per_page": "all"}, nil)
	if e != nil {
		return nil, e
	}
	return maps(decodeMap(r)["rows"]), nil
}
func fetchSearches(ctx context.Context, c *client.Client) ([]map[string]any, error) {
	r, e := c.LivewireCall(ctx, "/searches", nil, map[string]any{"data.tables.default.records_per_page": "all"}, nil)
	if e != nil {
		return nil, e
	}
	return maps(decodeMap(r)["rows"]), nil
}
func fetchAccount(ctx context.Context, c *client.Client, username string) (map[string]any, error) {
	// Account pages load in stages (loadEntryViewAccount, then refreshPerformance); follow them.
	r, e := c.LivewireFollowInits(ctx, "/accounts/"+url.PathEscape(username), nil)
	if e != nil {
		return nil, e
	}
	d := nestedMap(decodeMap(r), "data")
	a := nestedMap(d, "account")
	if a["id"] == nil && a["username"] == nil {
		return nil, notFoundErr(fmt.Errorf("pinterest account %q not found in PinClicks", username))
	}
	p := nestedMap(d, "performance")
	out := map[string]any{"username": username, "full_name": a["full_name"], "following": d["following"], "performance": map[string]any{}}
	for _, k := range []string{"keywords", "first", "top", "ranking", "newTop25", "lostTop25", "improved", "declined"} {
		out["performance"].(map[string]any)[k] = p[k]
	}
	return out, nil
}
func captureBestEffort(cmd *cobra.Command, flags *rootFlags, save func(*store.Store) error) {
	// Honor PINCLICKS_NO_LOCAL_DATA: never write snapshots when the operator opted out.
	if flags.dryRun || cliutil.IsVerifyEnv() || localDataDisabled() {
		return
	}
	db, e := store.OpenWithContext(cmd.Context(), defaultDBPath("pinclicks-pp-cli"))
	if e == nil {
		defer db.Close()
		e = save(db)
	}
	if e != nil {
		fmt.Fprintf(cmd.ErrOrStderr(), "warning: snapshot capture failed: %v\n", e)
	}
}
func loadOrFetchTopPins(cmd *cobra.Command, flags *rootFlags, c *client.Client, keyword string, refresh bool, dataSource string) ([]map[string]any, time.Time, string, error) {
	ctx := cmd.Context()
	var stored []map[string]any
	var storedAt time.Time
	haveStored := false
	if dataSource != "live" {
		var localErr error
		if db, e := openStoreForRead(ctx, "pinclicks-pp-cli"); e == nil && db != nil {
			defer db.Close()
			raw, at, found, e := db.LatestTopPins(ctx, keyword)
			switch {
			case e != nil:
				localErr = e
			case found:
				if e = json.Unmarshal(raw, &stored); e != nil {
					localErr = e
				} else {
					storedAt, haveStored = at, true
				}
			}
		} else if e != nil {
			localErr = e
		}
		if localErr != nil {
			// local mode must report a broken store; auto mode treats it as no fallback and goes live.
			if dataSource == "local" {
				return nil, time.Time{}, "", localErr
			}
			fmt.Fprintf(cmd.ErrOrStderr(), "warning: could not read saved top pins (%v); fetching live\n", localErr)
			stored, haveStored = nil, false
		}
	}
	stale := haveStored && flags.maxAge > 0 && time.Since(storedAt) > flags.maxAge
	if dataSource == "local" {
		if !haveStored {
			return []map[string]any{}, time.Time{}, "local", nil
		}
		if stale {
			fmt.Fprintf(cmd.ErrOrStderr(), "note: top pins for %q captured %s ago\n", keyword, time.Since(storedAt).Round(time.Second))
		}
		return stored, storedAt, "local", nil
	}
	if haveStored && !refresh && !stale {
		return stored, storedAt, "local", nil
	}
	if c == nil {
		var e error
		if c, e = flags.newClient(); e != nil {
			if haveStored {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %v; using top pins for %q captured %s ago\n", e, keyword, time.Since(storedAt).Round(time.Second))
				return stored, storedAt, "local", nil
			}
			return nil, time.Time{}, "", e
		}
	}
	pins, metrics, e := fetchTopPins(ctx, c, keyword, true)
	if e != nil {
		// auto mode: an existing local answer beats a failed live read.
		if haveStored && dataSource != "live" {
			fmt.Fprintf(cmd.ErrOrStderr(), "warning: live top pins fetch failed (%v); using top pins for %q captured %s ago\n", e, keyword, time.Since(storedAt).Round(time.Second))
			return stored, storedAt, "local", nil
		}
		return nil, time.Time{}, "", e
	}
	at := time.Now().UTC().Truncate(time.Second)
	b, _ := json.Marshal(pins)
	captureBestEffort(cmd, flags, func(s *store.Store) error {
		if !pinsNeedResolve(pins) {
			if e := s.SaveTopPins(ctx, keyword, b, at); e != nil {
				return e
			}
		}
		if len(metrics) == 0 {
			return nil
		}
		return s.SaveKeywordMetrics(ctx, store.KeywordMetric{Keyword: keyword, InterestID: idString(metrics["interest_id"]), SearchVolume: number(metrics["search_volume"]), FollowerCount: number(metrics["follower_count"]), CapturedAt: at})
	})
	return pins, at, "live", nil
}

func perItemCtx(parent context.Context, flags *rootFlags) (context.Context, context.CancelFunc) {
	if flags != nil && flags.timeout > 0 {
		return context.WithTimeout(parent, flags.timeout)
	}
	return context.WithCancel(parent)
}

// fetchPinStats runs Pin Stats for up to 50 pin URLs. PinClicks answers a
// first lookup of an unseen pin with a stub (no title, no annotations) while it
// fetches the pin, so stub records are re-requested up to twice.
func fetchPinStats(ctx context.Context, c *client.Client, urls []string) ([]map[string]any, error) {
	var pins []map[string]any
	for attempt := 0; attempt < 3; attempt++ {
		r, err := c.LivewireCall(ctx, "/stats", nil, map[string]any{"search": strings.Join(urls, "\n")}, nil)
		if err != nil {
			return nil, err
		}
		pins = maps(nestedMap(decodeMap(r), "data")["pins"])
		if !hasStubPin(pins) || attempt == 2 {
			break
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	return pins, nil
}

func hasStubPin(pins []map[string]any) bool {
	for _, p := range pins {
		if p["title"] == nil && len(annotationStrings(p["visual_annotation"])) == 0 && p["saves"] == nil {
			return true
		}
	}
	return false
}

// mergeLiveSnapshot adds a live result as the newest snapshot when it is not
// already stored, so history commands use current data even when the save was
// skipped (PINCLICKS_NO_LOCAL_DATA) or failed.
func mergeLiveSnapshot(snaps []store.ResourceSnapshot, kind, key string, live json.RawMessage, at time.Time) []store.ResourceSnapshot {
	if len(live) == 0 {
		return snaps
	}
	for _, s := range snaps {
		if s.CapturedAt.Equal(at) {
			return snaps
		}
	}
	return append(snaps, store.ResourceSnapshot{Kind: kind, Key: key, CapturedAt: at, Data: live})
}

// liveCapReachedErr reports a keyword that was skipped because --max-live was
// already spent.
func liveCapReachedErr(capLive int) error {
	return fmt.Errorf("skipped: --max-live %d reached", capLive)
}

// capLiveDataSource picks the data source for the next keyword once live
// fetches are counted against --max-live. Auto mode falls back to saved data
// when the cap is reached; explicit live mode skips the keyword instead of
// quietly answering from saved snapshots.
func capLiveDataSource(dataSource string, live, capLive int) (string, error) {
	if dataSource == "local" || live < capLive {
		return dataSource, nil
	}
	if dataSource == "live" {
		return "", liveCapReachedErr(capLive)
	}
	return "local", nil
}
