// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package client

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
)

// ErrPrivateDestination is returned when a guarded client would connect to a
// loopback, private, link-local, shared (CGNAT) or unspecified address.
var ErrPrivateDestination = errors.New("refusing connection to an internal network address")

var sharedAddressSpace = netip.MustParsePrefix("100.64.0.0/10")

// IsInternalIP reports whether ip is an address an MCP caller must not be
// able to reach through this client.
func IsInternalIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsInterfaceLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast() {
		return true
	}
	if addr, ok := netip.AddrFromSlice(ip); ok && sharedAddressSpace.Contains(addr.Unmap()) {
		return true
	}
	return false
}

// CheckPublicHost resolves host and fails if it is, or resolves to, any
// internal address. It gives a clear early error; the dial guard installed by
// RefusePrivateDestinations is what actually enforces the rule at connect
// time, so DNS answers that change between this check and the dial are still
// caught.
func CheckPublicHost(ctx context.Context, host string) error {
	if ip := net.ParseIP(host); ip != nil {
		if IsInternalIP(ip) {
			return fmt.Errorf("%w: %s", ErrPrivateDestination, host)
		}
		return nil
	}
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return fmt.Errorf("resolving %s: %w", host, err)
	}
	for _, a := range addrs {
		if IsInternalIP(a.IP) {
			return fmt.Errorf("%w: %s resolves to %s", ErrPrivateDestination, host, a.IP)
		}
	}
	return nil
}

// RefusePrivateDestinations makes every new connection this client opens fail
// when the connected peer is an internal address. The check runs on the
// socket's real remote address after the dial, so it cannot be bypassed by
// DNS rebinding. It returns a function that restores the previous transport.
// It fails closed when the transport chain has no *http.Transport to guard.
func (c *Client) RefusePrivateDestinations() (restore func(), err error) {
	if c == nil || c.HTTPClient == nil {
		return func() {}, fmt.Errorf("private destination guard: no HTTP client")
	}
	prev := c.HTTPClient.Transport
	guarded, err := guardRoundTripper(prev)
	if err != nil {
		return func() {}, err
	}
	c.HTTPClient.Transport = guarded
	return func() { c.HTTPClient.Transport = prev }, nil
}

func guardRoundTripper(rt http.RoundTripper) (http.RoundTripper, error) {
	switch t := rt.(type) {
	case nil:
		return guardTransport(http.DefaultTransport.(*http.Transport)), nil
	case *http.Transport:
		return guardTransport(t), nil
	case *publicPacer:
		inner, err := guardRoundTripper(t.next)
		if err != nil {
			return nil, err
		}
		return &publicPacer{next: inner, lockPath: t.lockPath}, nil
	default:
		return nil, fmt.Errorf("private destination guard: unsupported transport %T", rt)
	}
}

func guardTransport(tr *http.Transport) *http.Transport {
	clone := tr.Clone()
	dial := clone.DialContext
	if dial == nil {
		d := &net.Dialer{}
		dial = d.DialContext
	}
	clone.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		conn, err := dial(ctx, network, addr)
		if err != nil {
			return nil, err
		}
		var ip net.IP
		switch ra := conn.RemoteAddr().(type) {
		case *net.TCPAddr:
			ip = ra.IP
		case *net.UDPAddr:
			ip = ra.IP
		}
		if IsInternalIP(ip) {
			_ = conn.Close()
			// Terminal: the client must not retry or back off on a refusal.
			return nil, TerminalError(fmt.Errorf("%w: %s", ErrPrivateDestination, conn.RemoteAddr()))
		}
		return conn, nil
	}
	// A proxy would make the proxy the connected peer and hide the target.
	clone.Proxy = nil
	return clone
}
