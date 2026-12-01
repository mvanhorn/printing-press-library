package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/ai/gemini-notebook/internal/config"
)

func TestNotebookADCStoreBypassesExistingUnscopedStore(t *testing.T) {
	dir := t.TempDir()
	unscoped := filepath.Join(dir, "data.db")
	if err := os.WriteFile(unscoped, []byte("old fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	identity := config.NotebookADCFileIdentity([]byte("local ADC test fixture"))
	setDefaultDBScopeIdentity(identity, "", "https://notebook.googleapis.com")
	t.Cleanup(func() { setDefaultDBScopeIdentity("", "", "") })

	want := filepath.Join(dir, "data-"+hashDefaultDBScope(identity)+".db")
	if got := defaultDBPathInDir(dir); got != want {
		t.Fatalf("defaultDBPathInDir = %q; want new ADC-specific path %q", got, want)
	}
}
