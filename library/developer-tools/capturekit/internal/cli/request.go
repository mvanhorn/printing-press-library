// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live
// pp:client-call

package cli

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/capturekit/internal/client"
)

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		addNovelCommandIfAbsent(root, newRequestCmd(flags))
	})
}

// parseParamFlags turns ["url=https://x.dev", "format=pdf"] into a map.
func parseParamFlags(in []string) (map[string]string, error) {
	out := map[string]string{}
	for _, kv := range in {
		k, v, ok := strings.Cut(kv, "=")
		k = strings.TrimSpace(k)
		if !ok || k == "" {
			return nil, usageErr(fmt.Errorf("invalid --param %q: use name=value", kv))
		}
		out[k] = v
	}
	return out, nil
}

// readBodyFlag reads --body as inline JSON or @file.
func readBodyFlag(v string) (any, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil, nil
	}
	raw := []byte(v)
	if strings.HasPrefix(v, "@") {
		b, err := os.ReadFile(strings.TrimPrefix(v, "@"))
		if err != nil {
			return nil, usageErr(fmt.Errorf("reading --body file: %w", err))
		}
		raw = b
	}
	var body any
	if err := json.Unmarshal(raw, &body); err != nil {
		return nil, usageErr(fmt.Errorf("--body is not valid JSON: %v", err))
	}
	return body, nil
}

func newRequestCmd(flags *rootFlags) *cobra.Command {
	var flagMethod, flagBody, flagOutput string
	var flagParams []string

	cmd := &cobra.Command{
		Use:   "request <path>",
		Short: "Call any CaptureKit API path with GET or POST, binary-safe",
		Long: `Call any CaptureKit API path, including the POST variants of capture,
content, analyze and website crawler and paths newer than this CLI. Query
parameters come from --param name=value; a POST body from --body (inline
JSON or @file). Images and PDFs go to --output, or to stdout when it is not
a terminal. Billable calls are logged in the local ledger like typed ones.

Use the typed commands (capture, content, analyze, website, usage, stats)
when they cover the call: they validate flags and document every parameter.`,
		Example: strings.Trim(`
  capturekit-pp-cli request /v1/usage
  capturekit-pp-cli request /v1/content --param url=https://capturekit.dev --param include_markdown=true --json
  capturekit-pp-cli request /v1/capture --method POST --body '{"url":"https://capturekit.dev","format":"pdf"}' --output capturekit.pdf`, "\n"),
		Annotations: map[string]string{
			"pp:data-source": "live",
			"pp:happy-args":  "path=/v1/usage",
			"mcp:read-flags": "body",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "request")
			}
			if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("request takes exactly one API path, such as /v1/usage"))
			}
			path := strings.TrimSpace(args[0])
			if strings.Contains(path, "://") {
				return usageErr(fmt.Errorf("request takes an API path such as /v1/usage, not a full URL"))
			}
			if !strings.HasPrefix(path, "/") {
				path = "/" + path
			}
			method := strings.ToUpper(firstNonEmpty(flagMethod, http.MethodGet))
			if method != http.MethodGet && method != http.MethodPost {
				return usageErr(fmt.Errorf("--method must be GET or POST"))
			}
			params, err := parseParamFlags(flagParams)
			if err != nil {
				return err
			}
			body, err := readBodyFlag(flagBody)
			if err != nil {
				return err
			}
			if body != nil && method != http.MethodPost {
				return usageErr(fmt.Errorf("--body needs --method POST"))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := workCtx(cmd, flags)
			defer cancel()
			ctx = withCommand(ctx, "request")
			headers := map[string]string{client.BinaryResponseHeader: "true", "Accept": "*/*"}
			var data json.RawMessage
			if method == http.MethodGet {
				data, err = c.GetWithHeadersNoCache(ctx, path, params, headers)
			} else {
				data, _, err = c.PostQueryWithParamsAndHeaders(ctx, path, params, body, headers)
			}
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), scrubError(err), flags)
			}
			if raw, ct, ok := client.UnwrapBinaryResponse(data); ok {
				if flagOutput != "" && flagOutput != "-" {
					if err := writeOutputFile(flagOutput, raw); err != nil {
						return err
					}
					return printJSONFiltered(cmd.OutOrStdout(), map[string]any{
						"path": path, "file": flagOutput, "bytes": len(raw), "content_type": ct, "sha256": sha256Hex(raw)}, flags)
				}
				if isTerminal(cmd.OutOrStdout()) {
					return usageErr(fmt.Errorf("%s answered %s (%d bytes); use --output <file> or redirect stdout", path, ct, len(raw)))
				}
				_, err := cmd.OutOrStdout().Write(raw)
				return err
			}
			if e := apiBodyError(data); e != "" {
				return apiErr(fmt.Errorf("%s: %s", path, scrubSecrets(e)))
			}
			if flagOutput != "" && flagOutput != "-" {
				if err := writeOutputFile(flagOutput, data); err != nil {
					return err
				}
				return printJSONFiltered(cmd.OutOrStdout(), map[string]any{"path": path, "file": flagOutput, "bytes": len(data)}, flags)
			}
			if !json.Valid(data) {
				_, err := cmd.OutOrStdout().Write(data)
				return err
			}
			return printOutputWithFlagsMeta(cmd.OutOrStdout(), data, flags, map[string]any{"source": "live"})
		},
	}
	cmd.Flags().StringVar(&flagMethod, "method", "GET", "HTTP method: GET or POST")
	cmd.Flags().StringArrayVar(&flagParams, "param", nil, "Query parameter as name=value (repeatable)")
	cmd.Flags().StringVar(&flagBody, "body", "", "POST body as inline JSON or @file.json")
	cmd.Flags().StringVarP(&flagOutput, "output", "o", "", "Write the answer (image, PDF or JSON) to this file")
	return cmd
}
