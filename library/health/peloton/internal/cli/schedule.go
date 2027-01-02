// Copyright 2026 Felix Banuchi and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/mvanhorn/printing-press-library/library/health/peloton/internal/cliutil"
	"github.com/spf13/cobra"
)

// ScheduleWritesEnvVar turns on the two commands that change the Peloton
// calendar. Everything else in this CLI is read-only, so they are off unless the
// operator opts in: refused by the CLI and absent from the MCP tool list.
const ScheduleWritesEnvVar = "PELOTON_ENABLE_SCHEDULE_WRITES"

const (
	scheduleDefaultDays = 14
	scheduleMaxDays     = 31
	// scheduleAppDays is how many days past today Peloton's iOS app was seen to
	// list. Peloton accepts later starts than that, and other apps may differ, so
	// this only drives advice and never blocks an add.
	scheduleAppDays = 13
)

var (
	scheduleNow           = time.Now
	scheduleReadBackPause = time.Second
	rideIDPattern         = regexp.MustCompile(`^[0-9a-f]{32}$`)
	scheduledIDPattern    = regexp.MustCompile(`^[A-Za-z0-9+/_-]{1,1000}={0,2}$`)
)

// ScheduleWritesEnabled reports whether the operator opted in to calendar writes.
func ScheduleWritesEnabled() bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(ScheduleWritesEnvVar)))
	return v == "1" || v == "true"
}

type scheduleItem struct {
	ScheduledID string `json:"scheduled_id,omitempty"`
	Kind        string `json:"kind"`
	ClassID     string `json:"class_id,omitempty"`
	Title       string `json:"title,omitempty"`
	StartTime   string `json:"start_time,omitempty"`
	EndTime     string `json:"end_time,omitempty"`
}

type scheduleAddResult struct {
	Status             string         `json:"status"`
	Verified           bool           `json:"verified"`
	Item               *scheduleItem  `json:"item"`
	SameClassElsewhere []scheduleItem `json:"same_class_other_times"`
	Overlapping        []scheduleItem `json:"overlapping"`
	Notes              []string       `json:"notes,omitempty"`
}

type scheduleRemoveResult struct {
	Status      string        `json:"status"`
	Verified    bool          `json:"verified"`
	ScheduledID string        `json:"scheduled_id"`
	Item        *scheduleItem `json:"item,omitempty"`
	Notes       []string      `json:"notes,omitempty"`
}

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		root.AddCommand(newScheduleCmd(flags))
	})
}

// newScheduleCmd has no RunE on purpose: a non-runnable parent shows help in the
// CLI and is not mirrored as an MCP tool of its own.
func newScheduleCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "schedule",
		Short: "List, add and remove classes on your Peloton calendar.",
		Long:  "List, add and remove classes on your Peloton calendar. Adding and removing are off unless " + ScheduleWritesEnvVar + "=1 is set.",
	}
	cmd.AddCommand(newScheduleListCmd(flags), newScheduleAddCmd(flags), newScheduleRemoveCmd(flags))
	return cmd
}

func newScheduleListCmd(flags *rootFlags) *cobra.Command {
	var from string
	var days int
	cmd := &cobra.Command{
		Use:         "list",
		Short:       "List classes on your Peloton calendar.",
		Long:        "List classes on your Peloton calendar, read live. Times are UTC. Each scheduled class has a scheduled_id, which schedule remove takes, and the plain class_id used by the other class commands.",
		Example:     "  peloton-pp-cli schedule list --days 7 --json",
		Args:        cobra.NoArgs,
		Annotations: map[string]string{"mcp:read-only": "true"},
		RunE: func(cmd *cobra.Command, _ []string) error {
			if days < 1 || days > scheduleMaxDays {
				return usageErr(fmt.Errorf("--days must be between 1 and %d", scheduleMaxDays))
			}
			start := scheduleNow()
			if from != "" {
				var err error
				if start, err = parseScheduleTime("--from", from); err != nil {
					return err
				}
			}
			end := start.Add(time.Duration(days) * 24 * time.Hour)
			if preview := schedulePreview(flags, "list", map[string]any{"from": gatewayTime(start), "to": gatewayTime(end)}); preview != nil {
				return printSchedule(cmd, flags, preview)
			}
			g, err := openSchedule(flags)
			if err != nil {
				return err
			}
			items, err := g.list(cmd.Context(), start, end)
			if err != nil {
				return err
			}
			return printSchedule(cmd, flags, map[string]any{
				"from": gatewayTime(start), "to": gatewayTime(end), "count": len(items), "items": scheduleItems(items),
			})
		},
	}
	cmd.Flags().StringVar(&from, "from", "", "Start of the window, RFC 3339 with a UTC offset (default: now).")
	cmd.Flags().IntVar(&days, "days", scheduleDefaultDays, "Length of the window in days, 1 to 31.")
	return cmd
}

