// Copyright 2026 ElizabethcStone and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/marketing/pinclicks/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/marketing/pinclicks/internal/config"
	"github.com/mvanhorn/printing-press-library/library/marketing/pinclicks/internal/livewire"
	xhtml "golang.org/x/net/html"
)

const pinclicksRememberCookiePrefix = "remember_web_"

func init() {
	config.StoreScopeIdentity = pinclicksStoreScopeIdentity
}

// pinclicksStoreScopeIdentity returns a stable local-store scope key so
// rotating pinclicks_session or XSRF-TOKEN cookies keeps the same SQLite
// database and snapshot history. When a verified PinClicks account identity
// has been pinned during login/refresh, it takes precedence even if the
// remember_web cookie also rotates.
func pinclicksStoreScopeIdentity(c *config.Config) string {
	if c == nil || c.CredentialRouteBlocked() || c.HasCredentialRefusals() {
		return ""
	}
	rawCookie := strings.TrimSpace(c.CookieCredential())
	if rawCookie == "" {
		return ""
	}
	remember := extractRememberWebCookie(rawCookie)
	if remember != "" {
		if scope := lookupPinclicksAccountScope("remember:" + remember); scope != "" {
			return scope
		}
	}
	if scope := lookupPinclicksAccountScope("cookie:" + rawCookie); scope != "" {
		return scope
	}
	if remember != "" {
		return "pinclicks-remember:" + hashDefaultDBScope("remember:"+remember)
	}
	return ""
}

// extractRememberWebCookie returns the durable Laravel remember_web_* cookie
// value from a Cookie header string, ignoring short-lived session and XSRF
// cookies.
func extractRememberWebCookie(cookieHeader string) string {
	for _, part := range strings.Split(cookieHeader, ";") {
		part = strings.TrimSpace(part)
		eq := strings.IndexByte(part, '=')
		if eq <= 0 {
			continue
		}
		name := strings.TrimSpace(part[:eq])
		val := strings.TrimSpace(part[eq+1:])
		if strings.HasPrefix(name, pinclicksRememberCookiePrefix) && val != "" {
			return name + "=" + val
		}
	}
	return ""
}

func pinclicksAccountScopesPath() (string, error) {
	dir, err := cliutil.DataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, ".pinclicks-account-scopes.json"), nil
}

func lookupPinclicksAccountScope(tokenKey string) string {
	keyHash := hashDefaultDBScope(tokenKey)
	if keyHash == "" {
		return ""
	}
	path, err := pinclicksAccountScopesPath()
	if err != nil {
		return ""
	}
	data, err := os.ReadFile(filepath.Clean(path)) // #nosec G304 -- app-owned data directory path from cliutil.DataDir.
	if err != nil {
		return ""
	}
	var ledger map[string]string
	if err := json.Unmarshal(data, &ledger); err != nil {
		return ""
	}
	return strings.TrimSpace(ledger[keyHash])
}

// pinPinclicksAccountScope binds the current cookie credentials to a stable
// scope ID in a private ledger. Only keys belonging to the same verified
// account (or the same remember_web cookie) share a scope ID.
func pinPinclicksAccountScope(verifiedAccountID, rawCookie string) string {
	verifiedAccountID = strings.TrimSpace(verifiedAccountID)
	rawCookie = strings.TrimSpace(rawCookie)
	remember := extractRememberWebCookie(rawCookie)
	if verifiedAccountID == "" && remember == "" {
		return ""
	}
	if localDataDisabled() || cliutil.IsVerifyEnv() {
		if verifiedAccountID != "" {
			return "pinclicks-account:" + hashDefaultDBScope("account:"+verifiedAccountID)
		}
		return "pinclicks-remember:" + hashDefaultDBScope("remember:"+remember)
	}
	path, err := pinclicksAccountScopesPath()
	if err != nil {
		return ""
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return ""
	}
	var resolved string
	_ = cliutil.WithFileLock(path, func() error {
		ledger := map[string]string{}
		if data, readErr := os.ReadFile(filepath.Clean(path)); readErr == nil { // #nosec G304 -- app-owned data directory path from cliutil.DataDir.
			_ = json.Unmarshal(data, &ledger)
		}
		candidates := make([]string, 0, 3)
		if verifiedAccountID != "" {
			candidates = append(candidates, "account:"+verifiedAccountID)
		}
		if remember != "" {
			candidates = append(candidates, "remember:"+remember)
		}
		if rawCookie != "" {
			candidates = append(candidates, "cookie:"+rawCookie)
		}
		scopeID := ""
		for _, c := range candidates {
			if h := hashDefaultDBScope(c); h != "" {
				if existing := strings.TrimSpace(ledger[h]); existing != "" {
					scopeID = existing
					break
				}
			}
		}
		if scopeID == "" {
			switch {
			case remember != "":
				// Prefer the remember-cookie scope ID on first pin so an existing
				// remember-scoped DB does not need an extra rename.
				scopeID = "pinclicks-remember:" + hashDefaultDBScope("remember:"+remember)
			case verifiedAccountID != "":
				scopeID = "pinclicks-account:" + hashDefaultDBScope("account:"+verifiedAccountID)
			}
		}
		if scopeID == "" {
			return nil
		}
		resolved = scopeID
		for _, c := range candidates {
			if h := hashDefaultDBScope(c); h != "" {
				ledger[h] = scopeID
			}
		}
		encoded, mErr := json.Marshal(ledger)
		if mErr != nil {
			return mErr
		}
		return cliutil.AtomicWritePrivateFile(path, encoded, 0o600, 0o700)
	})
	return resolved
}

