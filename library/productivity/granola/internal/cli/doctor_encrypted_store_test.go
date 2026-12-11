// Copyright 2026 Damien Stevens and contributors. Licensed under Apache-2.0.

package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/productivity/granola/internal/granola"
	"github.com/mvanhorn/printing-press-library/library/productivity/granola/internal/store"
)

func TestDoctorUsesLiveMigratedSchemeProbeWithoutSyncState(t *testing.T) {
	support := t.TempDir()
	t.Setenv("GRANOLA_SUPPORT_DIR", support)
	t.Setenv("GRANOLA_SYNC_STATE_PATH", filepath.Join(t.TempDir(), "missing-state.json"))
	t.Setenv("GRANOLA_API_KEY", "")
	if err := os.WriteFile(filepath.Join(support, "cache-v6.json.enc"), []byte("synthetic"), 0o600); err != nil {
		t.Fatal(err)
	}
	report := map[string]any{}
	collectEncryptedStoreReport(report)
	got, _ := report["encrypted_store"].(string)
	if !strings.HasPrefix(got, "DEGRADED") {
		t.Fatalf("encrypted_store = %q, want DEGRADED", got)
	}
	hint, _ := report["encrypted_store_hint"].(string)
	if strings.Contains(hint, "Keychain prompt") || strings.Contains(hint, "Always Allow") {
		t.Fatalf("stale Keychain remediation leaked into migrated scheme hint: %q", hint)
	}
}

func TestDoctorHonorsRecoveredKeyOverrideWithoutSyncState(t *testing.T) {
	support := t.TempDir()
	t.Setenv("GRANOLA_SUPPORT_DIR", support)
	t.Setenv("GRANOLA_SYNC_STATE_PATH", filepath.Join(t.TempDir(), "missing-state.json"))
	t.Setenv("GRANOLA_SAFESTORAGE_KEY_OVERRIDE", "recovered-key-material")
	if err := os.WriteFile(filepath.Join(support, "cache-v6.json.enc"), []byte("synthetic"), 0o600); err != nil {
		t.Fatal(err)
	}

	report := map[string]any{}
	collectEncryptedStoreReport(report)
	got, _ := report["encrypted_store"].(string)
	if strings.HasPrefix(got, "DEGRADED") {
		t.Fatalf("encrypted_store = %q, recovered key override must remain a supported cache path", got)
	}
	if !strings.Contains(got, "recovered key override") {
		t.Fatalf("encrypted_store = %q, want recovered key override guidance", got)
	}
	hint, _ := report["encrypted_store_hint"].(string)
	if strings.Contains(hint, "Keychain prompt") || strings.Contains(hint, "Always Allow") {
		t.Fatalf("Keychain remediation leaked into recovered-key hint: %q", hint)
	}
}

func TestUpdateSyncStatePreservesPriorTimestampsAcrossFailures(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "sync_state.json")
	t.Setenv("GRANOLA_SYNC_STATE_PATH", statePath)

	prevAPI := time.Date(2026, 12, 11, 18, 0, 0, 0, time.UTC)
	prevCatalog := time.Date(2026, 12, 11, 17, 30, 0, 0, time.UTC)
	if err := granola.WriteSyncState(granola.SyncState{
		LastSyncAt:        prevAPI,
		LastCatalogSyncAt: prevCatalog,
		LastAPISyncAt:     prevAPI,
		LastAPISyncStatus: granola.APISyncStatusOK,
		LastTokenSource:   "cli_session",
	}); err != nil {
		t.Fatalf("seed sync state: %v", err)
	}

	recordSyncDecryptStatus(os.ErrPermission)
	recordAPISyncFailure(context.DeadlineExceeded)

	got, err := granola.ReadSyncState()
	if err != nil {
		t.Fatalf("ReadSyncState: %v", err)
	}
	if !got.LastAPISyncAt.Equal(prevAPI) {
		t.Errorf("LastAPISyncAt clobbered: got %v want %v", got.LastAPISyncAt, prevAPI)
	}
	if !got.LastCatalogSyncAt.Equal(prevCatalog) {
		t.Errorf("LastCatalogSyncAt clobbered: got %v want %v", got.LastCatalogSyncAt, prevCatalog)
	}
	if got.LastAPISyncStatus != granola.APISyncStatusFailed {
		t.Errorf("LastAPISyncStatus = %q, want failed", got.LastAPISyncStatus)
	}
	if !strings.Contains(got.LastAPISyncError, "deadline exceeded") {
		t.Errorf("LastAPISyncError = %q, want deadline exceeded", got.LastAPISyncError)
	}
}

