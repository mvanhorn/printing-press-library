// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live
// pp:client-call

package cli

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/capturekit/internal/cliutil"
)

type markdownFile struct {
	URL     string `json:"url"`
	File    string `json:"file,omitempty"`
	Status  string `json:"status"` // written, unchanged, failed
	Title   string `json:"title,omitempty"`
	Bytes   int    `json:"bytes,omitempty"`
	SHA256  string `json:"content_sha256,omitempty"`
	Credits int    `json:"credits"`
	Error   string `json:"error,omitempty"`
}

type markdownView struct {
	Dir           string         `json:"dir"`
	Written       int            `json:"written"`
	Unchanged     int            `json:"unchanged"`
	Failed        int            `json:"failed"`
	Credits       int            `json:"credits"`
	Files         []markdownFile `json:"files"`
	FetchFailures []fetchFailure `json:"fetch_failures,omitempty"`
}

// markdownPath maps a URL to <dir>/<host>/<path>-<hash>.md ("index" for the
// root); hash is the first 8 hex characters of the canonical URL's SHA-256.
func markdownPath(dir, pageURL string) string {
	u, _ := url.Parse(canonicalURL(pageURL))
	host := "page"
	if u != nil {
		host = firstNonEmpty(slugify(strings.TrimPrefix(u.Hostname(), "www."), 80), "page")
	}
	return filepath.Join(dir, host, urlPathSlug(pageURL, u, 120, "index")+".md")
}

// yamlString quotes a value for YAML front matter (JSON strings are valid YAML).
func yamlString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// renderMarkdownDoc builds the file: front matter with provenance, then the body.
func renderMarkdownDoc(pageURL, title, description, fetchedAt, sum, body string) []byte {
	var b strings.Builder
	b.WriteString("---\n")
	b.WriteString("url: " + yamlString(pageURL) + "\n")
	if title != "" {
		b.WriteString("title: " + yamlString(title) + "\n")
	}
	if description != "" {
		b.WriteString("description: " + yamlString(description) + "\n")
	}
	b.WriteString("fetched_at: " + yamlString(fetchedAt) + "\n")
	b.WriteString("source: \"capturekit /v1/content (defuddle)\"\n")
	b.WriteString("content_sha256: " + yamlString(sum) + "\n")
	b.WriteString("---\n\n")
	b.WriteString(strings.TrimSpace(body))
	b.WriteString("\n")
	return []byte(b.String())
}

// existingContentHash reads content_sha256 from a file's front matter.
func existingContentHash(p string) string {
	f, err := os.Open(filepath.Clean(p))
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for i := 0; sc.Scan() && i < 20; i++ {
		line := sc.Text()
		if i > 0 && line == "---" {
			break
		}
		if v, ok := strings.CutPrefix(line, "content_sha256: "); ok {
			var s string
			if json.Unmarshal([]byte(v), &s) == nil {
				return s
			}
			return strings.Trim(v, `"`)
		}
	}
	return ""
}

