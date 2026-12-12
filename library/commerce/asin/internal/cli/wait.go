// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live
// pp:client-call

package cli

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/commerce/asin/internal/cliutil"
)

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		addNovelCommandIfAbsent(root, newWaitCmd(flags))
	})
}

var productIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// parseWaitTimeout parses --wait-timeout and caps it under the live matrix.
func parseWaitTimeout(v string) (time.Duration, error) {
	d, err := cliutil.ParseDurationLoose(firstNonEmptyStr(v, "2m"))
	if err != nil || d <= 0 {
		return 0, usageErr(fmt.Errorf("invalid --wait-timeout %q: use a duration such as 2m", v))
	}
	if cliutil.IsDogfoodEnv() && d > 25*time.Second {
		d = 25 * time.Second
	}
	return d, nil
}

func newWaitCmd(flags *rootFlags) *cobra.Command {
	var flagInterval, flagWaitTimeout string

	cmd := &cobra.Command{
		Use:   "wait [product-id]",
		Short: "Block until a tracked product's check finishes, then print the product",
		Long: `Poll GET /products/{id} (free) until the product's check is done
(checking is false), backing off from --interval up to 30s, and print the
product with its latest price. Use it after 'products track' or 'products
check product' without --wait. Finished checks feed the local watchlist and
price history.

Exit codes: 0 check done, 3 product not found, 5 last check failed
(last_error set) or still checking at --wait-timeout.`,
		Example: strings.Trim(`
  asin-pp-cli wait PRODUCT_ID
  asin-pp-cli wait PRODUCT_ID --wait-timeout 1m --json --select price,in_stock,last_checked_at`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":       "true",
			"pp:data-source":      "live",
			"pp:typed-exit-codes": "0,2,3,4,5,7",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && !hasChangedLocalFlags(cmd) && !flags.dryRun {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "wait")
			}
			if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("wait takes exactly one product id"))
			}
			interval, err := cliutil.ParseDurationLoose(firstNonEmptyStr(flagInterval, "2s"))
			if err != nil || interval < time.Second {
				return usageErr(fmt.Errorf("invalid --interval %q: use a duration of at least 1s, such as 2s", flagInterval))
			}
			timeout, err := parseWaitTimeout(flagWaitTimeout)
			if err != nil {
				return err
			}
			id := strings.TrimSpace(args[0])
			if !productIDPattern.MatchString(id) {
				return usageErr(fmt.Errorf("product id %q: expected letters, digits, dashes and underscores, as 'products list' prints them", id))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := workContext(cmd, flags)
			defer cancel()
			deadline := time.Now().Add(timeout)
			var raw json.RawMessage
			var p productDoc
			for {
				raw, err = c.GetNoCache(ctx, "/products/"+url.PathEscape(id), nil)
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				p = productDoc{}
				if err := json.Unmarshal(raw, &p); err != nil {
					return apiErr(fmt.Errorf("reading the product answer: %w", err))
				}
				if !p.Checking || time.Now().Add(interval).After(deadline) {
					break
				}
				if !flags.quiet {
					fmt.Fprintf(cmd.ErrOrStderr(), "still checking %s; next poll in %s\n", id, interval.Round(time.Second))
				}
				select {
				case <-ctx.Done():
					return apiErr(fmt.Errorf("stopped waiting for %s: %w", id, ctx.Err()))
				case <-time.After(interval):
				}
				interval = time.Duration(float64(interval) * 1.5)
				if interval > 30*time.Second {
					interval = 30 * time.Second
				}
			}
			if err := printOutputWithFlagsMeta(cmd.OutOrStdout(), raw, flags, map[string]any{"source": "live"}); err != nil {
				return err
			}
			if p.Checking {
				return apiErr(fmt.Errorf("product %s is still checking after %s; run wait again later", id, timeout))
			}
			if p.LastError != nil && *p.LastError != "" {
				return apiErr(fmt.Errorf("the last check of %s failed: %s", id, *p.LastError))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&flagInterval, "interval", "2s", "First polling interval; it grows 1.5x per poll up to 30s")
	cmd.Flags().StringVar(&flagWaitTimeout, "wait-timeout", "2m", "Stop waiting after this long (the check keeps running on Asin)")
	return cmd
}
