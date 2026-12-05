// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package lt

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// FreeTierMaxRequestBytes is the documented free-tier per-request text cap
// (20KB). Chunks stay below it with a small margin for form encoding.
const FreeTierMaxRequestBytes = 20000

// DefaultChunkBytes is the default chunk size used by check and budget.
const DefaultChunkBytes = 18000

// Segment is a contiguous span of the original document, either text to
// check or markup LanguageTool should skip (optionally read as InterpretAs).
type Segment struct {
	Text        string
	Markup      bool
	InterpretAs string
	ByteStart   int
}

// Chunk is a run of segments sent in one /check request.
type Chunk struct {
	Segments  []Segment
	ByteStart int
}

// Raw returns the original document bytes this chunk covers.
func (c Chunk) Raw() string {
	var b strings.Builder
	for _, s := range c.Segments {
		b.WriteString(s.Text)
	}
	return b.String()
}

// HasText reports whether the chunk contains any checkable, non-blank text.
func (c Chunk) HasText() bool {
	for _, s := range c.Segments {
		if !s.Markup && strings.TrimSpace(s.Text) != "" {
			return true
		}
	}
	return false
}

// HasMarkup reports whether any segment is markup (requires the data field).
func (c Chunk) HasMarkup() bool {
	for _, s := range c.Segments {
		if s.Markup {
			return true
		}
	}
	return false
}

// DataJSON renders the chunk as a LanguageTool `data` annotation document.
func (c Chunk) DataJSON() string {
	type item struct {
		Text        string `json:"text,omitempty"`
		Markup      string `json:"markup,omitempty"`
		InterpretAs string `json:"interpretAs,omitempty"`
	}
	items := make([]item, 0, len(c.Segments))
	for _, s := range c.Segments {
		if s.Text == "" {
			continue
		}
		if s.Markup {
			items = append(items, item{Markup: s.Text, InterpretAs: s.InterpretAs})
		} else {
			items = append(items, item{Text: s.Text})
		}
	}
	b, _ := json.Marshal(map[string]any{"annotation": items})
	return string(b)
}

// PlainSegments treats the whole document as checkable text.
func PlainSegments(doc string) []Segment {
	if doc == "" {
		return nil
	}
	return []Segment{{Text: doc, ByteStart: 0}}
}

var (
	reInlineCode = regexp.MustCompile("`[^`\n]+`")
	reLinkTarget = regexp.MustCompile(`\]\([^)\s]*(?:\s+"[^"]*")?\)`)
	// reLink matches an inline link or image so its opening "[" (or "![")
	// can be masked together with the "](target)" tail; masking only the
	// tail left an unpaired "[" that LanguageTool flagged on every link.
	reLink       = regexp.MustCompile(`!?\[([^\[\]\n]*)\]\([^)\s]*(?:\s+"[^"]*")?\)`)
	reHTMLTag    = regexp.MustCompile(`</?[A-Za-z][^>\n]*>`)
	reHTMLCmt    = regexp.MustCompile(`(?s)<!--.*?-->`)
	reBareURL    = regexp.MustCompile(`https?://[^\s)>\]]+`)
	reHeading    = regexp.MustCompile(`(?m)^[ \t]{0,3}#{1,6}[ \t]+`)
	reListMarker = regexp.MustCompile(`(?m)^[ \t]*(?:[-*+]|\d+[.)])[ \t]+`)
	reEmphasis   = regexp.MustCompile(`\*\*|__`)
	reIndent     = regexp.MustCompile(`(?m)^[ \t]+`)
)

type span struct {
	start, end int
	interpret  string
}

