package flowrpc

import (
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// The payloads are JSPB: positional arrays where a zero/default field is
// often omitted as null. Every accessor below is tolerant: a missing or
// wrongly-typed slot yields the zero value, never a panic.

func at(v any, idx ...int) any {
	for _, i := range idx {
		arr, ok := v.([]any)
		if !ok || i < 0 || i >= len(arr) {
			return nil
		}
		v = arr[i]
	}
	return v
}

func sAt(v any, idx ...int) string {
	s, _ := at(v, idx...).(string)
	return s
}

func nAt(v any, idx ...int) (float64, bool) {
	n, ok := at(v, idx...).(float64)
	return n, ok
}

func aAt(v any, idx ...int) []any {
	a, _ := at(v, idx...).([]any)
	return a
}

// tsAt reads a [seconds, nanos] protobuf timestamp.
func tsAt(v any, idx ...int) string {
	sec, ok := nAt(v, append(idx, 0)...)
	if !ok || sec <= 0 {
		return ""
	}
	ns, _ := nAt(v, append(idx, 1)...)
	return time.Unix(int64(sec), int64(ns)).UTC().Format(time.RFC3339)
}

// Status names for generation records. 6 is set at submit, 2 while running,
// 3 when complete (measured); 4 is the stub Flow answers for an unknown id.
func StatusName(code int) string {
	switch code {
	case 0:
		return ""
	case 2:
		return "running"
	case 3:
		return "done"
	case 4:
		return "missing"
	case 6:
		return "submitted"
	default:
		return "status_" + strconv.Itoa(code)
	}
}

// Credits is the nzlxg reply.
type Credits struct {
	Balance   int    `json:"balance"`
	RefreshAt string `json:"refresh_at,omitempty"`
}

// Project is one Flow project.
type Project struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	CreatedAt string `json:"created_at,omitempty"`
}

// Media is one item or generation record of a project.
type Media struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	ProjectID  string `json:"project_id,omitempty"`
	MediaID    string `json:"media_id,omitempty"`
	WorkflowID string `json:"workflow_id,omitempty"`
	Caption    string `json:"caption,omitempty"`
	Prompt     string `json:"prompt,omitempty"`
	Model      string `json:"model,omitempty"`
	Status     string `json:"status,omitempty"`
	StatusCode int    `json:"status_code,omitempty"`
	// Archived is the trash flag. Only the Zzl0ze listing knows it; nil
	// (omitted) means this reply did not say, so a stored value survives.
	Archived  *bool  `json:"archived,omitempty"`
	CreatedAt string `json:"created_at,omitempty"`
	SizeBytes int64  `json:"size_bytes,omitempty"`
	VideoURL  string `json:"video_url,omitempty"`
	PosterURL string `json:"poster_url,omitempty"`
	ImageURL  string `json:"image_url,omitempty"`
}

// Variant is one billable model key with its credit price per plan tier.
type Variant struct {
	Key         string         `json:"key"`
	DurationSec int            `json:"duration_s,omitempty"`
	CostByTier  map[string]int `json:"cost_by_tier"`
}

// Model is one model family of the catalog.
type Model struct {
	Name      string    `json:"name"`
	Family    string    `json:"family"`
	Kind      string    `json:"kind"`
	Available bool      `json:"available"`
	RetiresOn string    `json:"retires_on,omitempty"`
	Variants  []Variant `json:"variants"`
}

