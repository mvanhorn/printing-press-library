// Copyright 2026 ElizabethcStone and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/marketing/pinclicks/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/marketing/pinclicks/internal/cliutil/testenv"
	"github.com/mvanhorn/printing-press-library/library/marketing/pinclicks/internal/config"
	"github.com/mvanhorn/printing-press-library/library/marketing/pinclicks/internal/store"
)

func TestStoreScopeStableAcrossSessionRefreshAndMigratesLegacyDB(t *testing.T) {
	testenv.Isolate(t)
	setLegacyDBClaimSuppressed(false)
	t.Cleanup(func() {
		setDefaultDBScopeIdentity("", "", "")
		setLegacyDBClaimSuppressed(false)
	})

	cookie1 := "remember_web_59ba36addc2b2f9401580f014c7f58ea4e30989d=rem-user-1; pinclicks_session=sess-1; XSRF-TOKEN=xsrf-1"
	cookie2 := "remember_web_59ba36addc2b2f9401580f014c7f58ea4e30989d=rem-user-1; pinclicks_session=sess-2; XSRF-TOKEN=xsrf-2"
	cookieOther := "remember_web_59ba36addc2b2f9401580f014c7f58ea4e30989d=rem-user-2; pinclicks_session=sess-3; XSRF-TOKEN=xsrf-3"

	cfg1 := &config.Config{BaseURL: "https://app.pinclicks.com", AccessToken: cookie1}
	cfg2 := &config.Config{BaseURL: "https://app.pinclicks.com", AccessToken: cookie2}
	cfgOther := &config.Config{BaseURL: "https://app.pinclicks.com", AccessToken: cookieOther}

	scope1 := cfg1.StoreScopeCredential()
	scope2 := cfg2.StoreScopeCredential()
	if scope1 == "" || scope1 != scope2 {
		t.Fatalf("expected identical stable scope across session refresh, got %q vs %q", scope1, scope2)
	}
	if scopeOther := cfgOther.StoreScopeCredential(); scopeOther == scope1 {
		t.Fatalf("different user remember cookie must not share scope %q", scope1)
	}

	// Simulate an existing legacy cookie-scoped DB created before StoreScopeIdentity existed.
	dataDir, err := cliutil.DataDir()
	if err != nil {
		t.Fatalf("DataDir: %v", err)
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	legacyHash := hashDefaultDBScope(cfg1.StoreScopeLegacyCredential())
	legacyDB := filepath.Join(dataDir, "data-"+legacyHash+".db")
	s, err := store.OpenWithContext(context.Background(), legacyDB)
	if err != nil {
		t.Fatalf("open legacy db: %v", err)
	}
	vol := int64(42000)
	if err := s.SaveKeywordMetrics(context.Background(), store.KeywordMetric{
		Keyword:      "self care",
		SearchVolume: &vol,
		CapturedAt:   time.Now().UTC().Truncate(time.Second),
	}); err != nil {
		t.Fatalf("SaveKeywordMetrics: %v", err)
	}
	_ = s.Close()

	// Refreshing session cookies adopts the legacy DB into the stable path.
	adoptPinclicksStoreScope(cfg2, cfg1.StoreScopeLegacyCredential())
	stablePath := defaultDBPath("pinclicks-pp-cli")
	if stablePath == legacyDB {
		t.Fatalf("expected stable DB path different from legacy %s", legacyDB)
	}
	migrated, err := store.OpenWithContext(context.Background(), stablePath)
	if err != nil {
		t.Fatalf("open migrated db: %v", err)
	}
	defer migrated.Close()
	m, ok, err := migrated.LatestKeywordMetric(context.Background(), "self care")
	if err != nil || !ok || m.SearchVolume == nil || *m.SearchVolume != 42000 {
		t.Fatalf("expected migrated keyword metric 42000, got ok=%v m=%+v err=%v", ok, m, err)
	}

	// Pinning a verified account identity keeps the same scope even if remember_web rotates.
	pinPinclicksAccountScope("id:12345", cookie2)
	cookieRotatedRemember := "remember_web_59ba36addc2b2f9401580f014c7f58ea4e30989d=rem-user-1-new; pinclicks_session=sess-4; XSRF-TOKEN=xsrf-4"
	pinPinclicksAccountScope("id:12345", cookieRotatedRemember)
	cfgRotated := &config.Config{BaseURL: "https://app.pinclicks.com", AccessToken: cookieRotatedRemember}
	if got := cfgRotated.StoreScopeCredential(); got != scope1 {
		t.Fatalf("expected rotated remember cookie for same verified user to keep scope %q, got %q", scope1, got)
	}
	// A different verified account stays isolated.
	pinPinclicksAccountScope("id:99999", cookieOther)
	if got := cfgOther.StoreScopeCredential(); got == scope1 {
		t.Fatalf("different verified account must not reuse scope %q", scope1)
	}
}

func TestKeywordsOpportunityAutoFallbackUsesStaleMetric(t *testing.T) {
	testenv.Isolate(t)
	t.Cleanup(func() { setDefaultDBScopeIdentity("", "", "") })

	// Seed a stale metric and stale top pins (older than --max-age 1m).
	dbPath := defaultDBPath("pinclicks-pp-cli")
	s, err := store.OpenWithContext(context.Background(), dbPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	oldAt := time.Now().UTC().Add(-2 * time.Hour).Truncate(time.Second)
	vol := int64(10000)
	if err := s.SaveKeywordMetrics(context.Background(), store.KeywordMetric{
		Keyword:      "self care",
		SearchVolume: &vol,
		CapturedAt:   oldAt,
	}); err != nil {
		t.Fatalf("SaveKeywordMetrics: %v", err)
	}
	pinsJSON := json.RawMessage(`[{"id":"p1","total_saves":99,"pin_score":50},{"id":"p2","total_saves":99,"pin_score":60}]`)
	if err := s.SaveTopPins(context.Background(), "self care", pinsJSON, oldAt); err != nil {
		t.Fatalf("SaveTopPins: %v", err)
	}
	_ = s.Close()

	// Closed test server simulates offline network failure.
	dead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	deadURL := dead.URL
	dead.Close()
	t.Setenv("PINCLICKS_BASE_URL", deadURL)

	cmd := RootCmd()
	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs([]string{"keywords", "opportunity", "self care", "--data-source", "auto", "--max-age", "1m", "--json"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("keywords opportunity --data-source auto failed: %v\nstdout=%s\nstderr=%s", err, stdout.String(), stderr.String())
	}
	var resp struct {
		Keywords []struct {
			Keyword          string   `json:"keyword"`
			SearchVolume     *int64   `json:"search_volume"`
			OpportunityScore *float64 `json:"opportunity_score"`
		} `json:"keywords"`
		FetchFailures []any `json:"fetch_failures"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal stdout: %v\n%s", err, stdout.String())
	}
	if len(resp.Keywords) != 1 || resp.Keywords[0].SearchVolume == nil || *resp.Keywords[0].SearchVolume != 10000 {
		t.Fatalf("expected fallback search_volume 10000, got %+v", resp.Keywords)
	}
	if resp.Keywords[0].OpportunityScore == nil || *resp.Keywords[0].OpportunityScore <= 0 {
		t.Fatalf("expected positive opportunity_score from stale fallback, got %+v", resp.Keywords[0])
	}
	if len(resp.FetchFailures) != 0 {
		t.Fatalf("expected no fetch_failures when auto fallback succeeded, got %+v", resp.FetchFailures)
	}
	if !strings.Contains(stderr.String(), "warning:") {
		t.Fatalf("expected warning on stderr during stale fallback, got %q", stderr.String())
	}

	// Live mode must stay strict and fail when offline.
	liveCmd := RootCmd()
	var liveOut, liveErr bytes.Buffer
	liveCmd.SetOut(&liveOut)
	liveCmd.SetErr(&liveErr)
	liveCmd.SetArgs([]string{"keywords", "opportunity", "self care", "--data-source", "live", "--agent"})
	if err := liveCmd.Execute(); err == nil {
		t.Fatalf("expected --data-source live to fail offline, got stdout=%s", liveOut.String())
	}
}

func TestAccountsSearchQueryDoesNotPolluteFollowedLocalCache(t *testing.T) {
	testenv.Isolate(t)
	t.Cleanup(func() { setDefaultDBScopeIdentity("", "", "") })

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if q := r.URL.Query().Get("search"); q != "" {
			_, _ = w.Write([]byte(`{"rows":[{"username":"unfollowed_user","followers":500}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"rows":[{"username":"followed_user","followers":1200}]}`))
	}))
	defer srv.Close()
	t.Setenv("PINCLICKS_BASE_URL", srv.URL)

	// 1. Search an unfollowed account — must not pollute local followed-accounts cache.
	qCmd := RootCmd()
	var qOut, qErr bytes.Buffer
	qCmd.SetOut(&qOut)
	qCmd.SetErr(&qErr)
	qCmd.SetArgs([]string{"accounts", "search", "--query", "unfollowed_user", "--agent"})
	if err := qCmd.Execute(); err != nil {
		t.Fatalf("accounts search --query failed: %v\n%s", err, qErr.String())
	}
	if !strings.Contains(qOut.String(), "unfollowed_user") {
		t.Fatalf("expected unfollowed_user in query output, got %s", qOut.String())
	}

	// 2. Local no-query read before any followed-accounts sync must not return unfollowed_user.
	localBefore := RootCmd()
	var lbOut, lbErr bytes.Buffer
	localBefore.SetOut(&lbOut)
	localBefore.SetErr(&lbErr)
	localBefore.SetArgs([]string{"accounts", "search", "--data-source", "local", "--agent"})
	if err := localBefore.Execute(); err == nil {
		t.Fatalf("expected no local followed accounts yet, got stdout=%s", lbOut.String())
	}

	// 3. No-query live read caches followed accounts only.
	fCmd := RootCmd()
	var fOut, fErr bytes.Buffer
	fCmd.SetOut(&fOut)
	fCmd.SetErr(&fErr)
	fCmd.SetArgs([]string{"accounts", "search", "--agent"})
	if err := fCmd.Execute(); err != nil {
		t.Fatalf("accounts search (followed) failed: %v\n%s", err, fErr.String())
	}

	// 4. Local no-query read returns only followed_user, never unfollowed_user.
	localAfter := RootCmd()
	var laOut, laErr bytes.Buffer
	localAfter.SetOut(&laOut)
	localAfter.SetErr(&laErr)
	localAfter.SetArgs([]string{"accounts", "search", "--data-source", "local", "--agent"})
	if err := localAfter.Execute(); err != nil {
		t.Fatalf("accounts search --data-source local failed: %v\n%s", err, laErr.String())
	}
	if !strings.Contains(laOut.String(), "followed_user") || strings.Contains(laOut.String(), "unfollowed_user") {
		t.Fatalf("expected only followed_user in local output, got %s", laOut.String())
	}
}

func TestPinsPromotedDryRunEmitsDryRunEnvelope(t *testing.T) {
	testenv.Isolate(t)

	hit := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hit = true
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	t.Setenv("PINCLICKS_BASE_URL", srv.URL)

	cmd := RootCmd()
	var out, errBuf bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errBuf)
	cmd.SetArgs([]string{"pins", "self care", "--dry-run", "--agent"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("pins --dry-run --agent failed: %v\nstdout=%s\nstderr=%s", err, out.String(), errBuf.String())
	}
	if hit {
		t.Fatal("pins --dry-run must not send an HTTP request")
	}
	var env map[string]any
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatalf("unmarshal dry-run output: %v\n%s", err, out.String())
	}
	if env["dry_run"] != true || env["success"] != true {
		t.Fatalf("expected dry_run=true and success=true envelope, got %s", out.String())
	}
}

func TestCapLiveDataSourceKeepsLiveModeStrict(t *testing.T) {
	if ds, err := capLiveDataSource("auto", 10, 10); err != nil || ds != "local" {
		t.Fatalf("auto at cap = %q, %v; want local fallback", ds, err)
	}
	if _, err := capLiveDataSource("live", 10, 10); err == nil {
		t.Fatalf("live at cap must skip instead of reading saved data")
	}
	if ds, err := capLiveDataSource("live", 3, 10); err != nil || ds != "live" {
		t.Fatalf("live under cap = %q, %v; want live", ds, err)
	}
	if ds, err := capLiveDataSource("local", 99, 10); err != nil || ds != "local" {
		t.Fatalf("local = %q, %v; want local", ds, err)
	}
}
