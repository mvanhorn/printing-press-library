package cli

// pp:data-source live

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/vista"
	"github.com/spf13/cobra"
)

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		if existing, _, err := root.Find([]string{"sync"}); err == nil && existing != root && existing.Name() == "sync" {
			root.RemoveCommand(existing)
		}
		root.AddCommand(newVistaSyncCmd(flags))
	})
}

func newVistaSyncCmd(flags *rootFlags) *cobra.Command {
	var resources, dbPath, since string
	var params, resourceParams, globalParams []string
	var maxPages int
	var full, latestOnly bool
	cmd := &cobra.Command{Use: "sync", Short: "Capture bounded read collections into scoped history and the searchable mirror",
		Long:        "Sync explicit collections or read-operation IDs. Each operation retains its exact selection scope, projected fields, time and completeness. --full means start at offset zero; --max-pages still bounds work. --latest-only fetches one page. --since is supported only where an explicit received_after filter exists; it is a selection window, not an incremental change cursor.",
		Example:     "  vistasocial-pp-cli sync --resources profiles --max-pages 5 --agent\n  vistasocial-pp-cli sync --resources posts --param 'profile_ids=[12345]' --param 'dateFrom=2026-11-02' --param 'dateTo=2026-11-08' --agent\n  vistasocial-pp-cli sync --resources inbox --param 'profile_id=[12345]' --param 'has_replies=false' --agent",
		Annotations: map[string]string{"mcp:local-write": "true", "pp:data-source": "live", "pp:happy-args": "--resources=profiles"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "sync")
			}
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if len(args) > 0 {
				return usageErr(errors.New("sync accepts flags only; choose --resources profiles,posts or an operation ID"))
			}
			if strings.TrimSpace(resources) == "" {
				return usageErr(errors.New("--resources is required; start with --resources profiles"))
			}
			if maxPages < 1 || maxPages > 100 {
				return usageErr(errors.New("--max-pages must be between 1 and 100"))
			}
			if full && since != "" {
				return usageErr(errors.New("--full and --since cannot be combined"))
			}
			if latestOnly {
				maxPages = 1
			}
			shared := map[string]any{}
			for _, raw := range append(append([]string{}, params...), globalParams...) {
				key, value, err := parseVistaSyncParam(raw)
				if err != nil {
					return usageErr(err)
				}
				shared[key] = value
			}
			perResource := map[string]map[string]any{}
			for _, raw := range resourceParams {
				parts := strings.SplitN(raw, ":", 2)
				if len(parts) != 2 || parts[0] == "" {
					return usageErr(fmt.Errorf("--resource-param %q must be resource:key=value", raw))
				}
				key, value, err := parseVistaSyncParam(parts[1])
				if err != nil {
					return usageErr(err)
				}
				if perResource[parts[0]] == nil {
					perResource[parts[0]] = map[string]any{}
				}
				perResource[parts[0]][key] = value
			}
			var after string
			if since != "" {
				duration, err := cliutil.ParseDurationLoose(since)
				if err != nil || duration <= 0 {
					return usageErr(errors.New("--since must be a positive duration such as 7d,24h,1w"))
				}
				after = time.Now().UTC().Add(-duration).Format(time.RFC3339)
			}
			type plan struct {
				op    vista.Operation
				input map[string]any
			}
			plans := make([]plan, 0)
			selected := map[string]bool{}
			for _, resource := range strings.Split(resources, ",") {
				resource = strings.TrimSpace(resource)
				if resource == "" {
					return usageErr(errors.New("--resources contains an empty value"))
				}
				op, ok := vistaSyncOperation(resource)
				if !ok {
					return usageErr(fmt.Errorf("no default read for resource %q; pass a specific read operation from api operations", resource))
				}
				if !op.ReadOnly {
					return usageErr(fmt.Errorf("%s modifies the account and cannot be synced", op.OperationID))
				}
				selected[resource] = true
				selected[op.OperationID] = true
				selected[vistaResourceType(op)] = true
				body := map[string]any{}
				for k, v := range shared {
					body[k] = v
				}
				for _, key := range []string{vistaResourceType(op), op.OperationID, resource} {
					for k, v := range perResource[key] {
						body[k] = v
					}
				}
				props, _ := op.Schema["properties"].(map[string]any)
				if full {
					for _, key := range []string{"skip", "offset"} {
						if _, ok := props[key]; ok {
							body[key] = 0
						}
					}
				}
				if after != "" {
					if _, ok := props["received_after"]; !ok {
						return usageErr(fmt.Errorf("--since has no documented incremental/date equivalent for %s; use explicit --resource-param filters instead", op.OperationID))
					}
					if _, exists := body["received_after"]; exists {
						return usageErr(errors.New("--since conflicts with an explicit received_after filter"))
					}
					body["received_after"] = after
				}
				if err := vista.ValidateInput(op, body); err != nil {
					return usageErr(err)
				}
				plans = append(plans, plan{op, body})
			}
			for key := range perResource {
				if !selected[key] {
					return usageErr(fmt.Errorf("--resource-param targets unselected resource %q", key))
				}
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			authScope, err := vista.ScopeKey(flags.configPath)
			if err != nil {
				return configErr(err)
			}
			path, err := vistaSnapshotDB(dbPath, flags)
			if err != nil {
				return configErr(err)
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			results := make([]vistaCaptureResult, 0, len(plans))
			for _, p := range plans {
				result, err := captureVistaSnapshot(ctx, c, p.op, p.input, maxPages, path, authScope)
				if err != nil {
					return err
				}
				results = append(results, result)
			}
			return printJSONFiltered(cmd.OutOrStdout(), results, flags)
		}}
	cmd.Flags().StringVar(&resources, "resources", "", "Comma-separated collections or exact read operation IDs to synchronize")
	cmd.Flags().StringVar(&dbPath, "db", "", "SQLite mirror path; defaults to the normal Vista Social data directory")
	cmd.Flags().IntVar(&maxPages, "max-pages", 5, "Maximum documented pages per collection before marking its snapshot partial (1-100)")
	cmd.Flags().StringArrayVar(&params, "param", nil, "Selection key=value applied to each resource; JSON scalars/arrays are accepted")
	cmd.Flags().StringArrayVar(&globalParams, "global-param", nil, "Selection key=value applied globally to all selected resources")
	cmd.Flags().StringArrayVar(&resourceParams, "resource-param", nil, "Per-resource key=value in resource:key=value form; overrides global values")
	cmd.Flags().BoolVar(&full, "full", false, "Start supported offset collections at zero; max-pages remains enforced")
	cmd.Flags().BoolVar(&latestOnly, "latest-only", false, "Capture one page per selected collection and preserve partial-result metadata")
	cmd.Flags().StringVar(&since, "since", "", "Positive inbox received-after window (7d/24h/1w); unsupported resources fail before network")
	return cmd
}

