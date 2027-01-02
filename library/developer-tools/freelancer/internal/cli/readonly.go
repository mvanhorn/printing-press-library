// Copyright 2026 fellowship-dev and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written. Preserved across reprints.

package cli

import (
	"errors"
	"net/http"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/freelancer/internal/client"
)

// errReadOnly is returned for any API request that is not a GET or HEAD.
var errReadOnly = errors.New("freelancer-pp-cli is read only: it sends GET and HEAD requests to the API and nothing else")

// readOnlyTransport refuses every request that could change something on the
// API side before a connection is opened. It wraps the transport of every
// API client the CLI and the MCP server build, so no command, generated or
// hand-written, can send a POST, PUT, PATCH or DELETE to Freelancer.
type readOnlyTransport struct {
	next http.RoundTripper
}

func (t readOnlyTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Method != http.MethodGet && req.Method != http.MethodHead {
		return nil, client.TerminalError(errReadOnly)
	}
	next := t.next
	if next == nil {
		next = http.DefaultTransport
	}
	return next.RoundTrip(req)
}

func enforceReadOnly(c *client.Client) error {
	if c == nil || c.HTTPClient == nil {
		return errors.New("read-only guard: client has no HTTP client")
	}
	c.HTTPClient.Transport = readOnlyTransport{next: c.HTTPClient.Transport}
	return nil
}

func init() {
	registerClientHook(enforceReadOnly)
}
