// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/devto/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/devto/internal/store"

	"github.com/spf13/cobra"
)

// devTagList accepts dev.to's two tag shapes: list endpoints return
// tag_list as a JSON array, single-article endpoints return it as a
// comma-separated string (with the array under "tags" instead).
type devTagList []string

func (t *devTagList) UnmarshalJSON(b []byte) error {
	var arr []string
	if err := json.Unmarshal(b, &arr); err == nil {
		*t = normalizeTags(arr)
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err == nil {
		*t = normalizeTags(strings.Split(s, ","))
		return nil
	}
	*t = nil
	return nil
}

type devPerson struct {
	Username string `json:"username"`
	Name     string `json:"name"`
}

// devArticle is the subset of a dev.to article the novel commands use.
type devArticle struct {
	ID           int64      `json:"id"`
	Title        string     `json:"title"`
	Description  string     `json:"description"`
	URL          string     `json:"url"`
	Path         string     `json:"path"`
	TagList      devTagList `json:"tag_list"`
	Tags         devTagList `json:"tags"`
	PublishedAt  string     `json:"published_at"`
	Reactions    int        `json:"public_reactions_count"`
	Comments     int        `json:"comments_count"`
	ReadingTime  int        `json:"reading_time_minutes"`
	BodyMarkdown string     `json:"body_markdown"`
	User         devPerson  `json:"user"`
	Organization *devPerson `json:"organization"`
	SyncedAt     string     `json:"-"`
}

// tagSet returns the article's tags whichever field carried them.
func (a devArticle) tagSet() []string {
	if len(a.TagList) > 0 {
		return a.TagList
	}
	return a.Tags
}

func (a devArticle) published() (time.Time, bool) {
	if a.PublishedAt == "" {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339, a.PublishedAt)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

func (a devArticle) orgUsername() string {
	if a.Organization == nil {
		return ""
	}
	return a.Organization.Username
}

// articleRow is the flat output shape shared by digest and unanswered.
type articleRow struct {
	Rank        int      `json:"rank,omitempty"`
	ID          int64    `json:"id"`
	Title       string   `json:"title"`
	URL         string   `json:"url"`
	Author      string   `json:"author"`
	Org         string   `json:"organization,omitempty"`
	Tags        []string `json:"tags"`
	MatchedTags []string `json:"matched_tags,omitempty"`
	Reactions   int      `json:"reactions"`
	Comments    int      `json:"comments"`
	ReadingTime int      `json:"reading_time_minutes"`
	PublishedAt string   `json:"published_at"`
	HoursOld    float64  `json:"hours_old"`
	Velocity    float64  `json:"reactions_per_hour"`
	SyncedAt    string   `json:"synced_at,omitempty"`
}

func newArticleRow(a devArticle, now time.Time, matched []string) articleRow {
	tags := a.tagSet()
	if tags == nil {
		tags = []string{}
	}
	row := articleRow{
		ID:          a.ID,
		Title:       a.Title,
		URL:         a.URL,
		Author:      a.User.Username,
		Org:         a.orgUsername(),
		Tags:        tags,
		MatchedTags: matched,
		Reactions:   a.Reactions,
		Comments:    a.Comments,
		ReadingTime: a.ReadingTime,
		PublishedAt: a.PublishedAt,
		SyncedAt:    a.SyncedAt,
	}
	if t, ok := a.published(); ok {
		row.HoursOld = round1(now.Sub(t).Hours())
		// Reaction counts are a snapshot from sync time, so measure velocity
		// up to that moment rather than up to now.
		end := now
		if st, ok := parseSyncedAt(a.SyncedAt); ok && st.After(t) && st.Before(now) {
			end = st
		}
		row.Velocity = round2(float64(a.Reactions) / math.Max(end.Sub(t).Hours(), 1))
	}
	return row
}

func parseSyncedAt(s string) (time.Time, bool) {
	if s == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02 15:04:05", "2006-01-02T15:04:05", "2006-01-02 15:04:05.999999999-07:00"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}

// termSafeWriter escapes terminal control sequences (ESC, BEL, ...) in text
// written by dev.to users, keeping tabs and newlines.
type termSafeWriter struct{ w io.Writer }

func (t termSafeWriter) Write(p []byte) (int, error) {
	if _, err := io.WriteString(t.w, cliutil.EscapeTerminalStream(string(p))); err != nil {
		return 0, err
	}
	return len(p), nil
}

// humanWriter wraps w for human output when w is a terminal.
func humanWriter(w io.Writer) io.Writer {
	if escapesTerminalControls(w) {
		return termSafeWriter{w}
	}
	return w
}

// warnUnsyncedTags tells the user which requested tags no synced article carries.
func warnUnsyncedTags(w io.Writer, articles []devArticle, tags []string) {
	if len(tags) == 0 {
		return
	}
	seen := map[string]bool{}
	for _, a := range articles {
		for _, t := range a.tagSet() {
			seen[t] = true
		}
	}
	for _, t := range tags {
		if !seen[t] {
			fmt.Fprintf(w, "note: no synced articles carry #%s; sync it with: devto-pp-cli sync --resources articles --resource-param articles:tag=%s\n", t, t)
		}
	}
}

func normalizeTag(s string) string {
	return strings.ToLower(strings.TrimPrefix(strings.TrimSpace(s), "#"))
}

func normalizeTags(in []string) []string {
	out := make([]string, 0, len(in))
	seen := map[string]bool{}
	for _, s := range in {
		t := normalizeTag(s)
		if t == "" || seen[t] {
			continue
		}
		seen[t] = true
		out = append(out, t)
	}
	return out
}

// parseTagsFlag accepts repeated and comma-separated --tags values.
func parseTagsFlag(vals []string) []string {
	var parts []string
	for _, v := range vals {
		parts = append(parts, strings.Split(v, ",")...)
	}
	return normalizeTags(parts)
}

// matchTags returns the wanted tags present on the article. An empty
// want list matches everything (returns an empty, non-nil slice).
func matchTags(articleTags, want []string) ([]string, bool) {
	if len(want) == 0 {
		return []string{}, true
	}
	have := map[string]bool{}
	for _, t := range articleTags {
		have[t] = true
	}
	matched := make([]string, 0)
	for _, w := range want {
		if have[w] {
			matched = append(matched, w)
		}
	}
	return matched, len(matched) > 0
}

func round1(f float64) float64 { return math.Round(f*10) / 10 }
func round2(f float64) float64 { return math.Round(f*100) / 100 }

// articleResourceTypes are the sync resource types whose rows are articles.
var articleResourceTypes = []string{"articles", "articles-latest", "articles_latest"}

// openArticleStore resolves the DB path and returns (nil, nil) when no local
// mirror exists yet, after printing the sync hint and an empty result.
func openArticleStore(ctx context.Context, cmd *cobra.Command, flags *rootFlags, dbPath string, emptyResult any) (*store.Store, bool, error) {
	if dbPath == "" {
		dbPath = defaultDBPath("devto-pp-cli")
	}
	if _, statErr := os.Stat(dbPath); os.IsNotExist(statErr) {
		fmt.Fprintf(cmd.ErrOrStderr(), "no local mirror at %s\nrun: devto-pp-cli sync --resources articles --db %s\n", dbPath, dbPath)
		if !wantsHumanTable(cmd.OutOrStdout(), flags) {
			return nil, true, printJSONFiltered(cmd.OutOrStdout(), emptyResult, flags)
		}
		fmt.Fprintln(cmd.OutOrStdout(), "No local data yet. Run: devto-pp-cli sync --resources articles")
		return nil, true, nil
	}
	db, err := store.OpenReadOnlyContext(ctx, dbPath)
	if err != nil {
		return nil, false, fmt.Errorf("opening database: %w", err)
	}
	syncHints(ctx, cmd, flags, db)
	return db, false, nil
}

// syncHints prints the generated stale/unsynced hints. A --max-pages capped
// sync of a newest-first feed stores rows without stamping last_synced_at,
// so the "not synced yet" hint is only shown when no article rows exist.
func syncHints(ctx context.Context, cmd *cobra.Command, flags *rootFlags, db *store.Store) {
	var n int
	q := `SELECT COUNT(*) FROM resources WHERE resource_type IN ('articles','articles-latest','articles_latest')`
	if err := db.DB().QueryRowContext(ctx, q).Scan(&n); err == nil && n > 0 {
		hintIfStale(cmd, db, "articles", flags.maxAge)
		return
	}
	hintIfUnsynced(cmd, db, "articles")
}

// loadLocalArticles reads every synced article, deduplicated by id. When the
// same article was synced several times (from different tag feeds or the
// latest feed), the copy with the highest reaction count wins because it is
// the freshest snapshot.
func loadLocalArticles(ctx context.Context, db *store.Store) ([]devArticle, error) {
	placeholders := make([]string, len(articleResourceTypes))
	args := make([]any, len(articleResourceTypes))
	for i, rt := range articleResourceTypes {
		placeholders[i] = "?"
		args[i] = rt
	}
	q := `SELECT data, COALESCE(CAST(synced_at AS TEXT), '') FROM resources WHERE resource_type IN (` + strings.Join(placeholders, ",") + `) ORDER BY resource_type, id`
	rows, err := db.DB().QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("query articles: %w", err)
	}
	raws := make([]rawArticleRow, 0)
	for rows.Next() {
		var r rawArticleRow
		if err := rows.Scan(&r.data, &r.synced); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("scan article row: %w", err)
		}
		raws = append(raws, r)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, fmt.Errorf("iterate article rows: %w", err)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("close article rows: %w", err)
	}
	return dedupeArticles(raws), nil
}

type rawArticleRow struct{ data, synced string }

// dedupeArticles keeps one copy per article id: the one synced most recently
// (articles and articles-latest can both hold it). Copies with no parseable
// synced_at lose to any dated copy; on a tie the first copy in query order
// (resource_type, id) wins, so the choice is stable.
func dedupeArticles(raws []rawArticleRow) []devArticle {
	byID := map[int64]devArticle{}
	order := make([]int64, 0, len(raws))
	for _, r := range raws {
		var a devArticle
		if err := json.Unmarshal([]byte(r.data), &a); err != nil || a.ID == 0 {
			continue
		}
		a.SyncedAt = r.synced
		prev, ok := byID[a.ID]
		if !ok {
			order = append(order, a.ID)
			byID[a.ID] = a
			continue
		}
		if syncedAfter(a.SyncedAt, prev.SyncedAt) {
			byID[a.ID] = a
		}
	}
	out := make([]devArticle, 0, len(order))
	for _, id := range order {
		out = append(out, byID[id])
	}
	return out
}

func syncedAfter(a, b string) bool {
	ta, okA := parseSyncedAt(a)
	tb, okB := parseSyncedAt(b)
	switch {
	case okA && !okB:
		return true
	case !okA:
		return false
	default:
		return ta.After(tb)
	}
}

// articleRef is a parsed article reference: a numeric id or a username/slug path.
type articleRef struct {
	ID       string
	Username string
	Slug     string
}

func (r articleRef) apiPath() string {
	if r.ID != "" {
		return "/api/articles/" + r.ID
	}
	return "/api/articles/" + url.PathEscape(r.Username) + "/" + url.PathEscape(r.Slug)
}

// parseArticleRef accepts a numeric id, "username/slug", "/username/slug",
// or any dev.to article URL (query string, fragment and trailing segments
// such as /comments are ignored).
func parseArticleRef(s string) (articleRef, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return articleRef{}, fmt.Errorf("article reference is empty")
	}
	if _, err := strconv.ParseInt(s, 10, 64); err == nil {
		return articleRef{ID: s}, nil
	}
	p := s
	low := strings.TrimPrefix(strings.ToLower(s), "www.")
	if strings.Contains(s, "://") || strings.HasPrefix(low, "dev.to/") {
		raw := s
		if !strings.Contains(raw, "://") {
			raw = "https://" + raw
		}
		u, err := url.Parse(raw)
		if err != nil {
			return articleRef{}, fmt.Errorf("invalid article URL %q: %w", s, err)
		}
		if host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www."); host != "dev.to" {
			return articleRef{}, fmt.Errorf("%q is not a dev.to URL", s)
		}
		p = u.Path
	} else if i := strings.IndexAny(p, "?#"); i >= 0 {
		p = p[:i]
	}
	segs := make([]string, 0, 2)
	for _, seg := range strings.Split(p, "/") {
		if seg != "" {
			segs = append(segs, seg)
		}
	}
	if len(segs) < 2 {
		return articleRef{}, fmt.Errorf("could not find username/slug in %q; pass an article id, a dev.to URL, or username/slug", s)
	}
	return articleRef{Username: segs[0], Slug: segs[1]}, nil
}

