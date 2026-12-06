// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/xkcd/internal/client"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/xkcd/internal/store"
)

// xkcdCLIName is the data-dir name used for the local store.
const xkcdCLIName = "xkcd-pp-cli"

// xkcdMissingComic is the comic number xkcd intentionally never published
// (the page returns HTTP 404 as the joke).
const xkcdMissingComic = 404

// comicRec is one comic as stored locally and as emitted to callers.
type comicRec struct {
	Num        int    `json:"num"`
	Title      string `json:"title"`
	SafeTitle  string `json:"safe_title"`
	Alt        string `json:"alt"`
	Transcript string `json:"transcript,omitempty"`
	Img        string `json:"img"`
	Link       string `json:"link,omitempty"`
	News       string `json:"news,omitempty"`
	Year       string `json:"year"`
	Month      string `json:"month"`
	Day        string `json:"day"`
	Date       string `json:"date"`
	URL        string `json:"url"`
}

// rawComic mirrors the upstream info.0.json shape.
type rawComic struct {
	Num        int    `json:"num"`
	Title      string `json:"title"`
	SafeTitle  string `json:"safe_title"`
	Alt        string `json:"alt"`
	Transcript string `json:"transcript"`
	Img        string `json:"img"`
	Link       string `json:"link"`
	News       string `json:"news"`
	Year       string `json:"year"`
	Month      string `json:"month"`
	Day        string `json:"day"`
}

// comicPermalink returns the canonical web URL for a comic.
func comicPermalink(num int) string {
	return fmt.Sprintf("https://xkcd.com/%d/", num)
}

// isoDate turns xkcd's unpadded year/month/day strings into YYYY-MM-DD.
// Returns "" when any part is missing or non-numeric.
func isoDate(year, month, day string) string {
	y, err1 := strconv.Atoi(strings.TrimSpace(year))
	m, err2 := strconv.Atoi(strings.TrimSpace(month))
	d, err3 := strconv.Atoi(strings.TrimSpace(day))
	if err1 != nil || err2 != nil || err3 != nil || y <= 0 || m < 1 || m > 12 || d < 1 || d > 31 {
		return ""
	}
	return fmt.Sprintf("%04d-%02d-%02d", y, m, d)
}

// parseComic decodes an info.0.json body into a comicRec.
func parseComic(data json.RawMessage) (comicRec, error) {
	var r rawComic
	if err := json.Unmarshal(data, &r); err != nil {
		return comicRec{}, fmt.Errorf("decoding comic JSON: %w", err)
	}
	if r.Num <= 0 {
		return comicRec{}, fmt.Errorf("decoding comic JSON: missing num")
	}
	return comicRec{
		Num:        r.Num,
		Title:      cleanText(stripTags(r.Title)),
		SafeTitle:  cleanText(r.SafeTitle),
		Alt:        cleanText(r.Alt),
		Transcript: cleanText(r.Transcript),
		Img:        r.Img,
		Link:       r.Link,
		News:       r.News,
		Year:       r.Year,
		Month:      r.Month,
		Day:        r.Day,
		Date:       isoDate(r.Year, r.Month, r.Day),
		URL:        comicPermalink(r.Num),
	}, nil
}

var htmlTagRe = regexp.MustCompile(`<[^>]*>`)

// stripTags removes inline HTML some titles carry (e.g. #472's colored span).
func stripTags(s string) string {
	if !strings.Contains(s, "<") {
		return s
	}
	return strings.TrimSpace(htmlTagRe.ReplaceAllString(s, ""))
}

// cleanText repairs UTF-8 text that upstream double-encoded as Latin-1
// (e.g. "dear\u00e2\u0080\u0094did" -> "dear\u2014did"). Text is only rewritten
// when every rune fits in one byte and those bytes form valid UTF-8, so
// genuine Latin-1 text such as "café" is left alone.
func cleanText(s string) string {
	hasHigh := false
	for _, r := range s {
		if r > 0xFF {
			return s
		}
		if r >= 0x80 {
			hasHigh = true
		}
	}
	if !hasHigh {
		return s
	}
	b := make([]byte, 0, len(s))
	for _, r := range s {
		b = append(b, byte(r)) // #nosec G115 -- loop above returns early when r > 0xFF
	}
	if !utf8.Valid(b) {
		return s
	}
	return string(b)
}

