package config

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/ai/gemini-notebook/internal/cliutil"
)

const googleNotebookHost = "notebook.googleapis.com"

func IsGoogleNotebookOrigin(u *url.URL) bool {
	return u != nil && u.Scheme == "https" && strings.EqualFold(u.Hostname(), googleNotebookHost) &&
		(u.Port() == "" || u.Port() == "443") && u.User == nil
}

const maxNotebookADCBytes = 4 << 20

func notebookADCPath() string {
	if path := strings.TrimSpace(cliutil.EnvOverride("GOOGLE_APPLICATION_CREDENTIALS")); path != "" {
		return path
	}
	if runtime.GOOS == "windows" {
		if appData := os.Getenv("APPDATA"); appData != "" {
			return filepath.Join(appData, "gcloud", "application_default_credentials.json")
		}
		return ""
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", "gcloud", "application_default_credentials.json")
}

func (c *Config) NotebookADCConfigured() bool {
	if c == nil || c.CredentialRouteBlocked() || c.HasCredentialRefusals() {
		return false
	}
	origin, err := url.Parse(c.BaseURL)
	if err != nil || !IsGoogleNotebookOrigin(origin) {
		return false
	}
	info, err := os.Stat(notebookADCPath())
	return err == nil && info.Mode().IsRegular() && info.Size() > 0 && info.Size() <= maxNotebookADCBytes
}

const notebookADCStorePrefix = "google-adc:"

func IsNotebookADCStoreIdentity(identity string) bool {
	return strings.HasPrefix(identity, notebookADCStorePrefix)
}

func init() {
	StoreScopeIdentity = notebookADCStoreIdentity
}

func notebookADCStoreIdentity(c *Config) string {
	if !c.NotebookADCConfigured() || c.CredentialConfigured() {
		return ""
	}
	raw, err := ReadNotebookADCFile()
	if err != nil {
		return ""
	}
	return NotebookADCFileIdentity(raw)
}

// ReadNotebookADCFile returns a bounded snapshot of the local ADC file. Callers
// use it only for a configured request to the official Google Notebook origin.
func ReadNotebookADCFile() ([]byte, error) {
	path := notebookADCPath()
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > maxNotebookADCBytes {
		return nil, errors.New("a readable local ADC file is required")
	}
	cleanPath := filepath.Clean(path)
	f, err := os.Open(cleanPath) // #nosec G304 -- standard Google ADC credential path validated as regular file <= 4 MiB
	if err != nil {
		return nil, errors.New("a readable local ADC file is required")
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxNotebookADCBytes+1))
	if err != nil || len(raw) == 0 || len(raw) > maxNotebookADCBytes {
		return nil, errors.New("a readable local ADC file is required")
	}
	return raw, nil
}

func NotebookADCFileIdentity(raw []byte) string {
	digest := sha256.Sum256(raw)
	return notebookADCStorePrefix + hex.EncodeToString(digest[:])
}
