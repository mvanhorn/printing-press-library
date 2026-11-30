package cli

import (
	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/client"
	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/config"
	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/vista"
	"testing"
	"time"
)

func TestVistaOAuthDisablesUnscopedHTTPCache(t *testing.T) {
	for _, tc := range []struct {
		name, base, key string
		want            bool
	}{{"oauth", "https://api.vistasocial.com", "", true}, {"rest", "https://api.vistasocial.com", "test-rest-key", false}, {"mock", "http://127.0.0.1:19841", "", false}} {
		t.Run(tc.name, func(t *testing.T) {
			c := client.New(&config.Config{BaseURL: tc.base, AuthHeaderVal: tc.key}, time.Second, 1)
			if err := ApplyClientHooks(c); err != nil {
				t.Fatal(err)
			}
			if c.NoCache != tc.want {
				t.Fatalf("NoCache=%v want%v", c.NoCache, tc.want)
			}
			guard, ok := c.HTTPClient.Transport.(*vista.RequestGuard)
			if !ok {
				t.Fatal("client is missing the shared request guard")
			}
			_, adapted := guard.Base.(*vista.Transport)
			if adapted != tc.want {
				t.Fatalf("adapted=%v want%v", adapted, tc.want)
			}
		})
	}
}
