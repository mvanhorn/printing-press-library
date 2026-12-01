package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/cliutil/testenv"
	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/vista"
)

func TestImportResourceWritePathsUseSafeCreateOrSaveOperations(t *testing.T) {
	expected := map[string]string{
		"users":            "/v2/users/save",
		"queues":           "/v2/queues/save",
		"posts":            "/v2/posts/save",
		"projects":         "/v2/projects/save",
		"calendar":         "/v2/calendar/notes/save",
		"knowledge":        "/v2/knowledge/save",
		"shared-calendars": "/v2/shared-calendars/save",
		"tags":             "/v2/tags/save",
		"workflows":        "/v2/workflows/save",
		"media":            "/v2/media/create",
	}
	for resource, wantPath := range expected {
		gotPath, err := resourceWritePath(resource)
		if err != nil {
			t.Fatalf("resource %q unexpected error: %v", resource, err)
		}
		if gotPath != wantPath {
			t.Errorf("resourceWritePath(%q) = %q, want %q", resource, gotPath, wantPath)
		}
	}

	for _, unsafe := range []string{"calendars", "inbox"} {
		if got, err := resourceWritePath(unsafe); err == nil {
			t.Errorf("resource %q should be rejected for import, got %q", unsafe, got)
		}
	}

	for resource, path := range resourceWritePaths {
		if strings.Contains(path, "/delete") || strings.Contains(path, "/clear") || strings.Contains(path, "/duplicate") || strings.Contains(path, "/comments/") || strings.Contains(path, "/actions") || strings.Contains(path, "/manage") {
			t.Errorf("resource %q maps to unsafe import path %q", resource, path)
		}
		op, known := vista.Lookup(path)
		if !known || op.ReadOnly {
			t.Errorf("resource %q path %q is not a known writable operation", resource, path)
		}
	}
}

func TestImportPreviewsByDefaultAndRequiresConfirmation(t *testing.T) {
	testenv.Isolate(t)
	t.Setenv("PRINTING_PRESS_VERIFY", "")
	t.Setenv("PRINTING_PRESS_DOGFOOD", "")

	var hits atomic.Int32
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"data":{"id":1}}`))
	}))
	defer srv.Close()

	cfgPath := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(cfgPath, []byte("base_url = \""+srv.URL+"\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("VISTA_SOCIAL_API_KEY", "test-key")

	inputPath := filepath.Join(t.TempDir(), "users.jsonl")
	if err := os.WriteFile(inputPath, []byte("{\"email\":\"member@example.com\",\"first_name\":\"Test\",\"last_name\":\"Member\",\"access\":\"MANAGER\"}\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Default invocation without --yes or --confirm previews and sends zero requests.
	var out bytes.Buffer
	root := RootCmd()
	root.SetOut(&out)
	root.SetErr(&bytes.Buffer{})
	root.SetArgs([]string{"import", "users", "--input", inputPath, "--config", cfgPath, "--agent"})
	if err := root.Execute(); err != nil {
		t.Fatalf("preview import failed: %v", err)
	}
	if hits.Load() != 0 {
		t.Fatalf("preview import sent %d network requests, want 0", hits.Load())
	}
	var envelope map[string]any
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("preview output not JSON: %v (%s)", err, out.String())
	}
	preview, _ := envelope["results"].(map[string]any)
	if preview["preview"] != true || preview["requires_confirmation"] != true || preview["path"] != "/v2/users/save" || preview["record_count"] != float64(1) {
		t.Fatalf("unexpected preview payload: %v", envelope)
	}

	// Under dogfood/verify harnesses, confirmed imports must be refused.
	t.Setenv("PRINTING_PRESS_DOGFOOD", "1")
	rootHarness := RootCmd()
	rootHarness.SetOut(&bytes.Buffer{})
	rootHarness.SetErr(&bytes.Buffer{})
	rootHarness.SetArgs([]string{"import", "users", "--input", inputPath, "--config", cfgPath, "--yes", "--agent"})
	if err := rootHarness.Execute(); err == nil {
		t.Fatal("confirmed import succeeded under dogfood harness")
	}
	if hits.Load() != 0 {
		t.Fatalf("harness import sent %d network requests, want 0", hits.Load())
	}

	// Explicit --yes outside harnesses executes POST to /v2/users/save.
	t.Setenv("PRINTING_PRESS_DOGFOOD", "")
	var execOut bytes.Buffer
	rootExec := RootCmd()
	rootExec.SetOut(&execOut)
	rootExec.SetErr(&bytes.Buffer{})
	rootExec.SetArgs([]string{"import", "users", "--input", inputPath, "--config", cfgPath, "--yes", "--agent"})
	if err := rootExec.Execute(); err != nil {
		t.Fatalf("confirmed import failed: %v", err)
	}
	if hits.Load() != 1 || gotPath != "/v2/users/save" {
		t.Fatalf("confirmed import sent %d requests to %q, want 1 to /v2/users/save", hits.Load(), gotPath)
	}
}
