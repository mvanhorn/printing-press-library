// Copyright 2026 GargantuaX and contributors. Licensed under Apache-2.0. See LICENSE.
// cli-printing-press: novel-scaffold-test

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/ai/yir/internal/cliutil/testenv"
	"github.com/mvanhorn/printing-press-library/library/ai/yir/internal/store"
)

// TestNovelLedgerHelpWires smoke-tests that the ledger command
// resolves at runtime and renders useful --help output.
func TestNovelLedgerHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"ledger", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("ledger --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "ledger"} {
		if !strings.Contains(help, want) {
			t.Fatalf("ledger --help missing %q in output:\n%s", want, help)
		}
	}
}

func TestYirRecordJobMergesAndLedgerReads(t *testing.T) {
	testenv.Isolate(t)
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "ledger.db")
	now := time.Now().Unix()
	queued := json.RawMessage(`{"id":"job_new","object":"job","status":"queued","model":"prodia/flux-fast-schnell","error":null,"created_at":` + itoa(now) + `}`)
	if err := yirRecordJobErr(ctx, dbPath, queued, map[string]any{"quoted_amount": "0.003", "created_by": "run"}); err != nil {
		t.Fatal(err)
	}
	done := json.RawMessage(`{"id":"job_new","object":"job","status":"succeeded","model":"prodia/flux-fast-schnell","final_provider":"prodia","error":null,"created_at":` + itoa(now) + `,"billing":{"status":"settled","total_charged_by_yir":"0.003"}}`)
	if err := yirRecordJobErr(ctx, dbPath, done, map[string]any{"saved_files": []string{"/tmp/job_new-1.png"}}); err != nil {
		t.Fatal(err)
	}
	old := json.RawMessage(`{"id":"job_old","object":"job","status":"failed","model":"openai/gpt-image-2","error":{"code":"X","message":"m","retryable":false},"created_at":` + itoa(now-10*86400) + `}`)
	if err := yirRecordJobErr(ctx, dbPath, old, nil); err != nil {
		t.Fatal(err)
	}
	db, err := store.OpenReadOnlyContext(ctx, dbPath)
	if err != nil {
		t.Fatal(err)
	}
	raw := make([]json.RawMessage, 0)
	if err := db.ListScan(yirJobResource, func(_ string, data json.RawMessage) bool {
		raw = append(raw, append(json.RawMessage(nil), data...))
		return true
	}); err != nil {
		t.Fatal(err)
	}
	db.Close()

	all := yirLedgerRows(raw, 0, "", "", 0)
	if len(all) != 2 || all[0].JobID != "job_new" || all[1].JobID != "job_old" {
		t.Fatalf("want newest first [job_new job_old], got %+v", all)
	}
	got := all[0]
	if got.Status != "succeeded" || got.QuotedAmount != "0.003" || got.ChargedAmount != "0.003" || got.FinalProvider != "prodia" || len(got.SavedFiles) != 1 {
		t.Fatalf("merged row lost fields: %+v", got)
	}
	recent := yirLedgerRows(raw, now-86400, "", "", 0)
	if len(recent) != 1 || recent[0].JobID != "job_new" {
		t.Fatalf("--since filter: got %+v", recent)
	}
	if rows := yirLedgerRows(raw, 0, "failed", "", 0); len(rows) != 1 || rows[0].JobID != "job_old" {
		t.Fatalf("--status filter: got %+v", rows)
	}
	if rows := yirLedgerRows(raw, 0, "", "no/such-model", 0); len(rows) != 0 {
		t.Fatalf("--model filter should match nothing, got %+v", rows)
	}
	if rows := yirLedgerRows(raw, 0, "", "", 1); len(rows) != 1 {
		t.Fatalf("--limit 1: got %d rows", len(rows))
	}
}

func TestYirLedgerRowsEmpty(t *testing.T) {
	rows := yirLedgerRows(nil, 0, "", "", 50)
	if rows == nil || len(rows) != 0 {
		t.Fatalf("want empty non-nil rows, got %#v", rows)
	}
	b, _ := json.Marshal(rows)
	if string(b) != "[]" {
		t.Fatalf("empty ledger marshals as %s, want []", b)
	}
}

func itoa(n int64) string {
	b, _ := json.Marshal(n)
	return strings.TrimSpace(string(b))
}

func TestYirRecordJobHonoursNoLocalData(t *testing.T) {
	testenv.Isolate(t)
	t.Setenv("PRINTING_PRESS_VERIFY", "")
	t.Setenv(noLocalDataEnvVar, "1")
	yirRecordJob(context.Background(), json.RawMessage(`{"id":"123","status":"queued","model":"m"}`), nil, nil)
	if _, err := os.Stat(defaultDBPath("yir-pp-cli")); !os.IsNotExist(err) {
		t.Fatalf("YIR_NO_LOCAL_DATA=1 must not create the local store; stat err = %v", err)
	}
}
