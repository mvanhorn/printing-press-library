package livewire

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func fixture(t *testing.T, n string) []byte {
	t.Helper()
	b, e := os.ReadFile("testdata/" + n)
	if e != nil {
		t.Fatal(e)
	}
	return b
}
func TestConvert(t *testing.T) {
	for _, n := range []string{"top.html", "keyword.html", "empty.html"} {
		t.Run(n, func(t *testing.T) {
			b, e := Convert(fixture(t, n))
			if e != nil {
				t.Fatal(e)
			}
			var v map[string]any
			if e = json.Unmarshal(b, &v); e != nil {
				t.Fatal(e)
			}
			if v["rows"] == nil {
				t.Fatalf("rows absent: %s", b)
			}
			if n == "empty.html" && !strings.Contains(string(b), `"rows":[]`) {
				t.Fatal(string(b))
			}
			if n == "keyword.html" {
				r := v["rows"].([]any)[0].(map[string]any)
				if r["id"] != "123456789012" || r["keyword"] != "garden ideas" || r["volume"] != float64(1857336) || !strings.HasSuffix(r["keyword_url"].(string), "/keyword/garden-ideas/123456789012") {
					t.Fatal(r)
				}
			}
			if n == "top.html" {
				d := v["data"].(map[string]any)
				p := d["pins"].([]any)
				if len(p) != 2 || p[0].(map[string]any)["position"] != float64(1) || len(p[0].(map[string]any)["visual_annotation"].([]any)) != 2 {
					t.Fatal(d)
				}
				for _, k := range []string{"notifications", "mountedActions", "paginators", "data"} {
					if _, ok := d[k]; ok {
						t.Fatal(k)
					}
				}
			}
		})
	}
	if IsPage([]byte("<html>hi</html>")) {
		t.Fatal("ordinary html")
	}
}
func TestUnwrap(t *testing.T) {
	for _, s := range []string{`[1,{"s":"arr"}]`, `[[2,{"s":"cbn"}],{"s":"arr"}]`} {
		b, e := Unwrap(json.RawMessage(s))
		if e != nil || strings.Contains(string(b), `"s"`) {
			t.Fatalf("%s %v", b, e)
		}
	}
	for _, s := range []string{`{"a":1}`, `[1,{"x":"arr"}]`} {
		b, _ := Unwrap(json.RawMessage(s))
		if len(b) == 0 {
			t.Fatal(s)
		}
	}
}

func TestBuildUpdateBodyNeverSendsNull(t *testing.T) {
	b, err := BuildUpdateBody("tok", `{"data":{}}`, nil, []Call{{Method: "refreshPerformance"}})
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if strings.Contains(s, "null") || !strings.Contains(s, `"updates":{}`) || !strings.Contains(s, `"params":[]`) || !strings.Contains(s, `"method":"refreshPerformance"`) {
		t.Fatalf("update body has null or missing fields: %s", s)
	}
}

func TestConvertDropsDebugPayload(t *testing.T) {
	page := []byte(`<div wire:snapshot="{&quot;data&quot;:{&quot;pins&quot;:[[{&quot;id&quot;:&quot;1&quot;,&quot;title&quot;:&quot;x&quot;,&quot;_debug&quot;:{&quot;raw&quot;:1}}],{&quot;s&quot;:&quot;arr&quot;}]},&quot;memo&quot;:{&quot;name&quot;:&quot;pin-stats&quot;,&quot;path&quot;:&quot;stats&quot;}}"></div>`)
	out, err := Convert(page)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "_debug") || !strings.Contains(string(out), `"title":"x"`) {
		t.Fatalf("unexpected convert output: %s", out)
	}
}

func TestExtractSnapshotForPrefersPageComponent(t *testing.T) {
	page := []byte(`<div wire:snapshot="{&quot;data&quot;:{&quot;top&quot;:true},&quot;memo&quot;:{&quot;name&quot;:&quot;topbar&quot;}}"></div><div wire:snapshot="{&quot;data&quot;:{&quot;pins&quot;:[]},&quot;memo&quot;:{&quot;name&quot;:&quot;top-pins&quot;,&quot;path&quot;:&quot;pins&quot;}}"></div>`)
	snap, err := ExtractSnapshotFor(page, func(name string) bool { return name == "top-pins" })
	if err != nil || !strings.Contains(snap, `"name":"top-pins"`) {
		t.Fatalf("snapshot=%s err=%v", snap, err)
	}
	out, err := ConvertFor(page, func(name string) bool { return name == "top-pins" })
	if err != nil || !strings.Contains(string(out), `"component":"top-pins"`) {
		t.Fatalf("convert=%s err=%v", out, err)
	}
}

func TestExtractInits(t *testing.T) {
	got := ExtractInits([]byte(`<div wire:init="loadEntryViewAccount"></div><div wire:init="refreshPerformance()"></div><i wire:init="loadEntryViewAccount"></i><b wire:init="withArgs(1)"></b>`))
	if strings.Join(got, ",") != "loadEntryViewAccount,refreshPerformance" {
		t.Fatalf("ExtractInits = %v", got)
	}
	if len(ExtractInits([]byte(`<div>none</div>`))) != 0 {
		t.Fatal("expected no inits")
	}
}

func TestExtractSnapshotKeepsLiteralEntities(t *testing.T) {
	// The pin title literally contains the text `&quot;` (escaped once more in the attribute).
	page := []byte(`<div wire:snapshot="{&quot;data&quot;:{&quot;title&quot;:&quot;a &amp;quot;b&amp;quot; &amp;amp; c&quot;},&quot;memo&quot;:{&quot;name&quot;:&quot;app.domains.x&quot;}}"></div>`)
	got, err := ExtractSnapshot(page)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, `a &quot;b&quot; &amp; c`) {
		t.Fatalf("snapshot was decoded twice: %s", got)
	}
	if !json.Valid([]byte(got)) {
		t.Fatalf("snapshot is not valid JSON: %s", got)
	}
}

func TestConvertPicksTopPinsAfterTopbar(t *testing.T) {
	page := []byte(`<div wire:snapshot="{&quot;data&quot;:{&quot;q&quot;:1},&quot;memo&quot;:{&quot;name&quot;:&quot;topbar&quot;}}"></div>` +
		`<div wire:snapshot="{&quot;data&quot;:{&quot;pins&quot;:[[{&quot;id&quot;:&quot;image:a&quot;,&quot;position&quot;:1}],{&quot;s&quot;:&quot;arr&quot;}]},&quot;memo&quot;:{&quot;name&quot;:&quot;top-pins&quot;}}"></div>`)
	out, err := Convert(page)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), `"component":"top-pins"`) || !strings.Contains(string(out), `"position":1`) {
		t.Fatalf("Convert picked the wrong component: %s", out)
	}
}
