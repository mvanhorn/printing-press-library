package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	mcplib "github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/vista"
)

type vistaMetadataNoNetwork struct{ calls int }

func (tr *vistaMetadataNoNetwork) RoundTrip(*http.Request) (*http.Response, error) {
	tr.calls++
	return nil, fmt.Errorf("metadata lookup must not send HTTP requests")
}

func TestVistaGetReturnsAllDocumentedEndpointSchemasWithoutNetwork(t *testing.T) {
	tr := &vistaMetadataNoNetwork{}
	previous := http.DefaultTransport
	http.DefaultTransport = tr
	t.Cleanup(func() { http.DefaultTransport = previous })
	for _, ep := range codeOrchEndpoints {
		result, err := handleCodeOrchGet(context.Background(), mcplib.CallToolRequest{Params: mcplib.CallToolParams{
			Arguments: map[string]any{"endpoint_id": ep.ID},
		}})
		if err != nil || result == nil || result.IsError {
			t.Fatalf("metadata %s failed: result=%v err=%v", ep.ID, result, err)
		}
		var metadata struct {
			EndpointID      string         `json:"endpoint_id"`
			Method          string         `json:"method"`
			MetadataOnly    bool           `json:"metadata_only"`
			OperationID     string         `json:"operation_id"`
			ReadOnly        bool           `json:"read_only"`
			RequiresConfirm bool           `json:"execution_requires_confirmation"`
			InvocationTool  string         `json:"invocation_tool"`
			InputSchema     map[string]any `json:"input_schema"`
			Fields          []string       `json:"fields"`
		}
		if err := json.Unmarshal([]byte(mcpTextContent(t, result)), &metadata); err != nil {
			t.Fatal(err)
		}
		op, _ := vista.Lookup(ep.Path)
		if metadata.EndpointID != ep.ID || metadata.Method != "POST" || !metadata.MetadataOnly || metadata.OperationID != op.OperationID {
			t.Fatalf("wrong metadata for %s: %+v", ep.ID, metadata)
		}
		if metadata.ReadOnly != op.ReadOnly || metadata.RequiresConfirm == op.ReadOnly || metadata.InputSchema["type"] != "object" {
			t.Fatalf("wrong effect/schema for %s: %+v", ep.ID, metadata)
		}
		if ep.ID == "me.me" && (metadata.InvocationTool != "vistasocial_read" || len(metadata.Fields) != 0) {
			t.Fatalf("identity read metadata=%+v", metadata)
		}
		if ep.ID == "posts.save" {
			properties, _ := metadata.InputSchema["properties"].(map[string]any)
			if metadata.InvocationTool != "vistasocial_execute" || properties["thumbnail_media_offset"] == nil || properties["customization"] == nil {
				t.Fatalf("write request schema lost its fields: %+v", metadata)
			}
		}
	}
	if tr.calls != 0 {
		t.Fatalf("metadata lookup sent %d requests", tr.calls)
	}
}

func TestVistaMCPContextDescribesOAuthAndTheRegisteredSurface(t *testing.T) {
	resetMCPPathEnv(t)
	t.Setenv("VISTA_SOCIAL_API_KEY", "metadata-test-secret")
	s := server.NewMCPServer("vista-metadata", "test")
	RegisterTools(s)
	result, err := handleContextResult(s, context.Background(), mcplib.CallToolRequest{})
	if err != nil || result == nil || result.IsError {
		t.Fatalf("context failed: result=%v err=%v", result, err)
	}
	text := mcpTextContent(t, result)
	if strings.Contains(text, "metadata-test-secret") {
		t.Fatal("context disclosed a configured credential")
	}
	var metadata struct {
		ToolCount     int    `json:"tool_count"`
		EndpointCount int    `json:"endpoint_count"`
		ToolSurface   string `json:"tool_surface"`
		Auth          struct {
			Type         string `json:"type"`
			Primary      string `json:"primary"`
			SetupCommand string `json:"setup_command"`
			RESTOptional bool   `json:"rest_api_key_optional"`
			EnvVars      []struct {
				Name     string `json:"name"`
				Required bool   `json:"required"`
			} `json:"env_vars"`
		} `json:"auth"`
	}
	if err := json.Unmarshal([]byte(text), &metadata); err != nil {
		t.Fatal(err)
	}
	if metadata.Auth.Type != "oauth_mcp_or_api_key" || metadata.Auth.Primary != "oauth_mcp" || !metadata.Auth.RESTOptional || metadata.Auth.SetupCommand != "vistasocial-pp-cli auth login" {
		t.Fatalf("incorrect auth metadata: %+v", metadata.Auth)
	}
	if len(metadata.Auth.EnvVars) != 1 || metadata.Auth.EnvVars[0].Name != "VISTA_SOCIAL_API_KEY" || metadata.Auth.EnvVars[0].Required {
		t.Fatalf("REST API key is not described as optional: %+v", metadata.Auth.EnvVars)
	}
	if metadata.ToolCount != len(s.ListTools()) || metadata.EndpointCount != 93 || !strings.Contains(metadata.ToolSurface, "code orchestration") || !strings.Contains(metadata.ToolSurface, "Individual endpoint tools are not registered") {
		t.Fatalf("incorrect tool surface: %+v", metadata)
	}
	get := s.GetTool("vistasocial_get")
	if get == nil || get.Tool.Description != vistaGetToolDescription || strings.Contains(get.Tool.Description, "one GET endpoint") {
		t.Fatalf("registered metadata tool still has the old GET-only description: %+v", get)
	}
}