var htmlTagRe = regexp.MustCompile(`(?s)<[^>]*>`)
var blockTagRe = regexp.MustCompile(`(?i)</?(p|br|div|li|ul|ol|pre|blockquote|h[1-6])[^>]*>`)
var spaceRunRe = regexp.MustCompile(`[ \t]+`)
var blankLinesRe = regexp.MustCompile(`\n{3,}`)

// htmlToText converts comment body_html to readable plain text.
var imgTagRe = regexp.MustCompile(`(?is)<img\b[^>]*?\bsrc="([^"]*)"[^>]*>`)

func htmlToText(s string) string {
	s = imgTagRe.ReplaceAllString(s, " [image: $1] ")
	s = blockTagRe.ReplaceAllString(s, "\n")
	s = htmlTagRe.ReplaceAllString(s, "")
	s = cliutil.CleanText(s)
	lines := strings.Split(s, "\n")
	kept := lines[:0]
	for _, l := range lines {
		l = strings.TrimSpace(spaceRunRe.ReplaceAllString(l, " "))
		// dev.to's code-block toolbar text, not part of the comment.
		if l == "Enter fullscreen mode" || l == "Exit fullscreen mode" {
			continue
		}
		kept = append(kept, l)
	}
	s = strings.Join(kept, "\n")
	s = blankLinesRe.ReplaceAllString(s, "\n\n")
	return strings.TrimSpace(s)
}

