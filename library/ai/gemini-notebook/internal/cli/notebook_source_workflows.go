// pp:client-call readNotebookSources fetches all pages through the generated HTTP client.
package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

func newNotebookSourceWaitCmd(flags *rootFlags) *cobra.Command {
	var interval, timeout time.Duration
	cmd := &cobra.Command{
		Use:     "wait <notebook-id> <source-id>",
		Short:   "Poll a notebook source until it becomes ACTIVE or fails (--interval, --wait-timeout)",
		Example: "  gemini-notebook-pp-cli sources wait 550e8400-e29b-41d4-a716-446655440000 880e8400-e29b-41d4-a716-446655440222 --wait-timeout 90s --agent",
		Annotations: map[string]string{
			"mcp:read-only":        "true",
			"pp:data-source":       "live",
			"pp:verified-by-proof": "sources-lifecycle-proof.md",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "sources wait")
			}
			if len(args) != 2 {
				return usageErr(fmt.Errorf("pass a notebook ID and a source ID"))
			}
			notebook, err := notebookID(args[0])
			if err != nil {
				return err
			}
			source, err := notebookSourceID(notebook, args[1])
			if err != nil {
				return err
			}
			if interval < time.Second || timeout <= 0 || interval > timeout {
				return usageErr(fmt.Errorf("--interval must be at least 1s and no longer than --wait-timeout"))
			}
			c, err := notebookWorkflowClient(flags)
			if err != nil {
				return err
			}
			ctx, cancel := context.WithTimeout(cmd.Context(), timeout)
			defer cancel()
			path := notebookSourcePath(notebook) + "/" + source
			for {
				raw, err := c.GetNoCache(ctx, path, nil)
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				var current notebookSourceMetadata
				if err := json.Unmarshal(raw, &current); err != nil || current.Name == "" {
					return apiErr(fmt.Errorf("invalid source response for notebooks/%s/sources/%s", notebook, source))
				}
				switch current.State {
				case "ACTIVE":
					return printJSONFilteredKeep(cmd.OutOrStdout(), current, flags, "state", "error")
				case "FAILED", "DELETING":
					if err := flags.printJSON(cmd, current); err != nil {
						return err
					}
					return apiErr(fmt.Errorf("source finished in state %s", current.State))
				}
				timer := time.NewTimer(interval)
				select {
				case <-ctx.Done():
					timer.Stop()
					return apiErr(fmt.Errorf("source was %s at the last poll: %w", current.State, ctx.Err()))
				case <-timer.C:
				}
			}
		},
	}
	cmd.Flags().DurationVar(&interval, "interval", 2*time.Second, "Time between Google processing checks")
	cmd.Flags().DurationVar(&timeout, "wait-timeout", 2*time.Minute, "Maximum time to wait for processing")
	return cmd
}

// pp:data-source live
func newNovelSourcesReadinessCmd(flags *rootFlags) *cobra.Command {
	var maxPages int
	cmd := &cobra.Command{
		Use:     "readiness <notebook-id>",
		Short:   "Summarize ACTIVE, PROCESSING, and FAILED source counts across all pages of a notebook",
		Long:    "Check processing across a notebook. Use sources reconcile to check an expected URL list.",
		Example: "  gemini-notebook-pp-cli sources readiness 550e8400-e29b-41d4-a716-446655440000 --agent",
		Annotations: map[string]string{
			"mcp:read-only":        "true",
			"pp:data-source":       "live",
			"pp:verified-by-proof": "sources-lifecycle-proof.md",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "sources readiness")
			}
			notebook, sources, err := fetchNotebookSourcesForCommand(cmd, flags, args, maxPages)
			if err != nil {
				return err
			}
			counts := notebookSourceStateCounts(sources)
			return printJSONFilteredKeep(cmd.OutOrStdout(), map[string]any{
				"notebook": "notebooks/" + notebook, "total": len(sources),
				"allReady": len(sources) > 0 && counts["ACTIVE"] == len(sources),
				"counts":   counts, "sources": sources,
			}, flags, "state", "error", "originalUrl")
		},
	}
	addNotebookPageBound(cmd, &maxPages)
	return cmd
}

func fetchNotebookSourcesForCommand(cmd *cobra.Command, flags *rootFlags, args []string, maxPages int) (string, []notebookSourceMetadata, error) {
	if len(args) != 1 {
		return "", nil, usageErr(fmt.Errorf("pass exactly one notebook ID"))
	}
	notebook, err := notebookID(args[0])
	if err != nil {
		return "", nil, err
	}
	if err := validateNotebookPageBound(maxPages); err != nil {
		return "", nil, err
	}
	c, err := notebookWorkflowClient(flags)
	if err != nil {
		return "", nil, err
	}
	sources, err := readNotebookSources(cmd.Context(), c, notebook, maxPages)
	return notebook, sources, classifyAPIErrorOnly(err)
}