// isNotFound reports whether err is an upstream HTTP 404.
func isNotFound(err error) bool {
	var apiErr *client.APIError
	if errors.As(err, &apiErr) {
		return apiErr.StatusCode == http.StatusNotFound
	}
	return false
}

// fetchComic fetches one comic live. num <= 0 fetches the current comic.
// found is false (with a nil error) when the comic does not exist (404).
func fetchComic(ctx context.Context, c *client.Client, num int) (comicRec, bool, error) {
	path := "/info.0.json"
	if num > 0 {
		path = fmt.Sprintf("/%d/info.0.json", num)
	}
	data, err := c.Get(ctx, path, map[string]string{})
	if err != nil {
		if isNotFound(err) {
			return comicRec{}, false, nil
		}
		return comicRec{}, false, err
	}
	rec, err := parseComic(data)
	if err != nil {
		return comicRec{}, false, err
	}
	return rec, true, nil
}

// xkcdDBPath resolves the --db override or the default store path.
func xkcdDBPath(override string) string {
	if strings.TrimSpace(override) != "" {
		return override
	}
	return defaultDBPath(xkcdCLIName)
}

// openXkcdStore opens the store read-write (running migrations).
func openXkcdStore(ctx context.Context, dbPath string) (*store.Store, error) {
	db, err := store.OpenWithContext(ctx, dbPath)
	if err != nil {
		return nil, fmt.Errorf("opening local store %s: %w", dbPath, err)
	}
	return db, nil
}

// openXkcdStoreIfExists opens an existing store read-only for lookups. It
// returns (nil, nil) when no store file exists yet. Commands that write the
// archive (sync, fresh) use openXkcdStore, which runs migrations.
func openXkcdStoreIfExists(ctx context.Context, dbPath string) (*store.Store, error) {
	if _, err := os.Stat(dbPath); os.IsNotExist(err) {
		return nil, nil
	}
	return store.OpenReadOnlyContext(ctx, dbPath)
}

// localLatestRaw returns the newest archived comic as JSON plus local
// provenance, in the same shape the live comics latest path prints.
func localLatestRaw(ctx context.Context, dbPath, reason string) (json.RawMessage, DataProvenance, error) {
	rec, ok, err := latestLocalComic(ctx, dbPath)
	if err != nil {
		return nil, DataProvenance{}, err
	}
	if !ok {
		return nil, DataProvenance{}, notFoundErr(fmt.Errorf("no comics in the local archive; run 'xkcd-pp-cli sync' first"))
	}
	data, err := json.Marshal(rec)
	if err != nil {
		return nil, DataProvenance{}, err
	}
	return data, DataProvenance{Source: "local", Reason: reason, ResourceType: "comics"}, nil
}

// ensureParentDir creates the directory that will hold path.
func ensureParentDir(path string) error {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		return os.MkdirAll(dir, 0o750)
	}
	return nil
}

// latestLocalComic returns the newest comic in the local archive.
func latestLocalComic(ctx context.Context, dbPath string) (comicRec, bool, error) {
	db, err := openXkcdStoreIfExists(ctx, xkcdDBPath(dbPath))
	if err != nil || db == nil {
		return comicRec{}, false, err
	}
	defer func() { _ = db.Close() }()
	recs, err := queryComics(ctx, db, `ORDER BY num DESC LIMIT 1`)
	if err != nil || len(recs) == 0 {
		return comicRec{}, false, err
	}
	return recs[0], true, nil
}

