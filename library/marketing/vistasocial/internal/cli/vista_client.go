package cli

import (
	"net/url"

	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/client"
	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/vista"
)

func init() {
	registerClientHook(func(c *client.Client) error {
		if err := vista.ValidateAuthConfig(c.Config); err != nil {
			return err
		}
		if _, guarded := c.HTTPClient.Transport.(*vista.RequestGuard); guarded {
			return nil
		}
		u, err := url.Parse(c.BaseURL)
		if err != nil {
			return err
		}
		if !cliutil.IsVerifyEnv() && u.Scheme == "https" && u.Host == "api.vistasocial.com" && c.Config.AuthHeader() == "" {
			// Generated HTTP cache keys only know REST credentials. OAuth
			// reads use the explicitly scoped snapshot mirror instead.
			c.NoCache = true
			c.HTTPClient.Transport = &vista.Transport{Base: c.HTTPClient.Transport, ConfigPath: c.Config.Path}
		}
		// Apply the same request validation and harness write refusal to
		// both REST and OAuth, including clients constructed by MCP.
		c.HTTPClient.Transport = &vista.RequestGuard{Base: c.HTTPClient.Transport}
		return nil
	})
}
