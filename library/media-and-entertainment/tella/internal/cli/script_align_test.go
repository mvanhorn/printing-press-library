// Copyright 2026 Greg Ceccarelli and contributors. Licensed under Apache-2.0. See LICENSE.
package cli

import (
	"slices"
	"strings"
	"testing"
)

const terminalScript = "Press Command and Space to open Spotlight, type Terminal, and press Enter to open a Terminal window."

func recorded(lines ...string) takeClip {
	c := takeClip{ID: "clip"}
	for _, line := range lines {
		for _, s := range strings.Fields(line) {
			start, end := c.Duration, c.Duration+250
			c.Words = append(c.Words, takeWord{Index: 10 + len(c.Words), Text: s, SourceStart: start + 3020, SourceEnd: end + 3020, Start: &start, End: &end})
			c.Duration = end
		}
		c.Duration += 1500
	}
	return c
}

func TestSpokenTokens(t *testing.T) {
	for text, want := range map[string]string{
		"Don’t re-run Command, TWENTY-one.": "dont re run command 21",
		"twenty seven files in AGENTS.md":   "27 files in agents .md",
		"Agents dot M D, ninety-second":     "agents .md 90 second",
		"press Command and Space.":          "press command and space",
		"I'm on day zero.":                  "im on day 0",
	} {
		var got []string
		for _, token := range scriptText(text) {
			got = append(got, token.text)
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%q => %v", text, got)
		}
	}
}

func TestTakeRetryAcrossClipsPrefersPlayback(t *testing.T) {
	scripts := []takeScript{{ID: "a", Text: "Press Command twice."}}
	first := recorded("Press Shift twice.")
	second := recorded("Press Command twice.")
	second.ID = "second"
	for i := range second.Words {
		w := &second.Words[i]
		w.Cut = true
		w.Start = nil
		w.End = nil
	}
	got, _, _, err := alignTakes(scripts, []takeClip{first, second})
	if err != nil || len(got[0].Attempts) != 2 || got[0].Attempts[1].PlaybackStart != nil || got[0].Best == nil || got[0].Best.Clip != first.ID {
		t.Fatal(got, err)
	}
}

func TestTakeRephrasedRetry(t *testing.T) {
	script := takeScript{ID: "a", Text: "Open the project folder and select the blue template from the sidebar."}
	c := recorded("Open the project folder and select", "Go into your workspace and pick the blue template from the sidebar.")
	for i := 6; i < len(c.Words); i++ {
		w := &c.Words[i]
		w.SourceStart += 500
		w.SourceEnd += 500
		*w.Start += 500
		*w.End += 500
	}
	got, _, _, err := alignTakes([]takeScript{script}, []takeClip{c})
	if err != nil || len(got[0].Attempts) != 2 || got[0].Best == nil || got[0].Best.First != 16 || got[0].Best.Last != 27 || got[0].Best.Unfinished {
		t.Fatal(got, err)
	}
}

func TestTakeTrailingStumble(t *testing.T) {
	s := takeScript{ID: "a", Text: "Open the project folder and select the blue template now."}
	c := recorded("Open the project folder and select wait sorry let me", "Open the project folder and select the blue template.")
	got, _, _, err := alignTakes([]takeScript{s}, []takeClip{c})
	if err != nil || len(got[0].Attempts) != 2 {
		t.Fatal(got, err)
	}
	first := got[0].Attempts[0]
	if !first.Unfinished || !first.PlaybackUnfinished || (got[0].Best != nil && got[0].Best.First == first.First) {
		t.Fatalf("trailing chatter completed the stumble: %+v", got[0])
	}
}

func TestTakeEdgeQualifiers(t *testing.T) {
	s := takeScript{ID: "a", Text: "Press Command and Space to open Spotlight."}
	for _, neg := range []string{"Never", "Do not", "Don't"} {
		c := recorded(neg + " press Command and Space to open Spotlight unless instructed.")
		got, _, _, err := alignTakes([]takeScript{s}, []takeClip{c})
		if err != nil || got[0].Best == nil {
			t.Fatal(got, err)
		}
		a := got[0].Best
		changes, _, err := compareScript(scriptText(s.Text), scriptTokens(c.Words[a.First-10:a.Last-9]))
		if err != nil || len(changes) < 3 || changes[0].Severity != "meaning_review" || changes[len(changes)-1].Heard != "instructed" || a.First != 10 || a.Last != c.Words[len(c.Words)-1].Index {
			t.Errorf("%s: %+v %v %v", neg, a, changes, err)
		}
	}
}

func TestTakeEdgesRespectAdjacentReading(t *testing.T) {
	scripts := []takeScript{{ID: "a", Text: "Open the project folder"}, {ID: "b", Text: "Select the blue template"}}
	got, _, _, err := alignTakes(scripts, []takeClip{recorded("Open the project folder select the blue template")})
	if err != nil || got[0].Best == nil || got[1].Best == nil || got[0].Best.Last != 13 || got[1].Best.First != 14 {
		t.Fatal(got, err)
	}
}

