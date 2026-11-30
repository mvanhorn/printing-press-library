package store

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func seedVistaReadOnlyFixture(t *testing.T, path string, version int) {
	t.Helper()
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(path)}
	u.RawQuery = "mode=rwc"
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE readonly_probe (value TEXT); INSERT INTO readonly_probe VALUES ('original')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(fmt.Sprintf("PRAGMA user_version=%d", version)); err != nil {
		t.Fatal(err)
	}
}

func TestVistaReadOnlySQLitePathsCannotOverrideMode(t *testing.T) {
	for _, name := range []string{"normal.db", "literal?mode=rw&ignored=", "cover #one%.db", "cover?mode=rw#fragment.db"} {
		t.Run(name, func(t *testing.T) {
			if runtime.GOOS == "windows" && strings.Contains(name, "?") {
				t.Skip("Windows does not allow literal question marks in filenames")
			}
			path := filepath.Join(t.TempDir(), name)
			seedVistaReadOnlyFixture(t, path, StoreSchemaVersion)
			// A relative filesystem path must keep the same escaping and mode.
			cwd, err := os.Getwd()
			if err != nil {
				t.Fatal(err)
			}
			relative, err := filepath.Rel(cwd, path)
			if err != nil {
				t.Fatal(err)
			}
			for _, input := range []string{path, relative} {
				s, err := OpenReadOnly(input)
				if err != nil {
					t.Fatalf("open literal path: %v", err)
				}
				var value string
				if err := s.DB().QueryRow(`SELECT value FROM readonly_probe`).Scan(&value); err != nil || value != "original" {
					t.Fatalf("wrong database: value=%q err=%v", value, err)
				}
				for _, query := range []string{
					`INSERT INTO readonly_probe VALUES ('changed')`,
					`WITH x AS (SELECT 'changed' AS value) INSERT INTO readonly_probe SELECT value FROM x`,
				} {
					if _, err := s.DB().Exec(query); err == nil || !strings.Contains(strings.ToLower(err.Error()), "readonly") {
						t.Fatalf("read-only write returned %v", err)
					}
				}
				// mode=ro remains in force even if a caller disables query_only.
				conn, err := s.DB().Conn(context.Background())
				if err != nil {
					t.Fatal(err)
				}
				if _, err := conn.ExecContext(context.Background(), "PRAGMA query_only=OFF"); err != nil {
					t.Fatal(err)
				}
				if _, err := conn.ExecContext(context.Background(), `INSERT INTO readonly_probe VALUES ('changed')`); err == nil {
					t.Fatal("mode=ro was not enforced after disabling query_only")
				}
				_ = conn.Close()
				_ = s.Close()
			}
		})
	}
}

func TestVistaReadOnlySchemaProbeUsesTheLiteralPath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not allow literal question marks in filenames")
	}
	path := filepath.Join(t.TempDir(), "newer?mode=rw&ignored=#version.db")
	seedVistaReadOnlyFixture(t, path, StoreSchemaVersion+1)
	if err := rejectNewerSchemaBeforeJournalMode(context.Background(), path); err == nil || !strings.Contains(err.Error(), "newer than supported") {
		t.Fatalf("schema probe missed newer literal database: %v", err)
	}
}

func TestVistaReadOnlySQLiteRejectsURIQuerySuffixAsAPath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "existing.db")
	seedVistaReadOnlyFixture(t, path, StoreSchemaVersion)
	if s, err := OpenReadOnly(path + "?mode=rw&ignored="); err == nil {
		_ = s.Close()
		t.Fatal("URI suffix retargeted the existing database instead of a literal filename")
	}
}

func TestVistaWriteReadRoundTripUsesLiteralPrivateFilename(t *testing.T) {
	for _, name := range []string{"normal.db", "literal?scope.db", "fragment#scope.db", "percent%scope.db", "literal?mode=ro&ignored=#%.db"} {
		t.Run(name, func(t *testing.T) {
			if runtime.GOOS == "windows" && strings.Contains(name, "?") {
				t.Skip("Windows disallows literal question marks")
			}
			path := filepath.Join(t.TempDir(), name)
			cwd, err := os.Getwd()
			if err != nil {
				t.Fatal(err)
			}
			relative, err := filepath.Rel(cwd, path)
			if err != nil {
				t.Fatal(err)
			}
			for _, input := range []string{path, relative} {
				writer, err := OpenWithContext(context.Background(), input)
				if err != nil {
					t.Fatalf("open literal writable path: %v", err)
				}
				if err := writer.Upsert("probe", "literal-record", []byte(`{"id":"literal-record","name":"synthetic"}`)); err != nil {
					writer.Close()
					t.Fatal(err)
				}
				info, err := os.Stat(path)
				if err != nil {
					writer.Close()
					t.Fatalf("writer opened a different filename: %v", err)
				}
				if runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
					writer.Close()
					t.Fatalf("actual database mode=%#o", info.Mode().Perm())
				}
				for _, suffix := range []string{"-wal", "-shm", "-journal"} {
					if sidecar, err := os.Stat(path + suffix); err == nil && runtime.GOOS != "windows" && sidecar.Mode().Perm() != 0600 {
						writer.Close()
						t.Fatalf("actual sidecar %s mode=%#o", suffix, sidecar.Mode().Perm())
					}
				}
				if err := writer.Close(); err != nil {
					t.Fatal(err)
				}
				reader, err := OpenReadOnly(input)
				if err != nil {
					t.Fatalf("reader cannot reopen writer's literal path: %v", err)
				}
				var value string
				err = reader.DB().QueryRow(`SELECT json_extract(data,'$.name') FROM resources WHERE resource_type='probe' AND id='literal-record'`).Scan(&value)
				if closeErr := reader.Close(); err != nil || closeErr != nil || value != "synthetic" {
					t.Fatalf("round trip returned wrong database: value=%q read=%v close=%v", value, err, closeErr)
				}
			}
			if prefix, _, found := strings.Cut(name, "?"); found {
				if _, err := os.Stat(filepath.Join(filepath.Dir(path), prefix)); !os.IsNotExist(err) {
					t.Fatal("writer also created a truncated query-prefix filename")
				}
			}
		})
	}
}