// adoptPinclicksStoreScope migrates any legacy cookie-scoped database to the
// current stable scope path when credentials have been verified.
func adoptPinclicksStoreScope(cfg *config.Config, legacyCredentials ...string) {
	if cfg == nil || localDataDisabled() || cliutil.IsVerifyEnv() || currentDefaultDBClaimSuppressed() {
		return
	}
	stable := strings.TrimSpace(cfg.StoreScopeCredential())
	if stable == "" {
		return
	}
	seen := map[string]bool{}
	candidates := append([]string{}, legacyCredentials...)
	candidates = append(candidates, cfg.StoreScopeLegacyCredential())
	for _, legacy := range candidates {
		legacy = strings.TrimSpace(legacy)
		if legacy == "" || legacy == stable || seen[legacy] {
			continue
		}
		seen[legacy] = true
		setDefaultDBScopeIdentity(stable, legacy, cfg.BaseURL)
		_ = defaultDBPath("pinclicks-pp-cli")
	}
	setDefaultDBScopeIdentity(stable, cfg.StoreScopeLegacyCredential(), cfg.BaseURL)
}

// extractVerifiedAccountIdentity inspects a validated PinClicks response
// (HTML with Livewire snapshots, or JSON) for a stable authenticated user
// identifier (user ID or email). Returns "" when none is present.
func extractVerifiedAccountIdentity(body []byte) string {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return ""
	}
	if trimmed[0] == '{' {
		var obj map[string]any
		if json.Unmarshal(trimmed, &obj) == nil {
			if id := accountIdentityFromMap(obj); id != "" {
				return id
			}
		}
		return ""
	}
	doc, err := xhtml.Parse(bytes.NewReader(trimmed))
	if err != nil {
		return ""
	}
	var found string
	var walk func(*xhtml.Node)
	walk = func(n *xhtml.Node) {
		if found != "" || n == nil {
			return
		}
		for _, a := range n.Attr {
			if a.Key != "wire:snapshot" || a.Val == "" {
				continue
			}
			var snap struct {
				Data json.RawMessage `json:"data"`
			}
			if json.Unmarshal([]byte(a.Val), &snap) != nil || len(snap.Data) == 0 {
				continue
			}
			unwrapped, uErr := livewire.Unwrap(snap.Data)
			if uErr != nil {
				continue
			}
			var data map[string]any
			if json.Unmarshal(unwrapped, &data) == nil {
				if id := accountIdentityFromMap(data); id != "" {
					found = id
					return
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return found
}

func accountIdentityFromMap(m map[string]any) string {
	if len(m) == 0 {
		return ""
	}
	if d, ok := m["data"].(map[string]any); ok {
		if id := accountIdentityFromMap(d); id != "" {
			return id
		}
	}
	if u, ok := m["user"].(map[string]any); ok {
		if id := userIdentityString(u["id"]); id != "" {
			return "id:" + id
		}
		if email := normalizedEmailString(u["email"]); email != "" {
			return "email:" + email
		}
	}
	if id := userIdentityString(m["user_id"]); id != "" {
		return "id:" + id
	}
	if id := userIdentityString(m["userId"]); id != "" {
		return "id:" + id
	}
	return ""
}

func userIdentityString(v any) string {
	switch x := v.(type) {
	case string:
		s := strings.TrimSpace(x)
		if s != "" && s != "0" {
			return s
		}
	case float64:
		if x > 0 {
			return strconv.FormatInt(int64(x), 10)
		}
	case int64:
		if x > 0 {
			return strconv.FormatInt(x, 10)
		}
	case json.Number:
		s := strings.TrimSpace(x.String())
		if s != "" && s != "0" {
			return s
		}
	}
	return ""
}

func normalizedEmailString(v any) string {
	s, ok := v.(string)
	if !ok {
		return ""
	}
	s = strings.ToLower(strings.TrimSpace(s))
	if strings.Count(s, "@") == 1 && !strings.HasPrefix(s, "@") && !strings.HasSuffix(s, "@") {
		return s
	}
	return ""
}