func TestDoctorMigratedStoreSurfacesAPISyncStatus(t *testing.T) {
	support := t.TempDir()
	statePath := filepath.Join(t.TempDir(), "sync_state.json")
	t.Setenv("GRANOLA_SUPPORT_DIR", support)
	t.Setenv("GRANOLA_SYNC_STATE_PATH", statePath)
	t.Setenv("GRANOLA_API_KEY", "")
	if err := os.WriteFile(filepath.Join(support, "cache-v6.json.enc"), []byte("synthetic"), 0o600); err != nil {
		t.Fatal(err)
	}

	lastAPI := time.Now().UTC().Add(-5 * time.Minute).Truncate(time.Second)
	if err := granola.WriteSyncState(granola.SyncState{
		LastSyncAt:            lastAPI,
		LastDecryptStatus:     granola.DecryptStatusFailed,
		LastDecryptErrorClass: "scheme_migrated",
		LastAPISyncAt:         lastAPI,
		LastAPISyncStatus:     granola.APISyncStatusOK,
		LastTokenSource:       "cli_session",
		LastDocumentsFetched:  7,
	}); err != nil {
		t.Fatal(err)
	}

	report := map[string]any{}
	collectEncryptedStoreReport(report)
	if report["encrypted_store_api_sync_status"] != granola.APISyncStatusOK {
		t.Fatalf("encrypted_store_api_sync_status = %v, want ok", report["encrypted_store_api_sync_status"])
	}
	if report["encrypted_store_last_api_sync"] != lastAPI.Format(time.RFC3339) {
		t.Fatalf("encrypted_store_last_api_sync = %v, want %v", report["encrypted_store_last_api_sync"], lastAPI.Format(time.RFC3339))
	}
}

func TestDoctorCacheReportTreatsActiveDomainSyncAsFreshWithoutAPIKey(t *testing.T) {
	tmpHome := t.TempDir()
	xdg := filepath.Join(tmpHome, ".local", "share")
	t.Setenv("HOME", tmpHome)
	t.Setenv("XDG_DATA_HOME", xdg)
	t.Setenv("GRANOLA_SYNC_STATE_PATH", filepath.Join(xdg, "granola-pp-cli", "sync_state.json"))
	t.Setenv("GRANOLA_API_KEY", "")

	dbPath := defaultDBPath("granola-pp-cli")
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	s, err := store.OpenWithContext(ctx, dbPath)
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	if err := granola.EnsureSchema(ctx, s.DB()); err != nil {
		t.Fatalf("EnsureSchema: %v", err)
	}
	// Seed ancient 3331h-old public-API sync_state rows alongside a fresh
	// granola_sync_meta.last_success_at written by CLI-session sync.
	ancient := time.Now().UTC().Add(-3331 * time.Hour)
	for _, rtype := range []string{"folders", "notes", "notes:auto_refresh_detail"} {
		if err := s.SaveSyncState(rtype, "", 5); err != nil {
			t.Fatalf("seed sync_state %s: %v", rtype, err)
		}
		if _, err := s.DB().ExecContext(ctx,
			`UPDATE sync_state SET last_synced_at = ? WHERE resource_type = ?`,
			ancient, rtype); err != nil {
			t.Fatalf("backdate sync_state %s: %v", rtype, err)
		}
	}
	freshAt := time.Now().UTC().Add(-10 * time.Minute)
	if _, err := s.DB().ExecContext(ctx,
		`INSERT INTO granola_sync_meta(key, value) VALUES ('last_success_at', ?)`,
		freshAt.Format(time.RFC3339Nano)); err != nil {
		t.Fatalf("seed granola_sync_meta: %v", err)
	}
	s.Close()

	if err := granola.WriteSyncState(granola.SyncState{
		LastSyncAt:            freshAt,
		LastDecryptStatus:     granola.DecryptStatusFailed,
		LastDecryptErrorClass: "scheme_migrated",
		LastAPISyncAt:         freshAt,
		LastAPISyncStatus:     granola.APISyncStatusOK,
		LastTokenSource:       "cli_session",
	}); err != nil {
		t.Fatal(err)
	}

	// Without GRANOLA_API_KEY: active domain sync is fresh; legacy sync_state rows are inactive.
	rep := collectCacheReportWithOptions(ctx, "", false)
	if rep["status"] != "fresh" {
		t.Fatalf("status = %v, want fresh (report=%#v)", rep["status"], rep)
	}
	if _, hasInactive := rep["inactive_public_api_resources"]; !hasInactive {
		t.Fatalf("expected inactive_public_api_resources in report: %#v", rep)
	}

	// With GRANOLA_API_KEY configured: stale sync_state rows must still report stale.
	repWithKey := collectCacheReportWithOptions(ctx, "", true)
	if repWithKey["status"] != "stale" {
		t.Fatalf("status with public API key = %v, want stale", repWithKey["status"])
	}

	// If sync_state.json records an API sync failure, doctor must NOT mask it as fresh.
	recordAPISyncFailure(context.DeadlineExceeded)
	repFailed := collectCacheReportWithOptions(ctx, "", false)
	if repFailed["status"] != "stale" {
		t.Fatalf("status after API sync failure = %v, want stale (report=%#v)", repFailed["status"], repFailed)
	}
}

