// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

// Package lobsters holds the pure logic behind the Lobsters novel commands:
// typed story/comment/user shapes, comment-tree reconstruction, feed merging,
// user activity stats, tag/domain trend windows, and score velocity.
package lobsters

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/url"
	"sort"
	"strings"
	"time"
)

// Story is one entry from a Lobsters story feed (/hottest.json and friends).
type Story struct {
	ShortID          string   `json:"short_id"`
	CreatedAt        string   `json:"created_at"`
	Title            string   `json:"title"`
	URL              string   `json:"url"`
	Score            int      `json:"score"`
	Flags            int      `json:"flags"`
	CommentCount     int      `json:"comment_count"`
	DescriptionPlain string   `json:"description_plain,omitempty"`
	SubmitterUser    string   `json:"submitter_user"`
	UserIsAuthor     bool     `json:"user_is_author"`
	Tags             []string `json:"tags"`
	ShortIDURL       string   `json:"short_id_url"`
	CommentsURL      string   `json:"comments_url"`
}

// Comment is one entry of the flat comments array on /s/<id>.json.
type Comment struct {
	ShortID        string  `json:"short_id"`
	CreatedAt      string  `json:"created_at"`
	IsDeleted      bool    `json:"is_deleted"`
	IsModerated    bool    `json:"is_moderated"`
	Score          int     `json:"score"`
	Flags          int     `json:"flags"`
	ParentComment  *string `json:"parent_comment"`
	CommentPlain   string  `json:"comment_plain"`
	Depth          int     `json:"depth"`
	CommentingUser string  `json:"commenting_user"`
	ShortIDURL     string  `json:"short_id_url"`
}

// StoryDetail is the /s/<id>.json payload: a story plus its comments.
type StoryDetail struct {
	Story
	Comments []Comment `json:"comments"`
}

// User is the /~<username>.json profile.
type User struct {
	Username       string  `json:"username"`
	CreatedAt      string  `json:"created_at"`
	IsAdmin        bool    `json:"is_admin"`
	IsModerator    bool    `json:"is_moderator"`
	Karma          int     `json:"karma"`
	About          string  `json:"about"`
	InvitedByUser  *string `json:"invited_by_user"`
	GithubUsername *string `json:"github_username"`
}

// ParseStories decodes a feed payload.
func ParseStories(data []byte) ([]Story, error) {
	stories := make([]Story, 0)
	if err := json.Unmarshal(data, &stories); err != nil {
		return nil, fmt.Errorf("decoding story feed: %w", err)
	}
	return stories, nil
}

