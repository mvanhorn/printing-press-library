package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNotebookADCStoreScopeChangesWithCredentialFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "fixture.json")
	t.Setenv("GOOGLE_APPLICATION_CREDENTIALS", file)
	cfg := &Config{BaseURL: "https://notebook.googleapis.com/"}
	writeADC := func(data string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	writeADC(`{"type":"authorized_user","fixture":"first"}`)
	first := cfg.StoreScopeCredential()
	if !cfg.NotebookADCConfigured() || !IsNotebookADCStoreIdentity(first) || cfg.StoreScopeLegacyCredential() != "" {
		t.Fatal("local ADC should have a dedicated scope with no legacy token scope")
	}
	if first != cfg.StoreScopeCredential() {
		t.Fatal("same ADC file did not keep the same store scope")
	}
	writeADC(`{"type":"authorized_user","fixture":"second"}`)
	if second := cfg.StoreScopeCredential(); !IsNotebookADCStoreIdentity(second) || second == first {
		t.Fatal("replaced ADC file should use a distinct store scope")
	}
	cfg.BaseURL = "https://example.org"
	if cfg.NotebookADCConfigured() || cfg.StoreScopeCredential() != "" {
		t.Fatal("ADC should not configure a foreign API origin")
	}
}

func TestNotebookADCPathIgnoresUnresolvedMCPBPlaceholder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("APPDATA", home)
	t.Setenv("GOOGLE_APPLICATION_CREDENTIALS", "${user_config.google_application_credentials}")
	got := notebookADCPath()
	if got == "" || got == "${user_config.google_application_credentials}" {
		t.Fatalf("expected default ADC path when placeholder is unresolved, got %q", got)
	}
	if !filepath.IsAbs(got) {
		t.Fatalf("expected absolute default ADC path, got %q", got)
	}
}
