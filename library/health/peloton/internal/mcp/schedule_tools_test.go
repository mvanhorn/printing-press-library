// Copyright 2026 Felix Banuchi and contributors. Licensed under Apache-2.0. See LICENSE.

package mcp

import (
	"testing"

	"github.com/mark3labs/mcp-go/server"
	"github.com/mvanhorn/printing-press-library/library/health/peloton/internal/cli"
)

// The calendar writes must be absent from the tool list, not merely refused,
// until the operator opts in, and must never carry a read-only hint.
func TestScheduleToolsFollowTheWriteSwitch(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		t.Setenv(cli.ScheduleWritesEnvVar, map[bool]string{false: "", true: "1"}[enabled])
		s := server.NewMCPServer("peloton", "test")
		RegisterTools(s)
		tools := s.ListTools()

		list, ok := tools["schedule_list"]
		if !ok || list.Tool.Annotations.ReadOnlyHint == nil || !*list.Tool.Annotations.ReadOnlyHint {
			t.Errorf("writes=%v: schedule_list missing or not marked read-only", enabled)
		}
		if _, ok := tools["schedule"]; ok {
			t.Errorf("writes=%v: the bare parent command became a tool", enabled)
		}
		for name, arg := range map[string]string{"schedule_add": "ride_id", "schedule_remove": "scheduled_id"} {
			tool, ok := tools[name]
			if ok != enabled {
				t.Errorf("writes=%v: %s registered = %v", enabled, name, ok)
				continue
			}
			if !enabled {
				continue
			}
			if hint := tool.Tool.Annotations.ReadOnlyHint; hint != nil && *hint {
				t.Errorf("%s is marked read-only", name)
			}
			if _, ok := tool.Tool.InputSchema.Properties[arg]; !ok {
				t.Errorf("%s does not declare %s", name, arg)
			}
		}
		if got := registeredToolCount(); got != len(tools) {
			t.Errorf("writes=%v: context reports %d tools, %d are registered", enabled, got, len(tools))
		}
	}
}
