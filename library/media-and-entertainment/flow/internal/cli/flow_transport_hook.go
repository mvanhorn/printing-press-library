// Copyright 2026 github-actionsbot and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/client"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/flowrpc"
)

// Flow has no REST API: every generated endpoint posts named JSON inputs to
// the batchexecute path with its rpc id in the query string. This hook puts
// flowrpc.Transport under the generated client so those requests go out in
// Flow's real wire format (f.req + the app shell's `at` token) and come back
// as plain JSON. Requests to other hosts, dry runs and verify mocks are not
// touched: the transport only rewrites POSTs to flow.google.com.
func init() {
	registerClientHook(func(c *client.Client) error {
		if c == nil || c.HTTPClient == nil {
			return nil
		}
		if _, done := c.HTTPClient.Transport.(*flowrpc.Transport); done {
			return nil
		}
		t := flowrpc.NewTransport(c.HTTPClient.Transport)
		t.Jar = c.HTTPClient.Jar
		t.OnResult = recordFlowResult
		c.HTTPClient.Transport = t
		return nil
	})
}