func parseVistaSyncParam(raw string) (string, any, error) {
	parts := strings.SplitN(raw, "=", 2)
	if len(parts) != 2 || strings.TrimSpace(parts[0]) == "" {
		return "", nil, fmt.Errorf("parameter %q must use key=value", raw)
	}
	key := strings.TrimSpace(parts[0])
	value := parts[1]
	parsed, err := decodeVistaSnapshotInput("{\"value\":" + value + "}")
	if err == nil {
		return key, parsed["value"], nil
	}
	return key, value, nil
}

func vistaSyncOperation(resource string) (vista.Operation, bool) {
	if op, ok := vista.Lookup(resource); ok {
		return op, true
	}
	defaults := map[string]string{"profiles": "profilesSearch", "posts": "postsSearch", "inbox": "inboxSearch", "profile-groups": "profileGroupsList", "tasks": "tasksSearch", "projects": "projectsList", "tags": "tagsSearch", "users": "usersList", "ideas": "ideasSearch", "media": "mediaSearch", "automations": "automationsSearch", "queues": "queuesList", "knowledge": "knowledgeList", "macros": "macrosList", "pages": "pagesList", "shared-calendars": "sharedCalendarsList", "workflows": "workflowsList", "trend-listeners": "trendListenersList", "devices": "devicesList", "networks": "networksList", "timezones": "timezonesList", "audit-log": "auditLogList"}
	if operation, ok := defaults[resource]; ok {
		return vista.Lookup(operation)
	}
	return vista.Operation{}, false
}
