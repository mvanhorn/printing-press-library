// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live
// pp:client-call

package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	pathpkg "path"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		addNovelCommandIfAbsent(root, newRequestCmd(flags))
	})
}

// parseParamFlags turns ["asin=B09DFCB66S", "days=90"] into a map.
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

// readJSONArg reads inline JSON or - (stdin), or the --<name>-file file.
func readJSONArg(cmd *cobra.Command, name, v, file string) (any, error) {
	v, file = strings.TrimSpace(v), strings.TrimSpace(file)
	if v != "" && file != "" {
		return nil, usageErr(fmt.Errorf("pass --%s or --%s-file, not both", name, name))
	}
	if v == "" && file == "" {
		return nil, nil
	}
	raw := []byte(v)
	switch {
	case file != "":
		f, err := os.Open(filepath.Clean(file))
		var b []byte
		if err == nil {
			b, err = io.ReadAll(io.LimitReader(f, 16<<20))
			_ = f.Close()
		}
		if err != nil {
			return nil, usageErr(fmt.Errorf("reading --%s-file: %w", name, err))
		}
		raw = b
	case strings.HasPrefix(v, "@"):
		return nil, usageErr(fmt.Errorf("--%s takes inline JSON or - for stdin; use --%s-file %s for a file", name, name, strings.TrimPrefix(v, "@")))
	case v == "-":
		b, err := io.ReadAll(io.LimitReader(cmd.InOrStdin(), 16<<20))
		if err != nil {
			return nil, usageErr(fmt.Errorf("reading --%s from stdin: %w", name, err))
		}
		raw = b
	}
	var out any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, usageErr(fmt.Errorf("--%s is not valid JSON: %v", name, err))
	}
	return out, nil
}

// billablePath says whether a POST to this path can spend a credit.
func billablePath(method, path string) bool {
	if method != http.MethodPost {
		return false
	}
	return path == "/offers" || path == "/products" || strings.HasSuffix(path, "/check")
}

func newRequestCmd(flags *rootFlags) *cobra.Command {
	var flagMethod, flagBody, flagParamsJSON, flagBodyFile, flagParamsFile string
	var flagParams []string

	cmd := &cobra.Command{
		Use:   "request [path]",
		Short: "Call any Asin API path with query parameters or a JSON body",
		Long: `Call any Asin API path under https://www.asin.dev/api/v1, including paths
newer than this CLI. The path is relative to that base, such as /account or
/products/{id}. Query parameters come from --param name=value (repeatable)
and/or a JSON object given with --params (inline, or - for stdin) or
--params-file. --method POST or PATCH with --body or --body-file sends a JSON
body; --method DELETE deletes. POST /offers, POST /products and POST
/products/{id}/check can spend 1 credit each. Answers feed the local price
history and watchlist like the typed commands.

Use the typed commands (account, amazon, history, offers, products) when they
cover the call: they validate flags and document every parameter.`,
		Example: strings.Trim(`
  asin-pp-cli request /account
  asin-pp-cli request /history --param asin=B09DFCB66S --param marketplace=com --json
  echo '{"target_price":19.99}' | asin-pp-cli request /products/PRODUCT_ID --method PATCH --body -`, "\n"),
		Annotations: map[string]string{
			"pp:data-source":      "live",
			"pp:happy-args":       "path=/account",
			"mcp:read-flags":      "params-file,body-file",
			"pp:typed-exit-codes": "0,2,3,4,5,7",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && !hasChangedLocalFlags(cmd) && !flags.dryRun {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "request")
			}
			if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("request takes exactly one API path, such as /account"))
			}
			path := strings.TrimSpace(args[0])
			if strings.Contains(path, "://") {
				return usageErr(fmt.Errorf("request takes an API path such as /account, not a full URL"))
			}
			if !strings.HasPrefix(path, "/") {
				path = "/" + path
			}
			if path == "/api/v1" || strings.HasPrefix(path, "/api/v1/") {
				path = strings.TrimPrefix(path, "/api/v1")
			}
			if !strings.HasPrefix(path, "/") {
				path = "/" + path
			}
			if strings.ContainsAny(path, "?#") {
				return usageErr(fmt.Errorf("put query parameters in --param name=value, not in the path"))
			}
			if strings.Contains(path, "%") || strings.Contains(path, "..") {
				return usageErr(fmt.Errorf("the path must be plain, such as /products/{id}; no escapes or .."))
			}
			path = pathpkg.Clean(path)
			method := strings.ToUpper(firstNonEmptyStr(flagMethod, http.MethodGet))
			switch method {
			case http.MethodGet, http.MethodPost, http.MethodPatch, http.MethodDelete:
			default:
				return usageErr(fmt.Errorf("--method must be GET, POST, PATCH or DELETE"))
			}
			params := map[string]string{}
			pj, err := readJSONArg(cmd, "params", flagParamsJSON, flagParamsFile)
			if err != nil {
				return err
			}
			if pj != nil {
				obj, ok := pj.(map[string]any)
				if !ok {
					return usageErr(fmt.Errorf("--params must be a JSON object of name/value pairs"))
				}
				for k, v := range obj {
					switch t := v.(type) {
					case string:
						params[k] = t
					case nil:
						params[k] = ""
					default:
						b, _ := json.Marshal(t)
						params[k] = string(b)
					}
				}
			}
			kv, err := parseParamFlags(flagParams)
			if err != nil {
				return err
			}
			for k, v := range kv {
				params[k] = v
			}
			body, err := readJSONArg(cmd, "body", flagBody, flagBodyFile)
			if err != nil {
				return err
			}
			if body != nil && method != http.MethodPost && method != http.MethodPatch {
				return usageErr(fmt.Errorf("--body needs --method POST or PATCH"))
			}
			if billablePath(method, path) && !flags.quiet {
				fmt.Fprintf(cmd.ErrOrStderr(), "note: POST %s can spend 1 credit\n", path)
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := workContext(cmd, flags)
			defer cancel()
			var data json.RawMessage
			switch method {
			case http.MethodGet:
				data, err = c.GetNoCache(ctx, path, params)
			case http.MethodPost:
				data, _, err = c.PostWithParams(ctx, path, params, body)
			case http.MethodPatch:
				data, _, err = c.PatchWithParams(ctx, path, params, body)
			case http.MethodDelete:
				data, _, err = c.DeleteWithParams(ctx, path, params)
			}
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			if len(data) == 0 {
				data = json.RawMessage(`{"ok":true}`)
			}
			if !json.Valid(data) {
				_, err := cmd.OutOrStdout().Write(data)
				return err
			}
			return printOutputWithFlagsMeta(cmd.OutOrStdout(), data, flags, map[string]any{"source": "live"})
		},
	}
	cmd.Flags().StringVar(&flagMethod, "method", "GET", "HTTP method: GET, POST, PATCH or DELETE")
	cmd.Flags().StringArrayVar(&flagParams, "param", nil, "Query parameter as name=value (repeatable)")
	cmd.Flags().StringVar(&flagParamsJSON, "params", "", "Query parameters as a JSON object: inline, or - for stdin")
	cmd.Flags().StringVar(&flagParamsFile, "params-file", "", "Read the query parameters JSON object from this file")
	cmd.Flags().StringVar(&flagBody, "body", "", "POST or PATCH body as inline JSON, or - for stdin")
	cmd.Flags().StringVar(&flagBodyFile, "body-file", "", "Read the POST or PATCH body JSON from this file")
	return cmd
}
