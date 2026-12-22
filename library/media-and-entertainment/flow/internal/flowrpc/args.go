package flowrpc

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// MaxProjectPage is the largest page UpteDb accepts (200+ is refused with code 3).
const MaxProjectPage = 100

var uuidRE = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}(_[a-z0-9]+)?$`)

// IsUUID reports whether s looks like a Flow id (a UUID, optionally with a
// derived suffix such as `_upsampled`).
func IsUUID(s string) bool { return uuidRE.MatchString(s) }

// Supported lists every rpc id this package can encode, with its purpose.
var Supported = map[string]string{
	"nzlxg":  "credit balance",
	"UpteDb": "project list",
	"ngNC2":  "project read",
	"jHPbke": "project create",
	"Zzl0ze": "project media listing",
	"as29s":  "generation status and signed URL",
	"pGCYOe": "media trash/restore",
	"mrlkwd": "agent sessions",
	"HTrJv":  "model catalog",
	"yBhWQ":  "entitlements",
	"tRARke": "flow tools",
	"orwuxb": "style presets",
}

// IsWrite reports whether the rpc changes state in Flow.
func IsWrite(rpcid string) bool { return rpcid == "jHPbke" || rpcid == "pGCYOe" }

// BuildArgs turns the CLI's named inputs into the positional payload Flow expects.
func BuildArgs(rpcid, op string, in map[string]any) (any, error) {
	str := func(k string) string {
		if v, ok := in[k]; ok && v != nil {
			return strings.TrimSpace(fmt.Sprint(v))
		}
		return ""
	}
	needID := func(k string) (string, error) {
		v := str(k)
		if v == "" {
			return "", fmt.Errorf("%s is required", k)
		}
		if !IsUUID(v) {
			return "", fmt.Errorf("%s %q is not a Flow id (expected a UUID)", k, v)
		}
		return v, nil
	}
	switch rpcid {
	case "nzlxg", "HTrJv", "yBhWQ", "tRARke", "orwuxb":
		return []any{}, nil
	case "UpteDb":
		size := 21
		if s := str("page_size"); s != "" {
			n, err := strconv.Atoi(s)
			if err != nil || n <= 0 {
				return nil, fmt.Errorf("page_size must be a positive integer")
			}
			size = n
		}
		if size > MaxProjectPage {
			size = MaxProjectPage
		}
		var token any
		if t := str("page_token"); t != "" {
			token = t
		}
		return []any{"projects/*", size, token, nil, nil, nil, []any{1}}, nil
	case "ngNC2":
		id, err := needID("project_id")
		if err != nil {
			return nil, err
		}
		return []any{"tools/PINHOLE/projects/" + id}, nil
	case "Zzl0ze":
		id, err := needID("project_id")
		if err != nil {
			return nil, err
		}
		return []any{"projects/" + id, nil, nil, nil, []any{1}}, nil
	case "mrlkwd":
		id, err := needID("project_id")
		if err != nil {
			return nil, err
		}
		return []any{id}, nil
	case "as29s":
		id, err := needID("workflow_id")
		if err != nil {
			return nil, err
		}
		// The bare form returns the original mp4 URL; [id,null,[1]] only the poster.
		return []any{id}, nil
	case "jHPbke":
		title := str("title")
		if title == "" {
			return nil, fmt.Errorf("title is required")
		}
		if len([]rune(title)) > 200 {
			return nil, fmt.Errorf("title is longer than 200 characters")
		}
		return []any{"projects/*", []any{nil, []any{title}}, []any{nil, 22}}, nil
	case "pGCYOe":
		media, err := needID("media_id")
		if err != nil {
			return nil, err
		}
		project, err := needID("project_id")
		if err != nil {
			return nil, err
		}
		switch op {
		case "trash":
			return []any{
				[]any{[]any{media, nil, nil, []any{nil, nil, 1}, project}},
				[]any{[]any{"metadata.archived"}},
			}, nil
		case "restore":
			return []any{
				[]any{[]any{media, "", nil, []any{}, project}},
				[]any{[]any{"metadata.archived", "collection_id"}},
			}, nil
		default:
			return nil, fmt.Errorf("pGCYOe needs op trash or restore")
		}
	}
	return nil, fmt.Errorf("rpc %s is not supported by this CLI", rpcid)
}
