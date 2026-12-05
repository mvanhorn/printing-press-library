package client

import (
	"fmt"
	"net/url"
	"strconv"
)

// redditFormBody form-encodes a map body for Reddit's write and moderation
// endpoints, which require application/x-www-form-urlencoded rather than JSON.
// It returns ok=false for any non-map body so the caller falls back to JSON.
func redditFormBody(body any) (encoded []byte, ok bool) {
	m, ok := body.(map[string]any)
	if !ok {
		return nil, false
	}
	form := url.Values{}
	for k, v := range m {
		form.Set(k, redditFormValue(v))
	}
	return []byte(form.Encode()), true
}

// redditFormValue renders a body value as a form field string. Bools become
// "true"/"false" and whole-number floats (JSON numbers decode as float64) drop
// the trailing ".0" so Reddit sees dir=1, not dir=1.0.
func redditFormValue(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case bool:
		if t {
			return "true"
		}
		return "false"
	case float64:
		if t == float64(int64(t)) {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'f', -1, 64)
	case int:
		return strconv.Itoa(t)
	case int64:
		return strconv.FormatInt(t, 10)
	case nil:
		return ""
	default:
		return fmt.Sprintf("%v", t)
	}
}
