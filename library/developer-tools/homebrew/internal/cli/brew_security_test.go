package cli

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/homebrew/internal/client"
	"github.com/mvanhorn/printing-press-library/library/developer-tools/homebrew/internal/config"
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