// Normalize turns the payload of rpcid into named JSON.
func Normalize(rpcid, op string, payload json.RawMessage, in map[string]any) (any, error) {
	var v any
	if err := json.Unmarshal(payload, &v); err != nil {
		return nil, fmt.Errorf("decoding %s payload: %w", rpcid, err)
	}
	switch rpcid {
	case "nzlxg":
		return normCredits(v)
	case "UpteDb":
		return normProjects(v), nil
	case "ngNC2":
		return Project{ID: sAt(v, 0), Title: sAt(v, 1, 0)}, nil
	case "jHPbke":
		p := Project{ID: sAt(v, 0), Title: sAt(v, 1, 0)}
		if p.ID == "" {
			return nil, fmt.Errorf("jHPbke reply carried no project id; the project may or may not exist, check `projects list` before retrying")
		}
		return p, nil
	case "Zzl0ze":
		pid, _ := in["project_id"].(string)
		return NormMediaListing(v, pid), nil
	case "as29s":
		return normStatus(v, in)
	case "pGCYOe":
		return normMutation(v, op)
	case "mrlkwd":
		out := make([]map[string]any, 0)
		for _, r := range aAt(v, 0) {
			out = append(out, map[string]any{
				"id":         sAt(r, 0),
				"created_at": tsAt(r, 1, 1),
				"updated_at": tsAt(r, 1, 2),
			})
		}
		return out, nil
	case "HTrJv":
		return NormModels(v), nil
	case "yBhWQ":
		out := make([]map[string]any, 0)
		for _, r := range aAt(v, 0) {
			n, _ := nAt(r, 1)
			out = append(out, map[string]any{"feature": sAt(r, 0), "enabled": n == 1})
		}
		return out, nil
	case "tRARke":
		out := make([]map[string]any, 0)
		for _, r := range aAt(v, 0) {
			out = append(out, map[string]any{
				"id":          sAt(r, 0),
				"name":        sAt(r, 2),
				"description": sAt(r, 3),
				"publisher":   sAt(r, 17),
				"updated_at":  tsAt(r, 8),
				"version":     sAt(r, 24),
			})
		}
		return out, nil
	case "orwuxb":
		out := make([]map[string]any, 0)
		for _, r := range aAt(v, 0) {
			tags := make([]string, 0)
			for _, t := range aAt(r, 4) {
				if s, ok := t.(string); ok {
					tags = append(tags, s)
				}
			}
			out = append(out, map[string]any{
				"id": sAt(r, 0), "name": sAt(r, 1), "key": sAt(r, 2),
				"preview_url": sAt(r, 3), "tags": tags,
			})
		}
		return out, nil
	}
	return v, nil
}

func normCredits(v any) (Credits, error) {
	arr, ok := v.([]any)
	if !ok {
		return Credits{}, fmt.Errorf("unexpected nzlxg reply shape")
	}
	c := Credits{RefreshAt: tsAt(arr, 6)}
	if n, ok := nAt(arr, 0); ok {
		if n < 0 {
			return Credits{}, fmt.Errorf("unexpected negative balance in nzlxg reply")
		}
		c.Balance = int(n)
		return c, nil
	}
	// JSPB omits a zero balance; accept null only when the rest keeps its shape.
	if _, ok := nAt(arr, 2); ok && len(arr) >= 7 && at(arr, 5) == nil && aAt(arr, 6) != nil {
		return c, nil
	}
	return Credits{}, fmt.Errorf("unexpected nzlxg reply shape: no balance at [0]")
}

// ProjectPage is the UpteDb reply: a page of projects and the next token.
type ProjectPage struct {
	Projects      []Project `json:"projects"`
	NextPageToken string    `json:"next_page_token,omitempty"`
}

func normProjects(v any) ProjectPage {
	page := ProjectPage{Projects: make([]Project, 0), NextPageToken: sAt(v, 1)}
	for _, r := range aAt(v, 0) {
		page.Projects = append(page.Projects, Project{
			ID: sAt(r, 0), Title: sAt(r, 1, 0), CreatedAt: tsAt(r, 1, 2),
		})
	}
	return page
}

// NormMediaListing merges a Zzl0ze reply's items (slot 1, carrying captions)
// with its generation records (slot 2, carrying status, model and URLs).
func NormMediaListing(v any, projectID string) []Media {
	out := make([]Media, 0)
	index := map[string]int{}
	for _, it := range aAt(v, 1) {
		meta := aAt(it, 3)
		m := Media{
			ID:        sAt(it, 0),
			ProjectID: firstNonEmpty(sAt(it, 4), projectID),
			Caption:   strings.TrimSpace(sAt(meta, 0)),
			CreatedAt: tsAt(meta, 1),
			MediaID:   sAt(meta, 4),
			Kind:      "image",
		}
		archived := false // JSPB omits a false flag
		if b, ok := at(meta, 2).(bool); ok {
			archived = b
		} else if n, ok := nAt(meta, 2); ok {
			archived = n == 1
		}
		m.Archived = &archived
		if m.ID == "" {
			continue
		}
		index[m.ID] = len(out)
		if m.MediaID != "" {
			index[m.MediaID] = len(out)
		}
		out = append(out, m)
	}
	for _, r := range aAt(v, 2) {
		rec := NormRecord(r)
		if rec.ID == "" {
			continue
		}
		if rec.ProjectID == "" {
			rec.ProjectID = projectID
		}
		if i, ok := firstIndex(index, rec.ID, rec.MediaID, rec.WorkflowID); ok {
			out[i] = mergeMedia(out[i], rec)
			continue
		}
		index[rec.ID] = len(out)
		out = append(out, rec)
	}
	return out
}

