// Copyright 2026 Greg Ceccarelli and contributors. Licensed under Apache-2.0. See LICENSE.
package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/tella/internal/client"
	"github.com/spf13/cobra"
)

type scriptInput struct {
	file, set string
	ids       []string
}

func readTakeFile(name string, limit int64) ([]byte, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("file exceeds %d bytes", limit)
	}
	return data, err
}

func (in scriptInput) read() ([]takeScript, error) {
	if in.file == "" {
		return nil, fmt.Errorf("--scripts is required")
	}
	raw, err := readTakeFile(in.file, 1<<20)
	if err != nil {
		return nil, err
	}
	raw = bytes.TrimSpace(raw)
	if !json.Valid(raw) {
		return nil, fmt.Errorf("invalid scripts JSON")
	}
	var all []takeScript
	if raw[0] == '{' {
		// Decode in file order so out-of-order reporting spans sets consistently.
		d := json.NewDecoder(bytes.NewReader(raw))
		_, _ = d.Token()
		for d.More() {
			key, _ := d.Token()
			var list []takeScript
			if err = d.Decode(&list); err != nil || list == nil {
				return nil, fmt.Errorf("expected script list for %v", key)
			}
			if in.set == "" || key == in.set {
				all = append(all, list...)
			}
		}
	} else if in.set != "" || json.Unmarshal(raw, &all) != nil {
		return nil, fmt.Errorf("expected script list (--set requires an object)")
	}
	if len(all) == 0 {
		return nil, fmt.Errorf("no scripts for set %q", in.set)
	}
	wanted := map[string]bool{}
	for _, id := range in.ids {
		wanted[id] = true
	}
	seen := map[string]bool{}
	var selected []takeScript
	for _, s := range all {
		s.ID = strings.TrimSpace(s.ID)
		if s.ID == "" || seen[s.ID] || len(scriptText(s.Text)) == 0 {
			return nil, fmt.Errorf("empty or duplicate id or empty text for take %q", s.ID)
		}
		seen[s.ID] = true
		if len(in.ids) == 0 || wanted[s.ID] {
			selected = append(selected, s)
			delete(wanted, s.ID)
		}
	}
	for id := range wanted {
		return nil, fmt.Errorf("unknown --take %q", id)
	}
	return selected, nil
}

type takePlan struct {
	Video       string        `json:"video_id"`
	Clip        string        `json:"clip_id,omitempty"`
	Fingerprint string        `json:"fingerprint"`
	Takes       []matchedTake `json:"takes"`
	Chatter     []takeWindow  `json:"pre_roll"`
	Endings     []takeWindow  `json:"unfinished_endings"`
	Warnings    []string      `json:"warnings"`
}

func loadTakePlan(name, video string) (takePlan, error) {
	var plan takePlan
	if name == "" {
		return plan, fmt.Errorf("--plan is required")
	}
	raw, err := readTakeFile(name, 32<<20)
	if err != nil {
		return plan, err
	}
	if err = json.Unmarshal(raw, &plan); err != nil {
		return plan, err
	}
	if plan.Video != video || plan.Fingerprint == "" || len(plan.Takes) == 0 {
		return plan, fmt.Errorf("invalid plan or wrong video")
	}
	return plan, nil
}

func writeTakeRecord(f *os.File, value any) error {
	if err := json.NewEncoder(f).Encode(value); err != nil {
		return err
	}
	return f.Sync()
}

