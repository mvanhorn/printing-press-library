package scengine

import (
	"regexp"
	"strings"
)

// Notice marks a work that is published ABOUT another paper and reports no
// study of its own. Like Retraction it is an axis of its own, never a stance: a
// notice repeats the title of the paper it is about ("Correction: X reduces
// Y"), so scoring it counts that paper's claim as a separate study.
type Notice string

const (
	// NotNotice is the zero value.
	NotNotice Notice = ""

	// NoticeEditorial is a retraction notice, an expression of concern or a
	// published correction.
	NoticeEditorial Notice = "editorial-notice"

	// NoticeReply is a letter or author reply answering another paper.
	NoticeReply Notice = "reader-reply"
)

// The title is the only signal used. The source index stores most expressions
// of concern as type "article", and a publication type of letter or comment
// also covers papers with data of their own, so neither can decide.
const (
	noticeKind  = `(?:(?:statement|notice)\s+of\s+retraction|retraction(?:\s+(?:note|notice|statement))?|(?:editorial\s+)?expression\s+of\s+concern|(?:(?:author|publisher)\s+)?(?:correction|corrigendum|erratum))`
	noticeQuote = `["'\x{2018}\x{2019}\x{201c}\x{201d}]`
	noticeEdge  = `[^\p{L}\p{N}]*`
)

var (
	// noticePrefix needs a colon after the marker, or nothing else in the title:
	// "Correction of vitamin D deficiency" is a study.
	noticePrefix = regexp.MustCompile(`(?i)^` + noticeEdge + noticeKind + `(?:\s+(?:to|on|for))?\s*(?::|` + noticeEdge + `$)`)

	// noticeSuffix is the marker in brackets at the end: "<title> [Retraction]".
	noticeSuffix = regexp.MustCompile(`(?i)[\[(]\s*` + noticeKind + `\s*[\])]` + noticeEdge + `$`)

	// replyTitle matches titles that say they answer another paper. A plain
	// "Letter to the Editor: <topic>" is not matched, because such letters can
	// report data; "respond to" needs a named person and a quoted title.
	replyTitle = regexp.MustCompile(`(?i)(?:` +
		`^` + noticeEdge + `(?:authors?` + noticeQuote + `?s?` + noticeQuote + `?\s+)?reply\s*(?:to\s*)?:` +
		`|^` + noticeEdge + `response\s+to\s*:` +
		`|^` + noticeEdge + `reply\s+(?:to|on)\s*` + noticeQuote +
		`|^` + noticeEdge + `letter\s+(?:to\s+the\s+editor\s+)?(?:in\s+response\s+to|concerning\s+the\s+article)\b` +
		`|^` + noticeEdge + `response\s+to\s+(?:discussion|letter|comment)` +
		`|^` + noticeEdge + `comments?\s+on\s*(?::|` + noticeQuote + `)` +
		`|\b(?:authors?|editors?|readers?)\s+responds?\s+to\s*` + noticeQuote +
		`|(?:[-\x{2013}\x{2014}.?:]\s*|authors?` + noticeQuote + `?s?\s+)reply` + noticeEdge + `$` +
		`)`)
)

// DetectNotice reports whether a title, alone, says that the work is a notice
// about another paper or a reply to one. When in doubt it returns NotNotice:
// keeping a notice adds one row, dropping a study loses evidence.
func DetectNotice(title string) Notice {
	title = strings.Join(strings.Fields(title), " ")
	switch {
	case noticePrefix.MatchString(title), noticeSuffix.MatchString(title):
		return NoticeEditorial
	case replyTitle.MatchString(title):
		return NoticeReply
	default:
		return NotNotice
	}
}

// Label is the reader-facing English reason, empty when there is none.
func (n Notice) Label() string {
	switch n {
	case NoticeEditorial:
		return "Notice about another paper (retraction, concern or correction), not a study — excluded from the score"
	case NoticeReply:
		return "Letter or reply about another paper, not a study — excluded from the score"
	default:
		return ""
	}
}