func truncateRunes(s string, n int) string {
	if n <= 0 {
		return s
	}
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

type tagCount struct {
	Tag   string `json:"tag"`
	Count int    `json:"count"`
}

func topTagCounts(counts map[string]int, n int) []tagCount {
	out := make([]tagCount, 0, len(counts))
	for t, c := range counts {
		out = append(out, tagCount{Tag: t, Count: c})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Tag < out[j].Tag
	})
	if n > 0 && len(out) > n {
		out = out[:n]
	}
	return out
}

func median(vals []int) float64 {
	if len(vals) == 0 {
		return 0
	}
	c := append([]int(nil), vals...)
	sort.Ints(c)
	m := len(c) / 2
	if len(c)%2 == 1 {
		return float64(c[m])
	}
	return float64(c[m-1]+c[m]) / 2
}

func avg(total, n int) float64 {
	if n == 0 {
		return 0
	}
	return round2(float64(total) / float64(n))
}

// fetchArticlePages pages a list endpoint (per_page=100) until a short page,
// maxPages, or stopBefore (articles published before it end the scan; the
// list endpoints return newest first). It returns the articles and the
// number scanned.
func fetchArticlePages(ctx context.Context, flags *rootFlags, path string, params map[string]string, maxPages int, stopBefore time.Time) ([]devArticle, int, bool, error) {
	c, err := flags.newClient()
	if err != nil {
		return nil, 0, false, err
	}
	const perPage = 100
	out := make([]devArticle, 0)
	scanned := 0
	capHit := true
	for page := 1; page <= maxPages; page++ {
		p := map[string]string{"per_page": strconv.Itoa(perPage), "page": strconv.Itoa(page)}
		for k, v := range params {
			p[k] = v
		}
		data, err := c.Get(ctx, path, p)
		if err != nil {
			return out, scanned, false, err
		}
		var batch []devArticle
		if err := json.Unmarshal(data, &batch); err != nil {
			return out, scanned, false, fmt.Errorf("parsing %s page %d: %w", path, page, err)
		}
		scanned += len(batch)
		reachedOld := false
		for _, a := range batch {
			if !stopBefore.IsZero() {
				if t, ok := a.published(); ok && t.Before(stopBefore) {
					reachedOld = true
					continue
				}
			}
			out = append(out, a)
		}
		if len(batch) < perPage || reachedOld {
			capHit = false
			break
		}
	}
	return out, scanned, capHit, nil
}

// isNotFoundCLIError reports whether a classified error is a 404 (exit 3).
// Auto-mode fallbacks must not hide "that user does not exist" behind stale
// local data.
func isNotFoundCLIError(err error) bool {
	var ce *cliError
	return errors.As(err, &ce) && ce.code == 3
}
