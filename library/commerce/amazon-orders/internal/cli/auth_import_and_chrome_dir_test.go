package cli

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/commerce/amazon-orders/internal/config"
	_ "modernc.org/sqlite"
)

func stubAmazonTransport(t *testing.T, fn func(*http.Request) (*http.Response, error)) {
	t.Helper()
	orig := http.DefaultTransport
	http.DefaultTransport = roundTripFunc(fn)
	t.Cleanup(func() { http.DefaultTransport = orig })
}

func runRootWithStdin(t *testing.T, stdin string, args ...string) (string, string, error) {
	t.Helper()
	cmd := RootCmd()
	var stdout, stderr bytes.Buffer
	cmd.SetIn(strings.NewReader(stdin))
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return stdout.String(), stderr.String(), err
}

func TestAuthImportValidateWritesProofForAuthenticatedOrderHistory(t *testing.T) {
	home := t.TempDir()
	cfgPath := filepath.Join(home, "config.toml")
	t.Setenv("HOME", home)
	t.Setenv("AMAZON_COOKIES", "")
	t.Setenv("AMAZON_ORDERS_BASE_URL", "")

	var seenCookie string
	stubAmazonTransport(t, func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != browserSessionValidationPath {
			t.Fatalf("unexpected path %q, want %q", r.URL.Path, browserSessionValidationPath)
		}
		seenCookie = r.Header.Get("Cookie")
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(realOrderPageHTML)),
			Header:     make(http.Header),
		}, nil
	})

	rawCookies := "session-id=123-456; ubid-main=789-012"
	out, _, err := runRootWithStdin(
		t,
		rawCookies,
		"--config", cfgPath,
		"auth", "import", "--stdin", "--raw-cookies", "--validate",
	)
	if err != nil {
		t.Fatalf("auth import --validate failed: %v (out=%q)", err, out)
	}
	if seenCookie != rawCookies {
		t.Fatalf("validation Cookie header = %q, want %q", seenCookie, rawCookies)
	}
	if !strings.Contains(out, "Browser session proof written") {
		t.Fatalf("expected proof confirmation in output, got %q", out)
	}

	cfg, err := config.Load(cfgPath)
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	ok, detail := browserSessionProofStatusForAuth(cfg, cfg.AuthHeader())
	if !ok {
		t.Fatalf("browserSessionProofStatusForAuth ok=false (%s), want true", detail)
	}
}

func TestAuthImportValidateRejectsInterstitialAndClearsStaleProof(t *testing.T) {
	home := t.TempDir()
	cfgPath := filepath.Join(home, "config.toml")
	t.Setenv("HOME", home)
	t.Setenv("AMAZON_COOKIES", "")
	t.Setenv("AMAZON_ORDERS_BASE_URL", "")

	staleProofPath := filepath.Join(home, "browser-session-proof.json")
	if err := os.WriteFile(staleProofPath, []byte(`{"api_name":"amazon-orders"}`), 0o600); err != nil {
		t.Fatalf("write stale proof: %v", err)
	}

	stubAmazonTransport(t, func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(signInInterstitialHTML)),
			Header:     make(http.Header),
		}, nil
	})

	_, _, err := runRootWithStdin(
		t,
		"session-id=expired-cookie",
		"--config", cfgPath,
		"auth", "import", "--stdin", "--raw-cookies", "--validate",
	)
	if err == nil {
		t.Fatal("expected error when validation returns sign-in interstitial")
	}
	if _, statErr := os.Stat(staleProofPath); !os.IsNotExist(statErr) {
		t.Fatalf("expected stale proof to be cleared, stat err = %v", statErr)
	}
}

func TestAuthImportValidateRejectsNonOrderHistoryPage(t *testing.T) {
	home := t.TempDir()
	cfgPath := filepath.Join(home, "config.toml")
	t.Setenv("HOME", home)
	t.Setenv("AMAZON_COOKIES", "")
	t.Setenv("AMAZON_ORDERS_BASE_URL", "")

	stubAmazonTransport(t, func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(`<html><head><title>Amazon.com</title></head><body>generic page</body></html>`)),
			Header:     make(http.Header),
		}, nil
	})

	_, _, err := runRootWithStdin(
		t,
		`{"schema":"amazon-orders-session/v1","domain":".amazon.com","cookies":"session-id=guest"}`,
		"--config", cfgPath,
		"auth", "import", "--stdin", "--validate",
	)
	if err == nil {
		t.Fatal("expected error when validation returns generic non-order-history HTML")
	}
}

