// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package lt

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

const schema = `
CREATE TABLE IF NOT EXISTS lt_runs (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  created_at TEXT NOT NULL,
  command TEXT NOT NULL,
  language TEXT,
  files TEXT,
  words INTEGER NOT NULL DEFAULT 0,
  match_count INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS lt_matches (
  run_id INTEGER NOT NULL,
  file TEXT, line INTEGER, col INTEGER,
  byte_offset INTEGER, byte_length INTEGER,
  rule_id TEXT, sub_id TEXT, rule_description TEXT,
  category_id TEXT, category_name TEXT, issue_type TEXT,
  message TEXT, short_message TEXT, replacements TEXT,
  matched_text TEXT, sentence TEXT, fingerprint TEXT
);
CREATE INDEX IF NOT EXISTS lt_matches_run ON lt_matches(run_id);
CREATE TABLE IF NOT EXISTS lt_words (
  word TEXT PRIMARY KEY,
  added_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS lt_baseline_v2 (
  file_key TEXT NOT NULL,
  fingerprint TEXT NOT NULL,
  occurrences INTEGER NOT NULL,
  rule_id TEXT,
  message TEXT,
  saved_at TEXT NOT NULL,
  PRIMARY KEY (file_key, fingerprint)
);
`

// EnsureSchema creates the LanguageTool history tables when missing.
func EnsureSchema(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, schema)
	return err
}

// WordCount counts whitespace-separated words.
func WordCount(s string) int { return len(strings.Fields(s)) }

// SaveRun stores a check run and its diagnostics, returning the run id. The
// flagged text, message and fingerprint are kept; whole sentences are not.
func SaveRun(ctx context.Context, db *sql.DB, command, language string, files []string, words int, diags []Diag) (int64, error) {
	if err := EnsureSchema(ctx, db); err != nil {
		return 0, err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback() //nolint:errcheck
	fb, _ := json.Marshal(files)
	res, err := tx.ExecContext(ctx, `INSERT INTO lt_runs(created_at, command, language, files, words, match_count) VALUES(?,?,?,?,?,?)`,
		time.Now().UTC().Format(time.RFC3339), command, language, string(fb), words, len(diags))
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	stmt, err := tx.PrepareContext(ctx, `INSERT INTO lt_matches(run_id, file, line, col, byte_offset, byte_length, rule_id, sub_id, rule_description, category_id, category_name, issue_type, message, short_message, replacements, matched_text, sentence, fingerprint) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`)
	if err != nil {
		return 0, err
	}
	defer stmt.Close()
	for _, d := range diags {
		rb, _ := json.Marshal(d.Replacements)
		if _, err := stmt.ExecContext(ctx, id, d.File, d.Line, d.Column, d.ByteOffset, d.ByteLength, d.Rule.ID, d.Rule.SubID, d.Rule.Description,
			d.Rule.Category.ID, d.Rule.Category.Name, d.Rule.IssueType, d.Message, d.ShortMessage, string(rb), d.MatchedText, "", d.Fingerprint); err != nil { // whole sentences are not persisted
			return 0, err
		}
	}
	return id, tx.Commit()
}

// RunInfo summarizes a stored run.
type RunInfo struct {
	ID         int64    `json:"id"`
	CreatedAt  string   `json:"created_at"`
	Command    string   `json:"command"`
	Language   string   `json:"language"`
	Files      []string `json:"files"`
	Words      int      `json:"words"`
	MatchCount int      `json:"match_count"`
}

// LatestRunID returns the newest run id, or 0 when no runs exist.
func LatestRunID(ctx context.Context, db *sql.DB) (int64, error) {
	if err := EnsureSchema(ctx, db); err != nil {
		return 0, err
	}
	var id sql.NullInt64
	if err := db.QueryRowContext(ctx, `SELECT MAX(id) FROM lt_runs`).Scan(&id); err != nil {
		return 0, err
	}
	return id.Int64, nil
}

// GetRun loads a run header.
func GetRun(ctx context.Context, db *sql.DB, id int64) (*RunInfo, error) {
	var r RunInfo
	var files string
	err := db.QueryRowContext(ctx, `SELECT id, created_at, command, COALESCE(language,''), COALESCE(files,'[]'), words, match_count FROM lt_runs WHERE id=?`, id).
		Scan(&r.ID, &r.CreatedAt, &r.Command, &r.Language, &files, &r.Words, &r.MatchCount)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("%w: no stored check run with id %d", ErrRunNotFound, id)
	}
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal([]byte(files), &r.Files)
	if r.Files == nil {
		r.Files = []string{}
	}
	return &r, nil
}