// ParseTime parses a Lobsters timestamp (RFC3339 with fractional seconds).
func ParseTime(s string) (time.Time, bool) {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

// Domain returns the link host of a story URL without a leading "www.".
// Text posts (empty URL) return "".
func Domain(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	return strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
}

// ---- comment threads ----

// ThreadNode is one comment with its replies.
type ThreadNode struct {
	ShortID      string        `json:"short_id"`
	Author       string        `json:"author"`
	Score        int           `json:"score"`
	Depth        int           `json:"depth"`
	CreatedAt    string        `json:"created_at"`
	Text         string        `json:"text"`
	URL          string        `json:"url"`
	Deleted      bool          `json:"deleted,omitempty"`
	SubtreeSize  int           `json:"subtree_size"`
	SubtreeScore int           `json:"subtree_score"`
	Replies      []*ThreadNode `json:"replies"`
}

// BuildThread rebuilds the reply tree from the flat comment list using
// parent_comment. Comments whose parent is missing are promoted to roots so
// nothing is dropped. Root and reply order follows the API's order.
func BuildThread(comments []Comment) []*ThreadNode {
	nodes := make(map[string]*ThreadNode, len(comments))
	order := make([]*ThreadNode, 0, len(comments))
	for _, c := range comments {
		n := &ThreadNode{
			ShortID:   c.ShortID,
			Author:    c.CommentingUser,
			Score:     c.Score,
			Depth:     c.Depth,
			CreatedAt: c.CreatedAt,
			Text:      strings.TrimSpace(strings.ReplaceAll(c.CommentPlain, "\r\n", "\n")),
			URL:       c.ShortIDURL,
			Deleted:   c.IsDeleted || c.IsModerated,
			Replies:   make([]*ThreadNode, 0),
		}
		nodes[c.ShortID] = n
		order = append(order, n)
	}
	parentOf := make(map[string]string, len(comments))
	for _, c := range comments {
		if c.ParentComment != nil {
			parentOf[c.ShortID] = *c.ParentComment
		}
	}
	// inCycle reports whether following parent links from id loops back to
	// id; such comments are promoted to roots so malformed data never drops
	// them or recurses forever.
	inCycle := func(id string) bool {
		cur := id
		for i := 0; i <= len(comments); i++ {
			next, ok := parentOf[cur]
			if !ok {
				return false
			}
			if next == id {
				return true
			}
			cur = next
		}
		return true
	}
	roots := make([]*ThreadNode, 0)
	for i, c := range comments {
		n := order[i]
		if c.ParentComment != nil && !inCycle(c.ShortID) {
			if parent, ok := nodes[*c.ParentComment]; ok && parent != n {
				parent.Replies = append(parent.Replies, n)
				continue
			}
		}
		roots = append(roots, n)
	}
	for _, r := range roots {
		computeSubtree(r)
	}
	return roots
}

func computeSubtree(n *ThreadNode) (int, int) {
	size, score := 1, n.Score
	for _, r := range n.Replies {
		s, sc := computeSubtree(r)
		size += s
		score += sc
	}
	n.SubtreeSize, n.SubtreeScore = size, score
	return size, score
}

// TopRoots returns the n top-level subtrees with the highest root score
// (ties broken by subtree score). n <= 0 returns all roots unchanged.
func TopRoots(roots []*ThreadNode, n int) []*ThreadNode {
	if n <= 0 || n >= len(roots) {
		return roots
	}
	sorted := append([]*ThreadNode(nil), roots...)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].Score != sorted[j].Score {
			return sorted[i].Score > sorted[j].Score
		}
		return sorted[i].SubtreeScore > sorted[j].SubtreeScore
	})
	return sorted[:n]
}

// FilterAuthor keeps only comments by author plus the ancestors needed for
// context. Replies to the author's comments are dropped unless they are by
// the author too. Matching is case-insensitive.
func FilterAuthor(roots []*ThreadNode, author string) []*ThreadNode {
	author = strings.ToLower(strings.TrimSpace(author))
	if author == "" {
		return roots
	}
	var walk func(n *ThreadNode) *ThreadNode
	walk = func(n *ThreadNode) *ThreadNode {
		kept := make([]*ThreadNode, 0)
		for _, r := range n.Replies {
			if k := walk(r); k != nil {
				kept = append(kept, k)
			}
		}
		if strings.ToLower(n.Author) != author && len(kept) == 0 {
			return nil
		}
		cp := *n
		cp.Replies = kept
		return &cp
	}
	out := make([]*ThreadNode, 0)
	for _, r := range roots {
		if k := walk(r); k != nil {
			computeSubtree(k)
			out = append(out, k)
		}
	}
	return out
}

// PruneDepth drops replies deeper than maxDepth levels below the roots
// (maxDepth 0 keeps only roots). A negative maxDepth keeps everything.
func PruneDepth(roots []*ThreadNode, maxDepth int) []*ThreadNode {
	if maxDepth < 0 {
		return roots
	}
	var prune func(n *ThreadNode, level int) *ThreadNode
	prune = func(n *ThreadNode, level int) *ThreadNode {
		cp := *n
		cp.Replies = make([]*ThreadNode, 0)
		if level < maxDepth {
			for _, r := range n.Replies {
				cp.Replies = append(cp.Replies, prune(r, level+1))
			}
		}
		return &cp
	}
	out := make([]*ThreadNode, 0, len(roots))
	for _, r := range roots {
		k := prune(r, 0)
		computeSubtree(k)
		out = append(out, k)
	}
	return out
}

// CountNodes returns the total number of comments in the forest.
func CountNodes(roots []*ThreadNode) int {
	total := 0
	for _, r := range roots {
		total++
		total += CountNodes(r.Replies)
	}
	return total
}

