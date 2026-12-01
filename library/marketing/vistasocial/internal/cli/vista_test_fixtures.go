package cli

import (
	"strings"

	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/vista"
	"github.com/spf13/cobra"
)

// Keep portable examples and explicit missing-fixture declarations separate
// from generated handlers. These annotations do not waive runtime validation
// or make account-specific resources exist.
func init() {
	registerNovelCommand(func(root *cobra.Command, _ *rootFlags) {
		var walk func(*cobra.Command)
		walk = func(cmd *cobra.Command) {
			vistaReadFixtureMetadata(cmd)
			for _, child := range cmd.Commands() {
				walk(child)
			}
		}
		walk(root)
	})
}

func vistaReadFixtureMetadata(cmd *cobra.Command) {
	op, known := vista.Lookup(cmd.Annotations["pp:path"])
	if !known || !op.ReadOnly {
		return
	}
	switch op.OperationID {
	case "knowledgeList":
		// knowledge_id is optional. An omitted ID lists the accessible
		// collection instead of looking up a fabricated individual record.
		cmd.Example = "  vistasocial-pp-cli knowledge list --agent"
	case "profilesSearch":
		// Profile ID filter is optional; omit fabricated profile IDs so live
		// listing runs against accessible workspace profiles.
		cmd.Example = "  vistasocial-pp-cli profiles --limit 5 --agent"
	case "projectsList":
		// Profile-group filters are optional; omit fabricated group IDs.
		cmd.Example = "  vistasocial-pp-cli projects list --agent"
	case "queuesList":
		cmd.Annotations["pp:happy-args"] = "--profile-id=example-value"
		cmd.Example = "  vistasocial-pp-cli queues list --profile-id \"$VISTA_PROFILE_ID\" --agent"
		vistaFixtureHelp(cmd, "Resolve a social profile ID with 'profiles --agent' before listing its queues.")
	case "tagsGet":
		cmd.Annotations["pp:happy-args"] = "--tag-id=example-value"
		cmd.Example = "  vistasocial-pp-cli tags get --tag-id \"$VISTA_TAG_ID\" --agent"
		vistaFixtureHelp(cmd, "Resolve an existing tag ID with 'tags search --agent' before fetching it.")
	case "workflowsList":
		cmd.Annotations["pp:happy-args"] = "--profile-group-ids=example-value"
		cmd.Example = "  vistasocial-pp-cli workflows list --profile-group-ids \"$VISTA_PROFILE_GROUP_IDS_JSON\" --agent"
		vistaFixtureHelp(cmd, "Use a JSON array of profile-group IDs resolved from 'profile-groups list --agent'. The account must have a configured workflow to return workflow records.")
	case "reportsPostPerformance":
		cmd.Annotations["pp:happy-args"] = "--date-from=2026-06-01;--date-to=2026-06-30;--profile-ids=example-value"
		cmd.Example = "  vistasocial-pp-cli reports post-performance --date-from 2026-06-01 --date-to 2026-06-30 --profile-ids \"$VISTA_PROFILE_IDS_JSON\" --agent"
		vistaFixtureHelp(cmd, "Use YYYY-MM-DD dates and a JSON array of real profile IDs resolved from 'profiles --agent'.")
	case "auditLogList":
		cmd.Annotations["pp:requires-tier"] = "audit-log-enabled"
		vistaFixtureHelp(cmd, "Audit logging must be enabled for this workspace. The API can return feature_disabled when that capability is absent; OAuth sign-in alone does not enable it. The audit-log-enabled capability tag does not identify a subscription plan.")
	}
}

func vistaFixtureHelp(cmd *cobra.Command, note string) {
	if strings.Contains(cmd.Long, note) {
		return
	}
	if cmd.Long == "" {
		cmd.Long = cmd.Short
	}
	cmd.Long = strings.TrimSpace(cmd.Long) + "\n\n" + note
}
