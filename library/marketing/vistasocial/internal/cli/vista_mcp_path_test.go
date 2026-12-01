package cli

import (
	"path/filepath"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/store"
	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/vista"
)

func TestVistaMCPStoreReadsTheScopedCLIMirror(t *testing.T) {
	for _, mode := range []string{"oauth", "rest"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv("VISTASOCIAL_HOME", t.TempDir())
			t.Setenv("VISTA_SOCIAL_API_KEY", "")
			restore, err := cliutil.SetHomeOverride("")
			if err != nil {
				t.Fatal(err)
			}
			defer restore()
			if mode == "rest" {
				t.Setenv("VISTA_SOCIAL_API_KEY", "scope-path-test-credential")
			} else if err := vista.SaveCredentials("", &vista.Credentials{
				AccessToken: "scope-path-test-token", ClientID: "public-test",
				SessionID: "00000000000000000000000000000001",
			}); err != nil {
				t.Fatal(err)
			}
			cliPath, err := vistaDefaultDBPath("")
			if err != nil {
				t.Fatal(err)
			}
			writer, err := store.Open(cliPath)
			if err != nil {
				t.Fatal(err)
			}
			_, err = writer.DB().Exec(`INSERT INTO resources (id, resource_type, data) VALUES ('scoped-record', 'profiles', '{"id":"scoped-record"}')`)
			closeErr := writer.Close()
			if err != nil || closeErr != nil {
				t.Fatalf("seed mirror: insert=%v close=%v", err, closeErr)
			}
			mcpPath, err := MCPStorePath()
			if err != nil || mcpPath != cliPath {
				t.Fatalf("MCP path=%q, CLI path=%q, err=%v", mcpPath, cliPath, err)
			}
			reader, err := store.OpenReadOnly(mcpPath)
			if err != nil {
				t.Fatal(err)
			}
			defer reader.Close()
			var id string
			if err := reader.DB().QueryRow(`SELECT id FROM resources`).Scan(&id); err != nil || id != "scoped-record" {
				t.Fatalf("MCP did not read the CLI mirror: id=%q err=%v", id, err)
			}
			if mode == "oauth" {
				if err := vista.SaveCredentials("", &vista.Credentials{
					AccessToken: "other-scope-test-token", ClientID: "public-test",
					SessionID: "00000000000000000000000000000002",
				}); err != nil {
					t.Fatal(err)
				}
				other, err := MCPStorePath()
				if err != nil || other == cliPath || filepath.Base(other) == "data.db" {
					t.Fatalf("new OAuth session reused the old mirror: path=%q err=%v", other, err)
				}
			}
		})
	}
}
