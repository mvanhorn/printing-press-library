// Copyright 2026 André Lamelas and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written: read El Corte Inglés (.pt/.es) cookies straight from Chrome's on-disk
// cookie store on macOS (Keychain "Chrome Safe Storage" + AES-128-CBC), so
// `auth login --chrome` needs no Python/Rust cookie tool.

package cli

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/sha1" // #nosec G505 -- Chrome derives its cookie key with PBKDF2-SHA1; not our choice
	"database/sql"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	_ "modernc.org/sqlite"
)

const eciSessionCookie = "msh.sid"

func chromeDecrypt(enc, key []byte, hostPrefix bool) string {
	if len(enc) < 3 || (string(enc[:3]) != "v10" && string(enc[:3]) != "v11") {
		return string(enc)
	}
	ct := enc[3:]
	if len(ct) == 0 || len(ct)%aes.BlockSize != 0 {
		return ""
	}
	b, err := aes.NewCipher(key)
	if err != nil {
		return ""
	}
	iv := []byte(strings.Repeat(" ", aes.BlockSize))
	pt := make([]byte, len(ct))
	cipher.NewCBCDecrypter(b, iv).CryptBlocks(pt, ct)
	if p := int(pt[len(pt)-1]); p > 0 && p <= aes.BlockSize && p <= len(pt) {
		pt = pt[:len(pt)-p]
	}
	// Chrome >= 130 prefixes the plaintext with SHA256(host_key).
	if hostPrefix && len(pt) >= 32 {
		pt = pt[32:]
	}
	return string(pt)
}

// readChromeCookies returns a Cookie header with every cookie Chrome holds for
// the site domain (".elcorteingles.pt" or ".elcorteingles.es"), from the
// profile that has a session cookie. profile "" picks automatically.
func readChromeCookies(profile, domain string) (string, string, error) {
	if runtime.GOOS != "darwin" {
		return "", "", fmt.Errorf("native Chrome cookie import is macOS-only; use --cookies-file")
	}
	home, _ := os.UserHomeDir()
	base := filepath.Join(home, "Library", "Application Support", "Google", "Chrome")
	out, err := exec.Command("security", "find-generic-password", "-a", "Chrome", "-s", "Chrome Safe Storage", "-w").Output()
	if err != nil {
		return "", "", fmt.Errorf("reading Chrome Safe Storage key from Keychain: %w", err)
	}
	key, err := pbkdf2.Key(sha1.New, strings.TrimSpace(string(out)), []byte("saltysalt"), 1003, 16)
	if err != nil {
		return "", "", err
	}
	// Chrome >= 96 keeps the DB at <profile>/Network/Cookies; older at <profile>/Cookies.
	newer, _ := filepath.Glob(filepath.Join(base, "*", "Network", "Cookies"))
	older, _ := filepath.Glob(filepath.Join(base, "*", "Cookies"))
	profileOf := func(p string) string {
		d := filepath.Dir(p)
		if filepath.Base(d) == "Network" {
			d = filepath.Dir(d)
		}
		return filepath.Base(d)
	}
	dbs := append(newer, older...)
	sort.SliceStable(dbs, func(i, j int) bool { return profileOf(dbs[i]) == "Default" && profileOf(dbs[j]) != "Default" })
	for _, p := range dbs {
		name := profileOf(p)
		if profile != "" && !strings.EqualFold(name, profile) {
			continue
		}
		header, ok := readCookieDB(p, key, domain)
		if ok {
			return header, name, nil
		}
	}
	return "", "", fmt.Errorf("no Chrome profile has a logged-in %s session (cookie %s); log in at https://www%s/supermercado/ in Chrome first", domain, eciSessionCookie, domain)
}

func readCookieDB(path string, key []byte, domain string) (string, bool) {
	data, err := os.ReadFile(path) // #nosec G304 -- path comes from a Glob under Chrome's own profile dir; copy because Chrome locks the live file
	if err != nil {
		return "", false
	}
	tmp, err := os.CreateTemp("", "eci-ck-*.db")
	if err != nil {
		return "", false
	}
	defer os.Remove(tmp.Name())
	_, werr := tmp.Write(data)
	if cerr := tmp.Close(); werr != nil || cerr != nil {
		return "", false
	}
	db, err := sql.Open("sqlite", "file:"+tmp.Name()+"?mode=ro")
	if err != nil {
		return "", false
	}
	defer db.Close()
	var version int
	_ = db.QueryRow(`SELECT value FROM meta WHERE key='version'`).Scan(&version)
	rows, err := db.Query(`SELECT name, value, encrypted_value FROM cookies WHERE host_key IN (?, ?) OR host_key LIKE ? ORDER BY length(host_key) DESC`, strings.TrimPrefix(domain, "."), domain, "%"+domain)
	if err != nil {
		return "", false
	}
	defer rows.Close()
	seen := map[string]bool{}
	var parts []string
	hasSession := false
	for rows.Next() {
		var n, v string
		var enc []byte
		if rows.Scan(&n, &v, &enc) != nil || seen[n] {
			continue
		}
		if v == "" {
			v = chromeDecrypt(enc, key, version >= 24)
		}
		if v == "" || strings.ContainsAny(v, "\x00\r\n;") {
			continue
		}
		seen[n] = true
		parts = append(parts, n+"="+v)
		if n == eciSessionCookie {
			hasSession = true
		}
	}
	return strings.Join(parts, "; "), hasSession
}
