package captcha

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestClearCrashRestoreResetsExitType(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "Default"), 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "Default", "Preferences")
	if err := os.WriteFile(path, []byte(`{"profile":{"exit_type":"Crashed","exited_cleanly":false},"other":1}`), 0o600); err != nil {
		t.Fatal(err)
	}

	clearCrashRestore(dir)

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var prefs map[string]any
	if err := json.Unmarshal(raw, &prefs); err != nil {
		t.Fatal(err)
	}
	profile, ok := prefs["profile"].(map[string]any)
	if !ok {
		t.Fatalf("profile missing from Preferences: %s", raw)
	}
	if profile["exit_type"] != "Normal" {
		t.Errorf("exit_type = %v, want Normal", profile["exit_type"])
	}
	if profile["exited_cleanly"] != true {
		t.Errorf("exited_cleanly = %v, want true", profile["exited_cleanly"])
	}
	if prefs["other"] != float64(1) {
		t.Errorf("unrelated keys dropped: %v", prefs)
	}
}

func TestClearCrashRestoreMissingFileIsNoop(t *testing.T) {
	clearCrashRestore(t.TempDir())
	clearCrashRestore("")
}
