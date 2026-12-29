package flowrpc

import (
	"strings"
	"testing"
)

const (
	fakeProject = "11111111-2222-4333-8444-555555555555"
	fakeMedia   = "66666666-7777-4888-9999-aaaaaaaaaaaa"
	fakeWF      = "bbbbbbbb-cccc-4ddd-8eee-ffffffffffff"
)

func TestBuildArgsShapes(t *testing.T) {
	cases := []struct {
		rpc, op string
		in      map[string]any
		want    string
	}{
		{"nzlxg", "", nil, `[]`},
		{"HTrJv", "", nil, `[]`},
		{"yBhWQ", "", nil, `[]`},
		{"tRARke", "", nil, `[]`},
		{"orwuxb", "", nil, `[]`},
		{"UpteDb", "", nil, `["projects/*",21,null,null,null,null,[1]]`},
		{"UpteDb", "", map[string]any{"page_size": "500", "page_token": "tok"}, `["projects/*",100,"tok",null,null,null,[1]]`},
		{"UpteDb", "", map[string]any{"page_size": 5.0}, `["projects/*",5,null,null,null,null,[1]]`},
		{"ngNC2", "", map[string]any{"project_id": fakeProject}, `["tools/PINHOLE/projects/` + fakeProject + `"]`},
		{"Zzl0ze", "", map[string]any{"project_id": " " + fakeProject + " "}, `["projects/` + fakeProject + `",null,null,null,[1]]`},
		{"mrlkwd", "", map[string]any{"project_id": fakeProject}, `["` + fakeProject + `"]`},
		{"as29s", "", map[string]any{"workflow_id": fakeWF}, `["` + fakeWF + `"]`},
		{"as29s", "", map[string]any{"workflow_id": fakeWF + "_upsampled"}, `["` + fakeWF + `_upsampled"]`},
		{"jHPbke", "", map[string]any{"title": "Harbor shoot"}, `["projects/*",[null,["Harbor shoot"]],[null,22]]`},
		{"pGCYOe", "trash", map[string]any{"media_id": fakeMedia, "project_id": fakeProject},
			`[[["` + fakeMedia + `",null,null,[null,null,1],"` + fakeProject + `"]],[["metadata.archived"]]]`},
		{"pGCYOe", "restore", map[string]any{"media_id": fakeMedia, "project_id": fakeProject},
			`[[["` + fakeMedia + `","",null,[],"` + fakeProject + `"]],[["metadata.archived","collection_id"]]]`},
	}
	for _, c := range cases {
		got, err := BuildArgs(c.rpc, c.op, c.in)
		if err != nil {
			t.Errorf("%s %s: %v", c.rpc, c.op, err)
			continue
		}
		if s := mustJSON(t, got); s != c.want {
			t.Errorf("%s %s = %s\nwant %s", c.rpc, c.op, s, c.want)
		}
	}
}

func TestBuildArgsValidation(t *testing.T) {
	cases := []struct {
		rpc, op string
		in      map[string]any
		wantErr string
	}{
		{"UpteDb", "", map[string]any{"page_size": "abc"}, "page_size"},
		{"UpteDb", "", map[string]any{"page_size": "0"}, "page_size"},
		{"ngNC2", "", map[string]any{}, "project_id is required"},
		{"ngNC2", "", map[string]any{"project_id": "my-project"}, "not a Flow id"},
		{"Zzl0ze", "", map[string]any{"project_id": "123"}, "not a Flow id"},
		{"mrlkwd", "", map[string]any{"project_id": nil}, "project_id is required"},
		{"as29s", "", map[string]any{"workflow_id": "abc"}, "not a Flow id"},
		{"as29s", "", nil, "workflow_id is required"},
		{"jHPbke", "", map[string]any{"title": "  "}, "title is required"},
		{"jHPbke", "", map[string]any{"title": strings.Repeat("x", 201)}, "longer than 200"},
		{"pGCYOe", "trash", map[string]any{"media_id": fakeMedia}, "project_id is required"},
		{"pGCYOe", "trash", map[string]any{"media_id": "m1", "project_id": fakeProject}, "not a Flow id"},
		{"pGCYOe", "delete", map[string]any{"media_id": fakeMedia, "project_id": fakeProject}, "op trash or restore"},
		{"pGCYOe", "", map[string]any{"media_id": fakeMedia, "project_id": fakeProject}, "op trash or restore"},
		{"zzzzz", "", nil, "not supported"},
	}
	for _, c := range cases {
		_, err := BuildArgs(c.rpc, c.op, c.in)
		if err == nil || !strings.Contains(err.Error(), c.wantErr) {
			t.Errorf("%s %s %v: err = %v, want %q", c.rpc, c.op, c.in, err, c.wantErr)
		}
	}
}

func TestSupportedRPCsAllBuild(t *testing.T) {
	in := map[string]any{"project_id": fakeProject, "workflow_id": fakeWF, "media_id": fakeMedia, "title": "t"}
	for rpc := range Supported {
		op := ""
		if rpc == "pGCYOe" {
			op = "trash"
		}
		if _, err := BuildArgs(rpc, op, in); err != nil {
			t.Errorf("Supported rpc %s does not build: %v", rpc, err)
		}
	}
	if !IsWrite("jHPbke") || !IsWrite("pGCYOe") || IsWrite("as29s") {
		t.Fatal("IsWrite")
	}
	if !IsUUID(fakeProject) || IsUUID("x"+fakeProject) || IsUUID(fakeProject+"_Upper") {
		t.Fatal("IsUUID")
	}
}
