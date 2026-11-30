// Copyright 2026 Cathryn Lavery and contributors. Licensed under Apache-2.0. See LICENSE.
// cli-printing-press: novel-scaffold-test
// Tests for circle-pp-cli spec command.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/circle/internal/cliutil/testenv"
)

// TestNovelSpecHelpWires smoke-tests that the spec command resolves at runtime
// and renders useful --help output. Catches wiring regressions (missing
// AddCommand, panicking RunE on --help, etc.) before review.
func TestNovelSpecHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"spec", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("spec --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "spec", circleAdminSwaggerURL} {
		if !strings.Contains(help, want) {
			t.Fatalf("spec --help missing %q in output:\n%s", want, help)
		}
	}
}

// TestNovelSpecDryRun verifies the dry-run path exits cleanly with a JSON envelope.
func TestNovelSpecDryRun(t *testing.T) {
	testenv.Isolate(t)
	flags := &rootFlags{asJSON: true, dryRun: true}
	cmd := newNovelSpecCmd(flags)
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{})
	err := cmd.Execute()
	if err != nil {
		t.Fatalf("dry run error = %v", err)
	}
	if !strings.Contains(out.String(), "dry_run") {
		t.Fatalf("dry run output missing 'dry_run': %s", &out)
	}
}

// TestFetchAdminSwaggerYAMLSuccess verifies a successful fetch against a local test server.
func TestFetchAdminSwaggerYAMLSuccess(t *testing.T) {
	const testYAML = "openapi: 3.0.1\ninfo:\n  title: Circle\n  version: v2\n"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/yaml")
		_, _ = w.Write([]byte(testYAML))
	}))
	defer srv.Close()

	// Redirect the constant to point at the test server for this test.
	body, err := fetchAdminSwaggerYAMLFrom(context.Background(), nil, srv.URL+"/api/admin/v2/swagger.yaml")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(body) != testYAML {
		t.Fatalf("body mismatch: got %q, want %q", body, testYAML)
	}
}

// TestFetchAdminSwaggerYAMLHTTPError verifies that non-200 status codes are surfaced as errors.
func TestFetchAdminSwaggerYAMLHTTPError(t *testing.T) {
	for _, code := range []int{401, 404, 500, 503} {
		code := code
		t.Run(http.StatusText(code), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, "error", code)
			}))
			defer srv.Close()

			_, err := fetchAdminSwaggerYAMLFrom(context.Background(), nil, srv.URL+"/api/admin/v2/swagger.yaml")
			if err == nil {
				t.Fatal("expected error, got nil")
			}
			if !strings.Contains(err.Error(), "HTTP") {
				t.Fatalf("error should mention HTTP status, got: %v", err)
			}
		})
	}
}

// TestFetchAdminSwaggerYAMLEmptyBody verifies that an empty body is treated as an error.
func TestFetchAdminSwaggerYAMLEmptyBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	_, err := fetchAdminSwaggerYAMLFrom(context.Background(), nil, srv.URL+"/api/admin/v2/swagger.yaml")
	if err == nil {
		t.Fatal("expected error for empty body, got nil")
	}
	if !strings.Contains(err.Error(), "empty") {
		t.Fatalf("error should mention empty response, got: %v", err)
	}
}

// TestNovelSpecJSONOutput verifies the --json envelope shape.
func TestNovelSpecJSONOutput(t *testing.T) {
	testenv.Isolate(t)
	const testYAML = "openapi: 3.0.1\ninfo:\n  title: Circle\n"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/yaml")
		_, _ = w.Write([]byte(testYAML))
	}))
	defer srv.Close()

	flags := &rootFlags{asJSON: true}
	cmd := newNovelSpecCmdWithURL(flags, srv.URL+"/api/admin/v2/swagger.yaml")
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var envelope map[string]any
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("invalid JSON: %v\noutput: %s", err, &out)
	}
	if envelope["source"] != "live" {
		t.Errorf("envelope.source = %v, want 'live'", envelope["source"])
	}
	if spec, ok := envelope["spec"].(string); !ok || spec != testYAML {
		t.Errorf("envelope.spec = %v, want %q", envelope["spec"], testYAML)
	}
	if _, ok := envelope["url"]; !ok {
		t.Error("envelope.url is missing")
	}
}