// RenderText writes an indented plain-text tree.
func RenderText(w io.Writer, roots []*ThreadNode) {
	var walk func(n *ThreadNode, level int)
	walk = func(n *ThreadNode, level int) {
		indent := strings.Repeat("  ", level)
		fmt.Fprintf(w, "%s[%+d] %s:\n", indent, n.Score, displayAuthor(n))
		for _, line := range strings.Split(wrapText(n.Text), "\n") {
			fmt.Fprintf(w, "%s  %s\n", indent, line)
		}
		for _, r := range n.Replies {
			walk(r, level+1)
		}
	}
	for _, r := range roots {
		walk(r, 0)
		fmt.Fprintln(w)
	}
}

// RenderMarkdown writes the tree as nested markdown block quotes.
func RenderMarkdown(w io.Writer, title, link string, roots []*ThreadNode) {
	if title != "" {
		fmt.Fprintf(w, "# %s\n\n", title)
	}
	if link != "" {
		fmt.Fprintf(w, "%s\n\n", link)
	}
	var walk func(n *ThreadNode, level int)
	walk = func(n *ThreadNode, level int) {
		prefix := strings.Repeat(">", level+1) + " "
		fmt.Fprintf(w, "%s**%s** (%+d)\n", prefix, displayAuthor(n), n.Score)
		for _, line := range strings.Split(n.Text, "\n") {
			fmt.Fprintf(w, "%s%s\n", prefix, line)
		}
		fmt.Fprintln(w)
		for _, r := range n.Replies {
			walk(r, level+1)
		}
	}
	for _, r := range roots {
		walk(r, 0)
	}
}

func displayAuthor(n *ThreadNode) string {
	if n.Deleted && n.Author == "" {
		return "[deleted]"
	}
	if n.Author == "" {
		return "[unknown]"
	}
	return n.Author
}

func wrapText(s string) string {
	if s == "" {
		return "(no text)"
	}
	return s
}

// ---- feed merging (radar) ----

// MatchedStory is a story plus the feeds that returned it.
type MatchedStory struct {
	Story
	Domain    string   `json:"domain"`
	MatchedBy []string `json:"matched_by"`
}

// FeedResult is one fetched feed.
type FeedResult struct {
	Label   string
	Stories []Story
}

// MergeFeeds deduplicates stories across feeds by short_id, recording every
// feed label that matched. since (zero = no filter) drops older stories.
// sortBy is "score" (desc) or "new" (created_at desc).
func MergeFeeds(feeds []FeedResult, since time.Time, sortBy string) []MatchedStory {
	byID := make(map[string]*MatchedStory)
	order := make([]string, 0)
	for _, f := range feeds {
		for _, s := range f.Stories {
			if !since.IsZero() {
				if t, ok := ParseTime(s.CreatedAt); ok && t.Before(since) {
					continue
				}
			}
			m, ok := byID[s.ShortID]
			if !ok {
				m = &MatchedStory{Story: s, Domain: Domain(s.URL), MatchedBy: make([]string, 0, 1)}
				byID[s.ShortID] = m
				order = append(order, s.ShortID)
			}
			if !containsString(m.MatchedBy, f.Label) {
				m.MatchedBy = append(m.MatchedBy, f.Label)
			}
		}
	}
	out := make([]MatchedStory, 0, len(order))
	for _, id := range order {
		out = append(out, *byID[id])
	}
	sort.SliceStable(out, func(i, j int) bool {
		if sortBy == "new" {
			ti, _ := ParseTime(out[i].CreatedAt)
			tj, _ := ParseTime(out[j].CreatedAt)
			return ti.After(tj)
		}
		return out[i].Score > out[j].Score
	})
	return out
}

func containsString(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}

// ---- user dossier ----

// Count is a key with a count, used for tag and domain distributions.
type Count struct {
	Key   string `json:"key"`
	Count int    `json:"count"`
}

