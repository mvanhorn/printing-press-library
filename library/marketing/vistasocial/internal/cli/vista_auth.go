// pp:data-source live
package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/config"
	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/vista"
	"github.com/spf13/cobra"
)

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		auth, _, err := root.Find([]string{"auth"})
		if err != nil {
			return
		}
		var oldStatus, oldLogout *cobra.Command
		for _, c := range auth.Commands() {
			switch c.Name() {
			case "setup":
				auth.RemoveCommand(c)
			case "status":
				oldStatus = c
			case "logout":
				oldLogout = c
			case "login":
				auth.RemoveCommand(c)
			}
		}
		if oldStatus != nil {
			auth.RemoveCommand(oldStatus)
		}
		if oldLogout != nil {
			auth.RemoveCommand(oldLogout)
		}
		auth.AddCommand(newVistaLoginCmd(flags), newVistaSetupCmd(flags), newVistaStatusCmd(flags), newVistaLogoutCmd(flags, oldLogout))
		bindVistaAuthMetadata(root, flags)
	})
}

func bindVistaAuthMetadata(root *cobra.Command, flags *rootFlags) {
	if contextCmd, _, err := root.Find([]string{"agent-context"}); err == nil && contextCmd.Name() == "agent-context" {
		contextCmd.RunE = func(cmd *cobra.Command, args []string) error {
			ctx := buildAgentContext(root)
			ctx.Auth.Mode = "oauth_mcp_or_api_key"
			for i := range ctx.Auth.EnvVars {
				ctx.Auth.EnvVars[i].Required = false
				ctx.Auth.EnvVars[i].Description = "Optional REST API key; official OAuth MCP uses auth login instead."
			}
			b, err := json.Marshal(ctx)
			if err != nil {
				return err
			}
			var out map[string]any
			if err := json.Unmarshal(b, &out); err != nil {
				return err
			}
			auth := out["auth"].(map[string]any)
			auth["primary"] = "oauth_mcp"
			auth["setup_command"] = "vistasocial-pp-cli auth login"
			auth["rest_api_key_optional"] = true
			auth["verified"] = false
			c, loadErr := vista.LoadCredentials(flags.configPath)
			auth["oauth_configured"] = loadErr == nil
			if c != nil {
				auth["expires_at"] = c.Expiry
				auth["refresh_token_present"] = c.RefreshToken != ""
			}
			enc := json.NewEncoder(cmd.OutOrStdout())
			if pretty, _ := cmd.Flags().GetBool("pretty"); pretty {
				enc.SetIndent("", "  ")
			}
			return enc.Encode(out)
		}
	}
	if doctor, _, err := root.Find([]string{"doctor"}); err == nil && doctor.Name() == "doctor" {
		original := doctor.RunE
		doctor.RunE = func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return original(cmd, args)
			}
			cfg, err := config.Load(flags.configPath)
			if err != nil || cfg.AuthHeader() != "" {
				return original(cmd, args)
			}
			creds, loadErr := vista.LoadCredentials(flags.configPath)
			if loadErr != nil {
				return original(cmd, args)
			}
			var captured bytes.Buffer
			writer := cmd.OutOrStdout()
			wasJSON, wasAgent, wasCompact, wasCSV, wasPlain, wasQuiet, wasSelect := flags.asJSON, flags.agent, flags.compact, flags.csv, flags.plain, flags.quiet, flags.selectFields
			cmd.SetOut(&captured)
			flags.asJSON = true
			flags.agent, flags.compact, flags.csv, flags.plain, flags.quiet, flags.selectFields = false, false, false, false, false, ""
			originalErr := original(cmd, args)
			flags.asJSON, flags.agent, flags.compact, flags.csv, flags.plain, flags.quiet, flags.selectFields = wasJSON, wasAgent, wasCompact, wasCSV, wasPlain, wasQuiet, wasSelect
			cmd.SetOut(writer)
			var report map[string]any
			if err := json.Unmarshal(captured.Bytes(), &report); err != nil {
				_, _ = writer.Write(captured.Bytes())
				return originalErr
			}
			report["auth"] = "configured OAuth MCP"
			report["auth_source"] = "private OAuth credentials"
			report["auth_mode"] = "oauth_mcp"
			report["env_vars"] = "OK OAuth configured; REST API key optional"
			report["auth_hint"] = "Reconnect with vistasocial-pp-cli auth login"
			delete(report, "auth_key_url")
			report["verified"] = false
			report["expires_at"] = creds.Expiry
			report["refresh_token_present"] = creds.RefreshToken != ""
			p, _ := vista.CredentialPath(flags.configPath)
			report["credentials_location"] = p
			report["credentials"] = "present, not verified"
			if !cliutil.IsAnyHarness() {
				ctx, cancel := boundCtx(cmd.Context(), flags)
				defer cancel()
				runtime, err := vista.NewRuntime(flags.configPath)
				if err == nil {
					_, err = runtime.Call(ctx, "whoami", map[string]any{})
				}
				if err != nil {
					report["credentials"] = "ERROR OAuth verification failed: " + err.Error()
				} else {
					report["credentials"] = "verified by MCP whoami"
					report["verified"] = true
				}
			}
			if err := flags.printJSON(cmd, report); err != nil {
				return err
			}
			failOn, _ := cmd.Flags().GetString("fail-on")
			return doctorExitForFailOn(failOn, report)
		}
	}
}