// FencedCodeSpans returns [start, end) byte ranges of CommonMark fenced code
// blocks. It follows the block structure that matters for fences:
//
//   - A fence opens with 3+ backticks or tildes indented at most three spaces
//     past its container (list item content column and/or blockquote
//     markers) and closes on a line of the same character, at least as long,
//     with nothing after it.
//   - A fence inside a list item or blockquote also closes when that
//     container ends: a non-blank line indented less than the item's content
//     column, or a line with fewer ">" markers.
//   - A top-level fence that never closes runs to the end of the document.
//   - Fence-looking lines inside an HTML comment block ("<!--" at the start
//     of a line, through the line containing "-->") are not fences.
func FencedCodeSpans(doc string) [][2]int {
	type openBlock struct {
		start   int  // byte offset where the block starts
		comment bool // HTML comment block rather than a fence
		ch      byte
		n       int
		bq      int // blockquote depth of the container
		indent  int // list content column of the container
	}
	var out [][2]int
	var blk *openBlock
	listIndent, listBQ := 0, 0
	pos, prevEnd := 0, 0
	for pos < len(doc) {
		lineEnd := len(doc)
		next := len(doc)
		if i := strings.IndexByte(doc[pos:], '\n'); i >= 0 {
			lineEnd = pos + i
			next = lineEnd + 1
		}
		line := doc[pos:lineEnd]
		if blk != nil {
			depth, rest := stripBlockquotes(line, blk.bq)
			ended := depth < blk.bq || (strings.TrimSpace(rest) != "" && leadingSpaces(rest) < blk.indent)
			if ended {
				// The container ended: the block closes implicitly before
				// this line, which is then scanned as ordinary content.
				if !blk.comment {
					out = append(out, [2]int{blk.start, prevEnd})
				}
				blk = nil
				continue
			}
			body := stripSpaces(rest, blk.indent)
			if blk.comment {
				if strings.Contains(body, "-->") {
					blk = nil
				}
			} else if ch, n, info, ok := fenceRun(body); ok && ch == blk.ch && n >= blk.n && strings.TrimSpace(info) == "" {
				out = append(out, [2]int{blk.start, lineEnd})
				blk = nil
			}
			prevEnd, pos = lineEnd, next
			continue
		}
		depth, rest := stripBlockquotes(line, -1)
		if depth != listBQ {
			listIndent, listBQ = 0, depth
		}
		lead := leadingSpaces(rest)
		item := listItemContent(rest, listIndent)
		if strings.TrimSpace(rest) != "" && lead < listIndent && item < 0 {
			listIndent = 0
		}
		indent := minInt(lead, listIndent)
		body := stripSpaces(rest, indent)
		if item >= 0 {
			// The item's own first line can open a block: "- ```".
			listIndent, indent, body = item, item, rest[minInt(item, len(rest)):]
		}
		if ch, n, info, ok := fenceRun(body); ok && !(ch == '`' && strings.ContainsRune(info, '`')) {
			blk = &openBlock{start: pos, ch: ch, n: n, bq: depth, indent: indent}
		} else if t := stripSpaces(body, 3); strings.HasPrefix(t, "<!--") && !strings.Contains(t[4:], "-->") {
			blk = &openBlock{start: pos, comment: true, bq: depth, indent: indent}
		}
		prevEnd, pos = lineEnd, next
	}
	if blk != nil && !blk.comment {
		out = append(out, [2]int{blk.start, len(doc)})
	}
	return out
}

// stripBlockquotes removes up to max ">" markers (each after at most three
// spaces, with one optional following space); max < 0 removes all of them.
// It returns how many were removed and the rest of the line.
func stripBlockquotes(line string, max int) (int, string) {
	depth := 0
	for max < 0 || depth < max {
		lead := leadingSpaces(line)
		if lead > 3 || lead >= len(line) || line[lead] != '>' {
			break
		}
		line = line[lead+1:]
		if strings.HasPrefix(line, " ") {
			line = line[1:]
		}
		depth++
	}
	return depth, line
}

var reListItem = regexp.MustCompile(`^( *)([-*+]|\d{1,9}[.)])( *)`)

// listItemContent returns the content column of a list item line, or -1. A
// marker may be indented up to three spaces past the enclosing item's
// content column, which is how nested lists are written. An item that starts
// blank, or whose text starts 5+ spaces after the marker, has its content
// column one space after the marker.
func listItemContent(line string, parent int) int {
	m := reListItem.FindStringSubmatchIndex(line)
	if m == nil || m[3]-m[2] > parent+3 {
		return -1
	}
	markerEnd, spaces := m[5], m[7]-m[6]
	if spaces == 0 && m[1] < len(line) {
		return -1 // "-foo" or "1.5" is not a list item
	}
	if m[1] == len(line) || spaces >= 5 {
		return markerEnd + 1
	}
	return markerEnd + spaces
}

