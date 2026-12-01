package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/spf13/cobra"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/vista"
)

func TestVistaOAuthLoginDryRunAndHarnessNeverOpenBrowser(t *testing.T) {
	for _, harness := range []string{"PRINTING_PRESS_VERIFY", "PRINTING_PRESS_DOGFOOD"} {
		t.Run(harness, func(t *testing.T) {
			t.Setenv(harness, "1")
			flags := &rootFlags{asJSON: true}
			cmd := newVistaLoginCmd(flags)
			var out bytes.Buffer
			cmd.SetOut(&out)
			if err := cmd.Flags().Parse([]string{"--launch"}); err != nil {
				t.Fatal(err)
			}
			if err := cmd.RunE(cmd, nil); err != nil {
				t.Fatal(err)
			}
			var d map[string]any
			if err := json.Unmarshal(out.Bytes(), &d); err != nil {
				t.Fatalf("unclean JSON:%s", out.String())
			}
			if d["refused"] != true {
				t.Fatal("harness did not refuse OAuth login")
			}
		})
	}
	flags := &rootFlags{asJSON: true, dryRun: true}
	cmd := newVistaLoginCmd(flags)
	var out bytes.Buffer
	cmd.SetOut(&out)
	if err := cmd.RunE(cmd, nil); err != nil {
		t.Fatal(err)
	}
	var d map[string]any
	_ = json.Unmarshal(out.Bytes(), &d)
	if d["dry_run"] != true {
		t.Fatal("dry-run not structured")
	}
}

func TestVistaOAuthStatusNeverPrintsTokens(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.toml")
	if err := vista.SaveCredentials(p, &vista.Credentials{AccessToken: "SECRET-ACCESS", RefreshToken: "SECRET-REFRESH", ClientID: "public", TokenEndpoint: vista.TokenURL, Expiry: time.Now().Add(time.Hour), Scope: "read"}); err != nil {
		t.Fatal(err)
	}
	flags := &rootFlags{asJSON: true, configPath: p}
	cmd := newVistaStatusCmd(flags)
	var out bytes.Buffer
	cmd.SetOut(&out)
	if err := cmd.RunE(cmd, nil); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "SECRET-") {
		t.Fatal("status exposed token")
	}
	var d map[string]any
	if err := json.Unmarshal(out.Bytes(), &d); err != nil {
		t.Fatal(err)
	}
	if d["authenticated"] != true || d["refresh_token_present"] != true || d["verified"] != false {
		t.Fatalf("status metadata incorrect:%s", out.String())
	}
}

func TestVistaOAuthLoginRejectsContradictoryBrowserFlags(t *testing.T) {
	t.Setenv("PRINTING_PRESS_VERIFY", "")
	t.Setenv("PRINTING_PRESS_DOGFOOD", "")
	flags := &rootFlags{asJSON: true}
	cmd := newVistaLoginCmd(flags)
	if err := cmd.Flags().Parse([]string{"--launch", "--no-open"}); err != nil {
		t.Fatal(err)
	}
	err := cmd.RunE(cmd, nil)
	if err == nil || ExitCode(err) != 2 {
		t.Fatalf("expected usageerror2,got%v", err)
	}
}

func TestVistaOAuthDoctorPreservesDiagnosticsAndDoesNotRequireRESTKey(t *testing.T) {
	t.Setenv("PRINTING_PRESS_VERIFY", "1")
	t.Setenv("VISTASOCIAL_BASE_URL", "https://api.example.com")
	t.Setenv("VISTA_SOCIAL_API_KEY", "")
	p := filepath.Join(t.TempDir(), "config.toml")
	if err := vista.SaveCredentials(p, &vista.Credentials{AccessToken: "SECRET-ACCESS", ClientID: "public", TokenEndpoint: vista.TokenURL}); err != nil {
		t.Fatal(err)
	}
	flags := &rootFlags{asJSON: true, configPath: p}
	root := &cobra.Command{Use: "vistasocial-pp-cli"}
	doctor := newDoctorCmd(flags)
	root.AddCommand(doctor)
	bindVistaAuthMetadata(root, flags)
	var out bytes.Buffer
	doctor.SetOut(&out)
	if err := doctor.RunE(doctor, nil); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "SECRET-") || strings.Contains(out.String(), "missing required: VISTA_SOCIAL_API_KEY") {
		t.Fatalf("misleading/unsafe doctor output:%s", out.String())
	}
	var d map[string]any
	if err := json.Unmarshal(out.Bytes(), &d); err != nil {
		t.Fatal(err)
	}
	if d["auth_mode"] != "oauth_mcp" || d["verified"] != false || d["credentials"] != "present, not verified" {
		t.Fatalf("incorrect OAuth presence:%s", out.String())
	}
	if d["api"] != "not configured (base_url is a placeholder)" || d["paths"] == nil || d["version"] == nil {
		t.Fatalf("other diagnostics lost:%s", out.String())
	}
}

