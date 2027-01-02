// Copyright 2026 fellowship-dev and contributors. Licensed under Apache-2.0.
package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/facebook/internal/client"
	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/facebook/internal/cliutil"
)

type noTransport struct{ t *testing.T }

func (n noTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	n.t.Errorf("preview sent %s", req.URL.Path)
	return nil, client.TerminalError(errors.New("no transport in previews"))
}

func runProbe(t *testing.T, home string, args ...string) ([]byte, error) {
	t.Helper()
	t.Cleanup(func() { _, _ = cliutil.SetHomeOverride("") })
	root := RootCmd()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&bytes.Buffer{})
	root.SetArgs(append(args, "--home", home))
	err := root.Execute()
	return out.Bytes(), err
}

func leaves(cmd *cobra.Command, visit func(string, *cobra.Command)) {
	for _, child := range cmd.Commands() {
		visit(strings.TrimPrefix(child.CommandPath(), cmd.Root().Name()+" "), child)
		leaves(child, visit)
	}
}

func TestPreviewsReportTheirActionWithoutReading(t *testing.T) {
	saved := clientHooks
	clientHooks = append(append([]func(*client.Client) error{}, saved...), func(c *client.Client) error {
		c.HTTPClient.Transport = noTransport{t}
		return nil
	})
	t.Cleanup(func() { clientHooks = saved })

	cases := map[string][]string{
		"api":                {"api"},
		"which":              {"which"},
		"workflow status":    {"workflow", "status"},
		"profile show saved": {"profile", "show", "saved"},
		"profile use saved":  {"profile", "use", "saved"},
	}
	endpoints := 0
	leaves(RootCmd(), func(path string, cmd *cobra.Command) {
		if cmd.Annotations["pp:endpoint"] == "" {
			return
		}
		endpoints++
		args := strings.Fields(path)
		cmd.LocalNonPersistentFlags().VisitAll(func(f *pflag.Flag) {
			if f.Name == "expand" {
				args = append(args, "--expand")
			} else if f.Name != "help" {
				args = append(args, "--"+f.Name+"=wordpress")
			}
		})
		cases[path] = args
	})
	if endpoints == 0 {
		t.Fatal("no endpoint commands found")
	}
	for action, args := range cases {
		t.Run(action, func(t *testing.T) {
			home := t.TempDir()
			out, err := runProbe(t, home, append(args, "--json", "--dry-run")...)
			if err != nil {
				t.Fatal(err)
			}
			var got dryRunResult
			if err := json.Unmarshal(out, &got); err != nil {
				t.Fatalf("%v: %s", err, out)
			}
			if !got.DryRun || !got.Success || !strings.HasPrefix(got.Action, action) {
				t.Fatalf("unexpected preview %+v", got)
			}
			_ = filepath.WalkDir(home, func(path string, entry fs.DirEntry, err error) error {
				if err == nil && !entry.IsDir() {
					t.Errorf("preview wrote %s", path)
				}
				return nil
			})
		})
	}
	if _, err := runProbe(t, t.TempDir(), "api", "missing", "--json", "--dry-run"); err == nil {
		t.Fatal("a preview must still reject an unknown interface")
	}
}

func TestProfileReadsAreRealWithoutDryRun(t *testing.T) {
	home := t.TempDir()
	for _, verb := range []string{"show", "use"} {
		if _, err := runProbe(t, home, "profile", verb, "saved", "--json"); err == nil {
			t.Fatalf("profile %s accepted a missing profile", verb)
		}
	}
	if _, err := runProbe(t, home, "profile", "save", "saved", "--json", "--compact"); err != nil {
		t.Fatal(err)
	}
	for _, verb := range []string{"show", "use"} {
		out, err := runProbe(t, home, "profile", verb, "saved", "--json")
		var got Profile
		if err != nil || json.Unmarshal(out, &got) != nil || got.Name != "saved" || got.Values["compact"] != "true" {
			t.Fatalf("profile %s: %v %s", verb, err, out)
		}
	}
	if _, err := runProbe(t, home, "profile", "delete", "saved", "--json", "--yes=false", "--dry-run"); err != nil {
		t.Fatal(err)
	}
	if _, err := runProbe(t, home, "profile", "show", "saved", "--json"); err != nil {
		t.Fatal("a delete preview removed the profile", err)
	}
}

func TestProbeFixturesNeverConfirm(t *testing.T) {
	leaves(RootCmd(), func(path string, cmd *cobra.Command) {
		for _, token := range strings.Split(cmd.Annotations["pp:happy-args"], ";") {
			name, value, _ := strings.Cut(strings.TrimSpace(token), "=")
			switch name {
			case "--yes", "-y", "--confirm", "--force", "--execute", "--apply", "--send", "--launch":
				if value != "false" {
					t.Errorf("%s fixture confirms a write: %s", path, token)
				}
			}
		}
	})
}