func TestTakeMostlyCutRetry(t *testing.T) {
	s := takeScript{ID: "a", Text: "Press Command and Space to open Spotlight."}
	c := recorded("Hit Command and Space to open Spotlight.", s.Text)
	for i := 7; i < 13; i++ {
		c.Words[i].Cut = true
		c.Words[i].Start = nil
		c.Words[i].End = nil
	}
	got, _, _, err := alignTakes([]takeScript{s}, []takeClip{c})
	if err != nil || len(got[0].Attempts) != 2 || got[0].Best == nil || got[0].Best.First != 10 || got[0].Attempts[1].Coverage != 1 || got[0].Attempts[1].PlaybackCoverage != 1.0/7 {
		t.Fatal(got, err)
	}
}

func TestTakeSignedNumber(t *testing.T) {
	changes, _, err := compareScript(scriptText("Set the offset to -10 before applying"), scriptText("Set the offset to ten before applying"))
	if err != nil || len(changes) != 1 || changes[0].Severity != "number" || changes[0].Expected != "-10" || changes[0].Heard != "10" {
		t.Fatal(changes, err)
	}
}

func TestTakePauseWithinScript(t *testing.T) {
	c := recorded("Press Command and Space to open Spotlight.", "Type Terminal and press Enter to open a Terminal window.")
	got, _, _, err := alignTakes([]takeScript{{ID: "clip-01", Text: terminalScript}}, []takeClip{c})
	if err != nil || len(got[0].Attempts) != 1 || got[0].Best == nil || got[0].Best.Coverage != 1 {
		t.Fatal(got, err)
	}
}

func TestRecordedTakes(t *testing.T) {
	scripts := []takeScript{{ID: "a", Text: terminalScript}, {ID: "b", Text: "Run the Homebrew install command shown on screen."}, {ID: "c", Text: "Today we open your project folder and book thirty linked practice blocks."}}
	c := recorded("Testing my microphone.", scripts[2].Text, "Press Command and Space to open", terminalScript, terminalScript, "Once you do this put it on your")
	takes, pre, tails, err := alignTakes(scripts, []takeClip{c})
	if err != nil {
		t.Fatal(err)
	}
	a := takes[0]
	if len(pre) != 1 || pre[0].Last != 12 || len(tails) != 1 || tails[0].Last != c.Words[len(c.Words)-1].Index {
		t.Fatal(pre, tails)
	}
	if len(a.Attempts) != 3 || !a.Attempts[0].Unfinished || !a.Duplicated || a.Best == nil || a.Best.Coverage != 1 || a.Best.Unfinished {
		t.Fatalf("%+v", a)
	}
	if !a.OutOfOrder || !takes[2].OutOfOrder || takes[1].Status != "missing" {
		t.Fatal(takes)
	}
}

func TestParaphrasedTake(t *testing.T) {
	c := recorded("Testing the microphone.", "First open Spotlight. So press Command and Space to open Spotlight and then type Terminal. Into the Spotlight bar and press Enter, and that is your Terminal window. This comes with every Mac. Once you do this put it on your")
	takes, pre, tails, err := alignTakes([]takeScript{{ID: "clip-01", Text: terminalScript}}, []takeClip{c})
	a := takes[0].Best
	if err != nil || a == nil || a.First != 16 || a.Last != 40 || a.SourceStart != *a.PlaybackStart+3020 || a.Coverage != 14.0/17 || a.Accuracy != 14.0/25 || a.Unfinished || len(pre) != 1 || len(tails) != 1 {
		t.Fatalf("%+v %v %v %v", a, pre, tails, err)
	}
}

func TestSimilarIntros(t *testing.T) {
	intro := "Ask Claude or Codex whether to take a"
	scripts := []takeScript{{ID: "a", Text: intro + " Friday afternoon market booth."}, {ID: "b", Text: intro + " morning flight to Boston."}}
	for _, tc := range []struct{ speech, a, b string }{
		{intro, "ambiguous", "ambiguous"},
		{scripts[0].Text, "found", "missing"},
		{scripts[1].Text, "missing", "found"},
	} {
		got, _, _, err := alignTakes(scripts, []takeClip{recorded(tc.speech)})
		if err != nil || got[0].Status != tc.a || got[1].Status != tc.b {
			t.Fatal(tc, got, err)
		}
	}
}

func TestTakeDiff(t *testing.T) {
	changes, unfinished, err := compareScript(scriptText("Open the project folder press Command twenty times and close the app"), scriptText("Launch the project folder um press Shift 30 times and close"))
	if err != nil || !unfinished {
		t.Fatal(changes, unfinished, err)
	}
	var severity, kind []string
	for _, c := range changes {
		severity = append(severity, c.Severity)
		kind = append(kind, c.Kind)
	}
	for _, want := range []string{"paraphrase", "filler", "number", "command", "meaning_review"} {
		if !slices.Contains(severity, want) {
			t.Error(want, changes)
		}
	}
	for _, want := range []string{"missing", "extra", "changed"} {
		if !slices.Contains(kind, want) {
			t.Error(want, changes)
		}
	}
}
