// Copyright 2026 Cathryn Lavery and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

// llmsTxtSourceURL is the public URL for Circle's LLM context document.
// It is a var (not const) so tests can substitute a local test server address.
var llmsTxtSourceURL = "https://api.circle.so/llms.txt"

// llmsTxtEntry represents a parsed link entry from the llms.txt document.
type llmsTxtEntry struct {
	Text        string `json:"text"`
	URL         string `json:"url"`
	Description string `json:"description,omitempty"`
	Section     string `json:"section,omitempty"`
}

// llmsTxtResult is the structured JSON output of the llms-txt command.
type llmsTxtResult struct {
	SourceURL string         `json:"source_url"`
	Title     string         `json:"title,omitempty"`
	Entries   []llmsTxtEntry `json:"entries"`
	Content   string         `json:"content"`
}

// fetchLlmsTxt fetches the llms.txt document from api.circle.so.
// No authentication is required; the endpoint is public.
func fetchLlmsTxt(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, llmsTxtSourceURL, nil)
	if err != nil {
		return "", fmt.Errorf("building llms.txt request: %w", err)
	}
	req.Header.Set("User-Agent", "circle-pp-cli")
	hc := &http.Client{
		Timeout:   30 * time.Second,
		Transport: http.DefaultTransport,
	}
	resp, err := hc.Do(req)
	if err != nil {
		return "", fmt.Errorf("fetching %s: %w", llmsTxtSourceURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("unexpected status %d from %s", resp.StatusCode, llmsTxtSourceURL)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("reading llms.txt response: %w", err)
	}
	return string(body), nil
}

// parseLlmsTxt parses the markdown-style llms.txt content into a structured
// result. It extracts the top-level H1 title, H2 section headings, and
// bullet-link entries of the form "- [Text](URL)" and "- [Text](URL): Description".
func parseLlmsTxt(content, sourceURL string) llmsTxtResult {
	result := llmsTxtResult{
		SourceURL: sourceURL,
		Content:   content,
		Entries:   []llmsTxtEntry{},
	}
	currentSection := ""
	scanner := bufio.NewScanner(strings.NewReader(content))
	for scanner.Scan() {
		line := scanner.Text()
		stripped := strings.TrimSpace(line)
		// Top-level H1 title (first occurrence only)
		if strings.HasPrefix(stripped, "# ") && result.Title == "" {
			result.Title = strings.TrimPrefix(stripped, "# ")
			continue
		}
		// H2 section headings
		if strings.HasPrefix(stripped, "## ") {
			currentSection = strings.TrimPrefix(stripped, "## ")
			continue
		}
		// Bullet entries: "- [Text](URL)" or "- [Text](URL): Description"
		if !strings.HasPrefix(stripped, "- [") {
			continue
		}
		entry := parseLlmsTxtEntry(stripped[2:], currentSection)
		if entry.URL != "" {
			result.Entries = append(result.Entries, entry)
		}
	}
	return result
}

// parseLlmsTxtEntry parses a single "[Text](URL)" or "[Text](URL): Description"
// token (the part after the leading "- ") into an llmsTxtEntry.
func parseLlmsTxtEntry(token, section string) llmsTxtEntry {
	// Find the closing bracket and the opening paren: "[Text]("
	closeBracket := strings.Index(token, "](")
	if closeBracket < 1 {
		return llmsTxtEntry{}
	}
	text := token[1:closeBracket] // drop leading "["
	rest := token[closeBracket+2:]
	closeParen := strings.Index(rest, ")")
	if closeParen < 0 {
		return llmsTxtEntry{}
	}
	entryURL := rest[:closeParen]
	description := ""
	after := strings.TrimSpace(rest[closeParen+1:])
	if strings.HasPrefix(after, ": ") {
		description = strings.TrimPrefix(after, ": ")
	}
	return llmsTxtEntry{
		Text:        text,
		URL:         entryURL,
		Description: description,
		Section:     section,
	}
}

func newNovelLlmsTxtCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "llms-txt",
		Short: "Fetch the Circle LLM context document from api.circle.so/llms.txt",
		Long: `Fetch and display the Circle LLM context document.

The document at https://api.circle.so/llms.txt lists Circle's developer
documentation in a machine-readable format designed for LLM consumption.
No authentication is required; the endpoint is public.

In human mode the raw document text is printed. With --json the document
is parsed into a structured envelope with title, entries (text, url,
description, section), and the original content string.`,
		Example: strings.TrimSpace(`
  circle-pp-cli llms-txt
  circle-pp-cli llms-txt --json
  circle-pp-cli llms-txt --agent`),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "llms-txt")
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			content, err := fetchLlmsTxt(ctx)
			if err != nil {
				return err
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				result := parseLlmsTxt(content, llmsTxtSourceURL)
				return printJSONFiltered(cmd.OutOrStdout(), result, flags)
			}
			_, err = fmt.Fprint(cmd.OutOrStdout(), content)
			return err
		},
	}
	return cmd
}
