package cli

import (
	"testing"

	"github.com/mvanhorn/printing-press-library/library/marketing/pinclicks/internal/store"
	"github.com/spf13/cobra"
)

func TestCaptureBestEffortHonorsNoLocalData(t *testing.T) {
	t.Setenv("PINCLICKS_NO_LOCAL_DATA", "1")
	t.Setenv("HOME", t.TempDir())
	called := false
	cmd := &cobra.Command{}
	captureBestEffort(cmd, &rootFlags{}, func(*store.Store) error { called = true; return nil })
	if called {
		t.Fatal("snapshot save ran despite PINCLICKS_NO_LOCAL_DATA=1")
	}
}
