// Copyright 2026 github-actionsbot and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/cliutil/testenv"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/store"
)

func TestQueueAddCreatesAssignsAndRejects(t *testing.T) {
	testenv.Isolate(t)
	path := filepath.Join(t.TempDir(), "shots.json")

	if _, _, err := runFlowCLIA(t, "queue", "add", "--file", path, "--kind", "video", "--model", "veo_3_1_fast", "--duration", "8", "--prompt", "Harbor at dawn", "--project", dlProjectA, "--json"); err != nil {
		t.Fatalf("add: %v", err)
	}
	cmd := RootCmd()
	cmd.SetArgs([]string{"queue", "add", path, "--stdin", "--json"})
	cmd.SetIn(strings.NewReader(`{"kind":"image","model":"imagen_4","count":4,"prompt":"Mug on linen"}` + "\n\n" + `{"id":"shot-x","kind":"video","model":"veo","duration_s":4,"prompt":"Rain"}` + "\n"))
	cmd.SetOut(&strings.Builder{})
	cmd.SetErr(&strings.Builder{})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("add --stdin: %v", err)
	}
	q, err := loadQueueFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, it := range q.Items {
		ids = append(ids, it.ID+":"+it.Status)
	}
	if strings.Join(ids, ",") != "item-001:pending,item-002:pending,shot-x:pending" {
		t.Fatalf("items = %v", ids)
	}
	if q.ProjectID != dlProjectA || q.Revision != 2 || q.Items[1].Count != 4 || q.Items[0].DurationSec != 8 {
		t.Fatalf("queue = %+v", q)
	}

	for name, args := range map[string][]string{
		"duplicate id": {"queue", "add", path, "--kind", "video", "--model", "veo", "--prompt", "x", "--id", "shot-x"},
		"empty prompt": {"queue", "add", path, "--kind", "video", "--model", "veo", "--prompt", "   "},
		"bad kind":     {"queue", "add", path, "--kind", "audio", "--model", "veo", "--prompt", "x"},
		"other proj":   {"queue", "add", path, "--kind", "video", "--model", "veo", "--prompt", "x", "--project", dlProjectB},
	} {
		if _, _, err := runFlowCLIA(t, args...); ExitCode(err) != 2 {
			t.Fatalf("%s: exit %d (%v), want 2", name, ExitCode(err), err)
		}
	}
	// A bad stdin line adds nothing, not even the good lines before it.
	cmd = RootCmd()
	cmd.SetArgs([]string{"queue", "add", path, "--stdin"})
	cmd.SetIn(strings.NewReader(`{"kind":"image","model":"m","prompt":"ok"}` + "\n" + `{"kind":"image","model":"m","prompt":""}` + "\n"))
	cmd.SetOut(&strings.Builder{})
	cmd.SetErr(&strings.Builder{})
	if err := cmd.Execute(); ExitCode(err) != 2 {
		t.Fatalf("bad stdin line: exit %d (%v), want 2", ExitCode(err), err)
	}
	if q2, _ := loadQueueFile(path); len(q2.Items) != 3 || q2.Revision != 2 {
		t.Fatalf("rejected input changed the file: %d items rev %d", len(q2.Items), q2.Revision)
	}
}

func TestQueueAddDryRunWritesNothing(t *testing.T) {
	testenv.Isolate(t)
	path := filepath.Join(t.TempDir(), "shots.json")
	out, _, err := runFlowCLIA(t, "queue", "add", path, "--kind", "image", "--model", "imagen_4", "--prompt", "would add", "--dry-run", "--json")
	if err != nil {
		t.Fatalf("dry-run: %v", err)
	}
	var v queueAddView
	if err := json.Unmarshal([]byte(out), &v); err != nil || !v.DryRun || len(v.Added) != 1 || v.Added[0].ID != "item-001" {
		t.Fatalf("dry-run output: %v %s", err, out)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("dry-run created the queue file")
	}
}

