package mcp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/cliutil/testenv"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/flowrpc"

	mcplib "github.com/mark3labs/mcp-go/mcp"
)

// project_overview is a two-step intent (projects.get, then media.list).
// Its result must carry both steps, keyed by capture name, not only the
// last step's media list.
func TestProjectOverviewReturnsEveryStep(t *testing.T) {
	testenv.Isolate(t)
	t.Setenv("FLOW_NO_LEARN", "true")
	const projectID = "7c7c7c7c-3333-4333-8333-333333333333"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("rpcids") {
		case "ngNC2":
			_ = json.NewEncoder(w).Encode(flowrpc.Project{ID: projectID, Title: "Overview fixture"})
		case "Zzl0ze":
			_ = json.NewEncoder(w).Encode([]flowrpc.Media{{ID: "media-1"}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	t.Setenv("FLOW_BASE_URL", srv.URL)

	req := mcplib.CallToolRequest{}
	req.Params.Name = "project_overview"
	req.Params.Arguments = map[string]any{"project_id": projectID}
	res, err := handleProjectOverview(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	if res.IsError {
		t.Fatalf("project_overview failed: %+v", res.Content)
	}
	text := res.Content[0].(mcplib.TextContent).Text
	var got struct {
		Project map[string]any   `json:"project"`
		Media   []map[string]any `json:"media"`
	}
	if err := json.Unmarshal([]byte(text), &got); err != nil {
		t.Fatalf("result is not {project, media}: %v\n%s", err, text)
	}
	if got.Project == nil || got.Project["title"] != "Overview fixture" {
		t.Fatalf("project step missing from result: %s", text)
	}
	if len(got.Media) != 1 {
		t.Fatalf("media step missing from result: %s", text)
	}
}
