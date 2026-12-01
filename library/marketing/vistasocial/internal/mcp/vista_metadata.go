package mcp

import (
	"sort"

	mcplib "github.com/mark3labs/mcp-go/mcp"
	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/vista"
)

const vistaGetToolDescription = "Get the documented input schema, fields and read/write effect for any endpoint_id returned by vistasocial_search. This local registry lookup accepts read and write endpoints and never calls the API or executes the operation."
const vistaGetEndpointDescription = "Endpoint identifier returned by vistasocial_search, such as me.me or posts.save. Any documented HTTP method is accepted for metadata lookup."

func vistaEndpointMetadataResult(ep *codeOrchEndpoint) (*mcplib.CallToolResult, error) {
	op, ok := vista.Lookup(ep.Path)
	if !ok {
		return mcplib.NewToolResultError("endpoint has no embedded Vista Social operation schema"), nil
	}
	metadata := codeOrchEndpointMetadata(ep)
	metadata["metadata_only"] = true
	metadata["operation_id"] = op.OperationID
	metadata["remote_tool"] = op.Tool
	metadata["read_only"] = op.ReadOnly
	metadata["execution_requires_confirmation"] = !op.ReadOnly
	metadata["schema_source"] = "embedded_official_openapi"
	metadata["input_schema"] = op.Schema
	metadata["invocation_tool"] = "vistasocial_read"
	if !op.ReadOnly {
		metadata["invocation_tool"] = "vistasocial_execute"
	}
	fields := make([]string, 0)
	if properties, ok := op.Schema["properties"].(map[string]any); ok {
		for field := range properties {
			fields = append(fields, field)
		}
	}
	sort.Strings(fields)
	metadata["fields"] = fields
	required := make([]string, 0)
	if names, ok := op.Schema["required"].([]any); ok {
		for _, name := range names {
			if field, ok := name.(string); ok {
				required = append(required, field)
			}
		}
	}
	sort.Strings(required)
	metadata["required_fields"] = required
	return toolResultJSON(metadata)
}

// Keep provider-specific auth and API2 semantics outside the generated context
// literal. This function only describes capabilities; it never loads secrets or
// creates an OAuth connection.
func vistaContextMetadata(metadata map[string]any) map[string]any {
	metadata["auth"] = map[string]any{
		"type": "oauth_mcp_or_api_key", "primary": "oauth_mcp",
		"setup_command":         "vistasocial-pp-cli auth login",
		"mcp_url":               vista.MCPURL,
		"rest_api_key_optional": true,
		"instructions":          "Authenticate with official OAuth MCP using auth login. A configured REST API key takes precedence and requires API access on the workspace plan; REST errors do not silently switch transports.",
		"env_vars": []map[string]any{{
			"name": "VISTA_SOCIAL_API_KEY", "kind": "per_call",
			"required": false, "sensitive": true,
			"description": "Optional REST API key; official OAuth MCP uses the private credentials saved by auth login.",
		}},
		"key_url": "https://vistasocial.com/settings/preferences/integrations",
	}
	metadata["tool_surface"] = "MCP uses code orchestration: vistasocial_search discovers endpoint IDs, vistasocial_get returns their input schemas and effects, vistasocial_read invokes read-only operations, and vistasocial_execute previews writes until confirm is boolean true. Individual endpoint tools are not registered. Runtime command-mirror tools run the companion vistasocial-pp-cli binary; context and sql are direct server tools."
	metadata["endpoint_count"] = len(vista.Operations())
	metadata["query_tips"] = []string{
		"Use vistasocial_get to inspect the exact input schema, required fields and effect before invoking an endpoint. Metadata lookup never executes a read or write operation.",
		"Vista Social API2 operations use POST; read-only effect, not the HTTP verb, selects vistasocial_read versus vistasocial_execute.",
		"Pagination and page-size defaults vary by operation. Use only its documented offset, skip, page or cursor fields; there is no universal after parameter.",
		"Run sync for explicit read collections before using local search or sql. Local records can be partial or stale; retained snapshots describe exact scope and completeness.",
	}
	return metadata
}
