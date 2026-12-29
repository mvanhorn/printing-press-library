package cli

import (
	"net/http"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/food-and-dining/mealie/internal/client"
)

var listQueryParams = []string{"categories", "tags", "tools", "foods", "households", "types"}

type listQueryTransport struct {
	next http.RoundTripper
}

func (t listQueryTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if request.Method != http.MethodGet || !takesListQuery(request.URL.Path) {
		return t.next.RoundTrip(request)
	}
	query := request.URL.Query()
	changed := false
	for _, name := range listQueryParams {
		values, ok := query[name]
		if !ok {
			continue
		}
		split := make([]string, 0, len(values))
		for _, value := range values {
			for part := range strings.SplitSeq(value, ",") {
				if part = strings.TrimSpace(part); part != "" {
					split = append(split, part)
				}
			}
		}
		if len(split) != len(values) {
			query[name] = split
			changed = true
		}
	}
	if !changed {
		return t.next.RoundTrip(request)
	}
	rewritten := request.Clone(request.Context())
	rewritten.URL.RawQuery = query.Encode()
	return t.next.RoundTrip(rewritten)
}

func takesListQuery(path string) bool {
	return strings.HasSuffix(path, "/recipes") ||
		strings.HasSuffix(path, "/recipes/suggestions") ||
		strings.Contains(path, "/households/mealplans/ical/")
}

type commaList struct {
	target *string
}

func listFlag(target *string) commaList {
	return commaList{target: target}
}

func (l commaList) String() string {
	if l.target == nil {
		return ""
	}
	return *l.target
}

func (l commaList) Set(value string) error {
	if *l.target == "" {
		*l.target = value
		return nil
	}
	*l.target += "," + value
	return nil
}

func (l commaList) Type() string {
	return "string"
}

func init() {
	registerClientHook(func(apiClient *client.Client) error {
		next := apiClient.HTTPClient.Transport
		if next == nil {
			next = http.DefaultTransport
		}
		apiClient.HTTPClient.Transport = listQueryTransport{next: next}
		return nil
	})
}
