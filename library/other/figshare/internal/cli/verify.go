// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"crypto/md5" // #nosec G501 -- figshare publishes MD5 file checksums; matching them requires MD5, not for security
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"
)

type verifyEntry struct {
	Name         string `json:"name"`
	Status       string `json:"status"` // match, mismatch, missing_local, size_mismatch, unverified, link_only
	ExpectedMD5  string `json:"expected_md5,omitempty"`
	LocalMD5     string `json:"local_md5,omitempty"`
	ExpectedSize int64  `json:"expected_size"`
	LocalSize    int64  `json:"local_size,omitempty"`
}

type verifyView struct {
	ArticleID  int64         `json:"article_id"`
	Version    int           `json:"version"`
	Dir        string        `json:"dir"`
	OK         bool          `json:"ok"`
	Matched    int           `json:"matched"`
	Mismatched int           `json:"mismatched"`
	Missing    int           `json:"missing_local"`
	Unverified int           `json:"unverified"`
	Files      []verifyEntry `json:"files"`
	ExtraLocal []string      `json:"extra_local"`
}

// errVerifyMismatch is returned with --fail-on-mismatch when files differ.
var errVerifyMismatch = errors.New("local files do not match the deposit")

func newNovelVerifyCmd(flags *rootFlags) *cobra.Command {
	var dir string
	var version int
	var failOnMismatch, allowUnverified bool
	cmd := &cobra.Command{
		Use:   "verify [article-id-or-doi]",
		Short: "Check a local folder against the deposit's md5 checksums.",
		Long: strings.Trim(`
Fetch the public file list (name, size, md5) for an article and compare it with
the files in --dir. Local files are hashed on this machine; nothing is downloaded.

Each deposited file is reported as match, mismatch, size_mismatch, missing_local,
unverified (Figshare published no checksum, so only the size could be compared)
or link_only, and files in --dir that are not in the deposit are listed under
extra_local. ok is true only when every file matched by checksum, unless
--allow-unverified is set. Exit code is 0 unless --fail-on-mismatch is set, in
which case any non-match (including unverified files) exits 6.

This command reads the local filesystem, so it is CLI-only and not exposed as an
MCP tool.`, "\n"),
		Example: strings.Trim(`
  figshare-pp-cli verify 33458047 --dir ./data
  figshare-pp-cli verify 10.6084/m9.figshare.33458047.v1 --dir ./data --fail-on-mismatch --agent`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":       "true",
			"pp:data-source":      "live",
			"pp:happy-args":       "article=33458047;--dir=.",
			"pp:typed-exit-codes": "0,6",
			"mcp:hidden":          "true",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "verify")
			}
			if len(args) != 1 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("exactly one article id or DOI is required"))
			}
			if version < 0 {
				return usageErr(fmt.Errorf("--version must be positive"))
			}
			if dir == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("--dir is required"))
			}
			st, err := os.Stat(dir)
			if err != nil || !st.IsDir() {
				return usageErr(fmt.Errorf("--dir %q is not a readable directory", dir))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ref, err := resolveFigshareRef(ctx, c, args[0])
			if err != nil {
				return err
			}
			v := ref.Version
			if version > 0 {
				v = version
			}
			if v == 0 {
				// Report the concrete version checked rather than 0 for "latest".
				art, aerr := fetchFigshareArticle(ctx, c, ref.ArticleID, 0)
				if aerr != nil {
					return aerr
				}
				v = art.Version
			}
			files, err := fetchFigshareFiles(ctx, c, ref.ArticleID, v)
			if err != nil {
				return err
			}
			view, err := verifyAgainstDir(dir, files, allowUnverified)
			if err != nil {
				return err
			}
			view.ArticleID, view.Version = ref.ArticleID, v
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				out := cmd.OutOrStdout()
				tw := tabwriter.NewWriter(out, 0, 2, 2, ' ', 0)
				fmt.Fprintln(tw, "STATUS\tNAME\tEXPECTED_MD5")
				for _, e := range view.Files {
					fmt.Fprintf(tw, "%s\t%s\t%s\n", e.Status, termSafe(e.Name), termSafe(e.ExpectedMD5))
				}
				_ = tw.Flush()
				fmt.Fprintf(out, "\n%d matched, %d mismatched, %d missing locally, %d unverified (no published checksum), %d extra local files\n",
					view.Matched, view.Mismatched, view.Missing, view.Unverified, len(view.ExtraLocal))
			} else if err := printJSONFiltered(cmd.OutOrStdout(), view, flags); err != nil {
				return err
			}
			if failOnMismatch && !view.OK {
				return &cliError{code: 6, err: errVerifyMismatch}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&dir, "dir", "", "Local directory holding the downloaded files")
	cmd.Flags().BoolVar(&allowUnverified, "allow-unverified", false, "Treat files without a published checksum but with a matching size as OK")
	cmd.Flags().IntVar(&version, "version", 0, "Article version to verify against (default: DOI .vN suffix, else latest)")
	cmd.Flags().BoolVar(&failOnMismatch, "fail-on-mismatch", false, "Exit 6 when any file does not match")
	return cmd
}

// verifyAgainstDir compares deposit files with the top-level files of dir.
func verifyAgainstDir(dir string, files []fsFile, allowUnverified bool) (verifyView, error) {
	view := verifyView{Dir: dir, Files: make([]verifyEntry, 0, len(files)), ExtraLocal: make([]string, 0)}
	expected := map[string]bool{}
	for _, f := range files {
		base := filepath.Base(f.Name)
		expected[base] = true
		e := verifyEntry{Name: f.Name, ExpectedMD5: f.MD5(), ExpectedSize: f.Size}
		p := filepath.Join(dir, base)
		st, err := os.Stat(p)
		switch {
		case f.IsLinkOnly:
			// Link-only files point at an external URL and are never part of a download.
			e.Status = "link_only"
		case err != nil || st.IsDir():
			e.Status = "missing_local"
			view.Missing++
		default:
			e.LocalSize = st.Size()
			sum, herr := md5File(p)
			if herr != nil {
				return view, fmt.Errorf("hashing %s: %w", p, herr)
			}
			e.LocalMD5 = sum
			switch {
			case e.ExpectedMD5 == "":
				if st.Size() == f.Size {
					e.Status = "unverified"
					view.Unverified++
				} else {
					e.Status = "size_mismatch"
					view.Mismatched++
				}
			case strings.EqualFold(sum, e.ExpectedMD5):
				e.Status = "match"
				view.Matched++
			default:
				e.Status = "mismatch"
				view.Mismatched++
			}
		}
		view.Files = append(view.Files, e)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return view, fmt.Errorf("reading %s: %w", dir, err)
	}
	for _, ent := range entries {
		if ent.Type().IsRegular() && !expected[ent.Name()] {
			view.ExtraLocal = append(view.ExtraLocal, ent.Name())
		}
	}
	sort.Strings(view.ExtraLocal)
	view.OK = view.Mismatched == 0 && view.Missing == 0 && (view.Unverified == 0 || allowUnverified)
	return view, nil
}

func md5File(path string) (string, error) {
	f, err := os.Open(filepath.Clean(path)) // #nosec G304 -- path is a file inside the directory the user asked to verify
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := md5.New() // #nosec G401 -- integrity match against figshare computed_md5, not a security control
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
