package flowrpc

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

func norm(t *testing.T, rpc, op string, payload any, in map[string]any) (any, error) {
	t.Helper()
	return Normalize(rpc, op, json.RawMessage(mustJSON(t, payload)), in)
}

func ts(sec int64) string { return time.Unix(sec, 0).UTC().Format(time.RFC3339) }

// slots builds a positional array with values at the given indexes.
func slots(n int, vals map[int]any) []any {
	out := make([]any, n)
	for i, v := range vals {
		out[i] = v
	}
	return out
}

func TestNormalizeCredits(t *testing.T) {
	got, err := norm(t, "nzlxg", "", []any{250, nil, 5, nil, nil, nil, []any{1766400000, 0}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if c := got.(Credits); c.Balance != 250 || c.RefreshAt != ts(1766400000) {
		t.Fatalf("credits = %+v", c)
	}
	// JSPB drops a zero balance; the rest of the shape stays.
	got, err = norm(t, "nzlxg", "", []any{nil, nil, 5, nil, nil, nil, []any{1766400000, 0}}, nil)
	if err != nil {
		t.Fatalf("zero-balance shape: %v", err)
	}
	if c := got.(Credits); c.Balance != 0 || c.RefreshAt == "" {
		t.Fatalf("zero credits = %+v", c)
	}
	for _, bad := range []any{[]any{nil}, []any{-5}, map[string]any{"a": 1}, []any{nil, nil, 5}} {
		if _, err := norm(t, "nzlxg", "", bad, nil); err == nil {
			t.Errorf("nzlxg %v should not normalize", bad)
		}
	}
}

func TestNormalizeProjects(t *testing.T) {
	page := []any{
		[]any{
			[]any{fakeProject, []any{"Harbor", nil, []any{1765000000, 500}}},
			[]any{"22222222-3333-4444-8555-666666666666", []any{"Mugs"}},
		},
		"next-token",
	}
	got, err := norm(t, "UpteDb", "", page, nil)
	if err != nil {
		t.Fatal(err)
	}
	p := got.(ProjectPage)
	if len(p.Projects) != 2 || p.NextPageToken != "next-token" || p.Projects[0].Title != "Harbor" || p.Projects[0].CreatedAt != ts(1765000000) || p.Projects[1].CreatedAt != "" {
		t.Fatalf("page = %+v", p)
	}
	got, _ = norm(t, "UpteDb", "", []any{[]any{[]any{fakeProject, []any{"Only"}}}}, nil)
	if p := got.(ProjectPage); p.NextPageToken != "" || len(p.Projects) != 1 {
		t.Fatalf("last page = %+v", p)
	}
	got, _ = norm(t, "UpteDb", "", []any{}, nil)
	if p := got.(ProjectPage); p.Projects == nil || len(p.Projects) != 0 {
		t.Fatalf("empty page must have [] projects: %+v", p)
	}
	b, _ := json.Marshal(got)
	if string(b) != `{"projects":[]}` {
		t.Fatalf("empty page JSON = %s", b)
	}
}

const (
	mediaV   = "aaaaaaaa-0000-4000-8000-000000000001"
	mediaI   = "aaaaaaaa-0000-4000-8000-000000000002"
	mediaX   = "aaaaaaaa-0000-4000-8000-000000000003"
	wfVideo  = "cccccccc-0000-4000-8000-000000000001"
	wfImage  = "cccccccc-0000-4000-8000-000000000002"
	videoURL = "https://flow-content.google/video/abc?sig=1"
	posterV  = "https://flow-content.google/image/poster?sig=2"
	imageURL = "https://flow-content.google/image/img?sig=3"
)

func videoRecord(status int) []any {
	details := slots(14, map[int]any{0: []any{1766000000, 0}, 1: " A foggy harbor ", 8: []any{status}, 10: posterV, 13: 123456})
	info0 := slots(13, map[int]any{8: videoURL, 12: "veo_3_1_fast"})
	return []any{wfVideo, fakeProject, mediaV, nil, nil, details, nil, []any{info0, nil, []any{wfVideo}}}
}

func imageRecord() []any {
	details := slots(11, map[int]any{0: []any{1766000100, 0}, 1: "A mug", 10: imageURL})
	return []any{wfImage, fakeProject, mediaI, nil, nil, details, nil}
}

func listingItem(id, caption string, archived any, mediaID string) []any {
	return []any{id, nil, nil, []any{caption, []any{1765999999, 0}, archived, nil, mediaID}, fakeProject}
}

func TestNormalizeMediaListing(t *testing.T) {
	payload := []any{
		nil,
		[]any{
			listingItem(mediaV, "  Harbor clip ", false, mediaV),
			listingItem(mediaX, "Uploaded still", 1, ""),
		},
		[]any{videoRecord(3), imageRecord()},
	}
	got, err := norm(t, "Zzl0ze", "", payload, map[string]any{"project_id": fakeProject})
	if err != nil {
		t.Fatal(err)
	}
	items := got.([]Media)
	if len(items) != 3 {
		t.Fatalf("items = %+v", items)
	}
	v := items[0]
	want := Media{ID: wfVideo, Kind: "video", ProjectID: fakeProject, MediaID: mediaV, WorkflowID: wfVideo, Caption: "Harbor clip",
		Prompt: "A foggy harbor", Model: "veo_3_1_fast", Status: "done", StatusCode: 3, CreatedAt: ts(1766000000), SizeBytes: 123456,
		VideoURL: videoURL, PosterURL: posterV, Archived: boolPtr(false)}
	if !reflect.DeepEqual(v, want) {
		t.Fatalf("merged video =\n%+v\nwant\n%+v", v, want)
	}
	x := items[1]
	if x.ID != mediaX || x.Kind != "image" || x.Archived == nil || !*x.Archived || x.Caption != "Uploaded still" || x.Status != "" {
		t.Fatalf("item-only entry = %+v", x)
	}
	img := items[2]
	if img.ID != wfImage || img.Kind != "image" || img.ImageURL != imageURL || img.Model != "" || img.Status != "" || img.VideoURL != "" || img.Prompt != "A mug" {
		t.Fatalf("image record = %+v", img)
	}
	// Unknown status codes stay unknown, not success.
	got, _ = norm(t, "Zzl0ze", "", []any{nil, nil, []any{videoRecord(7)}}, map[string]any{"project_id": fakeProject})
	if items = got.([]Media); items[0].Status != "status_7" {
		t.Fatalf("status 7 = %q", items[0].Status)
	}
}

func boolPtr(b bool) *bool { return &b }

func TestNormalizeStatus(t *testing.T) {
	// Record nested inside a wrapper; the video slot moved inside the
	// record, so the URL is picked by host from the record's subtree.
	rec := videoRecord(3)
	info := rec[7].([]any)
	info0 := info[0].([]any)
	info0[8] = nil
	info[1] = []any{"https://example.com/other", videoURL}
	wrapped := []any{[]any{nil, []any{rec}}}
	got, err := norm(t, "as29s", "", wrapped, map[string]any{"workflow_id": wfVideo})
	if err != nil {
		t.Fatal(err)
	}
	m := got.(Media)
	if m.WorkflowID != wfVideo || m.VideoURL != videoURL || m.Kind != "video" || m.Status != "done" {
		t.Fatalf("status = %+v", m)
	}
	if m.Archived != nil {
		t.Fatalf("as29s must not claim the trash flag: %+v", m.Archived)
	}
	// An image record: URL picked by the image host inside the record.
	img := imageRecord()
	img[5].([]any)[10] = nil
	img[6] = []any{imageURL}
	got, err = norm(t, "as29s", "", []any{[]any{img}}, map[string]any{"workflow_id": wfImage})
	if err != nil {
		t.Fatal(err)
	}
	if m := got.(Media); m.ImageURL != imageURL || m.Kind != "image" {
		t.Fatalf("image status = %+v", m)
	}
	// Wrong id and the status-4 stub are both NOT_FOUND.
	for name, c := range map[string]struct {
		payload any
		id      string
	}{
		"no match": {[]any{videoRecord(3)}, "dddddddd-0000-4000-8000-000000000009"},
		"stub":     {[]any{[]any{wfVideo, nil, nil, nil, nil, slots(9, map[int]any{8: []any{4}})}}, wfVideo},
	} {
		_, err := norm(t, "as29s", "", c.payload, map[string]any{"workflow_id": c.id})
		var re *RPCError
		if !errors.As(err, &re) || re.Code != 5 {
			t.Errorf("%s: err = %v, want RPCError code 5", name, err)
		}
	}
}

func TestNormalizeTrashRestore(t *testing.T) {
	reply := func(archived any) []any {
		return []any{[]any{[]any{mediaV, nil, nil, []any{"cap", nil, archived, nil, wfVideo}, fakeProject}}}
	}
	got, err := norm(t, "pGCYOe", "trash", reply(true), nil)
	if err != nil {
		t.Fatal(err)
	}
	m := got.(map[string]any)
	if m["status"] != "trashed" || m["archived"] != true || m["media_id"] != mediaV || m["project_id"] != fakeProject || m["workflow_id"] != wfVideo {
		t.Fatalf("trash = %v", m)
	}
	if _, err := norm(t, "pGCYOe", "trash", reply(false), nil); err == nil || !strings.Contains(err.Error(), "did not mark") {
		t.Fatalf("trash not applied must fail: %v", err)
	}
	got, err = norm(t, "pGCYOe", "restore", reply(nil), nil)
	if err != nil || got.(map[string]any)["status"] != "restored" {
		t.Fatalf("restore = %v %v", got, err)
	}
	if _, err := norm(t, "pGCYOe", "restore", reply(1), nil); err == nil {
		t.Fatal("restore still archived must fail")
	}
	if _, err := norm(t, "pGCYOe", "trash", []any{}, nil); err == nil {
		t.Fatal("empty reply must fail")
	}
}

func variant(key string, seconds int, tiers ...[]any) []any {
	return slots(17, map[int]any{0: key, 4: tiers, 16: seconds})
}

func TestNormalizeModels(t *testing.T) {
	video := []any{"Veo 3.1 Fast", []any{
		variant("veo_3_1_fast_8s", 8, []any{1, []any{nil, []any{}}}, []any{2, []any{[]any{nil, 20}}}, []any{3, []any{[]any{nil, 10}}}),
		variant("veo_3_1_fast_4s", 4, []any{2, []any{[]any{nil, 10}}}),
	}, true, "veo_3_1_fast"}
	image := []any{"Imagen 3", []any{slots(5, map[int]any{0: "imagen_3", 4: []any{[]any{1, []any{[]any{nil, 1}}}}})}, false, "imagen_3", nil, nil, []any{2026, 12, 22}}
	root := slots(8, map[int]any{4: []any{video}, 5: []any{image}})
	got, err := norm(t, "HTrJv", "", []any{root}, nil)
	if err != nil {
		t.Fatal(err)
	}
	models := got.([]Model)
	if len(models) != 2 || models[0].Kind != "image" || models[1].Kind != "video" {
		t.Fatalf("models = %+v", models)
	}
	img, vid := models[0], models[1]
	if img.RetiresOn != "2026-12-22" || img.Available || img.Family != "imagen_3" || img.Variants[0].CostByTier["1"] != 1 || img.Variants[0].DurationSec != 0 {
		t.Fatalf("image model = %+v", img)
	}
	if !vid.Available || vid.RetiresOn != "" || vid.Name != "Veo 3.1 Fast" || len(vid.Variants) != 2 {
		t.Fatalf("video model = %+v", vid)
	}
	v8 := vid.Variants[0]
	if v8.Key != "veo_3_1_fast_8s" || v8.DurationSec != 8 || !reflect.DeepEqual(v8.CostByTier, map[string]int{"2": 20, "3": 10}) {
		t.Fatalf("8s variant = %+v (tier 1 [1,[null,[]]] must be absent)", v8)
	}
	if _, ok := vid.Variants[1].CostByTier["1"]; ok {
		t.Fatal("tier missing from the reply must be absent")
	}
}

func TestNormalizeSmallReplies(t *testing.T) {
	got, err := norm(t, "yBhWQ", "", []any{[]any{[]any{"VEO_3", 1}, []any{"IMAGEN", 0}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if b := mustJSON(t, got); b != `[{"enabled":true,"feature":"VEO_3"},{"enabled":false,"feature":"IMAGEN"}]` {
		t.Fatalf("yBhWQ = %s", b)
	}
	got, _ = norm(t, "ngNC2", "", []any{fakeProject, []any{"Harbor"}}, nil)
	if p := got.(Project); p.ID != fakeProject || p.Title != "Harbor" {
		t.Fatalf("ngNC2 = %+v", p)
	}
	if _, err := norm(t, "jHPbke", "", []any{nil}, nil); err == nil {
		t.Fatal("jHPbke without an id must fail")
	}
	got, _ = norm(t, "mrlkwd", "", []any{}, nil)
	if b := mustJSON(t, got); b != "[]" {
		t.Fatalf("empty sessions = %s", b)
	}
	if _, err := Normalize("nzlxg", "", json.RawMessage("not json"), nil); err == nil {
		t.Fatal("invalid JSON payload must fail")
	}
	if StatusName(6) != "submitted" || StatusName(2) != "running" || StatusName(3) != "done" || StatusName(4) != "missing" || StatusName(0) != "" || StatusName(11) != "status_11" {
		t.Fatal("StatusName")
	}
}

// S1: the URL fallback reads only the matched record, never its prompt, and
// accepts only https URLs on flow-content.google under /video/ or /image/.
func TestNormalizeStatusURLFallbackIsRecordScoped(t *testing.T) {
	img := imageRecord()
	img[5].([]any)[10] = nil
	// Outside the record: a sibling of the record in the reply.
	got, err := norm(t, "as29s", "", []any{[]any{img, videoURL, imageURL}}, map[string]any{"workflow_id": wfImage})
	if err != nil {
		t.Fatal(err)
	}
	if m := got.(Media); m.ImageURL != "" || m.VideoURL != "" || m.Kind != "image" {
		t.Fatalf("URL outside the record was used or Kind flipped: %+v", m)
	}
	// Inside the prompt text slot.
	img = imageRecord()
	img[5].([]any)[10] = nil
	img[5].([]any)[1] = "https://flow-content.google/video/evil"
	got, _ = norm(t, "as29s", "", []any{img}, map[string]any{"workflow_id": wfImage})
	if m := got.(Media); m.VideoURL != "" || m.Kind != "image" {
		t.Fatalf("URL from the prompt slot was used: %+v", m)
	}
	// Look-alike hosts, http, and other paths are refused.
	for _, u := range []string{
		"http://flow-content.google/video/x",
		"https://flow-content.google.evil.com/video/x",
		"https://evil.com/flow-content.google/video/x",
		"https://flow-content.google/other/x",
		"https://flow-content.google:8443/video/x",
	} {
		if k := MediaURLKind(u); k != "" {
			t.Errorf("MediaURLKind(%q) = %q, want refused", u, k)
		}
		img = imageRecord()
		img[5].([]any)[10] = nil
		img[6] = []any{u}
		got, _ = norm(t, "as29s", "", []any{img}, map[string]any{"workflow_id": wfImage})
		if m := got.(Media); m.VideoURL != "" || m.ImageURL != "" {
			t.Errorf("%s accepted: %+v", u, m)
		}
	}
	if MediaURLKind(videoURL) != "video" || MediaURLKind(imageURL) != "image" {
		t.Fatal("real media URLs must be accepted")
	}
	if !IsPosterURL("https://lh3.googleusercontent.com/p") || IsPosterURL("https://googleusercontent.com.evil/p") || IsPosterURL("http://lh3.googleusercontent.com/p") {
		t.Fatal("poster allowlist wrong")
	}
}
