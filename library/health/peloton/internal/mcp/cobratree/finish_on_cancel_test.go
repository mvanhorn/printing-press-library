// Copyright 2026 Felix Banuchi and contributors. Licensed under Apache-2.0. See LICENSE.

package cobratree

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	mcplib "github.com/mark3labs/mcp-go/mcp"
	"github.com/spf13/cobra"
)

// The helper stands in for a write in progress: it signals that it has started,
// handles an interrupt, and records that it got to the end.
const finishHelper = `package main

import (
	"os"
	"os/signal"
	"time"
)

func main() {
	c := make(chan os.Signal, 1)
	signal.Notify(c, os.Interrupt)
	_ = os.WriteFile(os.Args[1]+".started", nil, 0o600)
	select {
	case <-c:
	case <-time.After(10 * time.Second):
	}
	time.Sleep(100 * time.Millisecond)
	_ = os.WriteFile(os.Args[1]+".finished", nil, 0o600)
}
`

func TestCanceledRequestLetsAnnotatedCommandFinish(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows cannot interrupt a child process")
	}
	dir := t.TempDir()
	src, bin := filepath.Join(dir, "main.go"), filepath.Join(dir, "helper")
	if err := os.WriteFile(src, []byte(finishHelper), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("go", "build", "-o", bin, src).CombinedOutput(); err != nil {
		t.Fatalf("build helper: %v\n%s", err, out)
	}
	exists := func(path string) bool { _, err := os.Stat(path); return err == nil }

	for _, annotated := range []bool{true, false} {
		cmd := &cobra.Command{Use: "write"}
		if annotated {
			cmd.Annotations = map[string]string{FinishOnCancelAnnotation: "true"}
		}
		mark := filepath.Join(dir, map[bool]string{true: "annotated", false: "plain"}[annotated])
		handler := shellOutWith(runnerFor(cmd), func() (string, error) { return bin, nil }, []string{mark}, nil, nil, nil, false, nil)
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() {
			defer close(done)
			_, _ = handler(ctx, mcplib.CallToolRequest{})
		}()
		for deadline := time.Now().Add(10 * time.Second); !exists(mark+".started") && time.Now().Before(deadline); {
			time.Sleep(5 * time.Millisecond)
		}
		cancel()
		<-done
		if got := exists(mark + ".finished"); got != annotated {
			t.Errorf("annotated=%v: finished = %v", annotated, got)
		}
	}
}