// RunDiags loads every diagnostic of a run (rows are drained before return).
func RunDiags(ctx context.Context, db *sql.DB, id int64) ([]Diag, error) {
	rows, err := db.QueryContext(ctx, `SELECT file, line, col, byte_offset, byte_length, rule_id, sub_id, rule_description, category_id, category_name, issue_type, message, short_message, replacements, matched_text, sentence, fingerprint FROM lt_matches WHERE run_id=? ORDER BY file, line, col`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Diag, 0)
	for rows.Next() {
		var d Diag
		var reps string
		if err := rows.Scan(&d.File, &d.Line, &d.Column, &d.ByteOffset, &d.ByteLength, &d.Rule.ID, &d.Rule.SubID, &d.Rule.Description,
			&d.Rule.Category.ID, &d.Rule.Category.Name, &d.Rule.IssueType, &d.Message, &d.ShortMessage, &reps, &d.MatchedText, &d.Sentence, &d.Fingerprint); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(reps), &d.Replacements)
		if d.Replacements == nil {
			d.Replacements = []string{}
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// StatRow is one aggregated group.
type StatRow struct {
	Key           string  `json:"key"`
	Label         string  `json:"label,omitempty"`
	Matches       int     `json:"matches"`
	Runs          int     `json:"runs"`
	Files         int     `json:"files"`
	PerThousand   float64 `json:"matches_per_1k_words"`
	SampleMessage string  `json:"sample_message"`
	SampleText    string  `json:"sample_text"`
}

// StatsBy aggregates stored matches by rule, category, issue-type or file.
// since filters runs created at or after that time (zero = all).
func StatsBy(ctx context.Context, db *sql.DB, by string, since time.Time, file string, limit int) ([]StatRow, int, error) {
	if err := EnsureSchema(ctx, db); err != nil {
		return nil, 0, err
	}
	keyCol, labelCol := "", "''"
	switch by {
	case "rule":
		keyCol, labelCol = "m.rule_id", "m.rule_description"
	case "category":
		keyCol, labelCol = "m.category_id", "m.category_name"
	case "issue-type":
		keyCol = "m.issue_type"
	case "file":
		keyCol = "m.file"
	default:
		return nil, 0, fmt.Errorf("%w %q (want rule, category, issue-type or file)", ErrUnknownGroup, by)
	}
	where := []string{"1=1"}
	args := []any{}
	if !since.IsZero() {
		where = append(where, "r.created_at >= ?")
		args = append(args, since.UTC().Format(time.RFC3339))
	}
	if file != "" {
		where = append(where, "m.file = ?")
		args = append(args, file)
	}
	var totalWords sql.NullInt64
	wq := `SELECT SUM(words) FROM lt_runs r WHERE 1=1`
	wargs := []any{}
	if !since.IsZero() {
		wq += ` AND r.created_at >= ?`
		wargs = append(wargs, since.UTC().Format(time.RFC3339))
	}
	if err := db.QueryRowContext(ctx, wq, wargs...).Scan(&totalWords); err != nil {
		return nil, 0, err
	}
	if file != "" {
		// Word counts are stored per run, not per file, so a per-file
		// ratio would be wrong; leave matches_per_1k_words at 0.
		totalWords = sql.NullInt64{}
	}
	if by == "file" {
		// Same reason as the --file filter: no per-file word counts.
		totalWords = sql.NullInt64{}
	}
	// MAX(m.rowid) is the only min/max aggregate, so SQLite takes the bare
	// label, message and matched_text columns from that one (latest) row,
	// keeping the sample message and its matched text from the same match.
	// #nosec G201 -- keyCol/labelCol come from the fixed switch above and where holds constant fragments; values bind via ?
	q := fmt.Sprintf(`SELECT %s AS k, %s AS label, COUNT(*), COUNT(DISTINCT m.run_id), COUNT(DISTINCT m.file), m.message, m.matched_text, MAX(m.rowid)
FROM lt_matches m JOIN lt_runs r ON r.id = m.run_id WHERE %s GROUP BY k ORDER BY COUNT(*) DESC, k LIMIT ?`, keyCol, labelCol, strings.Join(where, " AND "))
	args = append(args, limit)
	rows, err := db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]StatRow, 0)
	for rows.Next() {
		var r StatRow
		var key, label, msg, txt sql.NullString
		var lastRow sql.NullInt64
		if err := rows.Scan(&key, &label, &r.Matches, &r.Runs, &r.Files, &msg, &txt, &lastRow); err != nil {
			return nil, 0, err
		}
		r.Key, r.Label, r.SampleMessage, r.SampleText = key.String, label.String, msg.String, txt.String
		if totalWords.Int64 > 0 {
			r.PerThousand = float64(int(float64(r.Matches)*1000/float64(totalWords.Int64)*100)) / 100
		}
		out = append(out, r)
	}
	return out, int(totalWords.Int64), rows.Err()
}

// ErrUnknownGroup is returned by StatsBy for an unsupported grouping.
var ErrUnknownGroup = errors.New("unknown --by")

// ErrRunNotFound is returned by GetRun when the run id does not exist.
var ErrRunNotFound = errors.New("run not found")