// Dossier is a computed activity summary for one user.
type Dossier struct {
	Username         string  `json:"username"`
	Karma            int     `json:"karma"`
	CreatedAt        string  `json:"created_at"`
	AccountAgeDays   int     `json:"account_age_days"`
	InvitedBy        string  `json:"invited_by,omitempty"`
	GithubUsername   string  `json:"github_username,omitempty"`
	IsModerator      bool    `json:"is_moderator"`
	StoriesScanned   int     `json:"stories_scanned"`
	MeanScore        float64 `json:"mean_score"`
	CommentsPerStory float64 `json:"comments_per_story"`
	AuthoredRatio    float64 `json:"authored_ratio"`
	TopTags          []Count `json:"top_tags"`
	TopDomains       []Count `json:"top_domains"`
	BestStory        *Story  `json:"best_story,omitempty"`
	OldestScannedAt  string  `json:"oldest_scanned_story_at,omitempty"`
	ScanComplete     bool    `json:"scan_complete"`
	LatestStoryAt    string  `json:"latest_story_at,omitempty"`
}

// BuildDossier computes stats from a profile and the user's submissions.
func BuildDossier(u User, stories []Story, now time.Time, top int) Dossier {
	d := Dossier{
		Username:       u.Username,
		Karma:          u.Karma,
		CreatedAt:      u.CreatedAt,
		IsModerator:    u.IsModerator,
		StoriesScanned: len(stories),
		TopTags:        make([]Count, 0),
		TopDomains:     make([]Count, 0),
	}
	if u.InvitedByUser != nil {
		d.InvitedBy = *u.InvitedByUser
	}
	if u.GithubUsername != nil {
		d.GithubUsername = *u.GithubUsername
	}
	if t, ok := ParseTime(u.CreatedAt); ok {
		d.AccountAgeDays = int(now.Sub(t).Hours() / 24)
	}
	if len(stories) == 0 {
		return d
	}
	tags := map[string]int{}
	domains := map[string]int{}
	scoreSum, commentSum, authored := 0, 0, 0
	var best *Story
	var first, latest time.Time
	for i := range stories {
		s := stories[i]
		scoreSum += s.Score
		commentSum += s.CommentCount
		if s.UserIsAuthor {
			authored++
		}
		for _, t := range s.Tags {
			tags[t]++
		}
		if dom := Domain(s.URL); dom != "" {
			domains[dom]++
		}
		if best == nil || s.Score > best.Score {
			cp := s
			best = &cp
		}
		if t, ok := ParseTime(s.CreatedAt); ok {
			if first.IsZero() || t.Before(first) {
				first = t
			}
			if latest.IsZero() || t.After(latest) {
				latest = t
			}
		}
	}
	n := float64(len(stories))
	d.MeanScore = round2(float64(scoreSum) / n)
	d.CommentsPerStory = round2(float64(commentSum) / n)
	d.AuthoredRatio = round2(float64(authored) / n)
	d.TopTags = topCounts(tags, top)
	d.TopDomains = topCounts(domains, top)
	d.BestStory = best
	if !first.IsZero() {
		d.OldestScannedAt = first.Format(time.RFC3339)
		d.LatestStoryAt = latest.Format(time.RFC3339)
	}
	return d
}

func topCounts(m map[string]int, top int) []Count {
	out := make([]Count, 0, len(m))
	for k, v := range m {
		out = append(out, Count{Key: k, Count: v})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Key < out[j].Key
	})
	if top > 0 && len(out) > top {
		out = out[:top]
	}
	return out
}

func round2(f float64) float64 {
	return math.Round(f*100) / 100
}

// ---- trends ----

// TrendRow is one tag or domain's activity in the current and previous window.
type TrendRow struct {
	Key           string `json:"key"`
	Stories       int    `json:"stories"`
	Score         int    `json:"score"`
	Comments      int    `json:"comments"`
	PrevStories   int    `json:"prev_stories"`
	PrevScore     int    `json:"prev_score"`
	PrevComments  int    `json:"prev_comments"`
	StoriesDelta  int    `json:"stories_delta"`
	ScoreDelta    int    `json:"score_delta"`
	CommentsDelta int    `json:"comments_delta"`
}

