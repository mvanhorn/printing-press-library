// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/xkcd/internal/cliutil"
)

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		addNovelCommandIfAbsent(root, newXkcdDownloadCmd(flags))
	})
}

type downloadResult struct {
	Num   int    `json:"num"`
	Title string `json:"title"`
	Img   string `json:"img"`
	File  string `json:"file"`
	Bytes int    `json:"bytes"`
}

func newXkcdDownloadCmd(flags *rootFlags) *cobra.Command {
	var output string
	cmd := &cobra.Command{
		Use:   "download [num]",
		Short: "Download one comic's image to a file (omit num for the latest comic)",
		Long: strings.Trim(`
Download a single comic image. Without a number the current comic is used.
The file defaults to the image's own name in the current directory.

Use this command for one comic.
Do NOT use it to keep a full image mirror; use 'mirror' instead.`, "\n"),
		Example: strings.Trim(`
  xkcd-pp-cli download 614
  xkcd-pp-cli download 927 --output standards.png --agent`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "false", "mcp:hidden": "true", "pp:data-source": "live", "pp:happy-args": "num=614"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "download xkcd comic image")
			}
			num := 0
			if len(args) > 0 {
				n, err := strconv.Atoi(strings.TrimPrefix(args[0], "#"))
				if err != nil || n <= 0 {
					return usageErr(fmt.Errorf("comic number must be a positive integer, got %q", args[0]))
				}
				num = n
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			rec, found, err := fetchComic(ctx, c, num)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			if !found {
				return notFoundErr(fmt.Errorf("comic %d does not exist", num))
			}
			if !hasDownloadableImage(rec) {
				return notFoundErr(fmt.Errorf("comic %d (%s) has no static image file (interactive or special comic); see %s", rec.Num, rec.Title, rec.URL))
			}
			if cliutil.IsVerifyEnv() {
				return writeDryRun(cmd.OutOrStdout(), flags, "download "+rec.Img)
			}
			dest := output
			if dest == "" {
				dest = safeImageBase(rec.Img)
			}
			data, err := fetchImage(ctx, imageHTTPClient(flags.timeout), rec.Img)
			if err != nil {
				return apiErr(fmt.Errorf("downloading image: %w", err))
			}
			if dir := filepath.Dir(dest); dir != "." && dir != "" {
				if err := os.MkdirAll(dir, 0o755); err != nil { // #nosec G301 -- user-chosen output dir for public comic images, same as curl -O
					return err
				}
			}
			if err := os.WriteFile(dest, data, 0o644); err != nil { // #nosec G306 -- public comic image written where the user asked
				return fmt.Errorf("writing %s: %w", dest, err)
			}
			res := downloadResult{Num: rec.Num, Title: rec.Title, Img: rec.Img, File: dest, Bytes: len(data)}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), res, flags)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Saved #%d %s to %s (%d bytes)\n", res.Num, res.Title, res.File, res.Bytes)
			return nil
		},
	}
	cmd.Flags().StringVar(&output, "output", "", "Destination file path (default: the image file name)")
	return cmd
}
