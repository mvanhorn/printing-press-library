package vista

import (
	"fmt"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/config"
)

// ValidateAuthConfig keeps the account selected for cache scoping identical
// to the account sent over the wire. Custom auth-header overrides are refused.
func ValidateAuthConfig(cfg *config.Config) error {
	for name, value := range cfg.Headers {
		switch strings.ToLower(strings.TrimSpace(name)) {
		case "x-api-key":
			if value != cfg.AuthHeader() {
				return fmt.Errorf("config headers must not override x-api-key; use VISTA_SOCIAL_API_KEY or auth set-token for the active account")
			}
		case "authorization", "cookie":
			return fmt.Errorf("config headers must not override %s; use official OAuth login or the canonical REST API-key setting", name)
		}
	}
	return nil
}