// TestNovelSpecRawYAMLOutput verifies that the default (non-JSON) output is the raw YAML.
func TestNovelSpecRawYAMLOutput(t *testing.T) {
	testenv.Isolate(t)
	const testYAML = "openapi: 3.0.1\ninfo:\n  title: Circle\n"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/yaml")
		_, _ = w.Write([]byte(testYAML))
	}))
	defer srv.Close()

	flags := &rootFlags{}
	cmd := newNovelSpecCmdWithURL(flags, srv.URL+"/api/admin/v2/swagger.yaml")
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.String() != testYAML {
		t.Errorf("output = %q, want %q", out.String(), testYAML)
	}
}

// TestNovelSpecAnnotations verifies that required annotations are set.
func TestNovelSpecAnnotations(t *testing.T) {
	flags := &rootFlags{}
	cmd := newNovelSpecCmd(flags)
	if cmd.Annotations["mcp:read-only"] != "true" {
		t.Error("mcp:read-only annotation missing or not 'true'")
	}
	if cmd.Annotations["pp:data-source"] != "live" {
		t.Error("pp:data-source annotation missing or not 'live'")
	}
}

// TestNovelSpecUsesConfiguredClient proves spec dials with the unauthenticated
// client: --ca-cert and --tls-server-name change trust, and a Circle API token
// is not sent.
func TestNovelSpecUsesConfiguredClient(t *testing.T) {
	testenv.Isolate(t)
	t.Setenv("CIRCLE_API_TOKEN", "super-secret-token")

	const testYAML = "openapi: 3.0.1\ninfo:\n  title: Circle\n"
	var sawAuth string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/yaml")
		_, _ = w.Write([]byte(testYAML))
	}))
	defer srv.Close()

	cert := srv.Certificate()
	if cert == nil {
		t.Fatal("tls test server has no certificate")
	}
	caPath := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(caPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw}), 0o600); err != nil {
		t.Fatal(err)
	}
	specURL := srv.URL + "/api/admin/v2/swagger.yaml"

	flags := &rootFlags{timeout: 5 * time.Second}
	if _, err := fetchAdminSwaggerYAMLFrom(context.Background(), flags, specURL); err == nil {
		t.Fatal("expected TLS failure without --ca-cert")
	}

	flags.caCert = caPath
	body, err := fetchAdminSwaggerYAMLFrom(context.Background(), flags, specURL)
	if err != nil {
		t.Fatalf("fetch with --ca-cert: %v", err)
	}
	if string(body) != testYAML {
		t.Fatalf("body = %q, want %q", body, testYAML)
	}
	if sawAuth != "" {
		t.Fatalf("Authorization = %q, spec fetch must stay unauthenticated", sawAuth)
	}

	flags.tlsServerName = "not-in-cert.example"
	if _, err := fetchAdminSwaggerYAMLFrom(context.Background(), flags, specURL); err == nil {
		t.Fatal("expected TLS name failure with --tls-server-name")
	}

	flags.tlsServerName = "example.com"
	body, err = fetchAdminSwaggerYAMLFrom(context.Background(), flags, specURL)
	if err != nil {
		t.Fatalf("fetch with matching --tls-server-name: %v", err)
	}
	if string(body) != testYAML {
		t.Fatalf("body = %q, want %q", body, testYAML)
	}
}

// TestFetchAdminSwaggerYAMLHonorsTimeout proves --timeout is the HTTP client's
// deadline, not only a context wrapped around http.DefaultClient.
func TestFetchAdminSwaggerYAMLHonorsTimeout(t *testing.T) {
	testenv.Isolate(t)
	const hold = 4 * time.Second
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		timer := time.NewTimer(hold)
		defer timer.Stop()
		select {
		case <-r.Context().Done():
		case <-timer.C:
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer srv.Close()

	start := time.Now()
	_, err := fetchAdminSwaggerYAMLFrom(context.Background(), &rootFlags{timeout: 200 * time.Millisecond}, srv.URL)
	elapsed := time.Since(start)
	if err == nil {
		t.Fatal("expected timeout, got nil error")
	}
	if elapsed > 2*time.Second {
		t.Fatalf("fetch took %s; --timeout was not applied to the HTTP client", elapsed)
	}
}