// archiveLiveComic best-effort saves one live comic JSON object into the
// xkcd_comics archive (the table search, cite and the local fallbacks read).
// It does nothing when XKCD_NO_LOCAL_DATA=1 or the body is not a comic; a
// failed save never fails the live read that already succeeded.
func archiveLiveComic(ctx context.Context, dbPath string, data json.RawMessage) {
	if localDataDisabled() {
		return
	}
	rec, err := parseComic(data)
	if err != nil {
		return
	}
	path := xkcdDBPath(dbPath)
	if err := ensureParentDir(path); err != nil {
		return
	}
	db, err := openXkcdStore(ctx, path)
	if err != nil {
		return
	}
	defer func() { _ = db.Close() }()
	_ = upsertComics(ctx, db, []comicRec{rec})
}

// upsertComics writes comics and their FTS rows in a single transaction.
func upsertComics(ctx context.Context, db *store.Store, recs []comicRec) error {
	if len(recs) == 0 {
		return nil
	}
	tx, err := db.DB().BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin upsert: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	now := time.Now().UTC().Format(time.RFC3339)
	for _, r := range recs {
		if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO xkcd_comics
			(num, title, safe_title, alt, transcript, img, link, news, year, month, day, pub_date, fetched_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			r.Num, r.Title, r.SafeTitle, r.Alt, r.Transcript, r.Img, r.Link, r.News,
			r.Year, r.Month, r.Day, isoDate(r.Year, r.Month, r.Day), now); err != nil {
			return fmt.Errorf("upsert comic %d: %w", r.Num, err)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM xkcd_comics_fts WHERE num = ?`, r.Num); err != nil {
			return fmt.Errorf("refresh search index for comic %d: %w", r.Num, err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO xkcd_comics_fts (num, title, safe_title, alt, transcript) VALUES (?, ?, ?, ?, ?)`,
			r.Num, r.Title, r.SafeTitle, r.Alt, r.Transcript); err != nil {
			return fmt.Errorf("index comic %d: %w", r.Num, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit upsert: %w", err)
	}
	return nil
}

const comicColumns = `num, title, safe_title, alt, transcript, img, link, news, year, month, day`

// scanComicRows drains rows into comicRecs and closes them.
func scanComicRows(rows *sql.Rows) ([]comicRec, error) {
	defer rows.Close()
	out := make([]comicRec, 0)
	for rows.Next() {
		var r comicRec
		if err := rows.Scan(&r.Num, &r.Title, &r.SafeTitle, &r.Alt, &r.Transcript, &r.Img, &r.Link, &r.News, &r.Year, &r.Month, &r.Day); err != nil {
			return nil, err
		}
		r.Title = cleanText(stripTags(r.Title))
		r.SafeTitle = cleanText(r.SafeTitle)
		r.Alt = cleanText(r.Alt)
		r.Transcript = cleanText(r.Transcript)
		r.Date = isoDate(r.Year, r.Month, r.Day)
		r.URL = comicPermalink(r.Num)
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// queryComics runs a SELECT over xkcd_comics with the given suffix clause.
func queryComics(ctx context.Context, db *store.Store, clause string, args ...any) ([]comicRec, error) {
	rows, err := db.DB().QueryContext(ctx, `SELECT `+comicColumns+` FROM xkcd_comics `+clause, args...)
	if err != nil {
		return nil, fmt.Errorf("querying local comics: %w", err)
	}
	return scanComicRows(rows)
}

// getLocalComic returns one stored comic.
func getLocalComic(ctx context.Context, db *store.Store, num int) (comicRec, bool, error) {
	recs, err := queryComics(ctx, db, `WHERE num = ?`, num)
	if err != nil || len(recs) == 0 {
		return comicRec{}, false, err
	}
	return recs[0], true, nil
}

// localComicStats returns the stored row count and highest number.
func localComicStats(ctx context.Context, db *store.Store) (count int, maxNum int, err error) {
	var maxN sql.NullInt64
	err = db.DB().QueryRowContext(ctx, `SELECT COUNT(*), MAX(num) FROM xkcd_comics`).Scan(&count, &maxN)
	if maxN.Valid {
		maxNum = int(maxN.Int64)
	}
	return count, maxNum, err
}

// metaGet / metaSet read and write small key/value state (e.g. the fresh cursor).
func metaGet(ctx context.Context, db *store.Store, key string) (string, bool, error) {
	var v string
	err := db.DB().QueryRowContext(ctx, `SELECT value FROM xkcd_meta WHERE key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return v, true, nil
}

func metaSet(ctx context.Context, db *store.Store, key, value string) error {
	_, err := db.DB().ExecContext(ctx, `INSERT OR REPLACE INTO xkcd_meta (key, value) VALUES (?, ?)`, key, value)
	return err
}

// hintIfLocalEmpty prints a stderr hint when the local archive is empty or
// was last synced long ago. Stdout stays machine-clean.
func hintIfLocalEmpty(cmd *cobra.Command, flags *rootFlags, db *store.Store, count int) {
	if count == 0 {
		fmt.Fprintln(cmd.ErrOrStderr(), "hint: the local xkcd archive is empty; run: xkcd-pp-cli sync")
		return
	}
	if flags == nil || flags.maxAge <= 0 {
		return
	}
	_, last, _, err := db.GetSyncState("comics")
	if err == nil && !last.IsZero() && time.Since(last) > flags.maxAge {
		fmt.Fprintf(cmd.ErrOrStderr(), "hint: local archive last synced %s ago; run: xkcd-pp-cli sync\n", time.Since(last).Round(time.Minute))
	}
}

// emptyMirrorResult handles a missing store file: stderr hint plus an empty
// machine result. Returns handled=true when the caller should return.
func emptyMirrorResult(cmd *cobra.Command, flags *rootFlags, dbPath string) error {
	fmt.Fprintf(cmd.ErrOrStderr(), "no local mirror at %s\nrun: xkcd-pp-cli sync --db %s\n", dbPath, dbPath)
	if !wantsHumanTable(cmd.OutOrStdout(), flags) {
		return printJSONFiltered(cmd.OutOrStdout(), make([]comicRec, 0), flags)
	}
	return nil
}

// imageHTTPClient is used for imgs.xkcd.com downloads (a different host
// from the JSON API base URL).
func imageHTTPClient(timeout time.Duration) *http.Client {
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	return &http.Client{Timeout: timeout}
}

// fetchImage downloads an image URL and returns its bytes.
func fetchImage(ctx context.Context, hc *http.Client, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "xkcd-pp-cli/0.1.0")
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s returned HTTP %d", url, resp.StatusCode)
	}
	const maxImage = 50 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxImage+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxImage {
		return nil, fmt.Errorf("GET %s: image larger than %d bytes", url, maxImage)
	}
	return data, nil
}

// safeImageBase returns the image URL's last path segment, reduced to a
// plain file name on every OS (no separators, no "..").
func safeImageBase(img string) string {
	name := img
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	name = strings.ReplaceAll(name, "..", "_")
	if name == "" || name == "." {
		return "image"
	}
	return name
}

// hasDownloadableImage reports whether a comic has a static image file.
// Interactive and special comics often point img at an empty or
// directory-like path.
func hasDownloadableImage(r comicRec) bool {
	img := strings.ToLower(strings.TrimSpace(r.Img))
	if img == "" || strings.HasSuffix(img, "/") {
		return false
	}
	for _, ext := range []string{".png", ".jpg", ".jpeg", ".gif"} {
		if strings.HasSuffix(img, ext) {
			return true
		}
	}
	return false
}

// repairComicJSON applies stripTags/cleanText to a raw comic object so the
// generated comics get/latest output matches the archive-backed commands.
// Anything that is not a JSON object is returned unchanged.
func repairComicJSON(data json.RawMessage) json.RawMessage {
	var obj map[string]any
	if err := json.Unmarshal(data, &obj); err != nil || obj == nil {
		return data
	}
	changed := false
	for k, v := range obj {
		s, ok := v.(string)
		if !ok {
			continue
		}
		fixed := cleanText(s)
		if k == "title" {
			fixed = cleanText(stripTags(s))
		}
		if fixed != s {
			obj[k] = fixed
			changed = true
		}
	}
	if !changed {
		return data
	}
	out, err := json.Marshal(obj)
	if err != nil {
		return data
	}
	return out
}
