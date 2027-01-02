// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live
// pp:client-call

package cli

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/chartquery/internal/client"
)

var shareIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

type refillResult struct {
	ID        string `json:"id"`
	Output    string `json:"output"`
	Bytes     int    `json:"bytes"`
	SHA256    string `json:"sha256"`
	Format    string `json:"format,omitempty"`
	Credits   int    `json:"credits"`
	RenderURL string `json:"render_url"`
	ExpiresAt string `json:"expires_at,omitempty"`
	Expired   bool   `json:"expired,omitempty"`
}

type refillOptions struct {
	title, labels, data, format, csv, x, y, output string
	width, height                                  int
}

func newNovelRefillCmd(flags *rootFlags) *cobra.Command {
	var o refillOptions

	cmd := &cobra.Command{
		Use:   "refill [share-id|latest]",
		Short: "Update a shared chart with new labels, first-series data, title or size for free, through its public render link.",
		Long: `Update a shared chart with new labels, first-series data, title or size for free, through its public render link.

Use this command to update a chart that was already rendered with --share, using new labels or data, for free. Do NOT use this command for a new chart or a config change beyond title, labels, data1 and size; use 'plot' instead.

The chart is re-rendered through the public GET /v1/chart/render/{id} link
with the template overrides title, labels, data1 (from --data), width,
height and format; no API key is sent and no credits are spent. --csv reads
the labels (--x, default first column) and values (--y, default the first
other numeric column) from a file. "latest" (or no argument) picks the newest
unexpired chart share recorded by this CLI (plot --share, chart create
--share). Shares live 3 days: an expired share is reported, and the API's
410 answer means it must be rendered again with plot --share.`,
		Example: strings.Trim(`
  chartquery-pp-cli refill latest --labels Mon,Tue,Wed --data 3,5,8 --json
  chartquery-pp-cli refill cq-a1b2c3d4-e5f6-7890-abcd-ef1234567890 --labels Mon,Tue,Wed --data 12,15,9 -o today.png
  chartquery-pp-cli refill latest --csv week.csv --x day --y signups -o week.png
  chartquery-pp-cli refill latest --title "Signups this week" --width 800 --json`, "\n"),
		Annotations: map[string]string{
			"pp:data-source":     "live",
			"pp:live-happy-path": "true",
			"pp:happy-args":      "id=latest;--labels=Mon,Tue,Wed;--data=3,5,8;--output=refill.png",
			"mcp:read-flags":     "csv",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "refill")
			}
			if len(args) > 1 {
				return usageErr(fmt.Errorf("refill takes one share id, or latest"))
			}
			return runRefill(cmd, flags, o, args)
		},
	}
	f := cmd.Flags()
	f.StringVar(&o.title, "title", "", "New chart title")
	f.StringVar(&o.labels, "labels", "", "New labels, comma-separated (Mon,Tue,Wed)")
	f.StringVar(&o.data, "data", "", "New values of the first dataset, comma-separated (sent as data1)")
	f.IntVar(&o.width, "width", 0, "Image width in pixels")
	f.IntVar(&o.height, "height", 0, "Image height in pixels")
	f.StringVar(&o.format, "format", "", "Image format: png or svg (default: the share's own)")
	f.StringVar(&o.csv, "csv", "", "Read labels and values from this CSV/TSV/JSON file")
	f.StringVar(&o.x, "x", "", "Label column of --csv (default: first column)")
	f.StringVar(&o.y, "y", "", "Value column of --csv (default: first other numeric column)")
	f.StringVarP(&o.output, "output", "o", "", "Output file, or - for stdout (default: refill-<id8>.<format>)")
	return cmd
}

