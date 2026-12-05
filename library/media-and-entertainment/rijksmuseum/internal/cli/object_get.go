// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written: object get / object image / maker get, plus shared search filter flags.
// pp:data-source live

package cli

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/rijksmuseum/internal/cliutil"
)

// searchFilters holds every documented /search/collection filter.
type searchFilters struct {
	title, creator, typ, material, technique, creationDate, description string
	aboutActor, imageAvailable, memberOfSetID, objectNumber             string
}

func (f *searchFilters) params() map[string]string {
	p := map[string]string{
		"title": f.title, "creator": f.creator, "type": f.typ, "material": f.material,
		"technique": f.technique, "creationDate": f.creationDate, "description": f.description,
		"aboutActor": f.aboutActor, "imageAvailable": f.imageAvailable,
		"memberOfSetId": f.memberOfSetID, "objectNumber": f.objectNumber,
	}
	for k, v := range p {
		if strings.TrimSpace(v) == "" {
			delete(p, k)
		}
	}
	return p
}

func (f *searchFilters) validate() error {
	if f.imageAvailable != "" && f.imageAvailable != "true" && f.imageAvailable != "false" {
		return usageErr(fmt.Errorf("invalid value %q for --image-available: must be true or false", f.imageAvailable))
	}
	return nil
}

func zeroHitHint(cmd *cobra.Command, p map[string]string) {
	if p["title"] != "" {
		fmt.Fprintf(cmd.ErrOrStderr(), "hint: titles match keywords in the real titles; try the Dutch title or separate words (e.g. --title Nachtwacht), or --description %q\n", p["title"])
	}
}

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		if objectCmd, _, err := root.Find([]string{"object"}); err == nil && objectCmd != root {
			addNovelCommandIfAbsent(objectCmd, newObjectGetCmd(flags))
			addNovelCommandIfAbsent(objectCmd, newObjectImageCmd(flags))
		}
		if makerCmd, _, err := root.Find([]string{"maker"}); err == nil && makerCmd != root {
			addNovelCommandIfAbsent(makerCmd, newMakerGetCmd(flags))
		}
	})
}

func newObjectGetCmd(flags *rootFlags) *cobra.Command {
	var raw bool
	cmd := &cobra.Command{
		Use:   "get [object-number-or-id]",
		Short: "Resolve an object by object number (SK-C-5) or Linked Data ID into a flat summary",
		Long: "Resolve one collection object into titles, makers, date, type, materials, dimensions, " +
			"description, IIIF image URL, rights and web URL. Accepts an object number like SK-C-5, " +
			"a numeric ID like 200107928, or a full https://id.rijksmuseum.nl/ PID. Use --raw for the Linked Art JSON-LD.",
		Example: strings.Trim(`
  rijksmuseum-pp-cli object get SK-C-5
  rijksmuseum-pp-cli object get 200107928 --agent --select title,maker,date,image_url
  rijksmuseum-pp-cli object get SK-A-2344 --raw`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "ref=SK-C-5"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "object get")
			}
			if len(args) != 1 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("exactly one object number or ID is required, e.g. SK-C-5"))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			id, err := resolveObjectRef(ctx, c, args[0])
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			data, err := fetchEntity(ctx, c, id)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			if raw {
				return printOutput(cmd.OutOrStdout(), data, true)
			}
			s, err := flattenObject(data)
			if err != nil {
				return err
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), s, flags)
			}
			w := cmd.OutOrStdout()
			fmt.Fprintf(w, "%s  %s\n", s.ObjectNumber, s.Title)
			if s.TitleNL != "" {
				fmt.Fprintf(w, "  nl:          %s\n", s.TitleNL)
			}
			for _, kv := range [][2]string{
				{"maker", s.Maker}, {"date", s.Date}, {"type", strings.Join(s.Types, ", ")},
				{"materials", strings.Join(s.Materials, ", ")}, {"dimensions", strings.Join(s.Dimensions, "; ")},
				{"image", s.ImageURL}, {"rights", s.Rights}, {"web", s.WebURL}, {"pid", s.PID},
			} {
				if kv[1] != "" {
					fmt.Fprintf(w, "  %-12s %s\n", kv[0]+":", kv[1])
				}
			}
			if s.Description != "" {
				fmt.Fprintf(w, "\n%s\n", s.Description)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&raw, "raw", false, "Print the raw Linked Art JSON-LD record instead of the flat summary")
	return cmd
}

