package cli

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/homebrew/internal/client"
	"github.com/mvanhorn/printing-press-library/library/developer-tools/homebrew/internal/config"
	"github.com/mvanhorn/printing-press-library/library/developer-tools/homebrew/internal/platform"
)

func TestFetchSecurityFindingsAvailability(t *testing.T) {
	cases := []struct {
		name    string
		body    string
		wantErr bool
		want    int
	}{
		{"available", `{"available":true,"formulae":[{"formula":"wget","open":2}]}`, false, 1},
		{"unavailable", `{"available":false,"formulae":[]}`, true, 0},
		{"field absent", `{"formulae":[{"formula":"jq","open":1}]}`, false, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			c := client.New(&config.Config{BaseURL: srv.URL}, 5*time.Second, 0)
			got, err := fetchSecurityFindings(context.Background(), c)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if len(got) != tc.want {
				t.Fatalf("got %d findings, want %d", len(got), tc.want)
			}
		})
	}
}

func TestSecurityLookupErrKeepsExitCodes(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want int
	}{
		{"typed rate limit", &platform.RateLimitedError{Attempts: 3, Cause: errors.New("HTTP 429")}, 7},
		{"http 429 text", fmt.Errorf("GET /analytics/security/current.json returned HTTP 429"), 7},
		{"server error", fmt.Errorf("GET /analytics/security/current.json returned HTTP 500"), 5},
		{"feed unavailable", fmt.Errorf("the Homebrew security feed reports available=false"), 5},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ExitCode(securityLookupErr(tc.err)); got != tc.want {
				t.Fatalf("ExitCode = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestFetchLiveCatalogOnlyRequestedCatalogs(t *testing.T) {
	var formulaHits, caskHits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/formula.json":
			formulaHits.Add(1)
			_, _ = w.Write([]byte(`[{"name":"wget"}]`))
		case "/cask.json":
			caskHits.Add(1)
			_, _ = w.Write([]byte(`[{"token":"firefox"}]`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c := client.New(&config.Config{BaseURL: srv.URL}, 5*time.Second, 0)
	cat, err := fetchLiveCatalog(context.Background(), c, false, true)
	if err != nil {
		t.Fatal(err)
	}
	if formulaHits.Load() != 0 || caskHits.Load() != 1 {
		t.Fatalf("cask-only fetch hit formula=%d cask=%d", formulaHits.Load(), caskHits.Load())
	}
	if len(cat.Formulae) != 0 || cat.Casks["firefox"] == nil {
		t.Fatalf("unexpected catalog: %d formulae, casks %v", len(cat.Formulae), cat.Casks)
	}
}