func firstIndex(index map[string]int, keys ...string) (int, bool) {
	for _, k := range keys {
		if k == "" {
			continue
		}
		if i, ok := index[k]; ok {
			return i, true
		}
	}
	return 0, false
}

func mergeMedia(item, rec Media) Media {
	rec.Caption = firstNonEmpty(item.Caption, rec.Caption)
	if item.Archived != nil {
		rec.Archived = item.Archived
	}
	rec.CreatedAt = firstNonEmpty(rec.CreatedAt, item.CreatedAt)
	rec.MediaID = firstNonEmpty(rec.MediaID, item.MediaID)
	rec.ProjectID = firstNonEmpty(rec.ProjectID, item.ProjectID)
	return rec
}

// NormRecord reads one generation record:
// [workflow_id, project_id, media_id, _, _, DETAILS, _, MEDIA_INFO]
// DETAILS = [[created], prompt, ..., [8]=[status], [10]=poster url, [13]=size]
// MEDIA_INFO = [[..., [8]=video url, ..., [12]=model key], _, [workflow_id]]
// Image records stop at 7 slots: no MEDIA_INFO, no status, no model.
func NormRecord(r any) Media {
	arr, _ := r.([]any)
	m := Media{
		ID:         sAt(arr, 0),
		ProjectID:  sAt(arr, 1),
		MediaID:    sAt(arr, 2),
		WorkflowID: sAt(arr, 0),
		Kind:       "image",
	}
	details := aAt(arr, 5)
	m.CreatedAt = tsAt(details, 0)
	m.Prompt = strings.TrimSpace(sAt(details, 1))
	if code, ok := nAt(details, 8, 0); ok {
		m.StatusCode = int(code)
		m.Status = StatusName(m.StatusCode)
	}
	if n, ok := nAt(details, 13); ok {
		m.SizeBytes = int64(n)
	}
	poster := sAt(details, 10)
	info := aAt(arr, 7)
	if info != nil {
		m.Kind = "video"
		m.Model = sAt(info, 0, 12)
		m.VideoURL = sAt(info, 0, 8)
		if w := sAt(info, 2, 0); w != "" {
			m.WorkflowID = w
		}
		if m.Prompt == "" {
			m.Prompt = strings.TrimSpace(sAt(info, 0, 7))
		}
		m.PosterURL = poster
	} else {
		m.ImageURL = poster
	}
	return m
}

func normStatus(v any, in map[string]any) (Media, error) {
	want, _ := in["workflow_id"].(string)
	var found *Media
	var raw []any
	var walk func(x any)
	walk = func(x any) {
		arr, ok := x.([]any)
		if !ok || found != nil {
			return
		}
		if s, ok := at(arr, 0).(string); ok && IsUUID(s) && len(arr) >= 6 {
			rec := NormRecord(arr)
			if want == "" || rec.ID == want || rec.WorkflowID == want {
				found, raw = &rec, arr
				return
			}
		}
		for _, c := range arr {
			walk(c)
		}
	}
	walk(v)
	if found == nil {
		return Media{}, &RPCError{RPCID: "as29s", Code: 5}
	}
	// The bare as29s form carries the mp4 and image URLs anywhere in the
	// matched record; pick them by host and path when the slots moved. Only
	// the record's own subtree is read, never its prompt text, and only
	// https URLs on Flow's media host count.
	if found.VideoURL == "" || (found.Kind == "image" && found.ImageURL == "") {
		for _, u := range recordURLs(raw) {
			switch MediaURLKind(u) {
			case "video":
				if found.VideoURL == "" {
					found.VideoURL = u
					found.Kind = "video"
				}
			case "image":
				if found.ImageURL == "" {
					found.ImageURL = u
				}
			}
		}
	}
	if found.StatusCode == 4 && found.MediaID == "" {
		return Media{}, &RPCError{RPCID: "as29s", Code: 5}
	}
	return *found, nil
}

