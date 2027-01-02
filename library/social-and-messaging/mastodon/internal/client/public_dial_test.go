// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package client

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/mastodon/internal/config"
)

func newPublicDialClient(t *testing.T, base string) *Client {
	t.Helper()
	c := New(&config.Config{BaseURL: base}, 5*time.Second, 0)
	c.NoCache = true
	if err := c.RequirePublicDial(); err != nil {
		t.Fatalf("RequirePublicDial: %v", err)
	}
	return c
}

func TestRequirePublicDialRefusesHostnameResolvingPrivate(t *testing.T) {
	for _, ip := range []string{"10.0.0.5", "127.0.0.1", "169.254.169.254", "192.168.1.1", "::1"} {
		restoreResolve := swapDialResolve(func(context.Context, string) ([]net.IP, error) {
			return []net.IP{net.ParseIP(ip)}, nil
		})
		dialed := false
		restorePinned := swapDialPinned(func(context.Context, string, string) (net.Conn, error) {
			dialed = true
			return nil, errors.New("unexpected dial")
		})
		c := newPublicDialClient(t, "https://rebind.example")
		_, err := c.Get(context.Background(), "/api/v2/instance", nil)
		restorePinned()
		restoreResolve()
		if err == nil || !strings.Contains(err.Error(), "loopback, private") {
			t.Fatalf("%s: expected private-address refusal, got %v", ip, err)
		}
		if dialed {
			t.Fatalf("%s: dial happened for a blocked address", ip)
		}
	}
}

func TestRequirePublicDialPinsResolvedPublicIP(t *testing.T) {
	restoreResolve := swapDialResolve(func(context.Context, string) ([]net.IP, error) {
		return []net.IP{net.ParseIP("93.184.216.34")}, nil
	})
	defer restoreResolve()
	var got string
	restorePinned := swapDialPinned(func(_ context.Context, _ string, addr string) (net.Conn, error) {
		got = addr
		return nil, errors.New("stop after dial")
	})
	defer restorePinned()
	c := newPublicDialClient(t, "https://public.example")
	_, _ = c.Get(context.Background(), "/api/v2/instance", nil)
	if got != "93.184.216.34:443" {
		t.Fatalf("dialed %q, want the vetted IP", got)
	}
}
