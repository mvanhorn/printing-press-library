// Copyright 2026 Greg Ceccarelli and contributors. Licensed under Apache-2.0. See LICENSE.
package cli

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

type takeScript struct {
	ID    string `json:"id"`
	Where string `json:"where,omitempty"`
	Text  string `json:"text"`
}

type takeWord struct {
	Index       int      `json:"index"`
	Text        string   `json:"text"`
	SourceStart float64  `json:"sourceStartTimeMs"`
	SourceEnd   float64  `json:"sourceEndTimeMs"`
	Start       *float64 `json:"startTimeMs,omitempty"`
	End         *float64 `json:"endTimeMs,omitempty"`
	Cut         bool     `json:"cut,omitempty"`
}

type takeClip struct {
	ID               string
	Offset, Duration float64
	Words            []takeWord
}

type takeWindow struct {
	Clip          string   `json:"clip_id"`
	First         int      `json:"first_index"`
	Last          int      `json:"last_index"`
	SourceStart   float64  `json:"source_start_ms"`
	SourceEnd     float64  `json:"source_end_ms"`
	PlaybackStart *float64 `json:"video_start_ms,omitempty"`
	PlaybackEnd   *float64 `json:"video_end_ms,omitempty"`
}

func (c takeClip) window(lo, hi int) takeWindow {
	a, b := c.Words[lo], c.Words[hi]
	w := takeWindow{Clip: c.ID, First: a.Index, Last: b.Index, SourceStart: a.SourceStart, SourceEnd: b.SourceEnd}
	for _, word := range c.Words[lo : hi+1] {
		if word.Cut {
			continue
		}
		if w.PlaybackStart == nil || c.Offset+*word.Start < *w.PlaybackStart {
			start := c.Offset + *word.Start
			w.PlaybackStart = &start
		}
		if w.PlaybackEnd == nil || c.Offset+*word.End > *w.PlaybackEnd {
			end := c.Offset + *word.End
			w.PlaybackEnd = &end
		}
	}
	return w
}

type takeAttempt struct {
	takeWindow
	Coverage           float64 `json:"coverage"`
	Accuracy           float64 `json:"accuracy"`
	Unfinished         bool    `json:"unfinished"`
	PlaybackCoverage   float64 `json:"playback_coverage"`
	PlaybackAccuracy   float64 `json:"playback_accuracy"`
	PlaybackUnfinished bool    `json:"playback_unfinished"`
	Ambiguous          bool    `json:"ambiguous,omitempty"`
}

type matchedTake struct {
	takeScript
	Status     string        `json:"status"`
	Best       *takeAttempt  `json:"best,omitempty"`
	Attempts   []takeAttempt `json:"attempts"`
	Duplicated bool          `json:"duplicated"`
	OutOfOrder bool          `json:"out_of_order"`
}

type scriptToken struct {
	text        string
	first, last int
}

var spokenNumbers = func() map[string]int {
	numbers := map[string]int{}
	for i, s := range strings.Fields("zero one two three four five six seven eight nine ten eleven twelve thirteen fourteen fifteen sixteen seventeen eighteen nineteen") {
		numbers[s] = i
	}
	for i, s := range strings.Fields("twenty thirty forty fifty sixty seventy eighty ninety") {
		numbers[s] = (i + 2) * 10
	}
	return numbers
}()

var scriptPunctuation = strings.NewReplacer("’", "", "'", "", "‘", "", ".md", " dot md ")

func scriptTokens(words []takeWord) []scriptToken {
	var out []scriptToken
	tens := 0
	segment := 0
	for i, w := range words {
		text := strings.TrimLeft(scriptPunctuation.Replace(strings.ToLower(w.Text)), "(\"[")
		if i > 0 && w.SourceStart-words[i-1].SourceEnd >= 1500 {
			tens = 0
			segment = len(out)
		}
		for j, part := range strings.FieldsFunc(text, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
			t := scriptToken{part, i, i}
			if j == 0 && part[0] >= '0' && part[0] <= '9' && (strings.HasPrefix(text, "-") || strings.HasPrefix(text, "−")) {
				t.text = "-" + part
			}
			n := len(out)
			previous := tens
			tens = 0
			if num, ok := spokenNumbers[part]; ok {
				if num >= 20 {
					tens = num
				}
				if previous > 0 && num > 0 && num < 10 {
					t.first = out[n-1].first
					num += previous
					out = out[:n-1]
				}
				t.text = strconv.Itoa(num)
			} else if part == "d" && n-segment >= 2 && out[n-1].text == "m" && out[n-2].text == "dot" {
				t.text = ".md"
				t.first = out[n-2].first
				out = out[:n-2]
			} else if part == "md" && n > segment && out[n-1].text == "dot" {
				t.text = ".md"
				t.first = out[n-1].first
				out = out[:n-1]
			}
			out = append(out, t)
		}
	}
	return out
}

