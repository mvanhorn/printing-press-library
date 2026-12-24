// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package client

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/maps/nominatim/internal/config"
)

func TestIsInternalIP(t *testing.T) {
	internal := []string{"127.0.0.1", "::1", "10.1.2.3", "172.16.0.1", "192.168.1.1", "169.254.169.254", "fe80::1", "0.0.0.0", "100.64.0.1", "::ffff:127.0.0.1", "fd00::1"}
	for _, s := range internal {
		if !IsInternalIP(net.ParseIP(s)) {
			t.Errorf("%s should be internal", s)
		}
	}
	for _, s := range []string{"8.8.8.8", "2001:4860:4860::8888", "130.117.76.9"} {
		if IsInternalIP(net.ParseIP(s)) {
			t.Errorf("%s should be public", s)
		}
	}
}

func TestCheckPublicHostRefusesInternal(t *testing.T) {
	for _, h := range []string{"127.0.0.1", "localhost", "169.254.169.254", "::1"} {
		if err := CheckPublicHost(context.Background(), h); !errors.Is(err, ErrPrivateDestination) {
			t.Errorf("%s: err = %v, want ErrPrivateDestination", h, err)
		}
	}
}

// The guard works on a client built by New (the real transport chain,
// including the public-server pacer hook shape) and is undone by restore.
func TestRefusePrivateDestinationsDialGuard(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`[]`))
	}))
	defer srv.Close()

	c := New(&config.Config{BaseURL: srv.URL}, 5*time.Second, 0)
	c.HTTPClient.Transport = NewPublicPacer(c.HTTPClient.Transport, t.TempDir())
	c.NoCache = true

	restore, err := c.RefusePrivateDestinations()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Get(context.Background(), "/search", map[string]string{"q": "x"}); !errors.Is(err, ErrPrivateDestination) {
		t.Fatalf("guarded request to loopback: err = %v, want ErrPrivateDestination", err)
	}
	restore()
	if _, err := c.Get(context.Background(), "/search", map[string]string{"q": "y"}); err != nil {
		t.Fatalf("after restore: %v", err)
	}
}
