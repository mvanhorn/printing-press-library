package client

import (
	"context"
	"encoding/json"
	"html"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/marketing/pinclicks/internal/config"
)

func TestLivewireFollowInitsChainsStages(t *testing.T) {
	snap1 := `{"data":{"performance":[[],{"s":"arr"}]},"memo":{"name":"app.domains.accounts.panel.pages.account-rankings","path":"accounts/example_user"},"stage":1}`
	snap2 := `{"data":{"performance":[[],{"s":"arr"}]},"memo":{"name":"app.domains.accounts.panel.pages.account-rankings","path":"accounts/example_user"},"stage":2}`
	snap3 := `{"data":{"performance":[{"keywords":3,"first":1},{"s":"arr"}]},"memo":{"name":"app.domains.accounts.panel.pages.account-rankings","path":"accounts/example_user"},"stage":3}`
	page := `<meta name="csrf-token" content="tok"><div wire:snapshot="` + html.EscapeString(snap1) + `" wire:init="loadEntryViewAccount"></div>`
	var calls []string
	s := testServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/accounts/example_user" {
			w.Header().Set("Content-Type", "text/html")
			w.Write([]byte(page))
			return
		}
		body, _ := io.ReadAll(r.Body)
		var v struct {
			Components []struct {
				Snapshot string `json:"snapshot"`
				Calls    []struct {
					Method string `json:"method"`
				} `json:"calls"`
			} `json:"components"`
		}
		_ = json.Unmarshal(body, &v)
		m := v.Components[0].Calls[0].Method
		calls = append(calls, m)
		switch m {
		case "loadEntryViewAccount":
			if !strings.Contains(v.Components[0].Snapshot, `"stage":1`) {
				t.Errorf("first call should carry the page snapshot")
			}
			json.NewEncoder(w).Encode(map[string]any{"components": []any{map[string]any{"snapshot": snap2, "effects": map[string]any{"html": `<div wire:init="refreshPerformance()"></div>`}}}})
		case "refreshPerformance":
			if !strings.Contains(v.Components[0].Snapshot, `"stage":2`) {
				t.Errorf("second call must carry the first response's snapshot, got %s", v.Components[0].Snapshot)
			}
			json.NewEncoder(w).Encode(map[string]any{"components": []any{map[string]any{"snapshot": snap3, "effects": map[string]any{"html": `<div>done</div>`}}}})
		default:
			w.WriteHeader(419)
		}
	}))
	defer s.Close()
	c := New(&config.Config{BaseURL: s.URL}, 5*time.Second, 0)
	got, err := c.LivewireFollowInits(context.Background(), "/accounts/example_user", nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(calls, ",") != "loadEntryViewAccount,refreshPerformance" {
		t.Fatalf("calls = %v", calls)
	}
	if !strings.Contains(string(got), `"keywords":3`) {
		t.Fatalf("final data missing performance: %s", got)
	}
}
