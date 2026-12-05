// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package client

import (
	"context"
	"fmt"
	"net"
	"net/http"
)

// RequirePublicDial makes every connection this client opens, including to
// its own base URL host, resolve the hostname first and refuse loopback,
// private, link-local and unspecified addresses. The vetted IP is the one
// dialed, so a second DNS answer (rebinding) cannot move the connection, and
// redirects go through the same dialer. Use it for hosts that come from
// untrusted input (status URLs, --instance values), not for the operator's
// configured base URL.
func (c *Client) RequirePublicDial() error {
	if c == nil || c.HTTPClient == nil {
		return fmt.Errorf("client has no HTTP transport")
	}
	tr, ok := c.HTTPClient.Transport.(*http.Transport)
	if !ok {
		return fmt.Errorf("cannot enforce public-address dialing on transport %T", c.HTTPClient.Transport)
	}
	tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		return guardedDial(ctx, network, addr, "", nil)
	}
	return nil
}
