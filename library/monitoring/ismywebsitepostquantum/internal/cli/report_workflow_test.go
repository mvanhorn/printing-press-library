package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/monitoring/ismywebsitepostquantum/internal/client"
)

func TestDiffReportPreservesSparseChanges(t *testing.T) {
	before := writeReportFixture(t, "before.json", `{
		"domain":"EXAMPLE.COM","scannedAt":"2026-01-01T00:00:00Z","overallScore":0,
		"traffic":{},"certificates":{},"raw":{"keyExchangeGroup":null}
	}`)
	after := writeReportFixture(t, "after.json", `{"results":{
		"domain":"example.com","scannedAt":"2026-01-02T00:00:00Z","overallScore":90,
		"traffic":{"score":60},"certificates":{"score":30},
		"raw":{"tlsVersion":"TLSv1.3","minTlsVersion":"TLSv1.2","authorized":true}
	}}`)

	want := []map[string]any{
		{"field": "overallScore", "before": float64(0), "after": float64(90)},
		{"field": "traffic.score", "after": float64(60)},
		{"field": "certificates.score", "after": float64(30)},
		{"field": "raw.tlsVersion", "after": "TLSv1.3"},
		{"field": "raw.minTlsVersion", "after": "TLSv1.2"},
		{"field": "raw.keyExchangeGroup", "before": nil},
		{"field": "raw.authorized", "after": true},
	}
	for _, mode := range []string{"--json", "--compact", "--agent"} {
		t.Run(mode, func(t *testing.T) {
			flags := []string{mode}
			if mode == "--compact" {
				flags = append(flags, "--json")
			}
			output, err := runReportDiff(before, after, flags...)
			if err != nil {
				t.Fatal(err)
			}
			type reportDiff struct {
				Domain  string           `json:"domain"`
				Before  string           `json:"beforeScannedAt"`
				After   string           `json:"afterScannedAt"`
				Changes []map[string]any `json:"changes"`
			}
			var got reportDiff
			if mode == "--agent" {
				var envelope struct {
					Results json.RawMessage `json:"results"`
				}
				if err := json.Unmarshal(output, &envelope); err != nil {
					t.Fatal(err)
				}
				output = envelope.Results
			}
			if err := json.Unmarshal(output, &got); err != nil {
				t.Fatal(err)
			}
			if got.Domain != "example.com" || got.Before != "2026-01-01T00:00:00Z" || got.After != "2026-01-02T00:00:00Z" {
				t.Fatalf("unexpected report identity: %+v", got)
			}
			if !reflect.DeepEqual(got.Changes, want) {
				t.Errorf("changes = %#v, want %#v", got.Changes, want)
			}
		})
	}
}

func TestDiffReportRejectsMismatchedDomains(t *testing.T) {
	const report = `{"domain":"example.com","scannedAt":"2026-01-01T00:00:00Z","overallScore":0,"traffic":{},"certificates":{},"raw":{}}`
	before := writeReportFixture(t, "before.json", report)
	after := writeReportFixture(t, "after.json", strings.Replace(report, "example.com", "example.net", 1))
	_, err := runReportDiff(before, after, "--json")
	if err == nil || ExitCode(err) != 2 || !strings.Contains(err.Error(), "same domain") {
		t.Fatalf("expected a same-domain usage error, got %v", err)
	}
}

func TestReportCheckCacheMissGuidance(t *testing.T) {
	const cacheMiss = `{"error":"Submit this domain in the web app to run a fresh check."}`
	const scanURL = hostedScannerURL + "/?domain=example.com"
	tests := []struct {
		name       string
		baseURL    string
		body       string
		status     int
		wantAdvice bool
	}{
		{"hosted cache miss", hostedScannerURL + "/", cacheMiss, http.StatusForbidden, true},
		{"local response", "http://127.0.0.1:3000", cacheMiss, http.StatusForbidden, false},
		{"other hosted error", hostedScannerURL, "access denied", http.StatusForbidden, false},
		{"other status", hostedScannerURL, cacheMiss, http.StatusBadGateway, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var output bytes.Buffer
			cmd := &cobra.Command{}
			cmd.SetOut(&output)
			apiFailure := &client.APIError{Method: http.MethodGet, Path: "/api/check", StatusCode: tt.status, Body: tt.body}
			err := reportCheckError(cmd, &rootFlags{asJSON: true}, &client.Client{BaseURL: tt.baseURL}, "example.com", apiFailure)
			if err == nil || !strings.Contains(err.Error(), "HTTP") {
				t.Fatalf("expected an HTTP error, got %v", err)
			}
			var response struct {
				Error string `json:"error"`
			}
			if err := json.Unmarshal(output.Bytes(), &response); err != nil {
				t.Fatalf("decode error envelope: %v", err)
			}
			if strings.Contains(err.Error(), scanURL) != tt.wantAdvice || strings.Contains(response.Error, scanURL) != tt.wantAdvice {
				t.Errorf("scan URL presence should be %t in both error outputs, got %v and %q", tt.wantAdvice, err, response.Error)
			}
		})
	}
}

func writeReportFixture(t *testing.T, name, report string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(report), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func runReportDiff(before, after string, flags ...string) ([]byte, error) {
	var output bytes.Buffer
	cmd := RootCmd()
	cmd.SetOut(&output)
	cmd.SetErr(io.Discard)
	cmd.SetArgs(append([]string{"diff", before, after}, flags...))
	err := cmd.Execute()
	return output.Bytes(), err
}