func newScheduleAddCmd(flags *rootFlags) *cobra.Command {
	var at string
	var allowDuplicate bool
	cmd := &cobra.Command{
		Use:         "add <ride_id>",
		Short:       "Add an on-demand class to your Peloton calendar.",
		Long:        "Add an on-demand class to your Peloton calendar at a start time, then read the calendar back to confirm it. This changes your Peloton account. If the same class is already scheduled at that exact time, nothing is added and status is already_scheduled, so a retry is safe. The same class at another time and overlapping classes are reported, not refused. Needs " + ScheduleWritesEnvVar + "=1.",
		Example:     "  peloton-pp-cli schedule add 0123456789abcdef0123456789abcdef --at 2027-01-15T06:00:00-05:00 --json",
		Args:        cobra.ExactArgs(1),
		Annotations: scheduleWriteAnnotations(),
		RunE: func(cmd *cobra.Command, args []string) error {
			rideID := strings.ToLower(strings.TrimSpace(args[0]))
			if !rideIDPattern.MatchString(rideID) {
				return usageErr(errors.New("ride_id must be the 32-character hexadecimal class id"))
			}
			start, err := parseScheduleTime("--at", at)
			if err != nil {
				return err
			}
			if !start.After(scheduleNow()) {
				return usageErr(fmt.Errorf("--at %s is not in the future", at))
			}
			if preview := schedulePreview(flags, "add", map[string]any{"class_id": rideID, "start_time": gatewayTime(start)}); preview != nil {
				return printSchedule(cmd, flags, preview)
			}
			g, err := openScheduleForWrite(flags)
			if err != nil {
				return err
			}
			farAhead := beyondAppDays(start)
			ctx, stop := interruptible(cmd.Context())
			defer stop()
			result, err := addToSchedule(ctx, g, rideID, start, allowDuplicate)
			if err != nil {
				return explainFarRefusal(err, farAhead)
			}
			if farAhead {
				result.Notes = append(result.Notes, fmt.Sprintf("This start is more than %d days after today, so the Peloton app may not show it yet. The iOS app lists today plus %d days; other Peloton apps may differ.", scheduleAppDays, scheduleAppDays))
			}
			return printSchedule(cmd, flags, result)
		},
	}
	cmd.Flags().StringVar(&at, "at", "", "Start time, RFC 3339 with a UTC offset, e.g. 2027-01-15T06:00:00-05:00.")
	cmd.Flags().BoolVar(&allowDuplicate, "allow-duplicate", false, "Add a second copy even if this class is already scheduled at this exact time.")
	_ = cmd.MarkFlagRequired("at")
	return cmd
}

