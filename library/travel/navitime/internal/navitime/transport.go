package navitime

import (
	"net/http"
	"time"
)

// NewHTTPClient supplies the verified Firefox transport without cookies/auth.
// Callers set their own redirect policy; the provider refuses redirects.
func NewHTTPClient(timeout time.Duration) (*http.Client, error) {
	std := newFirefoxHTTPClient(timeout, nil, false)
	std.Jar = nil
	return std, nil
}