func TestAuthImportWithoutValidateClearsStaleProof(t *testing.T) {
	home := t.TempDir()
	cfgPath := filepath.Join(home, "config.toml")
	t.Setenv("HOME", home)
	t.Setenv("AMAZON_COOKIES", "")

	staleProofPath := filepath.Join(home, "browser-session-proof.json")
	if err := os.WriteFile(staleProofPath, []byte(`{"api_name":"amazon-orders"}`), 0o600); err != nil {
		t.Fatalf("write stale proof: %v", err)
	}

	out, _, err := runRootWithStdin(
		t,
		"session-id=fresh-unvalidated",
		"--config", cfgPath,
		"auth", "import", "--stdin", "--raw-cookies",
	)
	if err != nil {
		t.Fatalf("auth import failed: %v", err)
	}
	if !strings.Contains(out, "auth import --stdin --raw-cookies --validate") {
		t.Fatalf("expected runnable stdin hint in output, got %q", out)
	}
	if _, statErr := os.Stat(staleProofPath); !os.IsNotExist(statErr) {
		t.Fatalf("expected stale proof to be cleared on unvalidated import, stat err = %v", statErr)
	}
}

func TestAuthImportValidateRejectsConflictingEnvCookies(t *testing.T) {
	home := t.TempDir()
	cfgPath := filepath.Join(home, "config.toml")
	t.Setenv("HOME", home)
	t.Setenv("AMAZON_COOKIES", "session-id=existing-env-cookie")
	t.Setenv("AMAZON_ORDERS_BASE_URL", "")

	called := false
	stubAmazonTransport(t, func(r *http.Request) (*http.Response, error) {
		called = true
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(realOrderPageHTML)),
			Header:     make(http.Header),
		}, nil
	})

	_, _, err := runRootWithStdin(
		t,
		"session-id=different-stdin-cookie",
		"--config", cfgPath,
		"auth", "import", "--stdin", "--raw-cookies", "--validate",
	)
	if err == nil {
		t.Fatal("expected error when AMAZON_COOKIES conflicts with --stdin --validate")
	}
	if !strings.Contains(err.Error(), "unset AMAZON_COOKIES") {
		t.Fatalf("expected unset AMAZON_COOKIES guidance, got %v", err)
	}
	if called {
		t.Fatal("expected no live HTTP validation request when AMAZON_COOKIES conflicts")
	}
	if _, statErr := os.Stat(filepath.Join(home, "browser-session-proof.json")); !os.IsNotExist(statErr) {
		t.Fatalf("expected no proof written on conflicting env cookies, stat err = %v", statErr)
	}
}

func TestAuthImportValidateAllowsMatchingEnvCookies(t *testing.T) {
	home := t.TempDir()
	cfgPath := filepath.Join(home, "config.toml")
	rawCookies := "session-id=matching-cookie; ubid-main=789-012"
	t.Setenv("HOME", home)
	t.Setenv("AMAZON_COOKIES", rawCookies)
	t.Setenv("AMAZON_ORDERS_BASE_URL", "")

	stubAmazonTransport(t, func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(realOrderPageHTML)),
			Header:     make(http.Header),
		}, nil
	})

	out, _, err := runRootWithStdin(
		t,
		rawCookies,
		"--config", cfgPath,
		"auth", "import", "--stdin", "--raw-cookies", "--validate",
	)
	if err != nil {
		t.Fatalf("expected matching AMAZON_COOKIES to succeed, got %v (out=%q)", err, out)
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	if ok, detail := browserSessionProofStatusForAuth(cfg, cfg.AuthHeader()); !ok {
		t.Fatalf("expected proof to match reloaded config with matching AMAZON_COOKIES, got %s", detail)
	}
}

