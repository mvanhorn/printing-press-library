package cli

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

type loopsContactLifecycleBackend struct {
	baseURL, key, team string
	live               bool
	deleteCount        func(string) int
}

func TestLoopsContactLifecycleMatrix(t *testing.T) {
	var mu sync.Mutex
	contacts := map[string]map[string]any{}
	type request struct{ method, path, email string }
	var requests []request
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if r.Header.Get("Authorization") != "Bearer synthetic" {
			t.Error("fake received a request without synthetic authorization")
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		body := map[string]any{}
		if r.Method == http.MethodPost {
			if json.NewDecoder(r.Body).Decode(&body) != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
		}
		email, _ := body["email"].(string)
		if r.Method == http.MethodGet {
			email = r.URL.Query().Get("email")
		}
		requests = append(requests, request{r.Method, r.URL.Path, email})
		switch r.Method + " " + r.URL.Path {
		case "GET /v1/api-key":
			_, _ = w.Write([]byte(`{"success":true,"teamName":"Synthetic Team"}`))
		case "POST /v1/contacts/create":
			if _, exists := contacts[email]; exists {
				w.WriteHeader(http.StatusConflict)
				_, _ = w.Write([]byte(`{"success":false}`))
				return
			}
			if body["subscribed"] != false || body["firstName"] != "pp-test" || body["source"] != "pp-test" {
				t.Error("create must send subscribed=false and pp-test metadata")
			}
			body["id"] = "synthetic-" + email
			contacts[email] = body
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "id": body["id"]})
		case "GET /v1/contacts/find":
			found := []map[string]any{}
			if contact, exists := contacts[email]; exists {
				found = append(found, contact)
			}
			_ = json.NewEncoder(w).Encode(found)
		case "POST /v1/contacts/delete":
			if _, exists := contacts[email]; !exists {
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"success":false}`))
				return
			}
			delete(contacts, email)
			_, _ = w.Write([]byte(`{"success":true,"message":"Contact deleted."}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	backend := loopsContactLifecycleBackend{baseURL: server.URL, key: "synthetic", team: "Synthetic Team"}
	backend.deleteCount = func(email string) int {
		mu.Lock()
		defer mu.Unlock()
		count := 0
		for _, r := range requests {
			if r.method == http.MethodPost && r.path == "/v1/contacts/delete" && r.email == email {
				count++
			}
		}
		return count
	}
	runLoopsContactLifecycleMatrix(t, backend)
}

func TestLoopsContactLifecycleLive(t *testing.T) {
	if os.Getenv("LOOPS_LIVE_CONTACT_LIFECYCLE") != "1" {
		t.Skip("set LOOPS_LIVE_CONTACT_LIFECYCLE=1 to run live contact lifecycle tests")
	}
	var missing []string
	for _, name := range []string{"LOOPS_API_KEY", "LOOPS_TEAM"} {
		if strings.TrimSpace(os.Getenv(name)) == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		t.Fatalf("live contact lifecycle requires %s", strings.Join(missing, ", "))
	}
	baseURL := os.Getenv("LOOPS_BASE_URL")
	if baseURL == "" {
		baseURL = "https://app.loops.so/api"
	}
	runLoopsContactLifecycleMatrix(t, loopsContactLifecycleBackend{
		baseURL: baseURL, key: os.Getenv("LOOPS_API_KEY"), team: os.Getenv("LOOPS_TEAM"), live: true,
	})
}

func guardLoopsDisposableContact(t *testing.T, email string) {
	t.Helper()
	if !strings.HasPrefix(email, "pp-test-loops-") || !strings.HasSuffix(email, "@example.com") {
		t.Fatal("refusing to mutate a contact outside pp-test-loops-*@example.com")
	}
}

func runLoopsContactLifecycleMatrix(t *testing.T, backend loopsContactLifecycleBackend) {
	t.Helper()
	for _, variant := range []struct {
		name string
		args []string
	}{{name: "default"}, {name: "agent", args: []string{"--agent"}}, {name: "json", args: []string{"--json"}}} {
		t.Run(variant.name, func(t *testing.T) {
			for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME", "XDG_STATE_HOME", "LOOPS_SEND_JOURNAL_DIR"} {
				t.Setenv(name, t.TempDir())
			}
			t.Setenv("LOOPS_BASE_URL", backend.baseURL)
			if !backend.live {
				t.Setenv("LOOPS_API_KEY", "synthetic")
			}
			var suffix [4]byte
			if _, err := rand.Read(suffix[:]); err != nil {
				t.Fatal("generate disposable contact suffix failed")
			}
			runID := time.Now().UTC().Format("20060102T150405Z") + hex.EncodeToString(suffix[:])
			email := "pp-test-loops-" + variant.name + "-" + runID + "@example.com"
			exists, err := backend.find(context.Background(), email)
			if err != nil {
				t.Fatal("preflight find failed")
			}
			if exists {
				t.Fatal("preflight found an existing contact; refusing to create or delete it")
			}
			t.Cleanup(func() {
				backend.cleanupContact(t, email)
			})

			guardLoopsDisposableContact(t, email)
			args := []string{"contacts", "create", "--email", email, "--first-name", "pp-test", "--source", "pp-test", "--subscribed=false", "--execute", "--team", backend.team, "--no-cache", "--no-learn"}
			out, err := runLoopsCommand(t, append(args, variant.args...)...)
			backend.assertOutput(t, "create", out, err, false)
			backend.waitForContact(t, email, true)

			guardLoopsDisposableContact(t, email)
			body, err := json.Marshal(map[string]string{"email": email})
			if err != nil {
				t.Fatal("marshal delete body failed")
			}
			args = []string{"contacts", "delete", "--body-json", string(body), "--confirm-destructive", "--team", backend.team, "--no-cache", "--no-learn"}
			out, err = runLoopsCommand(t, append(args, variant.args...)...)
			backend.assertOutput(t, "delete", out, err, true)
			backend.waitForContact(t, email, false)
			if backend.deleteCount != nil {
				if count := backend.deleteCount(email); count != 1 {
					t.Errorf("fake received %d contact delete POSTs, want exactly one", count)
				}
			}
		})
	}
}

