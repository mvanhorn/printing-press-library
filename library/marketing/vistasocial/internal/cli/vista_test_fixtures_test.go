package cli

import (
	"reflect"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func TestVistaReadFixturesArePortableOrExplicitlyBlocked(t *testing.T) {
	root := RootCmd()
	for _, tc := range []struct {
		path, happy string
	}{
		{"queues list", "--profile-id=example-value"},
		{"tags get", "--tag-id=example-value"},
		{"workflows list", "--profile-group-ids=example-value"},
		{"reports post-performance", "--date-from=2026-06-01;--date-to=2026-06-30;--profile-ids=example-value"},
	} {
		cmd, _, err := root.Find(strings.Fields(tc.path))
		if err != nil || cmd == root {
			t.Fatalf("missing command %s: %v", tc.path, err)
		}
		if cmd.Annotations["pp:happy-args"] != tc.happy {
			t.Errorf("%s does not declare its missing account fixture", tc.path)
		}
		if strings.Contains(cmd.Example, "12345") || strings.Contains(cmd.Example, "64a1b2") {
			t.Errorf("%s advertises a fabricated resource as runnable", tc.path)
		}
		before := reflect.ValueOf(cmd.RunE).Pointer()
		vistaReadFixtureMetadata(cmd)
		if reflect.ValueOf(cmd.RunE).Pointer() != before {
			t.Errorf("%s metadata modified its runtime handler", tc.path)
		}
	}
	knowledge, _, _ := root.Find([]string{"knowledge", "list"})
	if strings.Contains(knowledge.Example, "knowledge-id") || knowledge.Annotations["pp:happy-args"] != "" {
		t.Fatal("optional knowledge ID is still used as a live fixture")
	}
	profiles, _, _ := root.Find([]string{"profiles"})
	if strings.Contains(profiles.Example, "12345") || profiles.Annotations["pp:happy-args"] != "" {
		t.Fatal("optional profile ID is still used as a live fixture")
	}
	projects, _, _ := root.Find([]string{"projects", "list"})
	if strings.Contains(projects.Example, "profile-group-ids") || projects.Annotations["pp:happy-args"] != "" {
		t.Fatal("optional project profile-group IDs are still used as a live fixture")
	}
	report, _, _ := root.Find([]string{"reports", "post-performance"})
	if strings.Contains(report.Example, "T00:") || strings.Contains(report.Example, "T23:") || !strings.Contains(report.Example, "--date-from 2026-06-01 --date-to 2026-06-30") {
		t.Fatal("post-performance example does not use the documented date format")
	}
	audit, _, _ := root.Find([]string{"audit-log"})
	if audit.Annotations["pp:requires-tier"] != "audit-log-enabled" || !strings.Contains(audit.Long, "feature_disabled") || !strings.Contains(audit.Long, "does not identify a subscription plan") {
		t.Fatal("audit-log capability limitation is not described honestly")
	}
}

func TestVistaReadFixtureMetadataLeavesMutationHandlersAlone(t *testing.T) {
	cmd := &cobra.Command{
		Use: "save", Example: "original write preview", Long: "original write help",
		Annotations: map[string]string{"pp:path": "/v2/posts/save"},
		RunE:        func(*cobra.Command, []string) error { return nil },
	}
	before := reflect.ValueOf(cmd.RunE).Pointer()
	vistaReadFixtureMetadata(cmd)
	if cmd.Example != "original write preview" || cmd.Long != "original write help" || len(cmd.Annotations) != 1 || reflect.ValueOf(cmd.RunE).Pointer() != before {
		t.Fatal("read fixture metadata changed a mutation's behavior or declarations")
	}
}
