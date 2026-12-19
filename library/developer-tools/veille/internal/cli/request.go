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

// parseParamFlags turns ["query=FR40303265045", "fields=valid"] into a map.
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

func newRequestCmd(flags *rootFlags) *cobra.Command {
	var flagMethod, flagBody, flagParamsJSON, flagBodyFile, flagParamsFile string
	var flagParams []string

	cmd := &cobra.Command{
		Use:   "request [path]",
		Short: "Call any Veille API path with query parameters from flags or JSON",
		Long: `Call any Veille API path, including paths newer than this CLI. Query
parameters come from --param name=value (repeatable) and/or a JSON object
given with --params (inline, or - for stdin) or --params-file. --method POST
with --body or --body-file sends a JSON body for paths that take one. Billable calls are logged in the local ledger like typed ones, and
check answers feed the local history.

Use the typed commands (intelligence, vat, usage, stats, veille-jobs) when
they cover the call: they validate flags and document every parameter.`,
		Example: strings.Trim(`
  veille-pp-cli request /v1/usage
  veille-pp-cli request /v1/vat --param query=FR40303265045 --json
  echo '{"query":"8.8.8.8","fields":"threat_score,asn.org"}' | veille-pp-cli request /v1/intelligence/ip --params -`, "\n"),
		Annotations: map[string]string{
			"pp:data-source": "live",
			"pp:happy-args":  "path=/v1/usage",
			"mcp:read-flags": "params-file,body-file",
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
				return usageErr(fmt.Errorf("request takes exactly one API path, such as /v1/usage"))
			}
			path := strings.TrimSpace(args[0])
			if strings.Contains(path, "://") {
				return usageErr(fmt.Errorf("request takes an API path such as /v1/usage, not a full URL"))
			}
			if !strings.HasPrefix(path, "/") {
				path = "/" + path
			}
			if strings.ContainsAny(path, "?#") {
				return usageErr(fmt.Errorf("put query parameters in --param name=value, not in the path"))
			}
			if strings.Contains(path, "%") {
				return usageErr(fmt.Errorf("percent-escapes are not allowed in the path; Veille paths are plain, such as /v1/vat"))
			}
			path = pathpkg.Clean(path)
			if !strings.HasPrefix(path, "/v1/") {
				return usageErr(fmt.Errorf("request calls Veille API paths under /v1/, such as /v1/usage"))
			}
			method := strings.ToUpper(firstNonEmpty(flagMethod, http.MethodGet))
			if method != http.MethodGet && method != http.MethodPost {
				return usageErr(fmt.Errorf("--method must be GET or POST"))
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
					s := anyString(v)
					if s == "" && v != nil {
						b, _ := json.Marshal(v)
						s = string(b)
					}
					params[k] = s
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
			if body != nil && method != http.MethodPost {
				return usageErr(fmt.Errorf("--body needs --method POST"))
			}
			if method == http.MethodPost && creditsForPath(path) > 0 {
				// Billable checks are GET; a POST would bypass the ledger.
				return usageErr(fmt.Errorf("%s is a billable GET endpoint; drop --method POST", path))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := workCtx(cmd, flags)
			defer cancel()
			ctx = withCommand(ctx, "request")
			var data json.RawMessage
			if method == http.MethodGet {
				data, err = c.GetNoCache(ctx, path, params)
			} else {
				data, _, err = c.PostQueryWithParams(ctx, path, params, body)
			}
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			if e := apiBodyError(data); e != "" && !flags.asJSON {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %s answered with an error: %s\n", path, e)
			}
			if !json.Valid(data) {
				_, err := cmd.OutOrStdout().Write(data)
				return err
			}
			return printOutputWithFlagsMeta(cmd.OutOrStdout(), data, flags, map[string]any{"source": "live"}, nil)
		},
	}
	cmd.Flags().StringVar(&flagMethod, "method", "GET", "HTTP method: GET or POST")
	cmd.Flags().StringArrayVar(&flagParams, "param", nil, "Query parameter as name=value (repeatable)")
	cmd.Flags().StringVar(&flagParamsJSON, "params", "", "Query parameters as a JSON object: inline, or - for stdin")
	cmd.Flags().StringVar(&flagParamsFile, "params-file", "", "Read the query parameters JSON object from this file")
	cmd.Flags().StringVar(&flagBody, "body", "", "POST body as inline JSON, or - for stdin")
	cmd.Flags().StringVar(&flagBodyFile, "body-file", "", "Read the POST body JSON from this file")
	return cmd
}
