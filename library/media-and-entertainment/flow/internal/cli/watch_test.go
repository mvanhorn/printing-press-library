// Copyright 2026 github-actionsbot and contributors. Licensed under Apache-2.0. See LICENSE.
// cli-printing-press: novel-scaffold-test
// Novel command scaffold tests. Keep the wiring smoke test and add behavior cases as needed.

package cli

import (
	"time"

	"bytes"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/flowrpc"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/cliutil/testenv"
)

// TestNovelWatchHelpWires smoke-tests that the watch command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelWatchHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"watch", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("watch --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "watch"} {
		if !strings.Contains(help, want) {
			t.Fatalf("watch --help missing %q in output:\n%s", want, help)
		}
	}
}

const (
	wfDone    = "aaaaaaaa-1111-4111-8111-111111111111"
	wfGone    = "bbbbbbbb-2222-4222-8222-222222222222"
	wfStuck   = "cccccccc-3333-4333-8333-333333333333"
	wfFinal   = "dddddddd-4444-4444-8444-444444444444"
	wfProject = "4f6c2d1e-8a3b-4c5d-9e7f-1a2b3c4d5e6f"
)

func watchFake(t *testing.T) *fakeFlow {
	return newFakeFlow(t, func(rpcid string, in map[string]any) (int, any) {
		if rpcid != "as29s" {
			return 404, map[string]any{}
		}
		switch in["workflow_id"] {
		case wfDone:
			return 200, flowrpc.Media{ID: wfDone, WorkflowID: wfDone, Kind: "video", Status: "done", StatusCode: 3}
		case wfStuck:
			return 200, flowrpc.Media{ID: wfStuck, WorkflowID: wfStuck, Kind: "video", Status: "running", StatusCode: 2}
		}
		return 404, map[string]any{"error": map[string]any{"code": 5, "status": "NOT_FOUND"}}
	})
}

func TestWatchReportsTransitionsUntilTerminal(t *testing.T) {
	testenv.Isolate(t)
	s := seedStore(t)
	now := time.Now().UTC()
	seedMedia(t, s,
		flowrpc.Media{ID: wfDone, WorkflowID: wfDone, ProjectID: wfProject, Kind: "video", Status: "running", Prompt: "lighthouse", CreatedAt: now.Add(-3 * time.Minute).Format(time.RFC3339)},
		flowrpc.Media{ID: wfGone, WorkflowID: wfGone, ProjectID: wfProject, Kind: "video", Status: "submitted", Prompt: "harbour", CreatedAt: now.Add(-2 * time.Minute).Format(time.RFC3339)},
		flowrpc.Media{ID: wfFinal, WorkflowID: wfFinal, ProjectID: wfProject, Kind: "video", Status: "done", Prompt: "already done", CreatedAt: now.Add(-time.Hour).Format(time.RFC3339)},
	)
	s.Close()
	fake := watchFake(t)
	out, _, err := runCLI(t, "watch", "--agent", "--interval", "2s")
	if err != nil {
		t.Fatalf("watch: %v\n%s", err, out)
	}
	var r watchReport
	decodeResults(t, out, &r)
	if r.Ended != "all_terminal" || r.Rounds != 1 || r.InFlightStart != 2 || r.Done != 1 || r.Failed != 1 {
		t.Fatalf("report = %+v", r)
	}
	if len(r.Transitions) != 2 || r.Transitions[0].To != "done" || r.Transitions[1].To != "missing" {
		t.Fatalf("transitions = %+v", r.Transitions)
	}
	if fake.count("as29s") != 2 {
		t.Fatalf("polled %d times, want 2 (the done record is not in flight)", fake.count("as29s"))
	}
}

func TestWatchFlagsStaleAndCurtailsUnderDogfood(t *testing.T) {
	testenv.Isolate(t)
	t.Setenv("PRINTING_PRESS_DOGFOOD", "1")
	s := seedStore(t)
	seedMedia(t, s, flowrpc.Media{ID: wfStuck, WorkflowID: wfStuck, ProjectID: wfProject, Kind: "video", Status: "running", Prompt: "stuck at 99%", CreatedAt: time.Now().UTC().Add(-2 * time.Hour).Format(time.RFC3339)})
	s.Close()
	watchFake(t)
	out, _, err := runCLI(t, "watch", "--json", "--stale", "30m")
	if err != nil {
		t.Fatal(err)
	}
	var r watchReport
	decodeResults(t, out, &r)
	if r.Rounds != 1 || r.StillInFlight != 1 || r.Stale != 1 || !r.Items[0].Stale || r.Ended != "one_round_under_dogfood" {
		t.Fatalf("report = %+v", r)
	}
	// --project that matches nothing: empty, exit 0.
	out, _, err = runCLI(t, "watch", "--json", "--project", "00000000-0000-4000-8000-000000000000")
	if err != nil {
		t.Fatal(err)
	}
	decodeResults(t, out, &r)
	if r.InFlightStart != 0 || len(r.Items) != 0 || r.Ended != "nothing_in_flight" || r.Note == "" {
		t.Fatalf("empty watch = %+v", r)
	}
}

func TestWatchNothingInFlightWithoutStore(t *testing.T) {
	testenv.Isolate(t)
	fake := watchFake(t)
	out, stderr, err := runCLI(t, "watch", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var r watchReport
	decodeResults(t, out, &r)
	if r.Ended != "nothing_in_flight" || r.Items == nil || len(r.Items) != 0 || fake.count("as29s") != 0 || !strings.Contains(stderr, "no local history") {
		t.Fatalf("report = %+v stderr=%q", r, stderr)
	}
	if _, _, err := runCLI(t, "watch", "--stale", "soon"); ExitCode(err) != 2 {
		t.Fatalf("bad --stale exit = %d", ExitCode(err))
	}
}