func notebookSourceStateCounts(sources []notebookSourceMetadata) map[string]int {
	counts := map[string]int{"ACTIVE": 0, "PROCESSING": 0, "FAILED": 0, "DELETING": 0, "STATE_UNSPECIFIED": 0}
	for _, source := range sources {
		state := source.State
		if state == "" {
			state = "STATE_UNSPECIFIED"
		}
		counts[state]++
	}
	return counts
}

type matchedNotebookURL struct {
	URL     string                   `json:"url"`
	Sources []notebookSourceMetadata `json:"sources"`
}

// pp:data-source live
func newNovelSourcesReconcileCmd(flags *rootFlags) *cobra.Command {
	var maxPages int
	var expected []string
	var listPath string
	cmd := &cobra.Command{
		Use:     "reconcile <notebook-id>",
		Short:   "Compare expected URLs (--url, --url-list) against notebook sources to find missing or duplicate entries",
		Long:    "Match expected URLs exactly against Google's originalUrl values. Use sources readiness to review processing states across the notebook.",
		Example: "  gemini-notebook-pp-cli sources reconcile 550e8400-e29b-41d4-a716-446655440000 --url 'https://notebook.googleapis.com/$discovery/rest?version=v1' --agent",
		Annotations: map[string]string{
			"mcp:read-only":        "true",
			"pp:data-source":       "live",
			"mcp:read-flags":       "url-list",
			"pp:verified-by-proof": "sources-lifecycle-proof.md",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "sources reconcile")
			}
			urls, err := expectedNotebookURLs(expected, listPath, cmd.InOrStdin())
			if err != nil {
				return err
			}
			notebook, sources, err := fetchNotebookSourcesForCommand(cmd, flags, args, maxPages)
			if err != nil {
				return err
			}
			byURL := map[string][]notebookSourceMetadata{}
			unknown := 0
			for _, source := range sources {
				if source.OriginalURL == "" {
					unknown++
				} else {
					byURL[source.OriginalURL] = append(byURL[source.OriginalURL], source)
				}
			}
			matched := make([]matchedNotebookURL, 0)
			duplicated := make([]matchedNotebookURL, 0)
			missing := make([]string, 0)
			for _, expectedURL := range urls {
				sources := byURL[expectedURL]
				if len(sources) == 0 {
					missing = append(missing, expectedURL)
					continue
				}
				record := matchedNotebookURL{URL: expectedURL, Sources: sources}
				matched = append(matched, record)
				if len(sources) > 1 {
					duplicated = append(duplicated, record)
				}
			}
			return flags.printJSON(cmd, map[string]any{
				"notebook": "notebooks/" + notebook, "expectedCount": len(urls),
				"matched": matched, "missing": missing, "duplicates": duplicated, "sourcesWithoutURL": unknown,
			})
		},
	}
	cmd.Flags().StringArrayVar(&expected, "url", nil, "Expected HTTP or HTTPS URL (repeatable)")
	cmd.Flags().StringVar(&listPath, "url-list", "", "One URL per line in this file (use - for stdin)")
	addNotebookPageBound(cmd, &maxPages)
	return cmd
}

func expectedNotebookURLs(values []string, path string, stdin io.Reader) ([]string, error) {
	const maxURLs = 500
	const maxListBytes = 2 * 1024 * 1024
	values = slices.Clone(values)
	if path != "" {
		input := stdin
		if path != "-" {
			cleanPath := filepath.Clean(path)
			file, err := os.Open(cleanPath) // #nosec G304 -- user-supplied --url-list path, bounded to 2 MiB
			if err != nil {
				return nil, usageErr(fmt.Errorf("open --url-list: %w", err))
			}
			defer file.Close()
			input = file
		}
		limited := &io.LimitedReader{R: input, N: maxListBytes + 1}
		scanner := bufio.NewScanner(limited)
		for scanner.Scan() {
			value := strings.TrimSpace(scanner.Text())
			if value != "" {
				values = append(values, value)
			}
			if len(values) > maxURLs {
				return nil, usageErr(fmt.Errorf("pass at most %d expected URLs", maxURLs))
			}
		}
		if err := scanner.Err(); err != nil {
			return nil, usageErr(fmt.Errorf("read --url-list: %w", err))
		}
		if limited.N == 0 {
			return nil, usageErr(fmt.Errorf("--url-list exceeds 2 MiB"))
		}
	}
	if len(values) == 0 || len(values) > maxURLs {
		return nil, usageErr(fmt.Errorf("pass between 1 and %d expected URLs with --url or --url-list", maxURLs))
	}
	unique := make([]string, 0, len(values))
	seen := make(map[string]bool)
	for i, value := range values {
		value = strings.TrimSpace(value)
		if !isNotebookWebURL(value) {
			return nil, usageErr(fmt.Errorf("expected URL %d must be a valid HTTP or HTTPS URL without credentials", i+1))
		}
		if !seen[value] {
			seen[value] = true
			unique = append(unique, value)
		}
	}
	return unique, nil
}

func isNotebookWebURL(value string) bool {
	parsed, err := url.ParseRequestURI(value)
	return err == nil && (parsed.Scheme == "https" || parsed.Scheme == "http") && parsed.Hostname() != "" && parsed.User == nil
}