func (b loopsContactLifecycleBackend) assertOutput(t *testing.T, action, out string, commandErr error, deleting bool) {
	t.Helper()
	fail := func(reason string) {
		t.Helper()
		if b.live {
			t.Fatalf("%s: %s", action, reason)
		}
		t.Fatalf("%s: %s; stdout = %s", action, reason, out)
	}
	if commandErr != nil {
		fail("CLI returned an error")
	}
	var result map[string]any
	if json.Unmarshal([]byte(out), &result) != nil || result == nil {
		fail("stdout is not a JSON object")
	}
	if dryRun, present := result["dry_run"]; present && dryRun != false {
		fail("dry_run must be absent or false")
	}
	if result["success"] != true {
		fail("success must be true")
	}
	if deleting {
		if result["executed"] == false {
			fail("executed must not be false")
		}
		if _, present := result["preview"]; present {
			fail("preview must be absent")
		}
		if status, present := result["status"]; present && status != float64(http.StatusOK) {
			fail("status must be 200 when present")
		}
	}
}

func (b loopsContactLifecycleBackend) cleanupContact(t *testing.T, email string) {
	t.Helper()
	exists, err := b.find(context.Background(), email)
	if err == nil && !exists {
		t.Log("cleanup: nothing to remove")
		return
	}
	guardLoopsDisposableContact(t, email)
	body, err := json.Marshal(map[string]string{"email": email})
	if err != nil {
		t.Fatal("marshal cleanup delete body failed")
	}
	var result struct{ Success bool }
	status, err := b.request(context.Background(), http.MethodPost, "/v1/contacts/delete", string(body), &result)
	if status == http.StatusNotFound {
		t.Log("cleanup: nothing to remove")
		return
	}
	if err != nil || !result.Success {
		t.Errorf("cleanup delete failed")
		return
	}
	t.Log("cleanup: removed leftover pp-test contact")
}

func TestLoopsContactLifecycleCleanup(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusNotFound} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			const email = "pp-test-loops-cleanup@example.com"
			var mu sync.Mutex
			var deletes int
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodGet && r.URL.Path == "/v1/contacts/find" {
					w.WriteHeader(http.StatusServiceUnavailable)
					return
				}
				if r.Method != http.MethodPost || r.URL.Path != "/v1/contacts/delete" {
					t.Error("unexpected cleanup request")
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				mu.Lock()
				deletes++
				mu.Unlock()
				var body map[string]string
				if json.NewDecoder(r.Body).Decode(&body) != nil || len(body) != 1 || body["email"] != email {
					t.Error("cleanup delete body must contain only the disposable email")
				}
				w.WriteHeader(status)
				_ = json.NewEncoder(w).Encode(map[string]bool{"success": status == http.StatusOK})
			}))
			defer server.Close()
			backend := loopsContactLifecycleBackend{baseURL: server.URL, key: "synthetic"}
			backend.cleanupContact(t, email)
			mu.Lock()
			defer mu.Unlock()
			if deletes != 1 {
				t.Errorf("cleanup delete requests = %d, want one despite failed find", deletes)
			}
		})
	}
}

func (b loopsContactLifecycleBackend) request(ctx context.Context, method, endpoint, body string, result any) (int, error) {
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(b.baseURL, "/")+endpoint, strings.NewReader(body))
	if err != nil {
		return 0, fmt.Errorf("construct request failed")
	}
	req.Header.Set("Authorization", "Bearer "+b.key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "pp-test-loops-lifecycle")
	client := &http.Client{Timeout: 5 * time.Second}
	response, err := client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("HTTP request failed")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return response.StatusCode, fmt.Errorf("unexpected HTTP status %d", response.StatusCode)
	}
	if json.NewDecoder(response.Body).Decode(result) != nil {
		return response.StatusCode, fmt.Errorf("invalid response JSON")
	}
	return response.StatusCode, nil
}

func (b loopsContactLifecycleBackend) find(ctx context.Context, email string) (bool, error) {
	var contacts []json.RawMessage
	_, err := b.request(ctx, http.MethodGet, "/v1/contacts/find?email="+url.QueryEscape(email), "", &contacts)
	if err == nil && contacts == nil {
		err = fmt.Errorf("find response must be an array")
	}
	return len(contacts) > 0, err
}

func (b loopsContactLifecycleBackend) waitForContact(t *testing.T, email string, wantExists bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		exists, err := b.find(ctx, email)
		if err != nil {
			t.Fatal("contact verification find failed")
		}
		if exists == wantExists {
			return
		}
		if !b.live {
			t.Fatalf("contact exists = %t, want %t", exists, wantExists)
		}
		select {
		case <-ctx.Done():
			t.Fatalf("contact did not reach exists = %t within 10s", wantExists)
		case <-ticker.C:
		}
	}
}
