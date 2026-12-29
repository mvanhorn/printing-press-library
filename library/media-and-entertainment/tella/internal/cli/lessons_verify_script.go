// Copyright 2026 Greg Ceccarelli and contributors. Licensed under Apache-2.0. See LICENSE.
package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/tella/internal/client"
	"github.com/spf13/cobra"
)

type wordChange struct {
	Kind     string `json:"kind"`
	Severity string `json:"severity"`
	Expected string `json:"expected,omitempty"`
	Heard    string `json:"heard,omitempty"`
	Position int    `json:"script_position"`
}

func changeSeverity(a, b string) string {
	for _, word := range []string{a, b} {
		if strings.IndexFunc(word, unicode.IsDigit) >= 0 {
			return "number"
		}
		switch word {
		case "command", "control", "shift", "option", "space", "enter", "return", "terminal", "spotlight", "brew", "npm", "node", "codex", "claude", "git", "sudo", "install", "version", "path", ".md":
			return "command"
		}
	}
	if a == "" && slices.Contains([]string{"um", "uh", "erm", "so", "then", "well"}, b) {
		return "filler"
	}
	for _, group := range [][]string{{"a", "an", "the", ""}, {"press", "hit", "tap"}, {"open", "launch"}, {"choose", "pick", "select"}, {"folder", "directory"}} {
		if slices.Contains(group, a) && slices.Contains(group, b) {
			return "paraphrase"
		}
	}
	return "meaning_review"
}

// Unit-cost edit distance, with one byte per cell for the traceback.
func compareScript(expected, spoken []scriptToken) ([]wordChange, bool, error) {
	n, m := len(expected), len(spoken)
	if (m+1)*(n+1) > 16000000 {
		return nil, false, fmt.Errorf("attempt too large for word diff")
	}
	steps := make([]byte, (n+1)*(m+1))
	row := make([]int, m+1)
	for j := range row {
		row[j] = j
		steps[j] = '+'
	}
	for i, a := range expected {
		diag := row[0]
		row[0]++
		base := (i + 1) * (m + 1)
		steps[base] = '-'
		for j, b := range spoken {
			cost, op := diag, byte('=')
			if a.text != b.text {
				cost++
				op = '~'
			}
			if row[j]+1 < cost {
				cost = row[j] + 1
				op = '+'
			}
			if row[j+1]+1 < cost {
				cost = row[j+1] + 1
				op = '-'
			}
			diag, row[j+1] = row[j+1], cost
			steps[base+j+1] = op
		}
	}
	changes := []wordChange{}
	unfinished := false
	for i, j := n, m; i > 0 || j > 0; {
		op := steps[i*(m+1)+j]
		if op == '=' {
			i--
			j--
			continue
		}
		change := wordChange{Kind: "changed", Position: i}
		if op != '+' {
			i--
			change.Expected = expected[i].text
		} else {
			change.Kind = "extra"
		}
		if op != '-' {
			j--
			change.Heard = spoken[j].text
		} else {
			change.Kind = "missing"
			unfinished = unfinished || i == n-1
		}
		change.Severity = changeSeverity(change.Expected, change.Heard)
		changes = append(changes, change)
	}
	slices.Reverse(changes)
	return changes, unfinished, nil
}

func playbackWords(ctx context.Context, c *client.Client, video, clip string) ([]takeWord, error) {
	raw, err := getClipTranscript(ctx, c, video, clip, false)
	if err != nil {
		return nil, err
	}
	var transcript struct{ Words []takeWord }
	if err = json.Unmarshal(raw, &transcript); err != nil || transcript.Words == nil {
		return nil, fmt.Errorf("invalid playback transcript for %s", clip)
	}
	return transcript.Words, nil
}

type scriptReview struct {
	ID         string       `json:"id"`
	Status     string       `json:"status"`
	Playback   string       `json:"playback,omitempty"`
	Changes    []wordChange `json:"changes"`
	Unfinished bool         `json:"unfinished"`
}

func newLessonsVerifyScriptCmd(flags *rootFlags) *cobra.Command {
	var input scriptInput
	var plan string
	cmd := &cobra.Command{Use: "verify-script <videoId>", Short: "Compare chosen takes with current playback", Args: workflowArgs(1), Annotations: map[string]string{"mcp:read-only": "true", "mcp:read-flags": "scripts,plan", "pp:data-source": "live"}}
	cmd.Flags().StringVar(&input.file, "scripts", "", "JSON script list or object of lists")
	cmd.Flags().StringVar(&input.set, "set", "", "Select one script list")
	cmd.Flags().StringArrayVar(&input.ids, "take", nil, "Select a take ID (repeatable)")
	cmd.Flags().StringVar(&plan, "plan", "", "Use the chosen stable word ranges from a match plan")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 {
			return cmd.Help()
		}
		if workflowOffline(flags) {
			return writeDryRun(cmd.OutOrStdout(), flags, "lessons verify-script")
		}
		scripts, err := input.read()
		if err != nil {
			return usageErr(err)
		}
		video := args[0]
		c, err := workflowClient(flags)
		if err != nil {
			return err
		}
		var p takePlan
		if plan != "" {
			p, err = loadTakePlan(plan, video)
			if err != nil {
				return err
			}
		} else {
			clips, fresh, err := readTakeClips(cmd.Context(), c, video, "")
			if err != nil {
				return err
			}
			p = fresh
			if err = p.match(scripts, clips); err != nil {
				return err
			}
		}
		byID := map[string]matchedTake{}
		for _, t := range p.Takes {
			byID[t.ID] = t
		}
		playback := map[string][]takeWord{}
		loadPlayback := func(clip string) ([]takeWord, error) {
			if words, ok := playback[clip]; ok {
				return words, nil
			}
			if err := workflowArgs(1)(cmd, []string{clip}); err != nil {
				return nil, err
			}
			words, err := playbackWords(cmd.Context(), c, video, clip)
			playback[clip] = words
			return words, err
		}
		var reviews []scriptReview
		for _, s := range scripts {
			t, ok := byID[s.ID]
			if !ok {
				return fmt.Errorf("take %q absent from plan", s.ID)
			}
			r := scriptReview{ID: s.ID, Status: t.Status}
			if a := t.Best; a != nil {
				current, err := loadPlayback(a.Clip)
				if err != nil {
					return err
				}
				var words []takeWord
				var text []string
				for _, w := range current {
					if w.Index >= a.First && w.Index <= a.Last && !w.Cut {
						words = append(words, w)
						text = append(text, w.Text)
					}
				}
				r.Playback = strings.Join(text, " ")
				r.Changes, r.Unfinished, err = compareScript(scriptText(s.Text), scriptTokens(words))
				if err != nil {
					return err
				}
			}
			reviews = append(reviews, r)
		}
		// A saved plan may predate the removal of a trailing fragment.
		var endings []map[string]any
		for _, end := range p.Endings {
			current, err := loadPlayback(end.Clip)
			if err != nil {
				return err
			}
			var words []string
			for _, w := range current {
				if !w.Cut && w.Index >= end.First && w.Index <= end.Last {
					words = append(words, w.Text)
				}
			}
			endings = append(endings, map[string]any{"clip_id": end.Clip, "audible": len(words) > 0, "playback": strings.Join(words, " ")})
		}
		return printJSONFiltered(cmd.OutOrStdout(), map[string]any{"takes": reviews, "unfinished_endings": endings}, flags)
	}
	return cmd
}
