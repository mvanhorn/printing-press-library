// Copyright 2026 bobe and contributors. Licensed under Apache-2.0.
// pp:data-source local
package cli

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/ops"
	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/snapshots"
	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/store"
	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/vista"
	"github.com/spf13/cobra"
)

func newNovelOpsCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{Use: "ops", Short: "Inspect scoped local observations for operational risks", Example: "  vistasocial-pp-cli ops readiness --agent", Annotations: opsAnnotations(""), RunE: parentNoSubcommandRunE(flags)}
	addNovelCommandIfAbsent(cmd, newNovelOpsChangesCmd(flags))
	addNovelCommandIfAbsent(cmd, newNovelOpsCollisionsCmd(flags))
	addNovelCommandIfAbsent(cmd, newNovelOpsCoverageCmd(flags))
	addNovelCommandIfAbsent(cmd, newNovelOpsReadinessCmd(flags))
	addNovelCommandIfAbsent(cmd, newNovelOpsWaitingCmd(flags))
	return cmd
}

func opsAnnotations(happy string) map[string]string {
	a := map[string]string{"mcp:read-only": "true", "pp:data-source": "local", "pp:typed-exit-codes": "0,2,3"}
	if happy != "" {
		a["pp:happy-args"] = happy
	}
	return a
}

type opsFlags struct {
	path   string
	window ops.WindowOptions
}

func addOpsFlags(cmd *cobra.Command, f *opsFlags, window bool) {
	cmd.Flags().StringVar(&f.path, "db", "", "Read an existing SQLite mirror; defaults to this authenticated account")
	cmd.Flags().IntVar(&f.window.Limit, "limit", 1000, "Maximum operational result rows to return, from 1 to 10000")
	if window {
		cmd.Flags().StringSliceVar(&f.window.ProfileIDs, "profile-ids", nil, "Restrict observed rows to these numeric social profile IDs")
		cmd.Flags().StringVar(&f.window.From, "from", "", "First local calendar date to inspect, using YYYY-MM-DD")
		cmd.Flags().StringVar(&f.window.To, "to", "", "Last local calendar date to inspect, inclusive, using YYYY-MM-DD")
		cmd.Flags().StringVar(&f.window.Timezone, "timezone", "America/Monterrey", "IANA timezone for calendar-day boundaries, such as America/Monterrey")
	}
}

func validateOpsInputs(cmd *cobra.Command, args []string, flags *rootFlags, f opsFlags) error {
	if len(args) > 0 {
		return usageErr(fmt.Errorf("%s accepts flags only", cmd.CommandPath()))
	}
	if flags.dataSource == "live" {
		return usageErr(fmt.Errorf("%s has no live equivalent; use --data-source local and capture snapshots first", cmd.CommandPath()))
	}
	if f.window.Limit < 1 || f.window.Limit > 10000 {
		return usageErr(fmt.Errorf("--limit must be between 1 and 10000"))
	}
	for i, id := range f.window.ProfileIDs {
		n, err := strconv.ParseUint(strings.TrimSpace(id), 10, 64)
		if err != nil || n == 0 {
			return usageErr(fmt.Errorf("--profile-ids must contain positive numeric social profile IDs"))
		}
		f.window.ProfileIDs[i] = strconv.FormatUint(n, 10)
	}
	return nil
}

// loadOpsObservations opens an existing mirror read-only. It never creates a
// mirror, performs HTTP requests, or combines records across account contexts.
func loadOpsObservations(cmd *cobra.Command, flags *rootFlags, path string) ([]snapshots.Snapshot, string, error) {
	var err error
	if path == "" {
		path, err = vistaDefaultDBPath(flags.configPath)
		if err != nil {
			return nil, "", configErr(err)
		}
	}
	if _, err = os.Stat(path); os.IsNotExist(err) {
		fmt.Fprintln(cmd.ErrOrStderr(), "No local mirror; run snapshot capture profilesSearch --input '{}' before operational checks.")
		return []snapshots.Snapshot{}, "no_local_mirror", nil
	} else if err != nil {
		return nil, "", configErr(err)
	}
	scope, err := vista.ScopeKey(flags.configPath)
	if err != nil {
		credentialPath, pathErr := vista.CredentialPath(flags.configPath)
		if pathErr != nil {
			return nil, "", configErr(pathErr)
		}
		if _, statErr := os.Lstat(credentialPath); !os.IsNotExist(statErr) {
			return nil, "", configErr(err)
		}
		scope = ""
	}
	mirror, err := store.OpenReadOnlyContext(cmd.Context(), path)
	if err != nil {
		return nil, "", configErr(err)
	}
	if !hintIfUnsynced(cmd, mirror, "") {
		hintIfStale(cmd, mirror, "", flags.maxAge)
	}
	if err = mirror.Close(); err != nil {
		return nil, "", configErr(err)
	}
	db, err := snapshots.OpenReadOnly(path)
	if err != nil {
		return nil, "", configErr(err)
	}
	history, readErr := db.List(cmd.Context(), "")
	closeErr := db.Close()
	if readErr != nil {
		return nil, "", configErr(readErr)
	}
	if closeErr != nil {
		return nil, "", configErr(closeErr)
	}
	for _, s := range history {
		if ops.Text(s.Meta["auth_scope"]) != scope {
			return nil, "", configErr(fmt.Errorf("mirror authentication scope differs from this session; choose the matching --config and account-specific --db"))
		}
	}
	reason := ""
	if len(history) == 0 {
		reason = "no_local_snapshots"
	}
	return history, reason, nil
}