func scriptText(s string) []scriptToken {
	words := []takeWord{}
	for _, part := range strings.Fields(s) {
		words = append(words, takeWord{Text: part})
	}
	return scriptTokens(words)
}

type alignment struct {
	score, matches, start, scriptStart int
}

type candidate struct {
	alignment
	take, end, scriptEnd int
}

// Smith-Waterman with rolling rows. Retain local endpoints so a later retry
// doesn't erase the first attempt. Only carry a direct continuation across a pause.
func takeCandidates(id int, script, speech []scriptToken, words []takeWord) ([]candidate, candidate) {
	prev, row := make([]alignment, len(script)+1), make([]alignment, len(script)+1)
	var hits []candidate
	var best, longest candidate
	for i, t := range speech {
		if i > 0 && words[t.first].SourceStart-words[speech[i-1].last].SourceEnd >= 1500 {
			clear(prev)
			next := best.scriptEnd + 1
			if best.matches >= 3 && next+3 <= len(script) && i+3 <= len(speech) &&
				slices.EqualFunc(script[next:next+3], speech[i:i+3], func(a, b scriptToken) bool { return a.text == b.text }) {
				prev[next] = best.alignment
			}
		}
		best = candidate{}
		for j, s := range script {
			a := prev[j]
			same := s.text == t.text
			if same {
				if a.score <= 0 {
					a = alignment{start: i, scriptStart: j}
				}
				a.score += 5
				a.matches++
			} else {
				a.score -= 2
			}
			if same && a.score > best.score {
				best = candidate{a, id, i, j}
			}
			if b := prev[j+1]; b.score-2 > a.score {
				a = b
				a.score -= 2
			}
			if b := row[j]; b.score-2 > a.score {
				a = b
				a.score -= 2
			}
			if a.score <= 0 {
				a = alignment{}
			}
			row[j+1] = a
		}
		prev, row = row, prev
		// Even a single surviving word counts toward playback coverage.
		if best.matches > longest.matches {
			longest = best
		}
		if best.matches < min(3, (len(script)+2)/2) || best.matches*2 < i-best.start+1 {
			continue
		}
		// Short fragments need a recognizable opening, not a stray common phrase.
		if best.matches*2 < len(script) && (best.scriptStart > 1 || best.matches < 4 && best.scriptStart != 0) {
			continue
		}
		hits = append(hits, best)
	}
	return hits, longest
}

func sentenceEnd(word string) bool {
	s := strings.TrimRight(word, "\"’”')")
	return strings.HasSuffix(s, ".") || strings.HasSuffix(s, "!") || strings.HasSuffix(s, "?")
}

func distinctiveMatch(script, speech, other []scriptToken) bool {
	heard := map[string]bool{}
	for _, t := range speech {
		heard[t.text] = true
	}
	for _, t := range other {
		delete(heard, t.text)
	}
	for _, t := range script {
		if heard[t.text] {
			return true
		}
	}
	return false
}

// Keep the source scores for review, but rank only what a duplicate will play.
func (a *takeAttempt) scorePlayback(script []scriptToken, words []takeWord) {
	if !slices.ContainsFunc(words, func(w takeWord) bool { return w.Cut }) {
		a.PlaybackCoverage, a.PlaybackAccuracy, a.PlaybackUnfinished = a.Coverage, a.Accuracy, a.Unfinished
		return
	}
	var audible []takeWord
	for _, w := range words {
		if !w.Cut {
			w.SourceStart, w.SourceEnd = *w.Start, *w.End
			audible = append(audible, w)
		}
	}
	spoken := scriptTokens(audible)
	_, hit := takeCandidates(0, script, spoken, audible)
	a.PlaybackCoverage = float64(hit.matches) / float64(len(script))
	a.PlaybackAccuracy = float64(hit.matches) / float64(max(1, len(spoken)))
	a.PlaybackUnfinished = hit.matches == 0 || hit.scriptEnd < len(script)-1
}

func (t *matchedTake) record(a takeAttempt) {
	t.Attempts = append(t.Attempts, a)
	if a.Ambiguous {
		if t.Best == nil {
			t.Status = "ambiguous"
		}
		return
	}
	if a.PlaybackCoverage < 0.5 {
		if t.Status == "missing" {
			t.Status = "partial"
		}
		return
	}
	if b := t.Best; b != nil {
		t.Duplicated = true
		// Prefer audible, complete deliveries, then coverage over brevity.
		if b.PlaybackUnfinished != a.PlaybackUnfinished {
			if a.PlaybackUnfinished {
				return
			}
		} else if 2*a.PlaybackCoverage+a.PlaybackAccuracy < 2*b.PlaybackCoverage+b.PlaybackAccuracy {
			return
		}
	}
	t.Status = "found"
	t.Best = &a
}