func readTakeClips(ctx context.Context, c *client.Client, video, only string) ([]takeClip, takePlan, error) {
	p := takePlan{Video: video, Clip: only}
	timeline, raw, err := readLessonTimeline(ctx, c, video)
	if err != nil {
		return nil, p, err
	}
	var edits struct {
		Clips   []struct{ Contents struct{ Cuts, Zooms int } }
		Details struct {
			Clips []struct {
				ClipID string
				Cuts   []json.RawMessage
			}
		}
	}
	if err = json.Unmarshal(raw, &edits); err != nil {
		return nil, p, err
	}
	cuts := map[string][]json.RawMessage{}
	for _, detail := range edits.Details.Clips {
		cuts[detail.ClipID] = detail.Cuts
	}
	var clips []takeClip
	for i, clip := range timeline.Clips {
		if only != "" && only != clip.ID {
			continue
		}
		if strings.ContainsAny(clip.ID, "/\\?#") || clip.ID == "." || clip.ID == ".." {
			return nil, p, fmt.Errorf("invalid timeline clip id")
		}
		data, err := getClipTranscript(ctx, c, video, clip.ID, true)
		if err != nil {
			return nil, p, err
		}
		var transcript struct{ Words []takeWord }
		if err = json.Unmarshal(data, &transcript); err != nil || transcript.Words == nil {
			return nil, p, fmt.Errorf("invalid transcript for %s", clip.ID)
		}
		counts := edits.Clips[i].Contents
		edited := counts.Cuts > 0 || counts.Zooms > 0 || len(cuts[clip.ID]) > 0
		previous := -1
		for _, w := range transcript.Words {
			if w.Index <= previous || w.SourceStart < 0 || w.SourceEnd < w.SourceStart || (!w.Cut && (w.Start == nil || w.End == nil || *w.Start < 0 || *w.End < *w.Start)) {
				return nil, p, fmt.Errorf("invalid timing or index in %s at word %d", clip.ID, w.Index)
			}
			previous = w.Index
			edited = edited || w.Cut
		}
		if edited {
			p.Warnings = append(p.Warnings, fmt.Sprintf("%s has existing cuts or zooms (possibly automatic edits). Check playback before splitting.", clip.ID))
		}
		clips = append(clips, takeClip{clip.ID, clip.TimelineStartMs, clip.DurationMs, transcript.Words})
	}
	if len(clips) == 0 {
		return nil, p, fmt.Errorf("no matching clip in timeline")
	}
	h := sha256.New()
	if err = json.NewEncoder(h).Encode([]any{clips, cuts, edits.Clips}); err != nil {
		return nil, p, err
	}
	p.Fingerprint = fmt.Sprintf("%x", h.Sum(nil))
	return clips, p, nil
}

func (p *takePlan) match(scripts []takeScript, clips []takeClip) error {
	var err error
	p.Takes, p.Chatter, p.Endings, err = alignTakes(scripts, clips)
	return err
}

func newLessonsMatchCmd(flags *rootFlags) *cobra.Command {
	var input scriptInput
	var clip, save string
	cmd := &cobra.Command{Use: "match <videoId>", Short: "Match recorded attempts to scripts before cleanup", Args: workflowArgs(1), Annotations: map[string]string{"mcp:read-only": "false", "mcp:read-flags": "scripts", "pp:data-source": "live"}}
	cmd.Flags().StringVar(&input.file, "scripts", "", "JSON script list or object of lists")
	cmd.Flags().StringVar(&input.set, "set", "", "Select one script list")
	cmd.Flags().StringArrayVar(&input.ids, "take", nil, "Select a take ID (repeatable)")
	cmd.Flags().StringVar(&clip, "clip", "", "Limit to one clip ID")
	cmd.Flags().StringVar(&save, "save-plan", "", "Write a new private match plan")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 {
			return cmd.Help()
		}
		if workflowOffline(flags) {
			return writeDryRun(cmd.OutOrStdout(), flags, "lessons match")
		}
		scripts, err := input.read()
		if err != nil {
			return usageErr(err)
		}
		c, err := workflowClient(flags)
		if err != nil {
			return err
		}
		clips, p, err := readTakeClips(cmd.Context(), c, args[0], clip)
		if err != nil {
			return err
		}
		if err = p.match(scripts, clips); err != nil {
			return err
		}
		if save != "" && !flags.dryRun {
			f, err := os.OpenFile(save, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if err != nil {
				return err
			}
			if err = errors.Join(writeTakeRecord(f, p), f.Close()); err != nil {
				return err
			}
		}
		if flags.asJSON || flags.compact || flags.selectFields != "" {
			return printJSONFiltered(cmd.OutOrStdout(), p, flags)
		}
		for _, w := range p.Warnings {
			fmt.Fprintln(cmd.ErrOrStderr(), w)
		}
		for _, t := range p.Takes {
			fmt.Fprintf(cmd.OutOrStdout(), "%s  %s  %d attempt(s)", t.ID, t.Status, len(t.Attempts))
			if a := t.Best; a != nil {
				fmt.Fprintf(cmd.OutOrStdout(), "  %s source %.2f–%.2fs  %.0f%% playback coverage", a.Clip, a.SourceStart/1000, a.SourceEnd/1000, a.PlaybackCoverage*100)
				if a.PlaybackUnfinished {
					fmt.Fprint(cmd.OutOrStdout(), "  unfinished")
				}
				if t.Duplicated {
					fmt.Fprint(cmd.OutOrStdout(), "  duplicated")
				}
				if t.OutOfOrder {
					fmt.Fprint(cmd.OutOrStdout(), "  out of order")
				}
			}
			fmt.Fprintln(cmd.OutOrStdout())
		}
		return nil
	}
	return cmd
}