func TestVistaOAuthAgentContextKeepsTreeAndMakesRESTOptional(t *testing.T) {
	t.Setenv("VISTA_SOCIAL_API_KEY", "")
	flags := &rootFlags{asJSON: true, configPath: filepath.Join(t.TempDir(), "config.toml")}
	root := &cobra.Command{Use: "vistasocial-pp-cli"}
	cmd := newAgentContextCmd(root)
	root.AddCommand(cmd, &cobra.Command{Use: "observable", Run: func(*cobra.Command, []string) {}})
	bindVistaAuthMetadata(root, flags)
	var out bytes.Buffer
	cmd.SetOut(&out)
	if err := cmd.RunE(cmd, nil); err != nil {
		t.Fatal(err)
	}
	var d map[string]any
	if err := json.Unmarshal(out.Bytes(), &d); err != nil {
		t.Fatal(err)
	}
	auth := d["auth"].(map[string]any)
	if auth["primary"] != "oauth_mcp" || auth["mode"] != "oauth_mcp_or_api_key" || auth["verified"] != false {
		t.Fatalf("wrong auth metadata:%s", out.String())
	}
	vars := auth["env_vars"].([]any)
	if vars[0].(map[string]any)["required"] != false {
		t.Fatal("REST key still required")
	}
	if !strings.Contains(out.String(), `"name":"observable"`) {
		t.Fatal("runtime command tree was lost")
	}
}

func TestVistaLoginNetworkTimeoutDoesNotBoundBrowserWait(t *testing.T) {
	t.Setenv("PRINTING_PRESS_VERIFY", "")
	t.Setenv("PRINTING_PRESS_DOGFOOD", "")
	for _, tc := range []struct {
		name    string
		timeout time.Duration
		want    time.Duration
	}{{"default", 60 * time.Second, 25 * time.Second}, {"short", time.Millisecond, time.Millisecond}} {
		t.Run(tc.name, func(t *testing.T) {
			flags := &rootFlags{configPath: filepath.Join(t.TempDir(), "config.toml"), timeout: tc.timeout}
			called := false
			cmd := newVistaLoginCmdWithRunner(flags, func(ctx context.Context, opts vista.LoginOptions) (*vista.Credentials, error) {
				called = true
				if opts.TokenTimeout != tc.want || opts.CallbackTimeout != 5*time.Minute {
					t.Fatalf("network/callback budgets = %s/%s", opts.TokenTimeout, opts.CallbackTimeout)
				}
				if _, bounded := ctx.Deadline(); bounded {
					t.Fatal("browser consent was incorrectly bounded by the network timeout")
				}
				return nil, context.DeadlineExceeded
			})
			cmd.SetErr(&bytes.Buffer{})
			cmd.SetContext(context.Background())
			if err := cmd.RunE(cmd, nil); !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("expected injected network timeout: %v", err)
			}
			if !called {
				t.Fatal("login runner not called")
			}
		})
	}
}

func TestVistaLoginOneMillisecondTimeoutCancelsStalledRegistration(t *testing.T) {
	t.Setenv("PRINTING_PRESS_VERIFY", "")
	t.Setenv("PRINTING_PRESS_DOGFOOD", "")
	stop := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-stop:
		}
	}))
	defer func() {
		close(stop)
		srv.CloseClientConnections()
		srv.Close()
	}()
	flags := &rootFlags{configPath: filepath.Join(t.TempDir(), "config.toml"), timeout: time.Millisecond}
	cmd := newVistaLoginCmdWithRunner(flags, func(ctx context.Context, opts vista.LoginOptions) (*vista.Credentials, error) {
		opts.RegistrationEndpoint = srv.URL
		return vista.Login(ctx, opts)
	})
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetContext(context.Background())
	started := time.Now()
	err := cmd.RunE(cmd, nil)
	if err == nil || !strings.Contains(err.Error(), "deadline exceeded") {
		t.Fatalf("stalled mock registration ignored --timeout: %v", err)
	}
	if time.Since(started) > time.Second {
		t.Fatal("short network timeout waited for the consent timeout")
	}
}
