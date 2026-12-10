// Copyright 2026 markvandeven and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func doctorProbeConfig(t *testing.T, baseURL string) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("TENDERNED_BASE_URL", "")
	path := filepath.Join(home, "config.toml")
	data := fmt.Sprintf("base_url = %q\nauth_header = %q\n[headers]\nX-Doctor-Test = %q\n",
		baseURL, "Bearer doctor-test", "fixture")
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func executeDoctorProbe(t *testing.T, ctx context.Context, path string, asJSON bool, failOn string) (string, error) {
	t.Helper()
	cmd := RootCmd()
	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	args := []string{"--config", path, "--no-color", "doctor"}
	if asJSON {
		args = append(args, "--json")
	}
	if failOn != "" {
		args = append(args, "--fail-on", failOn)
	}
	cmd.SetArgs(args)
	err := cmd.ExecuteContext(ctx)
	return stdout.String(), err
}

func doctorProbeAPI(t *testing.T, output string) string {
	t.Helper()
	var report map[string]json.RawMessage
	if err := json.Unmarshal([]byte(output), &report); err != nil {
		t.Fatalf("decode doctor JSON: %v; output=%s", err, output)
	}
	var status string
	if err := json.Unmarshal(report["api"], &status); err != nil {
		t.Fatalf("decode API status: %v", err)
	}
	return status
}

// The API root deliberately returns 404: only the real, one-item read probe
// can establish whether this CLI's service is usable.
func TestDoctorAPIProbe(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
		want   string
		failed bool
	}{
		{"success", 200, `{"content":[],"last":true}`, "reachable", false},
		{"unauthorized", 401, "unauthorized", "HTTP 401", true},
		{"forbidden", 403, "access denied", "HTTP 403", true},
		{"missing endpoint", 404, "not found", "HTTP 404", true},
		{"rate limited", 429, "slow down", "HTTP 429", true},
		{"server error", 500, "temporary failure", "HTTP 500", true},
		{"challenge 200", 200, "<title>Access Denied</title><p>Akamai</p>", "Akamai", true},
		{"challenge 403", 403, "<title>Access Denied</title><p>Akamai</p>", "Akamai", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, asJSON := range []bool{true, false} {
				for _, failOn := range []string{"", "error"} {
					t.Run(fmt.Sprintf("json=%t/fail-on=%s", asJSON, failOn), func(t *testing.T) {
						var requests atomic.Int32
						server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
							requests.Add(1)
							if r.URL.Path != "/publicaties" {
								http.NotFound(w, r)
								return
							}
							if r.Method != http.MethodGet || r.URL.Query().Get("size") != "1" {
								t.Errorf("probe must be a one-item GET: %s %s", r.Method, r.URL)
							}
							if r.Header.Get("Authorization") != "Bearer doctor-test" || r.Header.Get("X-Doctor-Test") != "fixture" {
								t.Error("probe did not preserve configured headers")
							}
							w.Header().Set("Retry-After", "1")
							w.Header().Set("Content-Type", "application/json")
							w.WriteHeader(tc.status)
							if _, err := io.WriteString(w, tc.body); err != nil {
								t.Errorf("write fixture response: %v", err)
							}
						}))
						defer server.Close()
						path := doctorProbeConfig(t, server.URL)
						ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
						defer cancel()
						output, err := executeDoctorProbe(t, ctx, path, asJSON, failOn)
						if (err != nil) != (tc.failed && failOn != "") {
							t.Errorf("doctor error = %v; failed=%t fail-on=%q", err, tc.failed, failOn)
						}
						if requests.Load() == 0 {
							t.Fatal("doctor never contacted the API")
						}
						if asJSON {
							status := doctorProbeAPI(t, output)
							if !strings.Contains(status, tc.want) {
								t.Errorf("API status %q does not contain %q", status, tc.want)
							}
							if tc.failed != strings.HasPrefix(status, "error:") {
								t.Errorf("API error classification: %q", status)
							}
						} else {
							label := "OK API:"
							if tc.failed {
								label = "FAIL API:"
								if strings.Contains(output, "OK API:") {
									t.Errorf("unusable API reported healthy: %s", output)
								}
							}
							if !strings.Contains(output, label) || !strings.Contains(output, tc.want) {
								t.Errorf("doctor output lacks %q / %q: %s", label, tc.want, output)
							}
						}
					})
				}
			}
		})
	}
}

func TestDoctorAPIProbeBypassesCachedSuccess(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := requests.Add(1)
		if n > 1 {
			http.Error(w, "access denied", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if _, err := io.WriteString(w, `{"content":[],"last":true}`); err != nil {
			t.Errorf("write fixture response: %v", err)
		}
	}))
	defer server.Close()
	path := doctorProbeConfig(t, server.URL)
	first, err := executeDoctorProbe(t, context.Background(), path, true, "error")
	if err != nil || !strings.Contains(doctorProbeAPI(t, first), "reachable") {
		t.Fatalf("initial healthy probe: %v; %s", err, first)
	}
	second, err := executeDoctorProbe(t, context.Background(), path, true, "error")
	if err == nil || !strings.Contains(doctorProbeAPI(t, second), "HTTP 403") {
		t.Fatalf("cached success hid current failure: %v; %s", err, second)
	}
	if requests.Load() != 2 {
		t.Fatalf("got %d requests, want two fresh probes", requests.Load())
	}
}

func TestDoctorAPIProbeTransportFailure(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	baseURL := server.URL
	server.Close()
	path := doctorProbeConfig(t, baseURL)
	output, err := executeDoctorProbe(t, context.Background(), path, true, "error")
	if err == nil || !strings.HasPrefix(doctorProbeAPI(t, output), "error:") {
		t.Fatalf("transport failure must fail health gate: %v; %s", err, output)
	}
}

func TestDoctorAPIProbeDeadline(t *testing.T) {
	path := doctorProbeConfig(t, "http://127.0.0.1:1")
	ctx, cancel := context.WithDeadline(context.Background(), time.Unix(0, 0))
	defer cancel()
	output, err := executeDoctorProbe(t, ctx, path, true, "error")
	status := doctorProbeAPI(t, output)
	if err == nil || !strings.HasPrefix(status, "error:") || !strings.Contains(status, "deadline exceeded") {
		t.Fatalf("deadline must fail health gate: %v; %s", err, output)
	}
}
