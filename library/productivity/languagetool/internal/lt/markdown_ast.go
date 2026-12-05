// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package lt

import (
	"sort"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// Markdown structure comes from goldmark, a CommonMark-compliant parser, so
// container rules (list items, blockquotes, lazy continuation, implicit
// closing) match what renderers do instead of a hand-written approximation.

type mdKind int

const (
	mdBlock    mdKind = iota // fenced code, indented code, HTML block
	mdCodeSpan               // `inline code`
	mdRawHTML                // inline tag or comment
)

type mdRange struct {
	start, end int
	kind       mdKind
	fenced     bool
}

// markdownMarkup returns the byte ranges of every code and raw HTML node in
// doc: FencedCodeBlock (fence lines included), CodeBlock, HTMLBlock,
// CodeSpan (backticks included) and RawHTML. Everything outside them is
// prose or ordinary Markdown syntax.
func markdownMarkup(doc string) []mdRange {
	src := []byte(doc)
	root := goldmark.New().Parser().Parse(text.NewReader(src))
	var out []mdRange
	var fences []*ast.FencedCodeBlock
	_ = ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch v := n.(type) {
		case *ast.FencedCodeBlock:
			fences = append(fences, v)
			return ast.WalkSkipChildren, nil
		case *ast.CodeBlock:
			if l := v.Lines(); l.Len() > 0 {
				out = append(out, mdRange{start: lineStartOf(doc, l.At(0).Start), end: trimNL(doc, l.At(l.Len()-1).Stop), kind: mdBlock})
			}
			return ast.WalkSkipChildren, nil
		case *ast.HTMLBlock:
			l := v.Lines()
			if l.Len() == 0 && !v.HasClosure() {
				return ast.WalkSkipChildren, nil
			}
			start, end := v.ClosureLine.Start, v.ClosureLine.Stop
			if l.Len() > 0 {
				start = l.At(0).Start
				if !v.HasClosure() {
					end = l.At(l.Len() - 1).Stop
				}
			}
			out = append(out, mdRange{start: start, end: trimNL(doc, end), kind: mdBlock})
			return ast.WalkSkipChildren, nil
		case *ast.CodeSpan:
			if end := codeSpanEnd(doc, v); end > v.Pos() {
				out = append(out, mdRange{start: v.Pos(), end: end, kind: mdCodeSpan})
			}
			return ast.WalkSkipChildren, nil
		case *ast.RawHTML:
			for i := 0; i < v.Segments.Len(); i++ {
				seg := v.Segments.At(i)
				out = append(out, mdRange{start: seg.Start, end: seg.Stop, kind: mdRawHTML})
			}
			return ast.WalkSkipChildren, nil
		}
		return ast.WalkContinue, nil
	})
	// A line where goldmark opened another fenced block belongs to that new
	// block (for example a fence after a blockquote ends), so it can never
	// be the closing fence of the block before it.
	opens := make(map[int]bool, len(fences))
	for _, f := range fences {
		opens[lineStartOf(doc, f.Pos())] = true
	}
	for _, f := range fences {
		out = append(out, mdRange{start: f.Pos(), end: fencedEnd(doc, f, opens), kind: mdBlock, fenced: true})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].start < out[j].start })
	return out
}

// FencedCodeSpans returns [start, end) byte ranges of fenced code blocks,
// from the opening fence through the closing fence when there is one.
func FencedCodeSpans(doc string) [][2]int {
	var out [][2]int
	for _, m := range markdownMarkup(doc) {
		if m.fenced {
			out = append(out, [2]int{m.start, m.end})
		}
	}
	return out
}

// fencedEnd finds where a fenced block ends. goldmark records the opening
// fence position and the content lines but not the closing fence, so the
// line after the content is included when it is a closing fence (same
// character, at least as long, nothing after it once container markers are
// stripped) and goldmark did not open a new fenced block on it (opens holds
// the line starts of every fenced block). Otherwise the block was closed
// implicitly by its container or the end of the document.
func fencedEnd(doc string, n *ast.FencedCodeBlock, opens map[int]bool) int {
	open := doc[n.Pos():]
	ch := open[0]
	runLen := 0
	for runLen < len(open) && open[runLen] == ch {
		runLen++
	}
	end := lineEndAt(doc, n.Pos())
	if l := n.Lines(); l.Len() > 0 {
		end = trimNL(doc, l.At(l.Len()-1).Stop)
	}
	if end >= len(doc) {
		return len(doc)
	}
	next := end + 1
	if opens[next] {
		return end
	}
	nextEnd := lineEndAt(doc, next)
	line := strings.TrimLeft(doc[next:nextEnd], " >\t")
	k := 0
	for k < len(line) && line[k] == ch {
		k++
	}
	if k >= runLen && strings.TrimSpace(line[k:]) == "" {
		return nextEnd
	}
	return end
}

// codeSpanEnd returns the offset just past a code span's closing backticks.
func codeSpanEnd(doc string, n *ast.CodeSpan) int {
	start := n.Pos()
	run := 0
	for start+run < len(doc) && doc[start+run] == '`' {
		run++
	}
	if run == 0 {
		return -1
	}
	closing := strings.Repeat("`", run)
	from := start + run
	if last := n.LastChild(); last != nil {
		if t, ok := last.(*ast.Text); ok && t.Segment.Stop > from {
			from = t.Segment.Stop
		}
	}
	i := strings.Index(doc[from:], closing)
	if i < 0 {
		return -1
	}
	return from + i + run
}

func lineEndAt(doc string, pos int) int {
	if i := strings.IndexByte(doc[pos:], '\n'); i >= 0 {
		return pos + i
	}
	return len(doc)
}

func lineStartOf(doc string, pos int) int {
	return strings.LastIndexByte(doc[:pos], '\n') + 1
}

// trimNL drops one trailing newline from a segment end.
func trimNL(doc string, end int) int {
	if end > 0 && end <= len(doc) && doc[end-1] == '\n' {
		return end - 1
	}
	return end
}