func TestRecentCatalogAttemptExistsIgnoresDocumentOnlyAPISync(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "sync_state.json")
	t.Setenv("GRANOLA_SYNC_STATE_PATH", statePath)

	// Frequent document syncs advance LastAPISyncAt, but catalog has never run
	// (or last ran > 1h ago): must NOT throttle catalog refresh.
	now := time.Now().UTC()
	if err := granola.WriteSyncState(granola.SyncState{
		LastSyncAt:           now,
		LastAPISyncAt:        now,
		LastAPISyncStatus:    granola.APISyncStatusOK,
		LastCatalogAttemptAt: now.Add(-2 * time.Hour),
		LastCatalogSyncAt:    now.Add(-2 * time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	if recentCatalogAttemptExists(time.Hour) {
		t.Fatal("recentCatalogAttemptExists must ignore recent LastAPISyncAt when catalog is >1h old")
	}

	// Once a catalog attempt runs, auto-refresh throttles within TTL.
	if err := granola.WriteSyncState(granola.SyncState{
		LastSyncAt:           now,
		LastAPISyncAt:        now,
		LastCatalogAttemptAt: now.Add(-5 * time.Minute),
	}); err != nil {
		t.Fatal(err)
	}
	if !recentCatalogAttemptExists(time.Hour) {
		t.Fatal("recentCatalogAttemptExists should throttle when LastCatalogAttemptAt is within TTL")
	}
}

func TestBackfillDocumentsFromStorePreservesSavedMeetingTimes(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("XDG_DATA_HOME", filepath.Join(tmpHome, ".local", "share"))

	ctx := context.Background()
	s, err := openGranolaStore(ctx)
	if err != nil {
		t.Fatalf("openGranolaStore: %v", err)
	}
	if _, err := s.DB().ExecContext(ctx, `INSERT INTO meetings(
		id, title, created_at, updated_at, started_at, ended_at, calendar_event_id, row_source
	) VALUES ('m-cal', 'Cal Meeting', '2026-12-10T20:00:00Z', '2026-12-10T21:00:00Z', '2026-12-10T18:00:00Z', '2026-12-10T18:30:00Z', 'cal-123', 'cache')`); err != nil {
		t.Fatalf("seed meeting: %v", err)
	}
	s.Close()

	c := &granola.Cache{}
	if err := backfillDocumentsFromStore(c); err != nil {
		t.Fatalf("backfillDocumentsFromStore: %v", err)
	}
	doc, ok := c.Documents["m-cal"]
	if !ok {
		t.Fatal("missing backfilled doc m-cal")
	}
	gotStart, gotEnd := granola.MeetingTimeWindow(&doc, nil)
	if gotStart != "2026-12-10T18:00:00Z" || gotEnd != "2026-12-10T18:30:00Z" {
		t.Fatalf("backfilled meeting times = (%q, %q), want (2026-12-10T18:00:00Z, 2026-12-10T18:30:00Z)", gotStart, gotEnd)
	}
	if doc.GoogleCalendarEvent == nil || doc.GoogleCalendarEvent.ID != "cal-123" {
		t.Fatalf("backfilled calendar_event_id lost: %+v", doc.GoogleCalendarEvent)
	}
}