func newScheduleRemoveCmd(flags *rootFlags) *cobra.Command {
	var from string
	cmd := &cobra.Command{
		Use:         "remove <scheduled_id>",
		Short:       "Remove a class from your Peloton calendar.",
		Long:        "Remove one class from your Peloton calendar by the scheduled_id that schedule list or schedule add returned, then read the calendar back to confirm it. This changes your Peloton account. It looks from yesterday through 30 days from now; for a booking on other dates, pass --from with a time shortly before it to search the 31 days after that. If it is not found in those dates, nothing is changed, status is not_scheduled and verified is false. Needs " + ScheduleWritesEnvVar + "=1.",
		Example:     "  peloton-pp-cli schedule remove <scheduled_id> --json",
		Args:        cobra.ExactArgs(1),
		Annotations: scheduleWriteAnnotations(),
		RunE: func(cmd *cobra.Command, args []string) error {
			id := strings.TrimSpace(args[0])
			if !scheduledIDPattern.MatchString(id) || rideIDPattern.MatchString(id) {
				return usageErr(errors.New("scheduled_id must be the scheduled_id from schedule list, not a class id"))
			}
			windowStart := scheduleNow().Add(-24 * time.Hour)
			if from != "" {
				var err error
				if windowStart, err = parseScheduleTime("--from", from); err != nil {
					return err
				}
			}
			if preview := schedulePreview(flags, "remove", map[string]any{"scheduled_id": id}); preview != nil {
				return printSchedule(cmd, flags, preview)
			}
			g, err := openScheduleForWrite(flags)
			if err != nil {
				return err
			}
			ctx, stop := interruptible(cmd.Context())
			defer stop()
			result, err := removeFromSchedule(ctx, g, id, windowStart)
			if err != nil {
				return err
			}
			return printSchedule(cmd, flags, result)
		},
	}
	cmd.Flags().StringVar(&from, "from", "", "Start of the 31 days to search, RFC 3339 with a UTC offset (default: yesterday).")
	return cmd
}

// interruptible cancels on an interrupt instead of dying, which lets a write
// that is already on its way be confirmed while the add lock is still held.
func interruptible(ctx context.Context) (context.Context, context.CancelFunc) {
	if ctx == nil {
		ctx = context.Background()
	}
	return signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
}

// startWrite is the point of no return: a caller that has already canceled gets
// no write, and one that cancels later cannot interrupt it. The HTTP client's
// own timeout still bounds the request.
func startWrite(ctx context.Context) (context.Context, error) {
	if err := ctx.Err(); err != nil {
		return nil, apiErr(fmt.Errorf("canceled before anything was sent, so the calendar is unchanged: %w", err))
	}
	return context.WithoutCancel(ctx), nil
}

// scheduleWriteAnnotations hides the write commands from the MCP tool list until
// the operator opts in. The command tree is built per process, so the variable
// must be set when the MCP server starts.
func scheduleWriteAnnotations() map[string]string {
	if ScheduleWritesEnabled() {
		return map[string]string{"mcp:finish-on-cancel": "true"}
	}
	return map[string]string{"mcp:hidden": "true"}
}

func openSchedule(flags *rootFlags) (*scheduleGateway, error) {
	if flags.dataSource == "local" {
		return nil, usageErr(errors.New("the Peloton schedule is only available live; drop --data-source local"))
	}
	return newScheduleGateway(flags)
}

func openScheduleForWrite(flags *rootFlags) (*scheduleGateway, error) {
	if !ScheduleWritesEnabled() {
		return nil, configErr(fmt.Errorf("changing the Peloton calendar is turned off; set %s=1 to allow it", ScheduleWritesEnvVar))
	}
	return openSchedule(flags)
}

// schedulePreview returns what would be sent, for --dry-run and for the
// verifier, which must never reach a real account.
func schedulePreview(flags *rootFlags, action string, request map[string]any) map[string]any {
	if !dryRunOK(flags) && (!cliutil.IsVerifyEnv() || cliutil.IsVerifyLiveHTTPEnv()) {
		return nil
	}
	return map[string]any{"status": "dry_run", "action": action, "request": request}
}

func parseScheduleTime(flag, value string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339, strings.TrimSpace(value))
	if err != nil {
		return time.Time{}, usageErr(fmt.Errorf("%s must be RFC 3339 with a UTC offset, e.g. 2027-01-15T06:00:00-05:00", flag))
	}
	return t.Truncate(time.Second), nil
}

// beyondAppDays compares calendar days in the offset the caller gave, which is
// the closest thing to the user's own time zone available here.
func beyondAppDays(start time.Time) bool {
	now := scheduleNow().In(start.Location())
	firstHidden := time.Date(now.Year(), now.Month(), now.Day()+scheduleAppDays+1, 0, 0, 0, 0, start.Location())
	return !start.Before(firstHidden)
}

// explainFarRefusal qualifies Peloton's refusal of a distant start. It answers
// "Cannot schedule an ineligible class type" for a class it accepts on a nearer
// date, which reads as if the class itself could never be scheduled.
func explainFarRefusal(err error, farAhead bool) error {
	var refused *scheduleRejection
	if !farAhead || !errors.As(err, &refused) {
		return err
	}
	return apiErr(fmt.Errorf("%w. The start time may be too far ahead: Peloton can give this reason for a class it accepts on a nearer date, so try an earlier start before ruling the class out", err))
}