// Trends groups stories by tag or domain ("tag" | "domain") over the window
// ending at now and the equally long window before it (when compare is true).
// authoredOnly keeps only user_is_author stories. Rows are sorted by the
// size of the stories change (gains and drops alike), then stories.
func Trends(stories []Story, by string, now time.Time, window time.Duration, compare, authoredOnly bool) []TrendRow {
	cur := now.Add(-window)
	prev := cur.Add(-window)
	rows := map[string]*TrendRow{}
	get := func(k string) *TrendRow {
		r, ok := rows[k]
		if !ok {
			r = &TrendRow{Key: k}
			rows[k] = r
		}
		return r
	}
	for _, s := range stories {
		if authoredOnly && !s.UserIsAuthor {
			continue
		}
		t, ok := ParseTime(s.CreatedAt)
		if !ok || t.After(now) {
			continue
		}
		inCur := !t.Before(cur)
		inPrev := compare && !inCur && !t.Before(prev)
		if !inCur && !inPrev {
			continue
		}
		keys := s.Tags
		if by == "domain" {
			d := Domain(s.URL)
			if d == "" {
				d = "(text post)"
			}
			keys = []string{d}
		}
		for _, k := range keys {
			r := get(k)
			if inCur {
				r.Stories++
				r.Score += s.Score
				r.Comments += s.CommentCount
			} else {
				r.PrevStories++
				r.PrevScore += s.Score
				r.PrevComments += s.CommentCount
			}
		}
	}
	out := make([]TrendRow, 0, len(rows))
	for _, r := range rows {
		r.StoriesDelta = r.Stories - r.PrevStories
		r.ScoreDelta = r.Score - r.PrevScore
		r.CommentsDelta = r.Comments - r.PrevComments
		out = append(out, *r)
	}
	sort.Slice(out, func(i, j int) bool {
		ai, aj := absInt(out[i].StoriesDelta), absInt(out[j].StoriesDelta)
		if ai != aj {
			return ai > aj
		}
		if out[i].StoriesDelta != out[j].StoriesDelta {
			return out[i].StoriesDelta > out[j].StoriesDelta
		}
		if out[i].Stories != out[j].Stories {
			return out[i].Stories > out[j].Stories
		}
		return out[i].Key < out[j].Key
	})
	return out
}

// ---- rising ----

// Snapshot is one observation of a story's score and comment count.
type Snapshot struct {
	ShortID      string
	Score        int
	CommentCount int
	ObservedAt   time.Time
}

// RisingRow ranks a story by its gain between two observations.
type RisingRow struct {
	ShortID         string  `json:"short_id"`
	Title           string  `json:"title"`
	URL             string  `json:"url"`
	Score           int     `json:"score"`
	CommentCount    int     `json:"comment_count"`
	ScoreDelta      int     `json:"score_delta"`
	CommentDelta    int     `json:"comment_delta"`
	HoursBetween    float64 `json:"hours_between"`
	ScorePerHour    float64 `json:"score_per_hour"`
	CommentsPerHour float64 `json:"comments_per_hour"`
}

// Rising compares each current story against its most recent earlier
// snapshot and returns stories with score_delta >= minDelta, ranked by score
// gain per hour. Stories with no earlier snapshot are skipped.
func Rising(current []Story, previous map[string]Snapshot, now time.Time, minDelta int) []RisingRow {
	out := make([]RisingRow, 0)
	for _, s := range current {
		p, ok := previous[s.ShortID]
		if !ok {
			continue
		}
		hours := now.Sub(p.ObservedAt).Hours()
		if hours <= 0 {
			continue
		}
		delta := s.Score - p.Score
		if delta < minDelta {
			continue
		}
		cd := s.CommentCount - p.CommentCount
		out = append(out, RisingRow{
			ShortID:         s.ShortID,
			Title:           s.Title,
			URL:             s.URL,
			Score:           s.Score,
			CommentCount:    s.CommentCount,
			ScoreDelta:      delta,
			CommentDelta:    cd,
			HoursBetween:    round2(hours),
			ScorePerHour:    round2(float64(delta) / hours),
			CommentsPerHour: round2(float64(cd) / hours),
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].ScorePerHour != out[j].ScorePerHour {
			return out[i].ScorePerHour > out[j].ScorePerHour
		}
		return out[i].CommentsPerHour > out[j].CommentsPerHour
	})
	return out
}

func absInt(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// OldestCreated returns the earliest parseable created_at among stories.
func OldestCreated(stories []Story) (time.Time, bool) {
	var oldest time.Time
	found := false
	for _, s := range stories {
		t, ok := ParseTime(s.CreatedAt)
		if !ok {
			continue
		}
		if !found || t.Before(oldest) {
			oldest, found = t, true
		}
	}
	return oldest, found
}