func latestOps(history []snapshots.Snapshot, operation string, ids []string) *snapshots.Snapshot {
	return latestOpsWhere(history, operation, ids, nil)
}

func latestOpsWhere(history []snapshots.Snapshot, operation string, ids []string, predicate func(*snapshots.Snapshot) bool) *snapshots.Snapshot {
	for i := range history {
		s := &history[i]
		if s.Operation != operation || (predicate != nil && !predicate(s)) {
			continue
		}
		stored := ops.Strings(s.Scope["profile_ids"])
		if operation == "inboxSearch" {
			stored = ops.Strings(s.Scope["profile_id"])
		}
		compatible := true
		if len(stored) > 0 {
			for _, id := range ids {
				found := false
				for _, v := range stored {
					if v == id {
						found = true
					}
				}
				if !found {
					compatible = false
				}
			}
		}
		if compatible {
			return s
		}
	}
	return nil
}

func printOps(cmd *cobra.Command, flags *rootFlags, r ops.Result, reason string) error {
	if reason != "" {
		r.Meta["reason"] = reason
		r.Meta["complete"] = false
	}
	if observations, ok := r.Meta["observations"].([]map[string]any); ok {
		if len(observations) > 0 {
			r.Meta["freshness"] = "fresh"
		}
		for _, o := range observations {
			if at, ok := o["fetched_at"].(time.Time); ok {
				o["age_seconds"] = int64(time.Since(at).Seconds())
				o["stale"] = flags.maxAge > 0 && time.Since(at) > flags.maxAge
				if o["stale"] == true {
					r.Meta["freshness"] = "stale"
				}
			}
		}
	}
	return flags.printJSON(cmd, r)
}

func scheduledOpsSnapshot(history []snapshots.Snapshot, ids []string) *snapshots.Snapshot {
	return latestOpsWhere(history, "postsSearch", ids, func(s *snapshots.Snapshot) bool {
		for _, v := range ops.Strings(s.Scope["status"]) {
			if v == "SCHEDULED" {
				return true
			}
		}
		return false
	})
}

func unansweredOpsSnapshot(history []snapshots.Snapshot, ids []string) *snapshots.Snapshot {
	return latestOpsWhere(history, "inboxSearch", ids, func(s *snapshots.Snapshot) bool {
		v, ok := s.Scope["has_replies"].(bool)
		own, _ := s.Scope["own"].(bool)
		return ok && !v && !own
	})
}

func coverageOpsSnapshot(history []snapshots.Snapshot, o ops.CoverageOptions) *snapshots.Snapshot {
	compatible := latestOpsWhere(history, "postsSearch", o.ProfileIDs, func(s *snapshots.Snapshot) bool {
		if ops.Text(s.Scope["dateFrom"]) == "" || ops.Text(s.Scope["dateFrom"]) > o.From || ops.Text(s.Scope["dateTo"]) < o.To || ops.Text(s.Scope["timezone"]) != o.Timezone {
			return false
		}
		for _, want := range o.Statuses {
			found := false
			for _, have := range ops.Strings(s.Scope["status"]) {
				if have == want {
					found = true
				}
			}
			if !found {
				return false
			}
		}
		for k := range s.Scope {
			switch k {
			case "profile_ids", "status", "dateFrom", "dateTo", "timezone", "response_mode", "include_profile", "include_insights", "include_media_urls", "include_full_message":
			default:
				return false
			}
		}
		return true
	})
	if compatible != nil {
		return compatible
	}
	return latestOps(history, "postsSearch", o.ProfileIDs)
}

// Prefer the newest selection that can answer the requested window. If none
// covers it, preserve observed matches while the ops layer marks it partial.
func scheduledOpsWindowSnapshot(history []snapshots.Snapshot, o ops.WindowOptions) *snapshots.Snapshot {
	if s := latestOpsWhere(history, "postsSearch", o.ProfileIDs, func(s *snapshots.Snapshot) bool { return ops.PostsScopeCovers(s, o) }); s != nil {
		return s
	}
	return scheduledOpsSnapshot(history, o.ProfileIDs)
}
func unansweredOpsWindowSnapshot(history []snapshots.Snapshot, o ops.WaitingOptions) *snapshots.Snapshot {
	if s := latestOpsWhere(history, "inboxSearch", o.ProfileIDs, func(s *snapshots.Snapshot) bool { return ops.WaitingScopeCovers(s, o) }); s != nil {
		return s
	}
	return unansweredOpsSnapshot(history, o.ProfileIDs)
}