func writeHandoffTestQueue(t *testing.T, project string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "shots.json")
	q := &QueueFile{ProjectID: project, Items: []QueueItem{
		{ID: "item-001", Kind: "video", Model: "veo", DurationSec: 8, Count: 1, Prompt: "first", Status: QueuePending},
		{ID: "item-002", Kind: "image", Model: "imagen_4", Count: 4, Prompt: "second", Status: QueueProduced},
		{ID: "item-003", Kind: "image", Model: "imagen_4", Count: 1, Prompt: "third", Status: QueuePending},
	}}
	if err := saveQueueFile(path, q); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestQueueHandoffMarksAndRecords(t *testing.T) {
	testenv.Isolate(t)
	path := writeHandoffTestQueue(t, dlProjectA)

	// Dry run: plan only.
	out, _, err := runFlowCLIA(t, "queue", "handoff", path, "--dry-run", "--json")
	if err != nil {
		t.Fatalf("dry-run: %v", err)
	}
	var v handoffView
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if !v.DryRun || v.Submits != 2 || v.Items[0].ID != "item-001" || v.Items[1].ID != "item-003" || v.MarkedHandedOff != 0 {
		t.Fatalf("dry-run plan = %+v", v)
	}
	if v.URL != "https://flow.google.com/project/"+dlProjectA {
		t.Fatalf("url = %s", v.URL)
	}
	if !strings.Contains(v.Pacing.Note, "8 submits in 120 s") || v.Pacing.MinGapSeconds != 15 {
		t.Fatalf("pacing = %+v", v.Pacing)
	}
	if q, _ := loadQueueFile(path); q.Items[0].Status != QueuePending || q.Revision != 1 {
		t.Fatalf("dry-run changed the queue")
	}

	// Real run on one item.
	out, _, err = runFlowCLIA(t, "queue", "handoff", "--file", path, "--items", "item-003", "--json")
	if err != nil {
		t.Fatalf("handoff: %v", err)
	}
	if err := json.Unmarshal([]byte(out), &v); err != nil || v.MarkedHandedOff != 1 || v.Opened {
		t.Fatalf("handoff output: %v %s", err, out)
	}
	q, _ := loadQueueFile(path)
	if q.Items[2].Status != QueueHandedOff || q.Items[2].HandedOffAt == "" || q.Items[0].Status != QueuePending {
		t.Fatalf("statuses after handoff: %+v", q.Items)
	}
	s, err := store.OpenReadOnly(defaultDBPath("flow-pp-cli"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var rows []map[string]any
	_ = s.ListScan(handoffEventType, func(id string, data json.RawMessage) bool {
		var m map[string]any
		_ = json.Unmarshal(data, &m)
		if !strings.HasSuffix(id, "|item-003") {
			t.Errorf("event id %q does not end in |item-003", id)
		}
		rows = append(rows, m)
		return true
	})
	if len(rows) != 1 || rows[0]["item_id"] != "item-003" || rows[0]["project_id"] != dlProjectA || rows[0]["kind"] != "image" || rows[0]["count"].(float64) != 1 || rows[0]["at"] == "" {
		t.Fatalf("handoff_events = %+v", rows)
	}

	// Produced items and unknown ids are refused.
	for _, items := range []string{"item-002", "nope"} {
		if _, _, err := runFlowCLIA(t, "queue", "handoff", path, "--items", items); ExitCode(err) != 2 {
			t.Fatalf("--items %s: exit %d, want 2", items, ExitCode(err))
		}
	}
}

func TestQueueHandoffOpenRefusedUnderHarness(t *testing.T) {
	testenv.Isolate(t)
	t.Setenv("PRINTING_PRESS_DOGFOOD", "1")
	path := writeHandoffTestQueue(t, "")
	out, _, err := runFlowCLIA(t, "queue", "handoff", path, "--open", "--json")
	if err != nil {
		t.Fatalf("refusal must exit 0: %v", err)
	}
	if !strings.Contains(out, `"refused":true`) {
		t.Fatalf("no refusal: %s", out)
	}
	if q, _ := loadQueueFile(path); q.Items[0].Status != QueuePending {
		t.Fatalf("refused handoff still marked items")
	}
}

func TestQueueHandoffNoProjectAndNothingPending(t *testing.T) {
	testenv.Isolate(t)
	path := writeHandoffTestQueue(t, "")
	_, _, _ = runFlowCLIA(t, "queue", "handoff", path, "--json")
	out, _, err := runFlowCLIA(t, "queue", "handoff", path, "--json")
	if err != nil {
		t.Fatal(err)
	}
	var v handoffView
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatal(err)
	}
	if v.URL != "https://flow.google.com/" || v.Submits != 0 || len(v.Items) != 0 || !strings.Contains(v.Note, "nothing pending") {
		t.Fatalf("second handoff = %+v", v)
	}
	if _, _, err := runFlowCLIA(t, "queue", "handoff", filepath.Join(t.TempDir(), "missing.json")); ExitCode(err) != 2 {
		t.Fatalf("missing file: exit %d, want 2", ExitCode(err))
	}
}

func TestHandoffPacingImageCap(t *testing.T) {
	q := &QueueFile{}
	for i := 0; i < 10; i++ {
		q.Items = append(q.Items, QueueItem{ID: "i", Kind: "image", Count: 10, Status: QueuePending})
	}
	idx, _ := selectHandoffItems(q, nil)
	_, p := handoffPlan(q, idx)
	if p.ImageOutputs != 100 || !strings.Contains(p.Note, "split them across days") || p.MinMinutes != 3 {
		t.Fatalf("pacing = %+v", p)
	}
}