type imageView struct {
	ObjectNumber string `json:"object_number"`
	Title        string `json:"title"`
	ImageURL     string `json:"image_url"`
	SizedURL     string `json:"sized_url"`
	IIIFInfo     string `json:"iiif_info_url,omitempty"`
	Rights       string `json:"rights,omitempty"`
	SavedTo      string `json:"saved_to,omitempty"`
	Opened       bool   `json:"opened"`
}

func newObjectImageCmd(flags *rootFlags) *cobra.Command {
	var width int
	var out string
	var open bool
	cmd := &cobra.Command{
		Use:   "image [object-number-or-id]",
		Short: "Get an object's IIIF image URL, a sized variant, and optionally download or open it",
		Long: "Print the IIIF image URL for one object plus a sized variant (--width). " +
			"--out downloads the image to a file or directory; --open opens it in the browser. " +
			"Use this command for the image of one known object. Do NOT use it to find many large images; use 'collection wallpapers' instead.",
		Example: strings.Trim(`
  rijksmuseum-pp-cli object image SK-C-5 --width 1200
  rijksmuseum-pp-cli object image SK-C-5 --width 2000 --out ./nightwatch.jpg`, "\n"),
		// Not mcp:read-only: --open launches the OS browser (a side effect agents
		// should be prompted for). --out is dropped from the MCP schema as a
		// filesystem write sink; under MCP read-only mode --open is dropped too.
		Annotations: map[string]string{"mcp:write-flags": "out", "mcp:read-only-unless-flags": "open", "pp:data-source": "live", "pp:happy-args": "ref=SK-C-5;--width=800"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "object image")
			}
			if len(args) != 1 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("exactly one object number or ID is required, e.g. SK-C-5"))
			}
			if width < 0 {
				return usageErr(fmt.Errorf("--width must be >= 0"))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			id, err := resolveObjectRef(ctx, c, args[0])
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			s, err := fetchObject(ctx, c, id)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			if s.ImageURL == "" {
				return notFoundErr(fmt.Errorf("object %s has no digital image", firstNonEmpty(s.ObjectNumber, id)))
			}
			v := imageView{ObjectNumber: s.ObjectNumber, Title: s.Title, ImageURL: s.ImageURL, SizedURL: iiifSized(s.ImageURL, width), Rights: s.Rights}
			if b := iiifBase(s.ImageURL); b != "" {
				v.IIIFInfo = b + "/info.json"
			}
			if out != "" && !cliutil.IsVerifyEnv() {
				dest, err := downloadImage(cmd, flags, v.SizedURL, out, firstNonEmpty(s.ObjectNumber, id))
				if err != nil {
					return err
				}
				v.SavedTo = dest
			}
			if open {
				if cliutil.IsAnyHarness() {
					return writeHarnessRefusal(cmd.OutOrStdout(), flags, "open image in browser")
				}
				if err := checkImageURL(v.SizedURL); err != nil {
					return err
				}
				if err := openBrowser(v.SizedURL); err != nil {
					fmt.Fprintf(cmd.ErrOrStderr(), "could not open browser: %v\n", err)
				} else {
					v.Opened = true
				}
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), v, flags)
			}
			fmt.Fprintln(cmd.OutOrStdout(), v.SizedURL)
			if v.SavedTo != "" {
				fmt.Fprintf(cmd.ErrOrStderr(), "saved %s\n", v.SavedTo)
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&width, "width", 0, "Width in pixels for the sized IIIF URL (0 = full size)")
	cmd.Flags().StringVar(&out, "out", "", "Download the image to this file, or into this directory as <object-number>.jpg")
	cmd.Flags().BoolVar(&open, "open", false, "Open the image in the default browser (prints the URL otherwise)")
	return cmd
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

func safeFileName(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			return r
		}
		return '_'
	}, s)
	if s == "" {
		s = "image"
	}
	return s
}

