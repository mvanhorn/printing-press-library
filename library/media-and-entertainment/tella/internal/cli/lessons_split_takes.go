// Copyright 2026 Greg Ceccarelli and contributors. Licensed under Apache-2.0. See LICENSE.
package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/tella/internal/client"
	"github.com/spf13/cobra"
)

type takeTrim struct {
	Start float64 `json:"startTime"`
	End   float64 `json:"endTime"`
}

type splitTake struct {
	ID         string   `json:"take_id"`
	Name       string   `json:"name"`
	Trim       takeTrim `json:"trim"`
	Created    string   `json:"created_video_id,omitempty"`
	Transcript string   `json:"transcript,omitempty"`
}

func trimTake(t matchedTake, c takeClip) (splitTake, error) {
	a := t.Best
	if a.PlaybackStart == nil || a.PlaybackEnd == nil {
		return splitTake{}, fmt.Errorf("%s has no playback", t.ID)
	}
	left, right := c.Offset, c.Offset+c.Duration
	for _, w := range c.Words {
		if w.Cut {
			continue
		}
		if w.Index < a.First {
			left = max(left, c.Offset+*w.End)
		}
		if w.Index > a.Last {
			right = min(right, c.Offset+*w.Start)
		}
	}
	if left > *a.PlaybackStart || right < *a.PlaybackEnd || right-left < 1000 {
		return splitTake{}, fmt.Errorf("%s cannot be isolated for one second without overlapping speech", t.ID)
	}
	start := max(left, *a.PlaybackStart-180)
	end := min(right, *a.PlaybackEnd+180)
	if end-start < 1000 {
		start = max(left, end-1000)
		end = start + 1000
	}
	name := []rune(strings.Join(strings.Fields(t.ID+" "+t.Where), " "))
	return splitTake{ID: t.ID, Name: string(name[:min(len(name), 255)]), Trim: takeTrim{start / 1000, end / 1000}}, nil
}

func duplicateTake(ctx context.Context, c *client.Client, video string, item *splitTake, record *os.File) error {
	body := map[string]any{"name": item.Name, "trim": item.Trim}
	raw, _, err := c.Post(ctx, videoPath(video)+"/duplicate", body)
	if err != nil {
		return err
	}
	var result struct{ Video struct{ ID string } }
	if err = json.Unmarshal(raw, &result); err != nil || result.Video.ID == "" || result.Video.ID == video {
		return fmt.Errorf("unexpected duplicate response for %s", item.ID)
	}
	item.Created = result.Video.ID
	if err = writeTakeRecord(record, item); err != nil {
		return fmt.Errorf("created %s but could not record it: %w", item.Created, err)
	}
	timeline, _, err := readLessonTimeline(ctx, c, item.Created)
	if err != nil {
		return err
	}
	var text []string
	for _, clip := range timeline.Clips {
		words, err := playbackWords(ctx, c, item.Created, clip.ID)
		if err != nil {
			return err
		}
		for _, w := range words {
			text = append(text, w.Text)
		}
	}
	item.Transcript = strings.Join(text, " ")
	if len(text) == 0 {
		return fmt.Errorf("no playback transcript for duplicate %s", item.Created)
	}
	return nil
}

func newLessonsSplitTakesCmd(flags *rootFlags) *cobra.Command {
	var plan string
	var apply bool
	cmd := &cobra.Command{Use: "split-takes <videoId>", Short: "Plan trimmed video copies for matched takes", Args: workflowArgs(1), Annotations: map[string]string{"mcp:read-only": "false", "mcp:read-flags": "plan", "pp:data-source": "live"}}
	cmd.Flags().StringVar(&plan, "plan", "", "Saved match plan")
	cmd.Flags().BoolVar(&apply, "apply", false, "Create the copies (--dry-run always wins)")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 {
			return cmd.Help()
		}
		if workflowOffline(flags) {
			return writeDryRun(cmd.OutOrStdout(), flags, "lessons split-takes")
		}
		video := args[0]
		p, err := loadTakePlan(plan, video)
		if err != nil {
			return usageErr(err)
		}
		c, err := workflowClient(flags)
		if err != nil {
			return err
		}
		clips, fresh, err := readTakeClips(cmd.Context(), c, video, p.Clip)
		if err != nil {
			return err
		}
		if fresh.Fingerprint != p.Fingerprint {
			return fmt.Errorf("stale plan: transcript or cuts changed")
		}
		scripts := make([]takeScript, len(p.Takes))
		for i, t := range p.Takes {
			scripts[i] = t.takeScript
		}
		if err = fresh.match(scripts, clips); err != nil {
			return err
		}
		if !reflect.DeepEqual(fresh.Takes, p.Takes) {
			return fmt.Errorf("plan selections changed, run match again")
		}
		byID := map[string]takeClip{}
		for _, clip := range clips {
			byID[clip.ID] = clip
		}
		items := []splitTake{}
		partial := []string{}
		for _, t := range fresh.Takes {
			if t.Best == nil {
				if t.Status == "partial" {
					partial = append(partial, t.ID)
				}
				continue
			}
			item, err := trimTake(t, byID[t.Best.Clip])
			if err != nil {
				return err
			}
			items = append(items, item)
		}
		write := apply && !flags.dryRun
		if write && len(items) > 0 {
			// Claim before POST. Even an interrupted or indeterminate write must not be retried blindly.
			file := plan + ".split.jsonl"
			f, err := os.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if os.IsExist(err) {
				return fmt.Errorf("split already attempted, check %s before creating more copies", file)
			}
			if err != nil {
				return err
			}
			defer f.Close()
			for i := range items {
				if err = duplicateTake(cmd.Context(), c, video, &items[i], f); err != nil {
					return workflowFailure(cmd, flags, items, fmt.Errorf("split stopped, check %s: %w", file, err))
				}
			}
		}
		return printJSONFiltered(cmd.OutOrStdout(), map[string]any{"apply": write, "videos": items, "partial": partial, "warnings": fresh.Warnings}, flags)
	}
	return cmd
}
