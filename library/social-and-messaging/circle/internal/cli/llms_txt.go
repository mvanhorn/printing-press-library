// Copyright 2026 Cathryn Lavery and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/circle/internal/client"
	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/circle/internal/config"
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

// llmsTxtHTTPClient is the public, unauthenticated client. NewPlainHTTPClient
// applies --timeout, --ca-cert, and --tls-server-name and does not attach
// Circle API credentials.
func llmsTxtHTTPClient(flags *rootFlags) (*http.Client, error) {
	if flags == nil {
		return nil, configErr(fmt.Errorf("missing flags"))
	}
	cfg, err := config.Load(flags.configPath)
	if err != nil {
		return nil, configErr(err)
	}
	flags.applyTLSFlags(cfg)
	hc, err := client.NewPlainHTTPClient(flags.timeout, cfg)
	if err != nil {
		return nil, configErr(err)
	}
	return hc, nil
}

// fetchLlmsTxt fetches the llms.txt document from api.circle.so.
// No authentication is required; the endpoint is public.
func fetchLlmsTxt(ctx context.Context, flags *rootFlags) (string, error) {
	hc, err := llmsTxtHTTPClient(flags)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, llmsTxtSourceURL, nil)
	if err != nil {
		return "", fmt.Errorf("building llms.txt request: %w", err)
	}
	req.Header.Set("User-Agent", "circle-pp-cli")
	resp, err := hc.Do(req)
	if err != nil {
		return "", fmt.Errorf("fetching %s: %w", llmsTxtSourceURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", llmsTxtStatusError(resp)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("reading llms.txt response: %w", err)
	}
	return string(body), nil
}

// llmsTxtStatusError keeps the HTTP status on a typed API error so callers
// can map it to the CLI exit codes without matching the error text.
func llmsTxtStatusError(resp *http.Response) error {
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	return &client.APIError{
		Method:     http.MethodGet,
		Path:       llmsTxtSourceURL,
		StatusCode: resp.StatusCode,
		Body:       truncate(strings.TrimSpace(string(raw)), 512),
	}
}

func classifyLlmsTxtError(w io.Writer, err error, flags *rootFlags) error {
	if err == nil {
		return nil
	}
	var typed *cliError
	if errors.As(err, &typed) {
		return err
	}
	var apiErrVal *client.APIError
	if errors.As(err, &apiErrVal) {
		classified := llmsTxtStatusExit(apiErrVal)
		writeAPIErrorEnvelope(w, flags, classified, ExitCode(classified))
		return classified
	}
	return classifyAPIError(w, err, flags)
}

func llmsTxtStatusExit(api *client.APIError) error {
	switch api.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden:
		return authErr(api)
	case http.StatusNotFound:
		return notFoundErr(api)
	case http.StatusTooManyRequests:
		return rateLimitErr(api)
	default:
		return apiErr(api)
	}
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
			content, err := fetchLlmsTxt(ctx, flags)
			if err != nil {
				return classifyLlmsTxtError(cmd.OutOrStdout(), err, flags)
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