func newVistaSetupCmd(flags *rootFlags) *cobra.Command {
	var launch bool
	cmd := &cobra.Command{Use: "setup", Short: "Explain OAuth MCP sign-in and optional REST API-key setup", Example: "  vistasocial-pp-cli auth setup --json\n  vistasocial-pp-cli auth login", RunE: func(cmd *cobra.Command, args []string) error {
		if dryRunOK(flags) {
			return writeDryRun(cmd.OutOrStdout(), flags, "show authentication setup")
		}
		if launch && cliutil.IsAnyHarness() {
			return writeHarnessRefusal(cmd.OutOrStdout(), flags, "launch authentication settings")
		}
		if launch {
			if err := openSetupURL("https://vistasocial.com/settings/preferences/integrations"); err != nil {
				return err
			}
		}
		return flags.printJSON(cmd, map[string]any{"primary": "official_oauth_mcp", "next_action": "vistasocial-pp-cli auth login", "mcp_url": vista.MCPURL, "rest_api_key": "Optional: VISTA_SOCIAL_API_KEY requires API access on the workspace plan.", "credentials": "Stored privately next to the normal config; tokens are never included in status output."})
	}}
	cmd.Flags().BoolVar(&launch, "launch", false, "Open Vista Social integration settings in your default browser")
	return cmd
}

func newVistaLoginCmd(flags *rootFlags) *cobra.Command {
	return newVistaLoginCmdWithRunner(flags, vista.Login)
}

func newVistaLoginCmdWithRunner(flags *rootFlags, login func(context.Context, vista.LoginOptions) (*vista.Credentials, error)) *cobra.Command {
	var launch, noOpen bool
	var clientID, redirect, scope string
	var wait string
	cmd := &cobra.Command{Use: "login", Short: "Authorize the official Vista Social MCP with OAuth PKCE", Long: "Sign in through Vista Social's official OAuth provider. The browser is never opened unless --launch is supplied. An authorize_url event is emitted on stderr, including under --json --no-open; open that URL and approve it in the browser. The final success envelope on stdout contains no tokens. Credentials are saved privately next to the normal config file.", Example: "  vistasocial-pp-cli auth login\n  vistasocial-pp-cli auth login --no-open --json\n  vistasocial-pp-cli auth login --launch", Annotations: map[string]string{"mcp:hidden": "true", "pp:data-source": "live"}, RunE: func(cmd *cobra.Command, args []string) error {
		if dryRunOK(flags) {
			return writeDryRun(cmd.OutOrStdout(), flags, "OAuth login")
		}
		if cliutil.IsAnyHarness() {
			return writeHarnessRefusal(cmd.OutOrStdout(), flags, "OAuth login")
		}
		if launch && noOpen {
			return usageErr(fmt.Errorf("--launch and --no-open cannot be combined"))
		}
		d, err := cliutil.ParseDurationLoose(wait)
		if err != nil || d <= 0 {
			return usageErr(fmt.Errorf("--callback-timeout must be a positive duration"))
		}
		networkTimeout := 25 * time.Second
		if flags.timeout > 0 && flags.timeout < networkTimeout {
			networkTimeout = flags.timeout
		}
		opts := vista.LoginOptions{ConfigPath: flags.configPath, ClientID: clientID, RedirectURI: redirect, Scope: scope, CallbackTimeout: d, TokenTimeout: networkTimeout, Notify: func(n vista.LoginNotice) error {
			return json.NewEncoder(cmd.ErrOrStderr()).Encode(map[string]any{"event": "oauth_authorization_required", "authorize_url": n.AuthorizeURL, "state_id": n.StateID, "expires_at": n.ExpiresAt})
		}}
		if launch {
			opts.Launch = openSetupURL
		}
		creds, err := login(cmd.Context(), opts)
		if err != nil {
			return authErr(err)
		}
		p, err := vista.CredentialPath(flags.configPath)
		if err != nil {
			return configErr(err)
		}
		return flags.printJSON(cmd, map[string]any{"authenticated": true, "auth_mode": "oauth_mcp", "credentials_path": p, "expires_at": creds.Expiry, "refresh_token_present": creds.RefreshToken != "", "scope": creds.Scope})
	}}
	cmd.Flags().BoolVar(&launch, "launch", false, "Open the official authorization page in your default browser")
	cmd.Flags().BoolVar(&noOpen, "no-open", false, "Print the authorization URL event without opening a browser")
	cmd.Flags().StringVar(&clientID, "client-id", "", "Use an existing public OAuth client; otherwise register one dynamically")
	cmd.Flags().StringVar(&redirect, "redirect-uri", vista.DefaultRedirectURI, "Registered loopback URL including its port and callback path")
	cmd.Flags().StringVar(&scope, "scope", "", "OAuth scopes documented for the registered public client")
	cmd.Flags().StringVar(&wait, "callback-timeout", "5m", "Maximum wait for browser authorization before token exchange")
	return cmd
}