func chooseAttempts(c takeClip, scripts [][]scriptToken, takes []matchedTake) (int, int) {
	words := c.Words
	speech := scriptTokens(words)
	var hits []candidate
	for i, s := range scripts {
		candidates, _ := takeCandidates(i, s, speech, words)
		hits = append(hits, candidates...)
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].score == hits[j].score {
			return hits[i].matches > hits[j].matches
		}
		return hits[i].score > hits[j].score
	})
	first, last := len(words), -1
	used := make([]bool, len(speech))
	// Reserve aligned spans before expanding edges into unpunctuated speech.
	var selected []int
	for k, h := range hits {
		if slices.Contains(used[h.start:h.end+1], true) {
			continue
		}
		selected = append(selected, k)
		for i := h.start; i <= h.end; i++ {
			used[i] = true
		}
	}
	for _, k := range selected {
		h := hits[k]
		rivals := map[int]candidate{}
		checked := map[int]bool{h.take: true}
		for _, r := range hits[k+1:] {
			if r.score*4 < h.score*3 {
				break
			}
			if checked[r.take] || r.start > h.end || r.end < h.start {
				continue
			}
			checked[r.take] = true
			// Close competitors need both a distinctive word and a score margin.
			distinctive := distinctiveMatch(scripts[h.take][h.scriptStart:h.scriptEnd+1], speech[h.start:h.end+1], scripts[r.take])
			if !distinctive || (h.score-r.score)*12 < h.score {
				rivals[r.take] = r
			}
		}
		// Keep qualifiers and rephrased openings within the spoken sentence.
		begin, end := h.start, h.end
		for begin > 0 && !used[begin-1] {
			prev := words[speech[begin-1].last]
			if sentenceEnd(prev.Text) || words[speech[begin].first].SourceStart-prev.SourceEnd >= 1500 {
				break
			}
			begin--
		}
		for end+1 < len(speech) && !used[end+1] {
			prev := words[speech[end].last]
			if sentenceEnd(prev.Text) || words[speech[end+1].first].SourceStart-prev.SourceEnd >= 1500 {
				break
			}
			end++
		}
		for i := begin; i <= end; i++ {
			used[i] = true
		}
		lo, hi := speech[begin].first, speech[end].last
		first = min(first, lo)
		last = max(last, hi)
		record := func(hit candidate) {
			n := len(scripts[hit.take])
			a := takeAttempt{
				takeWindow: c.window(lo, hi),
				Coverage:   float64(hit.matches) / float64(n),
				Accuracy:   float64(hit.matches) / float64(end-begin+1),
				Unfinished: hit.scriptEnd+end-h.end < n-1,
				Ambiguous:  len(rivals) > 0,
			}
			a.scorePlayback(scripts[hit.take], words[lo:hi+1])
			takes[hit.take].record(a)
		}
		record(h)
		for _, r := range rivals {
			record(r)
		}
	}
	return first, last
}

func alignTakes(scripts []takeScript, clips []takeClip) ([]matchedTake, []takeWindow, []takeWindow, error) {
	takes := make([]matchedTake, len(scripts))
	tokens := make([][]scriptToken, len(scripts))
	total := 0
	for i, s := range scripts {
		takes[i] = matchedTake{takeScript: s, Status: "missing", Attempts: []takeAttempt{}}
		tokens[i] = scriptText(s.Text)
		total += len(tokens[i])
	}
	var chatter, endings []takeWindow
	order := map[string]int{}
	for i, c := range clips {
		order[c.ID] = i
		if len(c.Words)*total > 100000000 {
			return nil, nil, nil, fmt.Errorf("alignment too large, narrow --take or --clip")
		}
		first, last := chooseAttempts(c, tokens, takes)
		if first > 0 && last >= 0 {
			chatter = append(chatter, c.window(0, first-1))
		}
		end := len(c.Words) - 1
		if end > last && !sentenceEnd(c.Words[end].Text) {
			start := end
			for start > last+1 && !sentenceEnd(c.Words[start-1].Text) && c.Words[start].SourceStart-c.Words[start-1].SourceEnd < 1500 {
				start--
			}
			endings = append(endings, c.window(start, end))
		}
	}
	before := func(a, b takeAttempt) bool {
		if a.Clip != b.Clip {
			return order[a.Clip] < order[b.Clip]
		}
		return a.First < b.First
	}
	for i, t := range takes {
		sort.SliceStable(t.Attempts, func(i, j int) bool { return before(t.Attempts[i], t.Attempts[j]) })
		if t.Best == nil {
			continue
		}
		for j := 0; j < i; j++ {
			if b := takes[j].Best; b != nil && before(*t.Best, *b) {
				takes[i].OutOfOrder = true
				takes[j].OutOfOrder = true
			}
		}
	}
	return takes, chatter, endings, nil
}
