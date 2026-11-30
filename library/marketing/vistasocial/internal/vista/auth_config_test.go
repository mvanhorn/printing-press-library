package vista

import (
	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/config"
	"testing"
)

func TestAuthHeadersCannotChangeSelectedAccount(t *testing.T) {
	for _, tc := range []struct {
		name, key, header, value string
		wantErr                  bool
	}{
		{"REST override", "syntheticA", "X-API-Key", "syntheticB", true},
		{"OAuth bypass", "", "x-api-key", "syntheticB", true},
		{"same REST key", "syntheticA", "x-api-key", "syntheticA", false},
		{"authz override", "", "Authorization", "syntheticBearer", true},
		{"cookie override", "", "Cookie", "syntheticCookie", true},
		{"ordinary header", "syntheticA", "Accept", "application/json", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &config.Config{AuthHeaderVal: tc.key, Headers: map[string]string{tc.header: tc.value}}
			err := ValidateAuthConfig(cfg)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err=%v wantErr=%v", err, tc.wantErr)
			}
		})
	}
}
