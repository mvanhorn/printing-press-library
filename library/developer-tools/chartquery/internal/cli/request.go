// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live
// pp:client-call

package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	pathpkg "path"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/chartquery/internal/client"
)

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		addNovelCommandIfAbsent(root, newRequestCmd(flags))
	})
}

type requestReceipt struct {
	Path        string `json:"path"`
	Output      string `json:"output"`
	Bytes       int    `json:"bytes"`
	ContentType string `json:"content_type,omitempty"`
	SHA256      string `json:"sha256"`
}

func newRequestCmd(flags *rootFlags) *cobra.Command {
	var flagMethod, flagBody, flagOutput string
	var flagParams []string

	cmd := &cobra.Command{
		Use:   "request [path]",
		Short: "Call any ChartQuery API path; images go to a file or stdout",
		Long: `Call any ChartQuery API path, including paths newer than this CLI.
Query parameters come from --param name=value (repeatable). --method POST with
--body sends a JSON body: inline JSON, @file.json, or - for stdin. Image
answers (PNG, SVG, PDF) are written to -o/--output, or to stdout when it is
not a terminal; JSON answers print like any other command. Billable calls are
logged in the local ledger (see spend) and images are stored for reuse.

Use the typed commands (chart, diagram, qrcode, barcode, label, usage, stats,
chartquery-jobs) when they cover the call: they validate and document every
parameter.`,
		Example: strings.Trim(`
  chartquery-pp-cli request /v1/usage
  chartquery-pp-cli request /v1/qrcode --method POST --body '{"data":"https://www.chartquery.com","format":"svg"}' -o qr.svg
  chartquery-pp-cli request /v1/chart/render/cq-a1b2c3d4 --param labels=Mon,Tue --param data1=3,5 -o chart.png`, "\n"),
		Annotations: map[string]string{
			"pp:data-source": "live",
			"pp:happy-args":  "path=/v1/usage",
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
			if strings.ContainsAny(path, "?#%") {
				return usageErr(fmt.Errorf("put query parameters in --param name=value, not in the path"))
			}
			path = pathpkg.Clean(path)
			if !strings.HasPrefix(path, "/v1/") {
				return usageErr(fmt.Errorf("request calls ChartQuery API paths under /v1/, such as /v1/usage"))
			}
			method := strings.ToUpper(firstNonEmpty(flagMethod, http.MethodGet))
			if method != http.MethodGet && method != http.MethodPost {
				return usageErr(fmt.Errorf("--method must be GET or POST"))
			}
			if method == http.MethodGet && path == "/v1/diagram/ai" {
				return usageErr(fmt.Errorf("GET /v1/diagram/ai answers 405; use --method POST with a JSON body"))
			}
			params, err := parseParamFlags(flagParams)
			if err != nil {
				return err
			}
			var body any
			if flagBody != "" {
				if method != http.MethodPost {
					return usageErr(fmt.Errorf("--body needs --method POST"))
				}
				raw, err := readInputArg(cmd, "body", flagBody)
				if err != nil {
					return err
				}
				if err := json.Unmarshal(raw, &body); err != nil {
					return usageErr(fmt.Errorf("--body is not valid JSON: %v", err))
				}
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := workCtx(cmd, flags)
			defer cancel()
			ctx = withCommand(ctx, "request")
			headers := map[string]string{client.BinaryResponseHeader: "true"}
			var data json.RawMessage
			if method == http.MethodGet {
				data, err = c.GetWithHeadersNoCache(ctx, path, params, headers)
			} else {
				data, _, err = c.PostQueryWithParamsAndHeaders(ctx, path, params, body, headers)
			}
			if err != nil {
				return cqClassify(err)
			}
			raw, ct, isBinary := client.UnwrapBinaryResponse(data)
			trimmed := bytes.TrimSpace(data)
			if !isBinary && !(len(trimmed) > 0 && (trimmed[0] == '{' || trimmed[0] == '[') && json.Valid(trimmed)) {
				raw, isBinary = []byte(data), true // SVG, HTML or other text
			}
			if !isBinary {
				if e := apiBodyError(data); e != "" && !flags.asJSON {
					fmt.Fprintf(cmd.ErrOrStderr(), "warning: %s answered with an error: %s\n", path, e)
				}
				return printOutputWithFlagsMeta(cmd.OutOrStdout(), data, flags, map[string]any{"source": "live"}, nil)
			}
			if flagOutput == "" || flagOutput == "-" {
				if isTerminal(cmd.OutOrStdout()) && !isImageText(raw) {
					return usageErr(fmt.Errorf("%s answered with %d bytes of %s; pass -o <file> or redirect stdout", path, len(raw), firstNonEmpty(ct, "binary data")))
				}
				_, err := cmd.OutOrStdout().Write(raw)
				return err
			}
			if err := writeOutputFile(flagOutput, raw); err != nil {
				return err
			}
			if flags.quiet {
				return nil
			}
			rec := requestReceipt{Path: path, Output: flagOutput, Bytes: len(raw), ContentType: ct, SHA256: sha256Hex(raw)}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				fmt.Fprintf(cmd.OutOrStdout(), "wrote %s (%d bytes)\n", flagOutput, len(raw))
				return nil
			}
			return printJSONFiltered(cmd.OutOrStdout(), rec, flags)
		},
	}
	cmd.Flags().StringVar(&flagMethod, "method", "GET", "HTTP method: GET or POST")
	cmd.Flags().StringArrayVar(&flagParams, "param", nil, "Query parameter as name=value (repeatable)")
	cmd.Flags().StringVar(&flagBody, "body", "", "POST body: inline JSON, @file.json, or - for stdin")
	cmd.Flags().StringVarP(&flagOutput, "output", "o", "", "Write an image answer to this file (default: stdout when not a terminal)")
	return cmd
}

// isImageText reports SVG/HTML text that is safe to print to a terminal.
func isImageText(b []byte) bool {
	head := strings.ToLower(string(b[:min(len(b), 512)]))
	return strings.Contains(head, "<svg") || strings.Contains(head, "<html") || strings.Contains(head, "<!doctype")
}
