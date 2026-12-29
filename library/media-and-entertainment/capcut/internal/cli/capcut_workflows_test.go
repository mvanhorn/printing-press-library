package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func runCapCutWorkflow(t *testing.T, args ...string) ([]byte, error) {
	t.Helper()
	var output bytes.Buffer
	root := RootCmd()
	root.SetOut(&output)
	root.SetErr(&output)
	root.SetArgs(append(args, "--json", "--no-color"))
	err := root.ExecuteContext(t.Context())
	return output.Bytes(), err
}

func capcutWorkflowOutput[T any](t *testing.T, args ...string) T {
	t.Helper()
	output, err := runCapCutWorkflow(t, args...)
	if err != nil {
		t.Fatalf("%v failed: %v", args, err)
	}
	var result T
	if err := json.Unmarshal(output, &result); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, output)
	}
	return result
}

func expectCapCutWorkflowError(t *testing.T, message string, args ...string) {
	t.Helper()
	_, err := runCapCutWorkflow(t, args...)
	if err == nil || !strings.Contains(err.Error(), message) {
		t.Fatalf("%v returned error %v, want %q", args, err, message)
	}
}

func writeCapCutWorkflowFixture(t *testing.T, name, contents string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCapCutDraftReviewCommand(t *testing.T) {
	type result struct {
		Preserved bool                  `json:"preserved"`
		Segments  []capcutSegmentReview `json:"segments"`
	}
	before := "../../examples/draft-before.json"
	after := "../../examples/draft-after.json"
	moved := capcutWorkflowOutput[result](t, "drafts", "review", "--before", before, "--after", after, "--segment", "intro")
	want := []capcutSegmentReview{{
		ID: "intro", Before: capcutRange{Start: 0, Duration: 4000},
		After: &capcutRange{Start: 250, Duration: 4000}, Changes: []string{"start_ms"},
	}}
	if moved.Preserved || !reflect.DeepEqual(moved.Segments, want) {
		t.Fatalf("moved segment result = %+v, want %+v", moved, want)
	}

	empty := writeCapCutWorkflowFixture(t, "empty.json", `{"segments":[{"id":"revised","type":"DRAFT"}]}`)
	missing := capcutWorkflowOutput[result](t, "drafts", "review", "--before", before, "--after", empty, "--segment", "intro")
	want[0].After = nil
	want[0].Changes = []string{"missing"}
	if missing.Preserved || !reflect.DeepEqual(missing.Segments, want) {
		t.Fatalf("missing segment result = %+v, want %+v", missing, want)
	}
	expectCapCutWorkflowError(t, "must identify root-level audio or video in --before", "drafts", "review", "--before", before, "--after", after, "--segment", "absent")
}

func TestCapCutCreditsCompareCommand(t *testing.T) {
	type result struct {
		Total       int64         `json:"estimated_credits_total"`
		TotalWithin *bool         `json:"total_within_budget"`
		Quotes      []capcutQuote `json:"quotes"`
	}
	got := capcutWorkflowOutput[result](t, "credits", "compare", "--input", "../../examples/quotes.json", "--budget", "50")
	if got.Total != 110 || got.TotalWithin == nil || *got.TotalWithin || len(got.Quotes) != 2 {
		t.Fatalf("combined estimate = %+v, want total 110 over budget 50 and two quotes", got)
	}
	for i, want := range []int64{30, 80} {
		quote := got.Quotes[i]
		if quote.Quote.Estimated == nil || *quote.Quote.Estimated != want || quote.WithinBudget == nil || *quote.WithinBudget != (want <= 50) {
			t.Errorf("quote %d = %+v, want %d credits and within_budget=%v", i, quote, want, want <= 50)
		}
	}

	t.Run("mixed labels", func(t *testing.T) {
		input := writeCapCutWorkflowFixture(t, "mixed.json", `[
			{"request":{},"quote":{"estimated_credits":1,"estimated_at_ms":1,"credits_label":"Credits"}},
			{"request":{},"quote":{"estimated_credits":2,"estimated_at_ms":1,"credits_label":"Coins"}}
		]`)
		expectCapCutWorkflowError(t, "quotes use different credit labels", "credits", "compare", "--input", input)
	})
	t.Run("overflow", func(t *testing.T) {
		input := writeCapCutWorkflowFixture(t, "overflow.json", `[
			{"request":{},"quote":{"estimated_credits":9223372036854775807,"estimated_at_ms":1}},
			{"request":{},"quote":{"estimated_credits":1,"estimated_at_ms":1}}
		]`)
		expectCapCutWorkflowError(t, "sum of quotes exceeds the supported integer range", "credits", "compare", "--input", input)
	})
}

func TestCapCutShortlistComposeCommand(t *testing.T) {
	type result struct {
		Count int               `json:"count"`
		Items []capcutReference `json:"items"`
	}
	got := capcutWorkflowOutput[result](t, "shortlist", "compose", "--templates", "../../examples/templates.json", "--materials", "../../examples/materials.json")
	want := []capcutReference{
		{Kind: "template", ID: "14291", Title: "Producto vertical", URL: "https://www.capcut.com/template-detail/14291"},
		{Kind: "template", ID: "9007199254740999", Title: "Cómo se fabrica"},
		{Kind: "material", ID: "m-3", Title: "Música ambiental"},
	}
	if got.Count != len(want) || !slices.Equal(got.Items, want) {
		t.Fatalf("shortlist = %+v, want %+v", got, want)
	}
	invalid := writeCapCutWorkflowFixture(t, "missing-id.json", `{"templates":[{"title":"Untitled"}]}`)
	expectCapCutWorkflowError(t, "without an ID", "shortlist", "compose", "--templates", invalid)
}

func TestCapCutFootageManifestCommand(t *testing.T) {
	type result struct {
		Count int               `json:"count"`
		Files []capcutMediaFile `json:"files"`
	}
	audio := writeCapCutWorkflowFixture(t, "audio.WAV", "audio")
	video := writeCapCutWorkflowFixture(t, "clip.mp4", "video data")
	got := capcutWorkflowOutput[result](t, "footage", "manifest", audio, video)
	want := []capcutMediaFile{
		{FileName: "audio.WAV", SizeBytes: 5, Kind: "audio"},
		{FileName: "clip.mp4", SizeBytes: 10, Kind: "video"},
	}
	if got.Count != len(want) || !slices.Equal(got.Files, want) {
		t.Fatalf("footage = %+v, want %+v", got, want)
	}
	duplicate := writeCapCutWorkflowFixture(t, "CLIP.MP4", "another clip")
	expectCapCutWorkflowError(t, "duplicate file name", "footage", "manifest", video, duplicate)
}

func TestCapCutWorkflowPreflightCommand(t *testing.T) {
	type result struct {
		Tool  string `json:"tool"`
		Valid bool   `json:"valid"`
	}
	const tool = "capcut_template_search"
	got := capcutWorkflowOutput[result](t, "workflow", "preflight", "--tool", tool, "--input", "../../examples/request.json")
	if !got.Valid || got.Tool != tool {
		t.Fatalf("preflight = %+v, want valid %s request", got, tool)
	}
	invalid := writeCapCutWorkflowFixture(t, "invalid-request.json", `{"query":"Video","count":"two"}`)
	expectCapCutWorkflowError(t, "count", "workflow", "preflight", "--tool", tool, "--input", invalid)
}