func runRefill(cmd *cobra.Command, flags *rootFlags, o refillOptions, args []string) error {
	ref := "latest"
	if len(args) == 1 && strings.TrimSpace(args[0]) != "" {
		ref = strings.TrimSpace(args[0])
	}
	q := url.Values{}
	if o.csv != "" {
		if o.labels != "" || o.data != "" {
			return usageErr(fmt.Errorf("use --csv or --labels/--data, not both"))
		}
		raw, err := os.ReadFile(filepath.Clean(o.csv))
		if err != nil {
			return usageErr(fmt.Errorf("reading --csv: %w", err))
		}
		t, err := parseTable(o.csv, raw)
		if err != nil {
			return err
		}
		y := o.y
		if y != "" && len(splitList(y)) > 1 {
			return usageErr(fmt.Errorf("--y takes one column: the public render link only overrides the first dataset (data1)"))
		}
		data, _, err := tableChartData(t, o.x, y, "bar")
		if err != nil {
			return err
		}
		labels := make([]string, 0)
		for _, l := range data["labels"].([]any) {
			labels = append(labels, cellText(l))
		}
		first := data["datasets"].([]any)[0].(map[string]any)["data"].([]any)
		vals := make([]string, 0, len(first))
		for _, v := range first {
			vals = append(vals, cellText(v))
		}
		q.Set("labels", strings.Join(labels, ","))
		q.Set("data1", strings.Join(vals, ","))
	}
	if o.labels != "" {
		q.Set("labels", strings.Join(splitList(o.labels), ","))
	}
	if o.data != "" {
		parts := splitList(o.data)
		for _, p := range parts {
			if _, ok := parseFinite(p); !ok {
				return usageErr(fmt.Errorf("--data %q: %q is not a number", o.data, p))
			}
		}
		if o.labels != "" && len(parts) != len(splitList(o.labels)) {
			return usageErr(fmt.Errorf("--data has %d values for %d labels", len(parts), len(splitList(o.labels))))
		}
		q.Set("data1", strings.Join(parts, ","))
	}
	if o.title != "" {
		q.Set("title", o.title)
	}
	if o.width > 0 {
		q.Set("width", strconv.Itoa(o.width))
	}
	if o.height > 0 {
		q.Set("height", strconv.Itoa(o.height))
	}
	if o.format != "" {
		f := strings.ToLower(o.format)
		if f != "png" && f != "svg" {
			return usageErr(fmt.Errorf("--format must be png or svg"))
		}
		q.Set("format", f)
	}
	ctx, cancel := workCtx(cmd, flags)
	defer cancel()
	db := cqStoreIfPresent(ctx)
	var known *shareRow
	id := ref
	if strings.EqualFold(ref, "latest") {
		shares, err := listShares(ctx, db, "chart")
		if err != nil {
			return err
		}
		now := time.Now()
		for i := range shares {
			// Stored ids come from API answers; they end up in the URL and
			// in the default output file name, so only well-formed ones count.
			if !shares[i].expired(now) && shareIDPattern.MatchString(shares[i].ID) {
				known = &shares[i]
				break
			}
		}
		if known == nil {
			_ = cmd.Usage()
			if len(shares) > 0 {
				return usageErr(fmt.Errorf("no live chart share recorded (%d expired or unusable); render a new one with 'chartquery-pp-cli plot ... --share'", len(shares)))
			}
			return usageErr(fmt.Errorf("no chart share recorded yet; render one with 'chartquery-pp-cli plot ... --share', or pass a share id"))
		}
		id = known.ID
	} else {
		if !shareIDPattern.MatchString(id) {
			return usageErr(fmt.Errorf("share id %q: expected letters, digits and dashes, as returned by --share", id))
		}
		if shares, err := listShares(ctx, db, ""); err == nil {
			for i := range shares {
				if shares[i].ID == id {
					known = &shares[i]
					break
				}
			}
		}
	}
	res := refillResult{ID: id, Format: q.Get("format")}
	if known != nil {
		res.ExpiresAt = known.ExpiresAt
		if known.expired(time.Now()) {
			res.Expired = true
			fmt.Fprintf(cmd.ErrOrStderr(), "warning: share %s expired at %s; the render link may answer 410\n", id, known.ExpiresAt)
		}
	}
	c, err := flags.newClient()
	if err != nil {
		return err
	}
	path := "/v1/chart/render/" + url.PathEscape(id)
	u := strings.TrimRight(c.RequestBaseURL(), "/") + path
	if enc := q.Encode(); enc != "" {
		u += "?" + enc
	}
	res.RenderURL = u
	req, err := http.NewRequestWithContext(withCommand(ctx, "refill"), http.MethodGet, u, nil)
	if err != nil {
		return usageErr(fmt.Errorf("building render link: %w", err))
	}
	req.Header.Set("Accept", "*/*")
	req.Header.Set("User-Agent", "chartquery-pp-cli/1.0.0")
	resp, err := c.HTTPClient.Do(req) // public link: no API key on purpose
	if err != nil {
		return apiErr(fmt.Errorf("GET %s: %w", path, err))
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return apiErr(fmt.Errorf("reading %s: %w", path, err))
	}
	insertLedger(ctx, cqStore(ctx), ledgerRow{Endpoint: "/v1/chart/render", Method: http.MethodGet, Kind: "chart", Command: "refill", Status: resp.StatusCode})
	switch {
	case resp.StatusCode == http.StatusGone:
		return notFoundErr(fmt.Errorf("share %s expired (HTTP 410); render again with 'chartquery-pp-cli plot ... --share'", id))
	case resp.StatusCode == http.StatusNotFound:
		return notFoundErr(fmt.Errorf("share %s not found (HTTP 404); check the id or render again with 'chartquery-pp-cli plot ... --share'", id))
	case resp.StatusCode >= 400:
		msg := firstNonEmpty(apiBodyError(body), strings.TrimSpace(truncate(string(body), 200)))
		return cqClassify(&client.APIError{Method: http.MethodGet, Path: path, StatusCode: resp.StatusCode, Body: msg})
	}
	if e := apiBodyError(body); e != "" && bytes.HasPrefix(bytes.TrimSpace(body), []byte("{")) {
		return apiErr(fmt.Errorf("%s: %s", path, e))
	}
	ext := extForContent(resp.Header.Get("Content-Type"), body)
	if res.Format == "" {
		res.Format = ext
	}
	output := firstNonEmpty(o.output, "refill-"+id[:min(8, len(id))]+"."+ext)
	if output == "-" {
		_, err := cmd.OutOrStdout().Write(body)
		return err
	}
	if err := writeOutputFile(output, body); err != nil {
		return err
	}
	res.Output, res.Bytes, res.SHA256 = output, len(body), sha256Hex(body)
	if flags.quiet {
		return nil
	}
	if wantsHumanTable(cmd.OutOrStdout(), flags) {
		fmt.Fprintf(cmd.OutOrStdout(), "wrote %s (%d bytes) from share %s, 0 credits\n", output, len(body), id)
		return nil
	}
	return printJSONFiltered(cmd.OutOrStdout(), res, flags)
}
