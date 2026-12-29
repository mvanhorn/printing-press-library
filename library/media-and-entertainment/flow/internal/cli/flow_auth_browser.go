// Copyright 2026 github-actionsbot and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

// Native Chromium cookie reader for `auth login --browser` on macOS.
//
// The generated login reads Chrome only, through an external tool
// (pycookiecheat, cookies, cookie-scoop-cli). This reader covers Chrome,
// Brave, Edge, Arc and Chromium without any tool: it copies the profile's
// Cookies database to a private temp dir, reads the google.com and
// flow.google.com rows, and decrypts them with the browser's "Safe Storage"
// password from the login keychain (macOS asks the user to allow that
// once). Cookie values are never printed or logged. On other systems, or
// when no browser profile has a Google session, login falls back to the
// generated tool chain.

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/sha1"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
)

// chromiumBrowser is one Chromium-based browser's macOS layout.
type chromiumBrowser struct {
	Key     string // --browser value
	Name    string // display name
	DataDir string // under ~/Library/Application Support
	Service string // keychain service holding the cookie password
	Account string // keychain account
}

// nativeBrowsers is the auto-detect order.
var nativeBrowsers = []chromiumBrowser{
	{"chrome", "Chrome", "Google/Chrome", "Chrome Safe Storage", "Chrome"},
	{"brave", "Brave", "BraveSoftware/Brave-Browser", "Brave Safe Storage", "Brave"},
	{"edge", "Edge", "Microsoft Edge", "Microsoft Edge Safe Storage", "Microsoft Edge"},
	{"arc", "Arc", "Arc/User Data", "Arc Safe Storage", "Arc"},
	{"chromium", "Chromium", "Chromium", "Chromium Safe Storage", "Chromium"},
}

func nativeBrowserKeys() []string {
	keys := make([]string, 0, len(nativeBrowsers))
	for _, b := range nativeBrowsers {
		keys = append(keys, b.Key)
	}
	return keys
}

// Test seams: the OS check, the Application Support root and the keychain.
var (
	nativeCookiesSupported = func() bool { return runtime.GOOS == "darwin" }
	nativeBrowserRoot      = func() (string, error) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, "Library", "Application Support"), nil
	}
	keychainPassword = func(service, account string) (string, error) {
		cmd := exec.Command("security", "find-generic-password", "-w", "-s", service, "-a", account)
		var out, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &stderr
		if err := cmd.Run(); err != nil {
			return "", fmt.Errorf("reading %q from the login keychain failed (allow access when macOS asks): %v", service, err)
		}
		return strings.TrimRight(out.String(), "\r\n"), nil
	}
)

// cookieHosts are the cookie host keys a Flow session needs.
var cookieHosts = []string{".google.com", "google.com", "flow.google.com", ".flow.google.com"}

// resolveLoginBrowser turns --chrome / --browser [name] into a browser key
// ("" when neither was given; "auto" to detect). `--browser brave` leaves
// "brave" as an argument because --browser may also be given alone.
func resolveLoginBrowser(chrome bool, browser string, args []string) (string, error) {
	if browser == "auto" && len(args) == 1 {
		browser = strings.ToLower(strings.TrimSpace(args[0]))
	} else if len(args) > 0 {
		return "", fmt.Errorf("unexpected argument %q (use --browser <name>)", args[0])
	}
	browser = strings.ToLower(strings.TrimSpace(browser))
	if chrome {
		if browser != "" && browser != "auto" && browser != "chrome" {
			return "", fmt.Errorf("--chrome conflicts with --browser %s", browser)
		}
		return "chrome", nil
	}
	if browser == "" || browser == "auto" {
		return browser, nil
	}
	for _, b := range nativeBrowsers {
		if b.Key == browser {
			return browser, nil
		}
	}
	return "", fmt.Errorf("unknown browser %q; use one of: auto, %s", browser, strings.Join(nativeBrowserKeys(), ", "))
}

// errNativeFallback means the native reader does not apply (not macOS, or no
// matching browser profile); the caller tries the cookie tools instead.
var errNativeFallback = errors.New("native browser cookie reader not applicable")

type nativeProfile struct {
	browser  chromiumBrowser
	dir      string // profile dir name, e.g. "Default"
	display  string
	cookies  string // Cookies database path
	required int    // required cookie names present
}