func newNovelMarkdownCmd(flags *rootFlags) *cobra.Command {
	var flagDir, flagFile string
	var flagForce bool

	cmd := &cobra.Command{
		Use:   "markdown [url...]",
		Short: "Turn URLs into Markdown files with provenance front matter; unchanged pages keep their files (each URL still costs 1 credit).",
		Long: `Fetch each URL's main content as Markdown (content with include_markdown and
Defuddle cleanup, 1 credit per URL) and write <dir>/<host>/<path>-<hash>.md with
YAML front matter: url, title, description, fetched_at, source and
content_sha256. A file whose content hash is unchanged is not rewritten, so
indexers can skip it; --force rewrites anyway. URLs come from the
arguments, --file or - for stdin.

Use this command to turn one or more URLs into Markdown files on disk for
LLM or RAG ingestion. Do NOT use this command for the raw metadata and links
JSON of a page; use 'content' instead. Do NOT use it to detect metadata or
link changes; use 'page-diff' instead.`,
		Example: strings.Trim(`
  capturekit-pp-cli markdown https://capturekit.dev --dir corpus --json
  capturekit-pp-cli markdown https://capturekit.dev https://capturekit.dev/pricing --dir corpus
  capturekit-pp-cli markdown --file docs-urls.txt --dir kb --force`, "\n"),
		Annotations: map[string]string{
			"pp:data-source":     "live",
			"pp:happy-args":      "url=https://capturekit.dev;--dir=corpus",
			"pp:live-happy-path": "true",
			"mcp:write-flags":    "dir",
			"mcp:read-flags":     "file",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "markdown")
			}
			urls, err := readURLInputs(cmd, args, flagFile)
			if err != nil {
				return err
			}
			if len(urls) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("markdown needs at least one URL (arguments, --file, or - for stdin)"))
			}
			if strings.TrimSpace(flagDir) == "" {
				return usageErr(fmt.Errorf("--dir must name a folder"))
			}
			if cliutil.IsDogfoodEnv() && len(urls) > 1 {
				urls = urls[:1]
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := workCtx(cmd, flags)
			defer cancel()
			view := markdownView{Dir: flagDir, Files: make([]markdownFile, 0, len(urls))}
			var fatal error
			for _, u := range urls {
				item := markdownFile{URL: u}
				if fatal != nil {
					item.Status, item.Error = "failed", "skipped after a fatal API error"
					view.Files = append(view.Files, item)
					continue
				}
				data, err := ckGetJSON(ctx, c, "/v1/content", map[string]string{"url": u, "include_markdown": "true", "use_defuddle": "true"}, "markdown")
				if err != nil {
					item.Status, item.Error = "failed", apiErrorText(err)
					if isFatalAPIError(err) {
						fatal = err
					}
					view.Files = append(view.Files, item)
					continue
				}
				item.Credits = 1
				m, err := decodeObject(data)
				if err != nil {
					item.Status, item.Error = "failed", err.Error()
					view.Files = append(view.Files, item)
					continue
				}
				md := contentMarkdown(m)
				if strings.TrimSpace(md) == "" {
					item.Status, item.Error = "failed", "the content answer has no Markdown for this page"
					view.Files = append(view.Files, item)
					continue
				}
				item.Title = strings.TrimSpace(stringAt(m, "data.metadata.title"))
				item.SHA256 = sha256Hex([]byte(strings.TrimSpace(md)))
				item.File = markdownPath(flagDir, u)
				if !flagForce && existingContentHash(item.File) == item.SHA256 {
					item.Status = "unchanged"
					view.Files = append(view.Files, item)
					continue
				}
				doc := renderMarkdownDoc(storeURL(u), item.Title, strings.TrimSpace(stringAt(m, "data.metadata.description")), nowTS(), item.SHA256, md)
				if err := writeOutputFile(item.File, doc); err != nil {
					item.Status, item.Error = "failed", err.Error()
				} else {
					item.Status, item.Bytes = "written", len(doc)
				}
				view.Files = append(view.Files, item)
			}
			for _, f := range view.Files {
				view.Credits += f.Credits
				switch f.Status {
				case "written":
					view.Written++
				case "unchanged":
					view.Unchanged++
				default:
					view.Failed++
					view.FetchFailures = append(view.FetchFailures, fetchFailure{Input: f.URL, Error: f.Error})
				}
			}
			if view.Failed > 0 {
				warnf(cmd.ErrOrStderr(), "%d of %d URLs failed; %d written, %d unchanged", view.Failed, len(urls), view.Written, view.Unchanged)
			}
			rows := make([]map[string]any, 0, len(view.Files))
			for _, f := range view.Files {
				rows = append(rows, map[string]any{"status": f.Status, "file": f.File, "title": truncate(f.Title, 50), "error": truncate(f.Error, 60)})
			}
			if err := emitResult(cmd, flags, view, rows, ""); err != nil {
				return err
			}
			if fatal != nil {
				return classifyAPIErrorOnly(fatal)
			}
			if view.Written+view.Unchanged == 0 {
				return apiErr(fmt.Errorf("no Markdown file was produced"))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&flagDir, "dir", "corpus", "Folder that receives <host>/<path>-<hash>.md files")
	cmd.Flags().StringVar(&flagFile, "file", "", "File with one URL per line (# comments allowed)")
	cmd.Flags().BoolVar(&flagForce, "force", false, "Rewrite files even when the content hash is unchanged")
	return cmd
}
