package mcp

import (
	"testing"

	"github.com/mark3labs/mcp-go/server"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/capcut/internal/cli"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/capcut/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/capcut/internal/mcp/cobratree"
)

func TestCapCutReadOnlyMCPExposesTemplateSearchAndStatus(t *testing.T) {
	t.Setenv(cliutil.MCPReadOnlyEnvVar, "1")
	s := server.NewMCPServer("capcut", "test")
	RegisterTools(s)

	root := cli.RootCmd()
	for _, command := range []string{"templates find", "templates status"} {
		name := cobratree.ToolNameForCommand(s, root, command)
		if name == "" {
			t.Errorf("%s is missing in read-only MCP mode", command)
			continue
		}
		if hint := s.GetTool(name).Tool.Annotations.ReadOnlyHint; hint == nil || !*hint {
			t.Errorf("%s is missing a read-only hint", name)
		}
	}
}