func leadingSpaces(line string) int {
	i := 0
	for i < len(line) && line[i] == ' ' {
		i++
	}
	return i
}

// stripSpaces removes up to n leading spaces.
func stripSpaces(line string, n int) string {
	i := 0
	for i < len(line) && i < n && line[i] == ' ' {
		i++
	}
	return line[i:]
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// fenceRun reports whether line starts (after at most three spaces) with a
// run of 3+ backticks or tildes, returning the character, run length and the
// rest of the line.
func fenceRun(line string) (byte, int, string, bool) {
	i := 0
	for i < len(line) && i < 3 && line[i] == ' ' {
		i++
	}
	if i >= len(line) || (line[i] != '`' && line[i] != '~') {
		return 0, 0, "", false
	}
	ch := line[i]
	j := i
	for j < len(line) && line[j] == ch {
		j++
	}
	if j-i < 3 {
		return 0, 0, "", false
	}
	return ch, j - i, line[j:], true
}

// MarkdownSegments splits a Markdown document into text and markup so that
// code blocks, inline code, link targets, URLs, HTML tags, heading and list
// markers and bold markers are not checked as prose. Segment texts
// concatenate back to the original document exactly.
func MarkdownSegments(doc string) []Segment {
	if doc == "" {
		return nil
	}
	covered := make([]bool, len(doc))
	var spans []span
	add := func(re *regexp.Regexp, interpret string) {
		for _, loc := range re.FindAllStringIndex(doc, -1) {
			overlap := false
			for i := loc[0]; i < loc[1]; i++ {
				if covered[i] {
					overlap = true
					break
				}
			}
			if overlap {
				continue
			}
			for i := loc[0]; i < loc[1]; i++ {
				covered[i] = true
			}
			spans = append(spans, span{loc[0], loc[1], interpret})
		}
	}
	addLoc := func(start, end int, interpret string) {
		for i := start; i < end; i++ {
			if covered[i] {
				return
			}
		}
		for i := start; i < end; i++ {
			covered[i] = true
		}
		spans = append(spans, span{start, end, interpret})
	}
	for _, loc := range FencedCodeSpans(doc) {
		addLoc(loc[0], loc[1], "\n\n")
	}
	for _, loc := range reInlineCode.FindAllStringIndex(doc, -1) {
		// Read inline code as a capitalized word at a sentence start so
		// LanguageTool does not report UPPERCASE_SENTENCE_START on it.
		interpret := "code"
		if atSentenceStart(doc, loc[0]) {
			interpret = "Code"
		}
		addLoc(loc[0], loc[1], interpret)
	}
	for _, m := range reLink.FindAllStringSubmatchIndex(doc, -1) {
		// m[2]:m[3] is the label; mask the opener and the "](target)" tail
		// so the label is still checked as prose.
		addLoc(m[0], m[2], "")
		addLoc(m[3], m[1], "")
	}
	add(reLinkTarget, "")
	add(reHTMLCmt, "")
	for _, loc := range reHTMLTag.FindAllStringIndex(doc, -1) {
		// A tag between spaces is a prose placeholder like "<files>"; read it
		// as a word so masking does not leave a double space behind.
		interpret := ""
		if loc[0] > 0 && loc[1] < len(doc) && doc[loc[0]-1] == ' ' && doc[loc[1]] == ' ' {
			interpret = "code"
		}
		addLoc(loc[0], loc[1], interpret)
	}
	add(reBareURL, "link")
	add(reHeading, "")
	add(reListMarker, "")
	add(reEmphasis, "")
	add(reIndent, "")
	// sort spans by start
	for i := 1; i < len(spans); i++ {
		for j := i; j > 0 && spans[j].start < spans[j-1].start; j-- {
			spans[j], spans[j-1] = spans[j-1], spans[j]
		}
	}
	var segs []Segment
	pos := 0
	for _, sp := range spans {
		if sp.start > pos {
			segs = append(segs, Segment{Text: doc[pos:sp.start], ByteStart: pos})
		}
		segs = append(segs, Segment{Text: doc[sp.start:sp.end], Markup: true, InterpretAs: sp.interpret, ByteStart: sp.start})
		pos = sp.end
	}
	if pos < len(doc) {
		segs = append(segs, Segment{Text: doc[pos:], ByteStart: pos})
	}
	return segs
}

// atSentenceStart reports whether byte offset off begins a sentence: only
// list/heading markers, emphasis or link openers precede it on its line, or
// the previous prose character ends a sentence.
func atSentenceStart(doc string, off int) bool {
	lineStart := strings.LastIndex(doc[:off], "\n") + 1
	prefix := doc[lineStart:off]
	if loc := reHeading.FindStringIndex(prefix); loc != nil && loc[0] == 0 {
		prefix = prefix[loc[1]:]
	} else if loc := reListMarker.FindStringIndex(prefix); loc != nil && loc[0] == 0 {
		prefix = prefix[loc[1]:]
	}
	prefix = strings.TrimRight(prefix, " \t*_[(")
	if strings.TrimLeft(prefix, " \t*_[(>|") == "" {
		return true
	}
	switch prefix[len(prefix)-1] {
	case '.', '!', '?', ':':
		return true
	}
	return false
}

// splitText splits s into pieces of at most max bytes, preferring paragraph,
// then line, then word boundaries, never splitting a UTF-8 rune.
func splitText(s string, max int) []string {
	if max <= 0 || len(s) <= max {
		return []string{s}
	}
	var out []string
	for len(s) > max {
		cut := -1
		window := s[:max]
		for _, sep := range []string{"\n\n", "\n", ". ", " "} {
			if i := strings.LastIndex(window, sep); i > max/4 {
				cut = i + len(sep)
				break
			}
		}
		if cut <= 0 {
			cut = max
			for cut > 0 && !utf8.RuneStart(s[cut]) {
				cut--
			}
			if cut == 0 {
				cut = max
			}
		}
		out = append(out, s[:cut])
		s = s[cut:]
	}
	if s != "" {
		out = append(out, s)
	}
	return out
}

// ChunkSegments groups segments into chunks of at most max bytes. Oversized
// text segments are split; oversized markup segments get their own chunk.
func ChunkSegments(segs []Segment, max int) []Chunk {
	if max <= 0 {
		max = DefaultChunkBytes
	}
	var flat []Segment
	for _, s := range segs {
		if s.Markup || len(s.Text) <= max {
			flat = append(flat, s)
			continue
		}
		off := s.ByteStart
		for _, piece := range splitText(s.Text, max) {
			flat = append(flat, Segment{Text: piece, ByteStart: off})
			off += len(piece)
		}
	}
	var chunks []Chunk
	var cur Chunk
	size := 0
	for _, s := range flat {
		if len(cur.Segments) > 0 && size+len(s.Text) > max {
			// Break at the last line boundary instead of mid-sentence so the
			// next chunk does not open with a sentence fragment.
			head, tail, tailSize := splitAtLastNewline(cur.Segments)
			if head != nil && tailSize+len(s.Text) <= max {
				chunks = append(chunks, Chunk{Segments: head, ByteStart: cur.ByteStart})
				cur = Chunk{Segments: tail, ByteStart: tail[0].ByteStart}
				size = tailSize
			} else {
				chunks = append(chunks, cur)
				cur = Chunk{}
				size = 0
			}
		}
		if len(cur.Segments) == 0 {
			cur.ByteStart = s.ByteStart
		}
		cur.Segments = append(cur.Segments, s)
		size += len(s.Text)
	}
	if len(cur.Segments) > 0 {
		chunks = append(chunks, cur)
	}
	return chunks
}

// splitAtLastNewline splits segs after the last newline found in a text
// segment, returning the head, the carried-over tail and the tail's byte size.
// head is nil when no usable boundary exists.
func splitAtLastNewline(segs []Segment) ([]Segment, []Segment, int) {
	for i := len(segs) - 1; i >= 0; i-- {
		sg := segs[i]
		if sg.Markup {
			continue
		}
		nl := strings.LastIndex(sg.Text, "\n")
		if nl < 0 {
			continue
		}
		cut := nl + 1
		head := append([]Segment{}, segs[:i]...)
		head = append(head, Segment{Text: sg.Text[:cut], ByteStart: sg.ByteStart})
		var tail []Segment
		if cut < len(sg.Text) {
			tail = append(tail, Segment{Text: sg.Text[cut:], ByteStart: sg.ByteStart + cut})
		}
		tail = append(tail, segs[i+1:]...)
		if len(tail) == 0 {
			return nil, nil, 0
		}
		size := 0
		for _, t := range tail {
			size += len(t.Text)
		}
		return head, tail, size
	}
	return nil, nil, 0
}

// UTF16ToByte converts a UTF-16 code-unit offset within s to a byte offset.
// Offsets past the end clamp to len(s).
func UTF16ToByte(s string, u16 int) int {
	if u16 <= 0 {
		return 0
	}
	units := 0
	for i, r := range s {
		if units >= u16 {
			return i
		}
		units += len(utf16.Encode([]rune{r}))
	}
	return len(s)
}

// LineCol returns the 1-based line and rune column of byte offset off in doc.
func LineCol(doc string, off int) (int, int) {
	if off > len(doc) {
		off = len(doc)
	}
	line := 1 + strings.Count(doc[:off], "\n")
	lineStart := strings.LastIndex(doc[:off], "\n") + 1
	col := utf8.RuneCountInString(doc[lineStart:off]) + 1
	return line, col
}

// Fingerprint identifies a match independent of its position, so baselines
// survive unrelated edits: file + rule id/subId + matched text + sentence.
func Fingerprint(file string, r Rule, matched, sentence string) string {
	norm := strings.Join(strings.Fields(strings.ToLower(sentence)), " ")
	h := sha256.Sum256([]byte(file + "\x00" + r.ID + "\x00" + r.SubID + "\x00" + strings.ToLower(matched) + "\x00" + norm))
	return hex.EncodeToString(h[:8])
}

// Checker is the subset of Client used by CheckDocument (mockable in tests).
type Checker interface {
	Check(ctx context.Context, text, data string, p CheckParams) (*CheckResponse, error)
}

// DocResult is the outcome of checking one document.
type DocResult struct {
	File             string `json:"file"`
	Language         string `json:"language"`
	DetectedLanguage string `json:"detected_language,omitempty"`
	Requests         int    `json:"requests"`
	Bytes            int    `json:"bytes"`
	Diags            []Diag `json:"-"`
}

// CheckDocument chunks doc, checks every chunk with text and maps matches
// back to file positions.
func CheckDocument(ctx context.Context, c Checker, file, doc string, markdown bool, maxBytes int, p CheckParams) (*DocResult, error) {
	segs := PlainSegments(doc)
	if markdown {
		segs = MarkdownSegments(doc)
	}
	res := &DocResult{File: file, Bytes: len(doc), Diags: make([]Diag, 0)}
	for _, ch := range ChunkSegments(segs, maxBytes) {
		if !ch.HasText() {
			continue
		}
		raw := ch.Raw()
		data := ""
		if ch.HasMarkup() {
			data = ch.DataJSON()
		}
		resp, err := c.Check(ctx, raw, data, p)
		if err != nil {
			return res, err
		}
		res.Requests++
		if res.Language == "" {
			res.Language = resp.Language.Code
			res.DetectedLanguage = resp.Language.DetectedLanguage.Code
		}
		for _, m := range resp.Matches {
			start := UTF16ToByte(raw, m.Offset)
			end := UTF16ToByte(raw, m.Offset+m.Length)
			gStart := ch.ByteStart + start
			line, col := LineCol(doc, gStart)
			reps := make([]string, 0, len(m.Replacements))
			for i, r := range m.Replacements {
				if i >= 5 {
					break
				}
				reps = append(reps, r.Value)
			}
			matched := raw[start:end]
			res.Diags = append(res.Diags, Diag{
				File: file, Line: line, Column: col,
				ByteOffset: gStart, ByteLength: end - start,
				MatchedText: matched, Message: m.Message, ShortMessage: m.ShortMessage,
				Replacements: reps, Sentence: m.Sentence, Rule: m.Rule,
				Fingerprint: Fingerprint(file, m.Rule, matched, m.Sentence),
			})
		}
	}
	return res, nil
}