// AddWords inserts words (case-insensitive) and returns how many were new.
func AddWords(ctx context.Context, db *sql.DB, words []string) (int, error) {
	if err := EnsureSchema(ctx, db); err != nil {
		return 0, err
	}
	added := 0
	now := time.Now().UTC().Format(time.RFC3339)
	for _, w := range words {
		w = strings.ToLower(strings.TrimSpace(w))
		if w == "" {
			continue
		}
		res, err := db.ExecContext(ctx, `INSERT OR IGNORE INTO lt_words(word, added_at) VALUES(?,?)`, w, now)
		if err != nil {
			return added, err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			added++
		}
	}
	return added, nil
}

// RemoveWords deletes words and returns how many existed.
func RemoveWords(ctx context.Context, db *sql.DB, words []string) (int, error) {
	if err := EnsureSchema(ctx, db); err != nil {
		return 0, err
	}
	removed := 0
	for _, w := range words {
		res, err := db.ExecContext(ctx, `DELETE FROM lt_words WHERE word = ?`, strings.ToLower(strings.TrimSpace(w)))
		if err != nil {
			return removed, err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			removed++
		}
	}
	return removed, nil
}

// WordEntry is one stored accepted word.
type WordEntry struct {
	Word    string `json:"word"`
	AddedAt string `json:"added_at"`
}

// ListWords returns the stored word list sorted alphabetically.
func ListWords(ctx context.Context, db *sql.DB) ([]WordEntry, error) {
	if err := EnsureSchema(ctx, db); err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `SELECT word, added_at FROM lt_words ORDER BY word`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]WordEntry, 0)
	for rows.Next() {
		var w WordEntry
		if err := rows.Scan(&w.Word, &w.AddedAt); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// WordSet returns the stored words as a lookup set.
func WordSet(ctx context.Context, db *sql.DB) (map[string]bool, error) {
	ws, err := ListWords(ctx, db)
	if err != nil {
		return nil, err
	}
	set := make(map[string]bool, len(ws))
	for _, w := range ws {
		set[w.Word] = true
	}
	return set, nil
}

// BaselineMatch is one current match identified by a stable file key (the
// absolute path, so different checkouts never share a baseline) and a
// position-independent fingerprint.
type BaselineMatch struct {
	Key         string
	Fingerprint string
	RuleID      string
	Message     string
}

// SaveBaseline replaces the baselines for keys with the occurrence count of
// every fingerprint in matches. It returns the number of saved occurrences.
func SaveBaseline(ctx context.Context, db *sql.DB, keys []string, matches []BaselineMatch) (int, error) {
	if err := EnsureSchema(ctx, db); err != nil {
		return 0, err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback() //nolint:errcheck
	for _, k := range keys {
		if _, err := tx.ExecContext(ctx, `DELETE FROM lt_baseline_v2 WHERE file_key = ?`, k); err != nil {
			return 0, err
		}
	}
	now := time.Now().UTC().Format(time.RFC3339)
	for _, m := range matches {
		if _, err := tx.ExecContext(ctx, `INSERT INTO lt_baseline_v2(file_key, fingerprint, occurrences, rule_id, message, saved_at) VALUES(?,?,1,?,?,?)
ON CONFLICT(file_key, fingerprint) DO UPDATE SET occurrences = occurrences + 1`, m.Key, m.Fingerprint, m.RuleID, m.Message, now); err != nil {
			return 0, err
		}
	}
	return len(matches), tx.Commit()
}

// BaselineCounts returns saved occurrence counts keyed by key+"\x00"+fingerprint
// and the total number of saved occurrences for keys.
func BaselineCounts(ctx context.Context, db *sql.DB, keys []string) (map[string]int, int, error) {
	if err := EnsureSchema(ctx, db); err != nil {
		return nil, 0, err
	}
	counts := map[string]int{}
	total := 0
	for _, k := range keys {
		rows, err := db.QueryContext(ctx, `SELECT fingerprint, occurrences FROM lt_baseline_v2 WHERE file_key = ?`, k)
		if err != nil {
			return nil, 0, err
		}
		for rows.Next() {
			var fp string
			var n int
			if err := rows.Scan(&fp, &n); err != nil {
				_ = rows.Close()
				return nil, 0, err
			}
			counts[k+"\x00"+fp] += n
			total += n
		}
		err = rows.Err()
		_ = rows.Close()
		if err != nil {
			return nil, 0, err
		}
	}
	return counts, total, nil
}

// DiffBaseline consumes one saved occurrence per current match. Matches with
// no saved occurrence left are new, so a second copy of a known mistake is
// reported even though it shares the fingerprint. It returns the indexes of
// new matches, how many were still present, and how many saved occurrences
// were not seen (fixed).
func DiffBaseline(saved map[string]int, current []BaselineMatch) (newIdx []int, still, fixed int) {
	remaining := make(map[string]int, len(saved))
	for k, v := range saved {
		remaining[k] = v
	}
	newIdx = []int{}
	for i, m := range current {
		k := m.Key + "\x00" + m.Fingerprint
		if remaining[k] > 0 {
			remaining[k]--
			still++
			continue
		}
		newIdx = append(newIdx, i)
	}
	for _, v := range remaining {
		fixed += v
	}
	return newIdx, still, fixed
}
