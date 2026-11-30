// Copyright 2026 Cathryn Lavery and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/circle/internal/client"
	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/circle/internal/config"
	"github.com/spf13/cobra"
)

// circleAdminSwaggerURL is the public Circle Admin API V2 OpenAPI spec endpoint.
// No authentication is required; it is the same spec used to generate the CLI.
const circleAdminSwaggerURL = "https://api-headless.circle.so/api/admin/v2/swagger.yaml"

// newNovelSpecCmd returns the top-level `spec` command.
func newNovelSpecCmd(flags *rootFlags) *cobra.Command {
	return newNovelSpecCmdWithURL(flags, circleAdminSwaggerURL)
}

// newNovelSpecCmdWithURL builds the spec command targeting the given URL.
// Callers other than newNovelSpecCmd should only be test helpers that point at
// a local httptest.Server instead of the production endpoint.
func newNovelSpecCmdWithURL(flags *rootFlags, url string) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "spec",
		Short: "Fetch the Circle Admin API V2 OpenAPI specification (swagger.yaml)",
		Long: `Fetch the Circle Admin API V2 OpenAPI 3.0.1 specification from Circle's
official public endpoint:

  ` + circleAdminSwaggerURL + `

No authentication is required. The document describes all 115 paths and
175 operations of the Circle Admin API V2.

Output is the raw YAML document printed to stdout. Use --json to get a
structured envelope with the spec text as a field, suitable for agent
pipelines or further processing.

Use --deliver file:<path> to write the spec to a file instead of stdout.`,
		Example: strings.TrimLeft(`
  # Print the raw YAML spec to stdout
  circle-pp-cli spec

  # JSON envelope (spec text + source metadata)
  circle-pp-cli spec --json

  # Save to a file via the --deliver sink
  circle-pp-cli spec --deliver file:./circle-admin-v2.yaml

  # Agent-safe invocation (non-interactive, compact)
  circle-pp-cli spec --agent
`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "spec")
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()

			body, err := fetchAdminSwaggerYAMLFrom(ctx, flags, url)
			if err != nil {
				return err
			}

			if flags.asJSON {
				return printJSONFiltered(cmd.OutOrStdout(), map[string]any{
					"url":    url,
					"spec":   string(body),
					"source": "live",
				}, flags)
			}

			_, err = fmt.Fprint(cmd.OutOrStdout(), string(body))
			return err
		},
	}
	return cmd
}

// fetchAdminSwaggerYAML fetches the Circle Admin API V2 OpenAPI spec from the
// canonical production URL. No authentication is required.
func fetchAdminSwaggerYAML(ctx context.Context) ([]byte, error) {
	return fetchAdminSwaggerYAMLFrom(ctx, nil, circleAdminSwaggerURL)
}

// fetchAdminSwaggerYAMLFrom fetches an OpenAPI spec from the given URL.
// Tests redirect this to a local httptest.Server to avoid real network calls.
// flags supplies --timeout, --ca-cert, and --tls-server-name. The request stays
// unauthenticated: Circle API credentials are never attached.
func fetchAdminSwaggerYAMLFrom(ctx context.Context, flags *rootFlags, url string) ([]byte, error) {
	httpClient, err := specHTTPClient(flags)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("spec: build request: %w", err)
	}
	req.Header.Set("Accept", "application/yaml, application/x-yaml, text/yaml, */*")
	req.Header.Set("User-Agent", "circle-pp-cli")

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("spec: fetch %s: %w", url, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("spec: %s returned HTTP %d", url, resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("spec: read body: %w", err)
	}
	if len(body) == 0 {
		return nil, fmt.Errorf("spec: empty response from %s", url)
	}
	return body, nil
}

// specHTTPClient is the public-spec transport. It reuses the plain client so
// timeout and TLS trust match every other command, without API credentials.
func specHTTPClient(flags *rootFlags) (*http.Client, error) {
	var (
		timeout time.Duration
		cfg     *config.Config
	)
	if flags != nil {
		timeout = flags.timeout
		loaded, err := config.Load(flags.configPath)
		if err != nil {
			return nil, configErr(err)
		}
		flags.applyTLSFlags(loaded)
		cfg = loaded
	}
	httpClient, err := client.NewPlainHTTPClient(timeout, cfg)
	if err != nil {
		return nil, configErr(err)
	}
	return httpClient, nil
}