// MediaHost is the host Flow serves signed media from.
const MediaHost = "flow-content.google"

// MediaURLKind returns "video" or "image" for an https URL on Flow's media
// host under /video/ or /image/, and "" for anything else.
func MediaURLKind(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || !strings.EqualFold(u.Hostname(), MediaHost) || u.Port() != "" {
		return ""
	}
	switch {
	case strings.HasPrefix(u.Path, "/video/"):
		return "video"
	case strings.HasPrefix(u.Path, "/image/"):
		return "image"
	}
	return ""
}

// IsPosterURL reports an https poster/thumbnail URL on *.googleusercontent.com.
func IsPosterURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return false
	}
	return strings.HasSuffix(strings.ToLower(u.Hostname()), ".googleusercontent.com")
}

// promptSlots are the record paths that hold user text (the prompt in
// DETAILS and in MEDIA_INFO); URLs inside them are never media URLs.
var promptSlots = [][]int{{5, 1}, {7, 0, 7}}

// recordURLs lists the https strings inside one generation record,
// skipping its prompt slots.
func recordURLs(rec []any) []string {
	var out []string
	var walk func(x any, path []int)
	walk = func(x any, path []int) {
		for _, skip := range promptSlots {
			if equalPath(path, skip) {
				return
			}
		}
		switch t := x.(type) {
		case string:
			if strings.HasPrefix(t, "https://") {
				out = append(out, t)
			}
		case []any:
			for i, c := range t {
				walk(c, append(append([]int(nil), path...), i))
			}
		}
	}
	walk(rec, nil)
	return out
}

func equalPath(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func normMutation(v any, op string) (map[string]any, error) {
	item := aAt(v, 0, 0)
	if item == nil {
		return nil, fmt.Errorf("unexpected pGCYOe reply shape")
	}
	meta := aAt(item, 3)
	archived := false
	switch a := at(meta, 2).(type) {
	case bool:
		archived = a
	case float64:
		archived = a == 1
	}
	if op == "trash" && !archived {
		return nil, fmt.Errorf("flow did not mark the media as trashed")
	}
	if op == "restore" && archived {
		return nil, fmt.Errorf("flow did not clear the trashed flag")
	}
	status := "trashed"
	if op == "restore" {
		status = "restored"
	}
	return map[string]any{
		"media_id":    sAt(item, 0),
		"project_id":  sAt(item, 4),
		"workflow_id": sAt(meta, 4),
		"archived":    archived,
		"status":      status,
	}, nil
}

// NormModels reads the HTrJv catalog: slot 4 video families, slot 5 image
// families, slot 7 audio. Family = [name, [variants], available, family_key,
// _, _, [y,m,d] retirement]; variant = [key, _, _, _, [[tier, [[_, credits]]]...], ..., [16]=seconds].
func NormModels(v any) []Model {
	out := make([]Model, 0)
	root := aAt(v, 0)
	for slot, kind := range map[int]string{4: "video", 5: "image", 7: "audio"} {
		for _, fam := range aAt(root, slot) {
			m := Model{
				Name:     sAt(fam, 0),
				Kind:     kind,
				Family:   sAt(fam, 3),
				Variants: make([]Variant, 0),
			}
			if b, ok := at(fam, 2).(bool); ok {
				m.Available = b
			}
			if y, ok := nAt(fam, 6, 0); ok {
				mo, _ := nAt(fam, 6, 1)
				d, _ := nAt(fam, 6, 2)
				m.RetiresOn = fmt.Sprintf("%04d-%02d-%02d", int(y), int(mo), int(d))
			}
			for _, vr := range aAt(fam, 1) {
				va := Variant{Key: sAt(vr, 0), CostByTier: map[string]int{}}
				if n, ok := nAt(vr, 16); ok {
					va.DurationSec = int(n)
				}
				for _, tc := range aAt(vr, 4) {
					tier, ok := nAt(tc, 0)
					if !ok {
						continue
					}
					if c, ok := nAt(tc, 1, 0, 1); ok {
						va.CostByTier[strconv.Itoa(int(tier))] = int(c)
					}
				}
				m.Variants = append(m.Variants, va)
			}
			out = append(out, m)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func firstNonEmpty(s ...string) string {
	for _, x := range s {
		if x != "" {
			return x
		}
	}
	return ""
}