// downloadImage fetches a IIIF image URL into out (file path or existing directory).
func downloadImage(cmd *cobra.Command, flags *rootFlags, imageURL, out, name string) (string, error) {
	dest := out
	if st, err := os.Stat(out); err == nil && st.IsDir() || strings.HasSuffix(out, string(os.PathSeparator)) {
		if err := os.MkdirAll(out, 0o750); err != nil {
			return "", err
		}
		dest = filepath.Join(out, safeFileName(name)+".jpg")
	}
	if err := checkImageURL(imageURL); err != nil {
		return "", err
	}
	ctx, cancel := boundCtx(cmd.Context(), flags)
	defer cancel()
	if err := iiifLimiter.Wait(ctx); err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, imageURL, nil)
	if err != nil {
		return "", err
	}
	resp, err := imageDownloadClient.Do(req)
	if err != nil {
		return "", apiErr(fmt.Errorf("downloading %s: %w", imageURL, err))
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusTooManyRequests {
		iiifLimiter.OnRateLimit()
		return "", &cliutil.RateLimitError{URL: imageURL}
	}
	if resp.StatusCode != http.StatusOK {
		return "", apiErr(fmt.Errorf("downloading %s: HTTP %d", imageURL, resp.StatusCode))
	}
	iiifLimiter.OnSuccess()
	f, err := os.CreateTemp(filepath.Dir(dest), ".rijksmuseum-image-*")
	if err != nil {
		return "", err
	}
	tmp := f.Name()
	if _, err := io.Copy(f, resp.Body); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return "", fmt.Errorf("downloading %s: %w", imageURL, err)
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	if err := os.Rename(tmp, dest); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	return dest, nil
}

// imageDownloadClient only follows redirects that stay on the IIIF host.
var imageDownloadClient = &http.Client{
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return fmt.Errorf("too many redirects")
		}
		return checkImageURL(req.URL.String())
	},
}

// checkImageURL refuses anything but an https URL on the Rijksmuseum IIIF host
// before the CLI downloads it or hands it to the OS browser launcher.
func checkImageURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() != "iiif.micr.io" {
		return apiErr(fmt.Errorf("refusing non-IIIF image URL %q (expected https://iiif.micr.io/...)", raw))
	}
	return nil
}

// openBrowser hands a validated IIIF image URL to the OS launcher. The URL is
// re-checked here so no caller can pass anything but https://iiif.micr.io/...
func openBrowser(u string) error {
	if err := checkImageURL(u); err != nil {
		return err
	}
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", u).Start() // #nosec G204 -- fixed binary; u validated by checkImageURL
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", u).Start() // #nosec G204 -- fixed binary; u validated by checkImageURL
	default:
		return exec.Command("xdg-open", u).Start() // #nosec G204 -- fixed binary; u validated by checkImageURL
	}
}

func newMakerGetCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "get [maker-id]",
		Short: "Resolve a maker (person or group) by Linked Data ID: name, life dates, ULAN/VIAF/Wikidata/RKD IDs",
		Example: strings.Trim(`
  rijksmuseum-pp-cli maker get 2103429
  rijksmuseum-pp-cli maker get https://id.rijksmuseum.nl/2103429 --agent`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "id=2103429"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "maker get")
			}
			if len(args) != 1 || !isNumericID(args[0]) {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("a numeric maker ID is required, e.g. 2103429 (see 'object get' makers[].id)"))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			m, err := fetchMaker(cmd.Context(), c, args[0])
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), m, flags)
			}
			w := cmd.OutOrStdout()
			fmt.Fprintf(w, "%s (%s)\n", m.Name, m.RecordType)
			if m.Born != "" || m.Died != "" {
				fmt.Fprintf(w, "  life: %s - %s\n", m.Born, m.Died)
			}
			for _, k := range []string{"ulan", "viaf", "wikidata", "rkd"} {
				if v := m.Authorities[k]; v != "" {
					fmt.Fprintf(w, "  %-9s %s\n", k+":", v)
				}
			}
			fmt.Fprintf(w, "  pid:      %s\n", m.PID)
			return nil
		},
	}
	return cmd
}