// nativeBrowserCookies returns a Cookie header for domain read from the
// chosen browser ("auto" picks the profile with the most Flow session
// cookies across installed browsers). profile selects a profile dir or its
// display name.
func nativeBrowserCookies(w io.Writer, browser, profile string, required []string) (string, error) {
	if !nativeCookiesSupported() {
		return "", errNativeFallback
	}
	root, err := nativeBrowserRoot()
	if err != nil {
		return "", errNativeFallback
	}
	var candidates []nativeProfile
	for _, b := range nativeBrowsers {
		if browser != "auto" && browser != b.Key {
			continue
		}
		dataDir := filepath.Join(root, b.DataDir)
		entries, err := os.ReadDir(dataDir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() || (e.Name() != "Default" && !strings.HasPrefix(e.Name(), "Profile ")) {
				continue
			}
			db := ""
			for _, rel := range []string{filepath.Join("Network", "Cookies"), "Cookies"} {
				if st, err := os.Stat(filepath.Join(dataDir, e.Name(), rel)); err == nil && !st.IsDir() {
					db = filepath.Join(dataDir, e.Name(), rel)
					break
				}
			}
			if db == "" {
				continue
			}
			p := nativeProfile{browser: b, dir: e.Name(), cookies: db,
				display: readProfileDisplayName(filepath.Join(dataDir, e.Name(), "Preferences"))}
			if profile != "" && !strings.EqualFold(profile, p.dir) && !strings.EqualFold(profile, p.display) {
				continue
			}
			p.required = countCookieNames(db, required)
			candidates = append(candidates, p)
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].required > candidates[j].required })
	if len(candidates) == 0 || candidates[0].required == 0 {
		if browser == "auto" || browser == "chrome" {
			return "", errNativeFallback
		}
		what := browser
		if profile != "" {
			what += " profile " + strconv.Quote(profile)
		}
		return "", fmt.Errorf("no %s profile has a Google session; sign in to https://flow.google.com in it first", what)
	}
	p := candidates[0]
	label := p.dir
	if p.display != "" && p.display != p.dir {
		label += " (" + p.display + ")"
	}
	fmt.Fprintf(w, "Reading cookies from %s profile %s...\n", p.browser.Name, label)
	password, err := keychainPassword(p.browser.Service, p.browser.Account)
	if err != nil {
		return "", err
	}
	values, err := readChromiumCookies(p.cookies, password, cookieHosts)
	if err != nil {
		return "", fmt.Errorf("reading %s cookies: %w", p.browser.Name, err)
	}
	names := make([]string, 0, len(values))
	for n := range values {
		names = append(names, n)
	}
	sort.Strings(names)
	parts := make([]string, 0, len(names))
	for _, n := range names {
		parts = append(parts, n+"="+values[n])
	}
	return strings.Join(parts, "; "), nil
}

// copyCookieDB copies a Cookies database (plus WAL/SHM) into a private temp
// dir; the caller removes the returned dir.
func copyCookieDB(src string) (dir, path string, err error) {
	dir, err = os.MkdirTemp("", "pp-cookie-read-")
	if err != nil {
		return "", "", err
	}
	path = filepath.Join(dir, "cookies.db")
	if err := copyFileIfExists(src, path); err != nil {
		os.RemoveAll(dir)
		return "", "", err
	}
	_ = copyFileIfExists(src+"-wal", path+"-wal")
	_ = copyFileIfExists(src+"-shm", path+"-shm")
	return dir, path, nil
}

// countCookieNames counts how many of names exist for the Flow hosts,
// without decrypting anything.
func countCookieNames(dbPath string, names []string) int {
	dir, path, err := copyCookieDB(dbPath)
	if err != nil {
		return 0
	}
	defer os.RemoveAll(dir)
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		return 0
	}
	defer db.Close()
	q, args := hostQuery("SELECT DISTINCT name FROM cookies", cookieHosts)
	rows, err := db.Query(q, args...)
	if err != nil {
		return 0
	}
	defer rows.Close()
	want := map[string]bool{}
	for _, n := range names {
		want[n] = true
	}
	n := 0
	for rows.Next() {
		var name string
		if rows.Scan(&name) == nil && want[name] {
			n++
		}
	}
	return n
}

