package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/spf13/cobra"
)

type capcutTimeline struct {
	Start    int64  `json:"start.ms"`
	Duration *int64 `json:"duration.ms"`
	End      *int64 `json:"end.ms"`
}

func (t capcutTimeline) duration() (int64, error) {
	if t.Start < 0 {
		return 0, errors.New("timeline starts before the project")
	}
	if t.Duration != nil && *t.Duration > 0 {
		return *t.Duration, nil
	}
	if t.Duration == nil && t.End != nil && *t.End > t.Start {
		return *t.End - t.Start, nil
	}
	return 0, errors.New("timeline requires a positive duration or a later end")
}

type capcutSegment struct {
	ID       string         `json:"id"`
	Type     string         `json:"type"`
	ParentID string         `json:"parent_id"`
	Timeline capcutTimeline `json:"timeline"`
}

type capcutRange struct {
	Start    int64 `json:"start_ms"`
	Duration int64 `json:"duration_ms"`
}

type capcutSegmentReview struct {
	ID        string       `json:"id"`
	Preserved bool         `json:"preserved"`
	Before    capcutRange  `json:"before"`
	After     *capcutRange `json:"after,omitempty"`
	Changes   []string     `json:"changes"`
}

func loadCapCutDraft(path string) (map[string]capcutSegment, string, error) {
	var raw json.RawMessage
	if err := capcutReadJSON(path, &raw); err != nil {
		return nil, "", err
	}
	raw = capcutResultPayload(raw)
	var wrapper struct {
		Snapshot json.RawMessage `json:"stdraft_json"`
	}
	if err := json.Unmarshal(raw, &wrapper); err != nil {
		return nil, "", err
	}
	if len(wrapper.Snapshot) > 0 {
		if bytes.HasPrefix(wrapper.Snapshot, []byte(`"`)) {
			var encoded string
			if err := json.Unmarshal(wrapper.Snapshot, &encoded); err != nil {
				return nil, "", err
			}
			raw = json.RawMessage(encoded)
		} else {
			raw = wrapper.Snapshot
		}
	}
	var draft struct {
		Segments []capcutSegment `json:"segments"`
	}
	if err := json.Unmarshal(raw, &draft); err != nil {
		return nil, "", fmt.Errorf("read STDraft %s: %w", path, err)
	}
	segments := make(map[string]capcutSegment, len(draft.Segments))
	root := ""
	for _, s := range draft.Segments {
		if s.ID == "" {
			return nil, "", fmt.Errorf("%s contains a segment without an ID", path)
		}
		if _, exists := segments[s.ID]; exists {
			return nil, "", fmt.Errorf("%s repeats segment ID %q", path, s.ID)
		}
		if s.Type == "DRAFT" {
			if root != "" {
				return nil, "", fmt.Errorf("%s contains more than one DRAFT root", path)
			}
			root = s.ID
		}
		segments[s.ID] = s
	}
	if root == "" {
		return nil, "", fmt.Errorf("%s does not contain a DRAFT root", path)
	}
	return segments, root, nil
}

// pp:data-source local
func capcutDraftReviewCmd(flags *rootFlags) *cobra.Command {
	var before, after string
	var segmentIDs []string
	cmd := &cobra.Command{
		Use: "review", Short: "Compare the timeline placement of selected media between two STDrafts",
		Example:     "  capcut-pp-cli drafts review --before examples/draft-before.json --after examples/draft-after.json --segment intro --json",
		Annotations: capcutLocalAnnotation("--before=examples/draft-before.json;--after=examples/draft-after.json;--segment=intro"),
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "drafts review")
			}
			if len(args) != 0 || before == "" || after == "" || len(segmentIDs) == 0 {
				return usageErr(errors.New("drafts review requires --before, --after and at least one --segment ID"))
			}
			oldDraft, oldRoot, err := loadCapCutDraft(before)
			if err != nil {
				return usageErr(err)
			}
			newDraft, newRoot, err := loadCapCutDraft(after)
			if err != nil {
				return usageErr(err)
			}
			preserved := true
			reviews := make([]capcutSegmentReview, 0, len(segmentIDs))
			seen := make(map[string]bool, len(segmentIDs))
			for _, id := range segmentIDs {
				if seen[id] {
					continue
				}
				seen[id] = true
				previous, ok := oldDraft[id]
				if !ok || previous.ParentID != oldRoot || (previous.Type != "VIDEO" && previous.Type != "AUDIO") {
					return usageErr(fmt.Errorf("segment %q must identify root-level audio or video in --before", id))
				}
				duration, err := previous.Timeline.duration()
				if err != nil {
					return usageErr(fmt.Errorf("segment %q in --before: %w", id, err))
				}
				review := capcutSegmentReview{ID: id, Before: capcutRange{previous.Timeline.Start, duration}, Changes: []string{}}
				current, exists := newDraft[id]
				switch {
				case !exists:
					review.Changes = append(review.Changes, "missing")
				case current.ParentID != newRoot || current.Type != previous.Type:
					review.Changes = append(review.Changes, "type_or_parent")
				default:
					newDuration, err := current.Timeline.duration()
					if err != nil {
						return usageErr(fmt.Errorf("segment %q in --after: %w", id, err))
					}
					review.After = &capcutRange{current.Timeline.Start, newDuration}
					if review.Before.Start != review.After.Start {
						review.Changes = append(review.Changes, "start_ms")
					}
					if review.Before.Duration != review.After.Duration {
						review.Changes = append(review.Changes, "duration_ms")
					}
				}
				review.Preserved = len(review.Changes) == 0
				preserved = preserved && review.Preserved
				reviews = append(reviews, review)
			}
			return flags.printJSON(cmd, map[string]any{"preserved": preserved, "segments": reviews})
		},
	}
	cmd.Flags().StringVar(&before, "before", "", "Original STDraft document or drafts get response")
	cmd.Flags().StringVar(&after, "after", "", "Revised STDraft document or drafts get response")
	cmd.Flags().StringSliceVar(&segmentIDs, "segment", nil, "Root-level audio or video segment ID to preserve, repeatable")
	return cmd
}

