package cli

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

func validateNotebookSourceBody(value any) error {
	body, _ := value.(map[string]any)
	web, hasWeb := readNotebookBodyField(body, "webContent", "web_content")
	inline, hasInline := readNotebookBodyField(body, "textContent", "text_content")
	if hasWeb == hasInline {
		return usageErr(fmt.Errorf("set exactly one of --web-content-url and --text-content-content (or webContent and textContent in JSON)"))
	}
	name, _ := readNotebookBodyField(body, "displayName", "display_name")
	if title, ok := name.(string); ok && utf8.RuneCountInString(title) > 500 {
		return usageErr(fmt.Errorf("source display name must contain at most 500 characters"))
	}
	if hasWeb {
		object, _ := web.(map[string]any)
		u, _ := object["url"].(string)
		if !isNotebookWebURL(u) {
			return usageErr(fmt.Errorf("--web-content-url must be an HTTP or HTTPS URL without credentials"))
		}
		return nil
	}
	object, _ := inline.(map[string]any)
	content, _ := object["content"].(string)
	if strings.TrimSpace(content) == "" || len(content) > 1000000 {
		return usageErr(fmt.Errorf("inline text must be non-empty and at most 1,000,000 bytes"))
	}
	media, exists := readNotebookBodyField(body, "mimeType", "mime_type")
	if exists && media != "" && media != "text/plain" && media != "text/markdown" {
		return usageErr(fmt.Errorf("inline text supports --mime-type text/plain or text/markdown"))
	}
	return nil
}

func readNotebookBodyField(body map[string]any, camel, snake string) (any, bool) {
	value, exists := body[camel]
	if exists {
		return value, true
	}
	value, exists = body[snake]
	return value, exists
}
