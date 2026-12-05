// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

//go:build !windows

package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

// TestBatchSignalHelperProcess is the child side of
// TestBatchCtrlCPrintsReport: it runs the real Execute entry point.
func TestBatchSignalHelperProcess(t *testing.T) {
	if os.Getenv("NOMINATIM_SIGNAL_HELPER") != "1" {
		t.Skip("helper process only")
	}
	if ready := os.Getenv("NOMINATIM_SIGNAL_READY_FILE"); ready != "" {
		_ = os.WriteFile(ready, []byte("ready\n"), 0o600)
	}
	os.Args = append([]string{"nominatim-pp-cli"}, strings.Split(os.Getenv("NOMINATIM_SIGNAL_ARGS"), "\x1f")...)
	err := Execute()
	os.Exit(ExitCode(err))
}

// Ctrl-C during batch cancels the run through Execute's signal context, so
// the process still prints a report with the remaining rows as not_run.
func TestBatchCtrlCPrintsReport(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1) > 1 {
			select {
			case <-r.Context().Done():
			case <-time.After(10 * time.Second):
			}
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"place_id":1,"osm_type":"way","osm_id":5,"lat":"48.8","lon":"2.3","place_rank":30,"importance":0.9,"display_name":"Somewhere"}]`))
	}))
	defer srv.Close()

	home := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^TestBatchSignalHelperProcess$")
	cmd.Env = append(os.Environ(),
		"NOMINATIM_SIGNAL_HELPER=1",
		"NOMINATIM_SIGNAL_ARGS="+strings.Join([]string{"batch", "--addresses", "one|two|three", "--json", "--no-cache"}, "\x1f"),
		"NOMINATIM_BASE_URL="+srv.URL,
		"HOME="+home, "XDG_CONFIG_HOME="+home, "XDG_CACHE_HOME="+home, "XDG_DATA_HOME="+home, "XDG_STATE_HOME="+home,
	)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for hits.Load() < 2 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if hits.Load() < 2 {
		_ = cmd.Process.Kill()
		t.Fatalf("second row never started; stderr:\n%s", stderr.String())
	}
	_ = cmd.Process.Signal(syscall.SIGINT)
	err := cmd.Wait()
	if ee, ok := err.(*exec.ExitError); !ok || ee.ExitCode() != 5 {
		t.Fatalf("exit = %v, want 5; stderr:\n%s", err, stderr.String())
	}
	var view batchView
	if jerr := json.Unmarshal(stdout.Bytes(), &view); jerr != nil {
		t.Fatalf("no report after Ctrl-C: %v\nstdout:\n%s\nstderr:\n%s", jerr, stdout.String(), stderr.String())
	}
	if view.Total != 3 || view.Matched != 1 || view.NotRun != 1 {
		t.Fatalf("report = %+v", view)
	}
}

// First SIGINT/SIGTERM while waiting on an open stdin pipe must exit promptly
// via Execute's cancelled context instead of hanging until EOF or a second signal.
func TestStdinCommandsExitOnFirstSignal(t *testing.T) {
	cases := []struct {
		name string
		args []string
		sig  syscall.Signal
	}{
		{name: "batch-stdin-sigint", args: []string{"batch", "--file", "-", "--json"}, sig: syscall.SIGINT},
		{name: "feedback-stdin-sigterm", args: []string{"feedback", "--stdin"}, sig: syscall.SIGTERM},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			readyFile := filepath.Join(home, "ready")
			pr, pw, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			defer pw.Close()
			defer pr.Close()

			cmd := exec.Command(os.Args[0], "-test.run=^TestBatchSignalHelperProcess$")
			cmd.Stdin = pr
			cmd.Env = append(os.Environ(),
				"NOMINATIM_SIGNAL_HELPER=1",
				"NOMINATIM_SIGNAL_READY_FILE="+readyFile,
				"NOMINATIM_SIGNAL_ARGS="+strings.Join(tc.args, "\x1f"),
				"HOME="+home, "XDG_CONFIG_HOME="+home, "XDG_CACHE_HOME="+home, "XDG_DATA_HOME="+home, "XDG_STATE_HOME="+home,
			)
			var stdout, stderr bytes.Buffer
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}

			deadline := time.Now().Add(10 * time.Second)
			for time.Now().Before(deadline) {
				if _, statErr := os.Stat(readyFile); statErr == nil {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			if _, statErr := os.Stat(readyFile); statErr != nil {
				_ = cmd.Process.Kill()
				t.Fatalf("helper process never became ready; stderr:\n%s", stderr.String())
			}
			// Give Execute() a brief moment to register signal.NotifyContext
			// and block inside the stdin read.
			time.Sleep(150 * time.Millisecond)

			if err := cmd.Process.Signal(tc.sig); err != nil {
				_ = cmd.Process.Kill()
				t.Fatalf("sending %v: %v", tc.sig, err)
			}

			done := make(chan error, 1)
			go func() {
				done <- cmd.Wait()
			}()

			select {
			case err := <-done:
				ee, ok := err.(*exec.ExitError)
				if !ok {
					t.Fatalf("exit = %v, want non-zero exit 1; stderr:\n%s", err, stderr.String())
				}
				if ws, ok := ee.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
					t.Fatalf("process was killed by signal %v instead of exiting via Execute context cancellation", ws.Signal())
				}
				if ee.ExitCode() != 1 {
					t.Fatalf("exit code = %d, want 1; stderr:\n%s", ee.ExitCode(), stderr.String())
				}
			case <-time.After(3 * time.Second):
				_ = cmd.Process.Kill()
				t.Fatalf("%s hung after first %v while stdin pipe remained open; stderr:\n%s", tc.name, tc.sig, stderr.String())
			}
		})
	}
}
