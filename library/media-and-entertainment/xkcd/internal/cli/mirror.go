// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source local

package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/xkcd/internal/cliutil"
)

type mirrorEntry struct {
	Num   int    `json:"num"`
	Title string `json:"title"`
	Date  string `json:"date"`
	Img   string `json:"img"`
	File  string `json:"file,omitempty"`
	Skip  string `json:"skipped,omitempty"`
}

type mirrorReport struct {
	Dir         string `json:"dir"`
	Considered  int    `json:"considered"`
	Downloaded  int    `json:"downloaded"`
	AlreadyHad  int    `json:"already_present"`
	NoImage     int    `json:"no_static_image"`
	Failed      []int  `json:"failed"`
	Remaining   int    `json:"remaining"`
	Manifest    string `json:"manifest"`
	StoredTotal int    `json:"stored_comics"`
	Note        string `json:"note,omitempty"`
}

// mirrorFileName is the on-disk name for a comic image: NNNN-<basename>.
func mirrorFileName(r comicRec) string {
	return fmt.Sprintf("%04d-%s", r.Num, safeImageBase(r.Img))
}

func newNovelMirrorCmd(flags *rootFlags) *cobra.Command {
	var dir string
	var sinceNum int
	var maxDownloads int
	var delay time.Duration
	var dbPath string

	cmd := &cobra.Command{
		Use:   "mirror",
		Short: "Keep a resumable, polite local mirror of comic images plus a manifest.json.",
		Long: strings.Trim(`
Download comic images for every synced comic into --dir, serially with
--delay between requests. Files already present are skipped, so re-running
resumes. Comic 404 and interactive comics without a static image are
recorded in manifest.json but not downloaded. Run 'xkcd-pp-cli sync' first;
the image list comes from the local archive.

Use this command to keep a full local image mirror in sync.
Do NOT use it for one comic; use 'download' instead.`, "\n"),
		Example: strings.Trim(`
  xkcd-pp-cli mirror --dir ./xkcd-images --since-num 3300
  xkcd-pp-cli mirror --dir ./xkcd-images --max 100 --agent`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "false", "mcp:hidden": "true", "pp:data-source": "local", "mcp:write-flags": "dir", "pp:live-happy-path": "true", "pp:happy-args": "--dir=./xkcd-images;--since-num=3300;--max=1"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "mirror xkcd images")
			}
			if strings.TrimSpace(dir) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("--dir is required"))
			}
			if maxDownloads < 0 {
				return usageErr(fmt.Errorf("--max must be 0 (no cap) or more"))
			}
			if cliutil.IsDogfoodEnv() && (maxDownloads == 0 || maxDownloads > 2) {
				maxDownloads = 2
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			if !cmd.Flags().Changed("timeout") {
				ctx = cmd.Context()
			}
			dbFile := xkcdDBPath(dbPath)
			if _, err := os.Stat(dbFile); os.IsNotExist(err) {
				fmt.Fprintf(cmd.ErrOrStderr(), "no local mirror at %s\nrun: xkcd-pp-cli sync --db %s\n", dbFile, dbFile)
				report := mirrorReport{Dir: dir, Failed: make([]int, 0), Note: "local archive is empty; run xkcd-pp-cli sync first"}
				if !wantsHumanTable(cmd.OutOrStdout(), flags) {
					return printJSONFiltered(cmd.OutOrStdout(), report, flags)
				}
				return nil
			}
			db, err := openXkcdStoreIfExists(ctx, dbFile)
			if err != nil {
				return err
			}
			// Load the whole archive so manifest.json always lists every comic;
			// --since-num limits only which images are downloaded.
			recs, err := queryComics(ctx, db, `ORDER BY num`)
			count, _, cerr := localComicStats(ctx, db)
			if err == nil {
				hintIfLocalEmpty(cmd, flags, db, count)
			}
			_ = db.Close()
			if err != nil {
				return err
			}
			if cerr != nil {
				return cerr
			}
			if err := os.MkdirAll(dir, 0o755); err != nil { // #nosec G301 -- user-chosen mirror dir of public comic images
				return fmt.Errorf("creating %s: %w", dir, err)
			}
			report := mirrorReport{Dir: dir, Considered: len(recs), Failed: make([]int, 0), StoredTotal: count, Manifest: filepath.Join(dir, "manifest.json")}
			entries := make([]mirrorEntry, 0, len(recs))
			hc := imageHTTPClient(flags.timeout)
			requests := 0
			report.Considered = 0
			for _, r := range recs {
				e := mirrorEntry{Num: r.Num, Title: r.Title, Date: r.Date, Img: r.Img}
				if r.Num < sinceNum {
					if !hasDownloadableImage(r) {
						e.Skip = "no static image (interactive or special comic)"
					} else if st, statErr := os.Stat(filepath.Join(dir, mirrorFileName(r))); statErr == nil && st.Size() > 0 {
						e.File = mirrorFileName(r)
					}
					entries = append(entries, e)
					continue
				}
				report.Considered++
				if !hasDownloadableImage(r) {
					e.Skip = "no static image (interactive or special comic)"
					report.NoImage++
					entries = append(entries, e)
					continue
				}
				name := mirrorFileName(r)
				dest := filepath.Join(dir, name)
				if st, statErr := os.Stat(dest); statErr == nil && st.Size() > 0 {
					e.File = name
					report.AlreadyHad++
					entries = append(entries, e)
					continue
				}
				if (maxDownloads > 0 && requests >= maxDownloads) || ctx.Err() != nil {
					report.Remaining++
					entries = append(entries, e)
					continue
				}
				if requests > 0 && delay > 0 {
					select {
					case <-ctx.Done():
					case <-time.After(delay):
					}
				}
				if ctx.Err() != nil {
					report.Remaining++
					entries = append(entries, e)
					continue
				}
				requests++
				data, ferr := fetchImage(ctx, hc, r.Img)
				if ferr != nil {
					fmt.Fprintf(cmd.ErrOrStderr(), "warning: comic %d image: %v\n", r.Num, ferr)
					report.Failed = append(report.Failed, r.Num)
					entries = append(entries, e)
					continue
				}
				if werr := writeMirrorFile(dir, name, data); werr != nil {
					return werr
				}
				e.File = name
				report.Downloaded++
				entries = append(entries, e)
			}
			manifest, err := json.MarshalIndent(map[string]any{
				"generated_at": time.Now().UTC().Format(time.RFC3339),
				"source":       "https://xkcd.com/json.html",
				"comics":       entries,
			}, "", "  ")
			if err != nil {
				return err
			}
			if err := os.WriteFile(report.Manifest, manifest, 0o644); err != nil { // #nosec G306 -- mirror manifest lists public comic metadata only
				return fmt.Errorf("writing manifest: %w", err)
			}
			if report.Remaining > 0 {
				report.Note = fmt.Sprintf("%d image(s) left; run mirror again (or raise --max) to continue", report.Remaining)
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), report, flags)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Mirror %s: %d downloaded, %d already present, %d without a static image, %d failed\n",
				report.Dir, report.Downloaded, report.AlreadyHad, report.NoImage, len(report.Failed))
			if report.Note != "" {
				fmt.Fprintln(cmd.OutOrStdout(), report.Note)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&dir, "dir", "", "Directory to write images and manifest.json into")
	cmd.Flags().IntVar(&sinceNum, "since-num", 1, "Only mirror comics with this number or higher")
	cmd.Flags().IntVar(&maxDownloads, "max", 0, "Maximum images to download this run (0 = no cap)")
	cmd.Flags().DurationVar(&delay, "delay", 250*time.Millisecond, "Pause between image requests to stay polite")
	cmd.Flags().StringVar(&dbPath, "db", "", "Local archive path (default: the CLI data dir)")
	return cmd
}

// writeMirrorFile writes data to dir/name atomically. Each call writes its own
// uniquely named temp file and renames it into place, so overlapping mirror
// runs never share a partial file: the final image is always one complete
// download, whichever run renames last.
func writeMirrorFile(dir, name string, data []byte) error {
	dest := filepath.Join(dir, name)
	tmp, err := os.CreateTemp(dir, "."+name+".*.part")
	if err != nil {
		return fmt.Errorf("creating temp file for %s: %w", dest, err)
	}
	tmpName := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpName) }
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		cleanup()
		return fmt.Errorf("writing %s: %w", tmpName, err)
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return fmt.Errorf("closing %s: %w", tmpName, err)
	}
	if err := os.Chmod(tmpName, 0o644); err != nil { // #nosec G302 -- public comic image in the user mirror dir
		cleanup()
		return fmt.Errorf("setting mode on %s: %w", tmpName, err)
	}
	if err := os.Rename(tmpName, dest); err != nil {
		cleanup()
		return fmt.Errorf("finalizing %s: %w", dest, err)
	}
	return nil
}
