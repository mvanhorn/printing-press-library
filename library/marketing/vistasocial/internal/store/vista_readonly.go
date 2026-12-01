package store

import (
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
)

// vistaSQLiteFileURL treats every dbPath as a filesystem path, never as a
// caller-supplied URI. Both writers and readers must address the same literal
// file when its name contains URI delimiters or percent escapes.
func vistaSQLiteFileURL(dbPath string) (url.URL, error) {
	absolute, err := filepath.Abs(dbPath)
	if err != nil {
		return url.URL{}, err
	}
	path := filepath.ToSlash(absolute)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return url.URL{Scheme: "file", Path: path}, nil
}

func vistaWriteSQLiteDSN(dbPath string) (string, error) {
	u, err := vistaSQLiteFileURL(dbPath)
	if err != nil {
		return "", err
	}
	q := url.Values{"mode": {"rwc"}, "_txlock": {"immediate"}}
	// The pragma value order matters: engage busy_timeout before changing
	// journal mode so concurrent first-run writers can wait for their peer.
	for _, pragma := range []string{"busy_timeout(5000)", "journal_mode(WAL)", "synchronous(NORMAL)", "foreign_keys(ON)", "temp_store(MEMORY)", "mmap_size(0)"} {
		q.Add("_pragma", pragma)
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// vistaReadOnlySQLiteDSN escapes before adding fixed query parameters so a
// filename cannot override mode=ro or select a different database.
func vistaReadOnlySQLiteDSN(dbPath string, busyTimeoutMillis int) (string, error) {
	u, err := vistaSQLiteFileURL(dbPath)
	if err != nil {
		return "", err
	}
	q := url.Values{"mode": {"ro"}}
	for _, pragma := range []string{
		fmt.Sprintf("busy_timeout(%d)", busyTimeoutMillis),
		"foreign_keys(ON)", "temp_store(MEMORY)", "mmap_size(0)", "query_only(ON)",
	} {
		q.Add("_pragma", pragma)
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}
