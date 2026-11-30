package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/vista"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

func TestVistaEveryTypedMutationGetsPreviewGuard(t *testing.T) {
	protected := map[string]bool{}
	var walk func(*cobra.Command)
	walk = func(cmd *cobra.Command) {
		if op, ok := vista.Lookup(cmd.Annotations["pp:path"]); ok && !op.ReadOnly {
			if cmd.Annotations["pp:preview-happy-path"] != "true" {
				t.Errorf("unguarded typed mutation %s", cmd.CommandPath())
			}
			protected[op.OperationID] = true
		}
		for _, child := range cmd.Commands() {
			walk(child)
		}
	}
	walk(RootCmd())
	for _, op := range vista.Operations() {
		if !op.ReadOnly && !protected[op.OperationID] {
			t.Errorf("missing guarded command for %s", op.OperationID)
		}
	}
	if len(protected) != 48 {
		t.Fatalf("protected operations=%d want48", len(protected))
	}
}

func TestVistaTypedJSONPrecisionAndNestedThumbnail(t *testing.T) {
	for _, tc := range []struct {
		name  string
		args  []string
		stdin string
	}{
		{"flags", []string{"posts", "save", "--profile-id", `[9007199254740993]`, "--message", "[literal caption]", "--thumbnail-media-offset", "0", "--customization-video-processing", "--json", "--no-learn"}, ""},
		{"stdin", []string{"posts", "save", "--stdin", "--json", "--no-learn"}, `{"profile_id":[9007199254740993],"message":"[literal caption]","thumbnail_media_offset":0,"customization":{"video_processing":true}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("VISTASOCIAL_HOME", t.TempDir())
			root := RootCmd()
			var out, stderr bytes.Buffer
			root.SetOut(&out)
			root.SetErr(&stderr)
			root.SetIn(strings.NewReader(tc.stdin))
			root.SetArgs(tc.args)
			if err := root.Execute(); err != nil {
				t.Fatalf("%v stderr=%s", err, stderr.String())
			}
			dec := json.NewDecoder(strings.NewReader(out.String()))
			dec.UseNumber()
			var got map[string]any
			if err := dec.Decode(&got); err != nil {
				t.Fatalf("%v: %s", err, out.String())
			}
			if got["preview"] != true {
				t.Fatalf("no preview: %v", got)
			}
			input := got["input"].(map[string]any)
			if input["profile_id"].([]any)[0] != json.Number("9007199254740993") || input["thumbnail_media_offset"] != json.Number("0") || input["message"] != "[literal caption]" {
				t.Fatalf("body changed: %#v", input)
			}
			if input["customization"].(map[string]any)["video_processing"] != true {
				t.Fatalf("nested flag lost: %v", input)
			}
		})
	}
}

func TestVistaTypedStringListsKeepCSVAndSingleValues(t *testing.T) {
	for _, tc := range []struct {
		name   string
		args   []string
		key    string
		values []string
	}{
		{"single media URL", []string{"media", "create", "--type", "video", "--media-url", "https://example.org/video.mp4", "--json", "--no-learn"}, "media_url", []string{"https://example.org/video.mp4"}},
		{"CSV fields", []string{"profiles", "--fields", "id,name", "--dry-run", "--json", "--no-learn"}, "fields", []string{"id", "name"}},
		{"CSV tags", []string{"posts", "save", "--profile-id", "42", "--message", "caption", "--tags", "launch,q3", "--json", "--no-learn"}, "tags", []string{"launch", "q3"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("VISTASOCIAL_HOME", t.TempDir())
			out, stderr, err := runRootArgs(t, tc.args...)
			if err != nil {
				t.Fatalf("%v stderr=%s", err, stderr)
			}
			var got map[string]any
			if err := json.Unmarshal([]byte(out), &got); err != nil {
				t.Fatalf("%v: %s", err, out)
			}
			input, ok := got["input"].(map[string]any)
			if !ok {
				t.Fatalf("no input in %v", got)
			}
			values, ok := input[tc.key].([]any)
			if !ok || len(values) != len(tc.values) {
				t.Fatalf("list=%#v", input[tc.key])
			}
			for i, want := range tc.values {
				if values[i] != want {
					t.Fatalf("list=%#v", values)
				}
			}
		})
	}
}

func TestVistaTypedScalarNumericIDIsExact(t *testing.T) {
	t.Setenv("VISTASOCIAL_HOME", t.TempDir())
	out, stderr, err := runRootArgs(t, "profiles", "--profile-id", "9007199254740993", "--dry-run", "--json", "--no-learn")
	if err != nil {
		t.Fatalf("%v stderr=%s", err, stderr)
	}
	dec := json.NewDecoder(strings.NewReader(out))
	dec.UseNumber()
	var got map[string]any
	if err := dec.Decode(&got); err != nil {
		t.Fatal(err)
	}
	if got["input"].(map[string]any)["profile_id"] != json.Number("9007199254740993") {
		t.Fatalf("rounded scalar: %s", out)
	}
}

func TestVistaTypedDryRunActionAndBooleanExamples(t *testing.T) {
	t.Setenv("VISTASOCIAL_HOME", t.TempDir())
	out, stderr, err := runRootArgs(t, "me", "--dry-run", "--json", "--no-learn")
	if err != nil {
		t.Fatalf("%v stderr=%s", err, stderr)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	if got["action"] != "preview me" || got["would"] != "POST /v2/me" || got["dry_run"] != true {
		t.Fatalf("unactionable preview: %v", got)
	}
	var walk func(*cobra.Command)
	walk = func(cmd *cobra.Command) {
		cmd.LocalNonPersistentFlags().VisitAll(func(f *pflag.Flag) {
			if f.Value.Type() == "bool" {
				for _, value := range []string{"true", "false"} {
					if strings.Contains(cmd.Example, "--"+f.Name+" "+value) {
						t.Errorf("invalid bool example %s: %s", cmd.CommandPath(), f.Name)
					}
				}
			}
		})
		for _, child := range cmd.Commands() {
			walk(child)
		}
	}
	walk(RootCmd())
}

func TestVistaEveryTypedFlagHasSchemaBinding(t *testing.T) {
	checked := 0
	var walk func(*cobra.Command)
	walk = func(cmd *cobra.Command) {
		if op, ok := vista.Lookup(cmd.Annotations["pp:path"]); ok {
			bindings := map[string]bool{}
			var fields func(map[string]any, string)
			fields = func(s map[string]any, prefix string) {
				props, _ := s["properties"].(map[string]any)
				for name, value := range props {
					key := prefix + vistaFlagKey(name)
					bindings[key] = true
					p, _ := value.(map[string]any)
					fields(p, key)
				}
			}
			fields(op.Schema, "")
			cmd.LocalNonPersistentFlags().VisitAll(func(f *pflag.Flag) {
				if f.Name != "stdin" && f.Name != "help" && !bindings[vistaFlagKey(f.Name)] {
					t.Errorf("unbound %s --%s", cmd.CommandPath(), f.Name)
				}
			})
			checked++
		}
		for _, child := range cmd.Commands() {
			walk(child)
		}
	}
	walk(RootCmd())
	if checked < 93 {
		t.Fatalf("checked%d endpoints, want>=93", checked)
	}
}

func TestVistaTypedWritesPreviewAndHarnessBoundary(t *testing.T) {
	for _, tc := range []struct {
		name, harness string
		yes, dryRun   bool
		wantErr       bool
		wantCalls     int64
	}{
		{"default preview", "", false, false, false, 0},
		{"explicit execution only mock", "", true, false, false, 1},
		{"verify refuses execution", "PRINTING_PRESS_VERIFY", true, false, true, 0},
		{"dogfood refuses execution", "PRINTING_PRESS_DOGFOOD", true, false, true, 0},
		{"dogfood allows dry-run", "PRINTING_PRESS_DOGFOOD", true, true, false, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("PRINTING_PRESS_VERIFY", "")
			t.Setenv("PRINTING_PRESS_DOGFOOD", "")
			if tc.harness != "" {
				t.Setenv(tc.harness, "1")
			}
			t.Setenv("VISTASOCIAL_HOME", t.TempDir())
			var calls atomic.Int64
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.URL.Path != "/v2/posts/delete" || r.Method != "POST" {
					t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"ok":true,"data":{"deleted":true}}`))
			}))
			defer server.Close()
			t.Setenv("VISTASOCIAL_BASE_URL", server.URL)
			t.Setenv("VISTA_SOCIAL_API_KEY", "synthetic-rest-key")
			args := []string{"posts", "delete", "--publication-id", "synthetic-publication", "--agent", "--no-learn", "--rate-limit", "0"}
			if tc.yes {
				args = append(args, "--yes")
			}
			if tc.dryRun {
				args = append(args, "--dry-run")
			}
			out, stderr, err := runRootArgs(t, args...)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err=%v stderr=%s stdout=%s", err, stderr, out)
			}
			if calls.Load() != tc.wantCalls {
				t.Fatalf("network calls=%d want%d", calls.Load(), tc.wantCalls)
			}
			if !tc.wantErr && !json.Valid([]byte(out)) {
				t.Fatalf("not JSON: %s", out)
			}
		})
	}
}

func TestVistaInputRetainsLargeNumericIDs(t *testing.T) {
	m, err := vistaInput(`{"profile_id":9007199254740993}`)
	if err != nil {
		t.Fatal(err)
	}
	if m["profile_id"] != json.Number("9007199254740993") {
		t.Fatalf("numeric ID changed: %#v", m["profile_id"])
	}
}
