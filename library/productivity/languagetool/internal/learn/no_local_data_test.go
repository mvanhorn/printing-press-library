// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package learn

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/productivity/languagetool/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/productivity/languagetool/internal/cliutil/testenv"
)

func TestJournalCaptureDisabledHonorsNoLocalData(t *testing.T) {
	testenv.Isolate(t, cliutil.StateDir)
	t.Setenv(cliutil.VerifyEnvVar, "")
	t.Setenv(cliutil.DogfoodEnvVar, "")
	t.Setenv(journalNoLearnEnvVar, "")
	t.Setenv(journalNoCaptureEnvVar, "")
	t.Setenv(journalNoLocalDataEnvVar, "")

	if JournalCaptureDisabled() {
		t.Fatal("JournalCaptureDisabled() = true with all disable switches unset")
	}

	t.Setenv(journalNoLocalDataEnvVar, "1")
	if !JournalCaptureDisabled() {
		t.Fatal("JournalCaptureDisabled() = false with LANGUAGETOOL_NO_LOCAL_DATA=1")
	}

	if err := AppendJournalEntry(JournalEntry{Cmd: []string{"check"}, ExitCode: 0}); err != nil {
		t.Fatalf("AppendJournalEntry: %v", err)
	}
	stateDir, err := cliutil.StateDir()
	if err != nil {
		t.Fatalf("StateDir: %v", err)
	}
	if _, err := os.Stat(filepath.Join(stateDir, journalDirName)); !os.IsNotExist(err) {
		t.Fatalf("learn journal dir created despite %s=1: %v", journalNoLocalDataEnvVar, err)
	}
}