func createFakeChromeProfile(t *testing.T, rootDir, profileDir, displayName string, cookieNames []string) {
	t.Helper()
	pdir := filepath.Join(rootDir, profileDir)
	if err := os.MkdirAll(pdir, 0o700); err != nil {
		t.Fatalf("mkdir profile: %v", err)
	}
	prefs, _ := json.Marshal(map[string]any{"profile": map[string]any{"name": displayName}})
	if err := os.WriteFile(filepath.Join(pdir, "Preferences"), prefs, 0o600); err != nil {
		t.Fatalf("write Preferences: %v", err)
	}
	db, err := sql.Open("sqlite", filepath.Join(pdir, "Cookies"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE cookies (host_key TEXT, name TEXT)`); err != nil {
		t.Fatalf("create table: %v", err)
	}
	for _, name := range cookieNames {
		if _, err := db.Exec(`INSERT INTO cookies (host_key, name) VALUES (?, ?)`, ".amazon.com", name); err != nil {
			t.Fatalf("insert cookie: %v", err)
		}
	}
}

func TestResolveChromeDataDirPriorityAndValidation(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	envDir := filepath.Join(home, "env-chrome")
	flagDir := filepath.Join(home, "flag-chrome")
	if err := os.MkdirAll(envDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(flagDir, 0o700); err != nil {
		t.Fatal(err)
	}

	t.Setenv(chromeUserDataDirEnvVar, envDir)
	got, err := resolveChromeDataDir(flagDir)
	if err != nil || got != flagDir {
		t.Fatalf("flag override: got (%q, %v), want (%q, nil)", got, err, flagDir)
	}

	got, err = resolveChromeDataDir("")
	if err != nil || got != envDir {
		t.Fatalf("env override: got (%q, %v), want (%q, nil)", got, err, envDir)
	}

	got, err = resolveChromeDataDir("~/flag-chrome")
	if err != nil || got != flagDir {
		t.Fatalf("tilde expansion: got (%q, %v), want (%q, nil)", got, err, flagDir)
	}

	if _, err := resolveChromeDataDir(filepath.Join(home, "does-not-exist")); err == nil {
		t.Fatal("expected error for missing --user-data-dir")
	}

	filePath := filepath.Join(home, "not-a-dir")
	if err := os.WriteFile(filePath, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := resolveChromeDataDir(filePath); err == nil {
		t.Fatal("expected error when --user-data-dir points to a file")
	}
}

func TestDiscoverAndResolveProfileInCustomUserDataDir(t *testing.T) {
	customDir := t.TempDir()
	createFakeChromeProfile(t, customDir, "Default", "Automation", []string{"session-id", "ubid-main", "at-main", "x-main"})
	createFakeChromeProfile(t, customDir, "Profile 1", "Guest", []string{"session-id"})

	profiles, err := discoverChromeProfilesInDir(customDir, ".amazon.com", requiredAuthCookies())
	if err != nil {
		t.Fatalf("discoverChromeProfilesInDir: %v", err)
	}
	if len(profiles) != 2 {
		t.Fatalf("len(profiles) = %d, want 2", len(profiles))
	}
	if profiles[0].Dir != "Default" || profiles[0].DisplayName != "Automation" {
		t.Fatalf("top profile = %+v, want Default/Automation", profiles[0])
	}

	got, err := resolveProfileByNameInDir(customDir, "Automation")
	if err != nil || got != "Default" {
		t.Fatalf("resolveProfileByNameInDir = (%q, %v), want (Default, nil)", got, err)
	}

	var out bytes.Buffer
	selected, err := resolveChromeProfileInDir(&out, strings.NewReader(""), customDir, ".amazon.com", "", requiredAuthCookies())
	if err != nil || selected != "Default" {
		t.Fatalf("resolveChromeProfileInDir = (%q, %v), want (Default, nil)", selected, err)
	}
}

func TestCookieToolSupportsUserDataDir(t *testing.T) {
	if !cookieToolSupportsUserDataDir("pycookiecheat") || !cookieToolSupportsUserDataDir("pycookiecheat-cli") {
		t.Fatal("pycookiecheat backends should support --user-data-dir")
	}
	if cookieToolSupportsUserDataDir("cookies") || cookieToolSupportsUserDataDir("cookie-scoop") {
		t.Fatal("cookies/cookie-scoop should not claim --user-data-dir support")
	}
}