func newVistaStatusCmd(flags *rootFlags) *cobra.Command {
	return &cobra.Command{Use: "status", Short: "Inspect OAuth MCP and optional REST credentials without revealing tokens", Example: "  vistasocial-pp-cli auth status --agent", Annotations: map[string]string{"mcp:read-only": "true"}, RunE: func(cmd *cobra.Command, args []string) error {
		if dryRunOK(flags) {
			return writeDryRun(cmd.OutOrStdout(), flags, "inspect OAuth authentication")
		}
		cfg, err := config.Load(flags.configPath)
		if err != nil {
			return configErr(err)
		}
		c, oauthErr := vista.LoadCredentials(flags.configPath)
		out := map[string]any{"authenticated": false, "verified": false, "rest_api_key_present": cfg.AuthHeader() != "", "oauth_present": oauthErr == nil}
		if c != nil {
			out["authenticated"] = true
			out["auth_mode"] = "oauth_mcp"
			out["expires_at"] = c.Expiry
			out["expired"] = !c.Expiry.IsZero() && time.Now().After(c.Expiry)
			out["refresh_token_present"] = c.RefreshToken != ""
			out["scope"] = c.Scope
		}
		if cfg.AuthHeader() != "" {
			out["authenticated"] = true
			out["auth_mode"] = "rest_api_key"
		}
		if out["authenticated"] == false {
			out["next_action"] = "vistasocial-pp-cli auth login"
		}
		if err := flags.printJSON(cmd, out); err != nil {
			return err
		}
		if out["authenticated"] == false {
			return authErr(oauthErr)
		}
		return nil
	}}
}

func newVistaLogoutCmd(flags *rootFlags, old *cobra.Command) *cobra.Command {
	return &cobra.Command{Use: "logout", Short: "Remove saved local OAuth and REST credentials", Long: "Remove this CLI's locally saved credentials. This does not revoke the provider grant; revoke it in Vista Social Settings > Security if needed.", Example: "  vistasocial-pp-cli auth logout --json", Annotations: map[string]string{"mcp:hidden": "true"}, RunE: func(cmd *cobra.Command, args []string) error {
		if dryRunOK(flags) {
			return writeDryRun(cmd.OutOrStdout(), flags, "remove local credentials")
		}
		if cliutil.IsAnyHarness() {
			return writeHarnessRefusal(cmd.OutOrStdout(), flags, "remove local credentials")
		}
		if err := vista.ClearCredentials(flags.configPath); err != nil {
			return configErr(err)
		}
		if old != nil && old.RunE != nil {
			return old.RunE(cmd, args)
		}
		return flags.printJSON(cmd, map[string]any{"logged_out": true, "provider_revoked": false})
	}}
}