func addToSchedule(ctx context.Context, g *scheduleGateway, rideID string, start time.Time, allowDuplicate bool) (*scheduleAddResult, error) {
	release, err := lockScheduleAdds(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	from, to := scheduleWindow(start)
	before, err := g.list(ctx, from, to)
	if err != nil {
		return nil, fmt.Errorf("nothing was added; the calendar could not be checked first: %w", err)
	}
	known := map[string]bool{}
	for _, item := range before {
		known[item.ID] = true
		if !allowDuplicate && isSlot(item, rideID, start) {
			return describeAdd("already_scheduled", true, item, before, nil), nil
		}
	}

	ctx, err = startWrite(ctx)
	if err != nil {
		return nil, err
	}
	id, writeErr := g.add(ctx, rideID, start)
	var unclear *scheduleUnclear
	if writeErr != nil && !errors.As(writeErr, &unclear) {
		return nil, writeErr
	}
	match := func(item wireScheduledClass) bool {
		if id != "" {
			return item.ID == id
		}
		return !known[item.ID] && isSlot(item, rideID, start)
	}
	after, found, readErr := readBackSchedule(ctx, g, from, to, match, true)
	if writeErr != nil {
		if found == nil {
			return nil, unclearWrite("add", writeErr, readErr)
		}
		return describeAdd("scheduled", true, *found, after, []string{"Peloton's reply was unclear, but the class is on the calendar."}), nil
	}
	if found == nil {
		item := wireScheduledClass{Typename: "ScheduledClass", ID: id, StartTime: start}
		item.PelotonClass.ClassID = rideID
		return describeAdd("scheduled", false, item, after, []string{"Peloton accepted the class, but it could not be confirmed on the calendar. Run schedule list before adding it again."}), nil
	}
	if !isSlot(*found, rideID, start) {
		return describeAdd("scheduled", false, *found, after, []string{"The calendar shows a different class or time from the one requested. Check item."}), nil
	}
	return describeAdd("scheduled", true, *found, after, nil), nil
}

func removeFromSchedule(ctx context.Context, g *scheduleGateway, id string, from time.Time) (*scheduleRemoveResult, error) {
	to := from.Add(scheduleMaxDays * 24 * time.Hour)
	before, err := g.list(ctx, from, to)
	if err != nil {
		return nil, fmt.Errorf("nothing was removed; the calendar could not be checked first: %w", err)
	}
	result := &scheduleRemoveResult{Status: "not_scheduled", ScheduledID: id}
	match := func(item wireScheduledClass) bool { return item.ID == id }
	target := findScheduled(before, match)
	if target == nil {
		result.Notes = []string{fmt.Sprintf("No class with this scheduled_id is on the calendar between %s and %s. Other dates were not checked; use --from to search them.", gatewayTime(from), gatewayTime(to))}
		return result, nil
	}
	item := scheduleItemFrom(*target)
	result.Item = &item

	ctx, err = startWrite(ctx)
	if err != nil {
		return nil, err
	}
	result.Verified = true
	writeErr := g.remove(ctx, id)
	var unclear *scheduleUnclear
	if writeErr != nil && !errors.As(writeErr, &unclear) {
		return nil, writeErr
	}
	_, left, readErr := readBackSchedule(ctx, g, from, to, match, false)
	if writeErr != nil && (readErr != nil || left != nil) {
		return nil, unclearWrite("remove", writeErr, readErr)
	}
	result.Status = "removed"
	switch {
	case writeErr != nil:
		result.Notes = []string{"Peloton's reply was unclear, but the class is no longer on the calendar."}
	case readErr != nil || left != nil:
		result.Verified = false
		result.Notes = []string{"Peloton accepted the removal, but it could not be confirmed. Run schedule list to check."}
	}
	return result, nil
}

// scheduleWindow covers yesterday through 31 days out, stretched to include a
// later start, so duplicate checks and read-back see the slot being changed.
func scheduleWindow(start time.Time) (time.Time, time.Time) {
	from := scheduleNow().Add(-24 * time.Hour)
	to := from.Add(scheduleMaxDays * 24 * time.Hour)
	if late := start.Add(24 * time.Hour); late.After(to) {
		to = late
	}
	return from, to
}

// readBackSchedule lists until the matching item is present (or absent), up to
// three times. It outlives the caller's deadline: when a write timed out, this
// read is what tells the caller whether it took effect.
func readBackSchedule(ctx context.Context, g *scheduleGateway, from, to time.Time, match func(wireScheduledClass) bool, wantPresent bool) ([]wireScheduledClass, *wireScheduledClass, error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	var items []wireScheduledClass
	var found *wireScheduledClass
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			time.Sleep(scheduleReadBackPause)
		}
		if items, err = g.list(ctx, from, to); err != nil {
			found = nil
			continue
		}
		if found = findScheduled(items, match); (found != nil) == wantPresent {
			break
		}
	}
	return items, found, err
}

