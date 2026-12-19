// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source local

package cli

import (
	"fmt"
	"html"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/chartquery/internal/cliutil"
)

type shareView struct {
	shareRow
	Expired   bool   `json:"expired"`
	ExpiresIn string `json:"expires_in"`
}

func newNovelSharesCmd(flags *rootFlags) *cobra.Command {
	var flagAll, flagMarkdown bool
	var flagExpiring, flagKind string
	var flagLimit int

	cmd := &cobra.Command{
		Use:   "shares",
		Short: "See every chart, diagram, QR code, barcode or label shared through this CLI, its links, and when each one expires.",
		Long: `See every chart, diagram, QR code, barcode or label shared through this CLI, its links, and when each one expires.

The API has no endpoint that lists shares, so this CLI records every share=true
answer it receives (plot --share, chart create --share, qrcode --share, any
renderer, from the CLI or MCP) with its view, render and embed links and its
expiry (3 days). By default only live shares are listed, newest first; --all
adds expired ones, --expiring 24h keeps live shares that expire within that
window, --kind filters by chart, diagram, qrcode, barcode or label, and
--markdown prints ready-to-paste embed snippets. Reads the local store only.`,
		Example: strings.Trim(`
  chartquery-pp-cli shares --expiring 24h --json
  chartquery-pp-cli shares --kind chart --markdown
  chartquery-pp-cli shares --all --select id,kind,expires_at`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "local",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "shares")
			}
			if len(args) > 0 {
				return usageErr(fmt.Errorf("shares takes no arguments; filter with --kind or --expiring"))
			}
			var window time.Duration
			if flagExpiring != "" {
				d, err := cliutil.ParseDurationLoose(flagExpiring)
				if err != nil || d <= 0 {
					return usageErr(fmt.Errorf("invalid --expiring %q: use a duration such as 24h or 2d", flagExpiring))
				}
				window = d
			}
			kind := strings.ToLower(strings.TrimSpace(flagKind))
			if kind != "" && kind != "chart" && kind != "diagram" && kind != "qrcode" && kind != "barcode" && kind != "label" {
				return usageErr(fmt.Errorf("--kind must be chart, diagram, qrcode, barcode or label"))
			}
			ctx, cancel := workCtx(cmd, flags)
			defer cancel()
			db := cqStoreIfPresent(ctx)
			all, err := listShares(ctx, db, kind)
			if err != nil {
				return err
			}
			now := time.Now()
			views := make([]shareView, 0, len(all))
			for _, s := range all {
				expired := s.expired(now)
				if expired && !flagAll {
					continue
				}
				if window > 0 {
					t, ok := parseTS(s.ExpiresAt)
					if expired || !ok || t.After(now.Add(window)) {
						continue
					}
				}
				v := shareView{shareRow: s, Expired: expired}
				if t, ok := parseTS(s.ExpiresAt); ok {
					if expired {
						v.ExpiresIn = "expired"
					} else {
						v.ExpiresIn = t.Sub(now).Round(time.Minute).String()
					}
				}
				views = append(views, v)
				if flagLimit > 0 && len(views) >= flagLimit {
					break
				}
			}
			if len(views) == 0 {
				hint := "no live shares recorded; render one with 'chartquery-pp-cli plot ... --share'"
				if len(all) > 0 {
					hint = fmt.Sprintf("no matching shares (%d recorded; --all includes expired ones)", len(all))
				}
				fmt.Fprintln(cmd.ErrOrStderr(), hint)
			}
			if flagMarkdown && !flags.asJSON {
				for _, v := range views {
					fmt.Fprintln(cmd.OutOrStdout(), shareMarkdown(v.shareRow))
				}
				return nil
			}
			rows := make([]map[string]any, 0, len(views))
			for _, v := range views {
				rows = append(rows, map[string]any{"id": v.ID, "kind": v.Kind, "expires_in": v.ExpiresIn, "expires_at": v.ExpiresAt, "view_url": v.ViewURL, "render_url": v.RenderURL})
			}
			return emitResult(cmd, flags, views, rows, []string{"id", "kind", "expires_in", "view_url", "render_url"}, "")
		},
	}
	cmd.Flags().BoolVar(&flagAll, "all", false, "Include expired shares")
	cmd.Flags().StringVar(&flagExpiring, "expiring", "", "Only live shares that expire within this window (24h, 2d)")
	cmd.Flags().StringVar(&flagKind, "kind", "", "Only this kind: chart, diagram, qrcode, barcode or label")
	cmd.Flags().BoolVar(&flagMarkdown, "markdown", false, "Print Markdown/HTML embed snippets instead of a table")
	cmd.Flags().IntVar(&flagLimit, "limit", 0, "Return at most this many shares (0: all)")
	return cmd
}

// shareMarkdown is a ready-to-paste embed snippet for one share.
func shareMarkdown(s shareRow) string {
	img := firstNonEmpty(s.RenderURL, s.EmbedURL, s.ViewURL)
	alt := s.Kind + " " + s.ID
	line := fmt.Sprintf("![%s](%s)", alt, img)
	if s.ViewURL != "" {
		line = fmt.Sprintf("[![%s](%s)](%s)", alt, img, s.ViewURL)
	}
	if s.EmbedURL != "" {
		// HTML-escape the API's URL: Go's %q quoting is not attribute-safe.
		line += fmt.Sprintf("\n<iframe src=\"%s\" width=\"600\" height=\"400\" frameborder=\"0\"></iframe>", html.EscapeString(s.EmbedURL))
	}
	return line
}