type capcutQuote struct {
	Request json.RawMessage `json:"request"`
	Quote   struct {
		Estimated     *int64 `json:"estimated_credits"`
		Original      *int64 `json:"original_credits,omitempty"`
		Insufficient  *bool  `json:"insufficient_credits,omitempty"`
		EstimatedAtMS int64  `json:"estimated_at_ms"`
		Label         string `json:"credits_label,omitempty"`
	} `json:"quote"`
	WithinBudget *bool `json:"within_budget,omitempty"`
}

// pp:data-source local
func capcutCreditsCompareCmd(flags *rootFlags) *cobra.Command {
	var input string
	var budget int64
	cmd := &cobra.Command{
		Use: "compare", Short: "Compare saved CapCut credit quotes against a total budget",
		Example:     "  capcut-pp-cli credits compare --input examples/quotes.json --budget 500 --json",
		Annotations: capcutLocalAnnotation("--input=examples/quotes.json;--budget=500"),
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "credits compare")
			}
			if len(args) != 0 || input == "" || budget < 0 {
				return usageErr(errors.New("credits compare requires --input and an optional nonnegative --budget"))
			}
			var rawQuotes []json.RawMessage
			if err := capcutReadJSON(input, &rawQuotes); err != nil {
				return usageErr(err)
			}
			if len(rawQuotes) == 0 {
				return usageErr(errors.New("--input must contain a nonempty array of estimates"))
			}
			quotes := make([]capcutQuote, len(rawQuotes))
			withBudget := cmd.Flags().Changed("budget")
			var total int64
			var currency string
			for index := range quotes {
				quote := &quotes[index]
				if err := json.Unmarshal(capcutResultPayload(rawQuotes[index]), quote); err != nil {
					return usageErr(fmt.Errorf("quote %d: %w", index+1, err))
				}
				if quote.Quote.Estimated == nil || *quote.Quote.Estimated < 0 || quote.Quote.EstimatedAtMS <= 0 || !bytes.HasPrefix(bytes.TrimSpace(quote.Request), []byte("{")) {
					return usageErr(fmt.Errorf("quote %d requires request parameters, a nonnegative estimate and a timestamp", index+1))
				}
				label := strings.TrimSpace(quote.Quote.Label)
				if label != "" && currency != "" && !strings.EqualFold(label, currency) {
					return usageErr(errors.New("quotes use different credit labels"))
				}
				if currency == "" {
					currency = label
				}
				amount := *quote.Quote.Estimated
				if amount > math.MaxInt64-total {
					return usageErr(errors.New("sum of quotes exceeds the supported integer range"))
				}
				total += amount
				quote.WithinBudget = nil
				if withBudget {
					fits := amount <= budget
					quote.WithinBudget = &fits
				}
			}
			slices.SortStableFunc(quotes, func(a, b capcutQuote) int {
				if *a.Quote.Estimated < *b.Quote.Estimated {
					return -1
				}
				if *a.Quote.Estimated > *b.Quote.Estimated {
					return 1
				}
				return 0
			})
			result := map[string]any{"estimated_credits_total": total, "quotes": quotes}
			if withBudget {
				result["budget"] = budget
				result["total_within_budget"] = total <= budget
			}
			return flags.printJSON(cmd, result)
		},
	}
	cmd.Flags().StringVar(&input, "input", "", "JSON array of saved credits estimate responses")
	cmd.Flags().Int64Var(&budget, "budget", 0, "Credit ceiling to compare each variant and the combined estimate")
	return cmd
}