func unclearWrite(action string, writeErr, readErr error) error {
	if readErr != nil {
		return apiErr(fmt.Errorf("it is not known whether the %s took effect: %v; reading the calendar back also failed: %w. Run schedule list before retrying", action, writeErr, readErr))
	}
	return apiErr(fmt.Errorf("the %s does not show on the calendar after an unclear reply: %w. Run schedule list before retrying", action, writeErr))
}

func findScheduled(items []wireScheduledClass, match func(wireScheduledClass) bool) *wireScheduledClass {
	for i := range items {
		if items[i].Typename == "ScheduledClass" && match(items[i]) {
			return &items[i]
		}
	}
	return nil
}

func isSlot(item wireScheduledClass, rideID string, start time.Time) bool {
	return item.Typename == "ScheduledClass" && item.PelotonClass.ClassID == rideID && item.StartTime.Equal(start)
}

func describeAdd(status string, verified bool, item wireScheduledClass, all []wireScheduledClass, notes []string) *scheduleAddResult {
	shown := scheduleItemFrom(item)
	r := &scheduleAddResult{Status: status, Verified: verified, Item: &shown, SameClassElsewhere: []scheduleItem{}, Overlapping: []scheduleItem{}, Notes: notes}
	opaque := 0
	for _, other := range all {
		if other.Typename != "ScheduledClass" {
			opaque++
			continue
		}
		if other.ID == item.ID {
			continue
		}
		if other.PelotonClass.ClassID == item.PelotonClass.ClassID && !other.StartTime.Equal(item.StartTime) {
			r.SameClassElsewhere = append(r.SameClassElsewhere, scheduleItemFrom(other))
		}
		if other.StartTime.Before(item.EndTime) && item.StartTime.Before(other.EndTime) {
			r.Overlapping = append(r.Overlapping, scheduleItemFrom(other))
		}
	}
	if opaque > 0 {
		r.Notes = append(r.Notes, fmt.Sprintf("%d other calendar item(s) have no readable time, so they were not checked for overlap.", opaque))
	}
	if item.EndTime.IsZero() {
		r.Notes = append(r.Notes, "The class's end time is unknown, so overlaps were not checked.")
	}
	return r
}

func scheduleItemFrom(item wireScheduledClass) scheduleItem {
	if item.Typename != "ScheduledClass" {
		return scheduleItem{Kind: item.Typename}
	}
	out := scheduleItem{ScheduledID: item.ID, Kind: "scheduled_class", ClassID: item.PelotonClass.ClassID, Title: item.PelotonClass.Title, StartTime: gatewayTime(item.StartTime)}
	if !item.EndTime.IsZero() {
		out.EndTime = gatewayTime(item.EndTime)
	}
	return out
}

func scheduleItems(items []wireScheduledClass) []scheduleItem {
	out := make([]scheduleItem, 0, len(items))
	for _, item := range items {
		out = append(out, scheduleItemFrom(item))
	}
	return out
}

// printSchedule skips --compact: its allow-list would drop scheduled_id, the one
// field a caller needs to undo an add, and these payloads are already small.
func printSchedule(cmd *cobra.Command, flags *rootFlags, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	out := *flags
	out.compact = false
	return printOutputWithFlagsMeta(cmd.OutOrStdout(), raw, &out, map[string]any{"source": "live"})
}
