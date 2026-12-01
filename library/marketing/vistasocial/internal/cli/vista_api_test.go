package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestVistaInput(t *testing.T) {
	for _, tc := range []struct {
		raw   string
		valid bool
	}{{"{}", true}, {`{"profile_id":[42]}`, true}, {"null", false}, {"[]", false}, {"1", false}, {"{", false}} {
		t.Run(tc.raw, func(t *testing.T) {
			m, err := vistaInput(tc.raw)
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%v err=%v", tc.valid, err)
			}
			if tc.valid && m == nil {
				t.Fatal("valid JSON object decoded nil")
			}
		})
	}
}

func TestVistaMutationDefaultsToPreviewWithoutAuth(t *testing.T) {
	flags := &rootFlags{asJSON: true}
	cmd := newVistaAPICallCmd(flags)
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"postsDelete", "--input", `{"publication_id":"test-publication"}`})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	var result map[string]any
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatalf("invalid JSON %s: %v", out.String(), err)
	}
	if result["preview"] != true || result["requires_confirmation"] != true {
		t.Fatalf("unsafe result: %v", result)
	}
	if result["operation"] != "postsDelete" {
		t.Fatalf("wrong operation: %v", result)
	}
}

func TestVistaAPILegacyInterfaceAndTypedChildren(t *testing.T) {
	stdout, stderr, err := runRootArgs(t, "api", "posts", "--json", "--no-learn")
	if err != nil {
		t.Fatalf("legacy api posts failed: %v stderr=%s", err, stderr)
	}
	var legacy struct {
		Interface string           `json:"interface"`
		Methods   []map[string]any `json:"methods"`
	}
	if err := json.Unmarshal([]byte(stdout), &legacy); err != nil {
		t.Fatalf("legacy output is not JSON: %s", stdout)
	}
	if legacy.Interface != "posts" || len(legacy.Methods) == 0 {
		t.Fatalf("legacy interface result=%#v", legacy)
	}
	stdout, stderr, err = runRootArgs(t, "api", "call", "postsDelete", "--input", `{"publication_id":"test-publication"}`, "--json", "--no-learn")
	if err != nil {
		t.Fatalf("wired api call failed: %v stderr=%s", err, stderr)
	}
	var preview map[string]any
	if err := json.Unmarshal([]byte(stdout), &preview); err != nil {
		t.Fatalf("typed call output is not JSON: %s", stdout)
	}
	if preview["preview"] != true || preview["operation"] != "postsDelete" {
		t.Fatalf("wired child did not preserve safe operation preview: %#v", preview)
	}
}

func TestVistaAPIChildrenInAgentContext(t *testing.T) {
	ctx := buildAgentContext(RootCmd())
	var api *agentContextCommand
	for i := range ctx.Commands {
		if ctx.Commands[i].Name == "api" {
			api = &ctx.Commands[i]
			break
		}
	}
	if api == nil {
		t.Fatal("api is absent from agent-context")
	}
	counts := map[string]int{}
	for _, child := range api.Subcommands {
		counts[child.Name]++
		if child.Name == "call" {
			input, confirm := false, false
			for _, flag := range child.Flags {
				if flag.Name == "input" {
					input = true
				}
				if flag.Name == "confirm" {
					confirm = true
				}
			}
			if !input || !confirm || child.Use != "call [operation]" {
				t.Fatalf("typed call flags/use missing: %#v", child)
			}
		}
	}
	if counts["call"] != 1 || counts["operations"] != 1 {
		t.Fatalf("agent-context child counts=%#v; want one call and one operations", counts)
	}
}

func TestVistaRemoteUnknownDefaultsToPreview(t *testing.T) {
	flags := &rootFlags{asJSON: true}
	cmd := newVistaRemote(flags)
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"call", "unknownFutureTool", "--input", `{"key":"value"}`})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	var result map[string]any
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatalf("invalid JSON: %s", out.String())
	}
	if result["preview"] != true {
		t.Fatalf("unknown tool executed instead of preview: %v", result)
	}
}

func TestVistaReadSQLRejectsWritesAndMultipleStatements(t *testing.T) {
	for _, tc := range []struct {
		query string
		valid bool
	}{{"SELECT 1", true}, {"SELECT 1;", true}, {"WITH x AS (SELECT 1) SELECT * FROM x", true}, {"EXPLAIN SELECT 1", true}, {"", false}, {"DELETE FROM resources", false}, {"ATTACH DATABASE 'elsewhere' AS other", false}, {"PRAGMA journal_mode=WAL", false}, {"SELECT 1; DELETE FROM resources", false}} {
		t.Run(tc.query, func(t *testing.T) {
			err := vistaReadSQL(tc.query)
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%v err=%v", tc.valid, err)
			}
		})
	}
}

func TestVistaEmptySearchAndQueryOutputJSON(t *testing.T) {
	flags := &rootFlags{asJSON: true}
	for _, name := range []string{"search", "query"} {
		t.Run(name, func(t *testing.T) {
			cmd := newVistaSearch(flags)
			args := []string{"absent-campaign", "--db", t.TempDir() + "/missing.db"}
			if name == "query" {
				cmd = newVistaQuery(flags)
				args[0] = "SELECT COUNT(*) AS count FROM resources"
			}
			var out, hints bytes.Buffer
			cmd.SetOut(&out)
			cmd.SetErr(&hints)
			cmd.SetArgs(args)
			if err := cmd.Execute(); err != nil {
				t.Fatal(err)
			}
			if strings.TrimSpace(out.String()) != "[]" {
				t.Fatalf("expected [], got %s", out.String())
			}
			if hints.Len() == 0 {
				t.Fatal("missing mirror must carry a human hint on stderr")
			}
		})
	}
}
