package client

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/ai/gemini-notebook/internal/config"
)

func TestNotebookWritesRefuseRedirectReplay(t *testing.T) {
	c := New(&config.Config{BaseURL: "https://notebook.googleapis.com"}, time.Second, 0)
	next, err := http.NewRequest(http.MethodPost, "https://example.org/", nil)
	if err != nil {
		t.Fatal(err)
	}
	original, err := http.NewRequest(http.MethodPost, c.BaseURL+"/v1/notebooks/research/sources", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.HTTPClient.CheckRedirect(next, []*http.Request{original}); !errors.Is(err, ErrNotebookWriteRedirect) || !terminalTransportRefusal(err) {
		t.Fatalf("write redirect error = %v; want a terminal Notebook write refusal", err)
	}
}

func TestNotebookADCRejectsChangedCredentialFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "fixture.json")
	t.Setenv("GOOGLE_APPLICATION_CREDENTIALS", file)
	previous := []byte(`{"type":"authorized_user","fixture":"previous"}`)
	current := []byte(`{"type":"authorized_user","fixture":"current"}`)
	if err := os.WriteFile(file, current, 0600); err != nil {
		t.Fatal(err)
	}
	c := New(&config.Config{BaseURL: "https://notebook.googleapis.com"}, time.Second, 0)
	c.PinNotebookADCStoreScope(config.NotebookADCFileIdentity(previous))
	transport := c.HTTPClient.Transport.(*notebookTransport)
	transport.loadADC(context.Background())
	if !errors.Is(transport.problem, ErrNotebookADC) || !strings.Contains(transport.problem.Error(), "changed") {
		t.Fatalf("unexpected result for replaced ADC file: %v", transport.problem)
	}
	if transport.credentials != nil {
		t.Fatal("replacement credential was accepted")
	}
}

func TestNotebookTransportIgnoresUnresolvedMCPBQuotaProjectPlaceholder(t *testing.T) {
	t.Setenv("GEMINI_NOTEBOOK_QUOTA_PROJECT", "${user_config.gemini_notebook_quota_project}")
	transport := newNotebookTransport(http.DefaultTransport, true)
	if transport.project != "" {
		t.Fatalf("expected unresolved MCPB placeholder to be ignored, got %q", transport.project)
	}
	c := New(&config.Config{BaseURL: "https://example.org"}, time.Second, 0)
	if _, wrapped := c.HTTPClient.Transport.(*notebookTransport); wrapped {
		t.Fatal("unresolved MCPB quota project placeholder should not attach notebookTransport to foreign origins")
	}
}