func hostQuery(prefix string, hosts []string) (string, []any) {
	ph := make([]string, len(hosts))
	args := make([]any, len(hosts))
	for i, h := range hosts {
		ph[i], args[i] = "?", h
	}
	return prefix + " WHERE host_key IN (" + strings.Join(ph, ",") + ")", args
}

// readChromiumCookies decrypts the cookies of hosts in a Chromium Cookies
// database with the browser's Safe Storage password. A cookie set on a
// more specific host wins over the same name on a parent domain.
func readChromiumCookies(dbPath, password string, hosts []string) (map[string]string, error) {
	dir, path, err := copyCookieDB(dbPath)
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		return nil, err
	}
	defer db.Close()
	metaVersion := 0
	var v string
	if db.QueryRow(`SELECT value FROM meta WHERE key = 'version'`).Scan(&v) == nil {
		metaVersion, _ = strconv.Atoi(strings.TrimSpace(v))
	}
	key, err := pbkdf2.Key(sha1.New, password, []byte("saltysalt"), 1003, 16)
	if err != nil {
		return nil, err
	}
	q, args := hostQuery("SELECT host_key, name, value, encrypted_value FROM cookies", hosts)
	rows, err := db.Query(q, args...)
	if err != nil {
		return nil, fmt.Errorf("reading the cookies table: %w", err)
	}
	defer rows.Close()
	out := map[string]string{}
	specificity := map[string]int{}
	for rows.Next() {
		var host, name, plain string
		var enc []byte
		if err := rows.Scan(&host, &name, &plain, &enc); err != nil {
			return nil, err
		}
		val := plain
		if len(enc) > 0 {
			val, err = decryptChromiumCookie(enc, key, metaVersion, host)
			if err != nil {
				// Name the cookie, never its value.
				return nil, fmt.Errorf("decrypting cookie %s for %s: %w", name, host, err)
			}
		}
		rank := len(strings.TrimPrefix(host, "."))
		if prev, seen := specificity[name]; seen && prev > rank {
			continue
		}
		specificity[name] = rank
		out[name] = val
	}
	return out, rows.Err()
}

// decryptChromiumCookie decrypts one macOS "v10" cookie value: AES-128-CBC,
// IV of 16 spaces, PKCS#7 padding. Databases at meta version 24 or later
// prefix the plaintext with SHA-256(host_key).
func decryptChromiumCookie(enc, key []byte, metaVersion int, host string) (string, error) {
	if !bytes.HasPrefix(enc, []byte("v10")) {
		return "", fmt.Errorf("unsupported cookie encryption (prefix %q)", string(enc[:min(3, len(enc))]))
	}
	data := enc[3:]
	if len(data) == 0 || len(data)%aes.BlockSize != 0 {
		return "", errors.New("ciphertext is not a whole number of blocks")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	plain := make([]byte, len(data))
	cipher.NewCBCDecrypter(block, bytes.Repeat([]byte(" "), aes.BlockSize)).CryptBlocks(plain, data)
	pad := int(plain[len(plain)-1])
	if pad < 1 || pad > aes.BlockSize || pad > len(plain) || !bytes.Equal(plain[len(plain)-pad:], bytes.Repeat([]byte{byte(pad)}, pad)) {
		return "", errors.New("bad padding (wrong keychain password?)")
	}
	plain = plain[:len(plain)-pad]
	if metaVersion >= 24 {
		if len(plain) < sha256.Size {
			return "", errors.New("value shorter than its host digest")
		}
		sum := sha256.Sum256([]byte(host))
		if !bytes.Equal(plain[:sha256.Size], sum[:]) {
			return "", errors.New("host digest mismatch")
		}
		plain = plain[sha256.Size:]
	}
	return string(plain), nil
}

// cookieToolMissingNote is doctor's cookie_tool line when no external
// cookie tool is installed.
func cookieToolMissingNote() string {
	note := "not found (optional; install one of: pip install pycookiecheat, brew install barnardb/cookies/cookies, cargo install cookie-scoop-cli"
	if nativeCookiesSupported() {
		note += "; on macOS `auth login --browser` reads Chrome, Brave, Edge, Arc and Chromium without one"
	} else {
		note += "; or use `auth login --cookies-file`"
	}
	return note + ")"
}
