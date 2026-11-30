package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/ai/gemini-notebook/internal/client"
	"github.com/spf13/cobra"
)

const notebookListPath = "/v1/notebooks"

var notebookResourceID = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

type notebookMetadata struct {
	Name        string `json:"name"`
	DisplayName string `json:"displayName,omitempty"`
	CreateTime  string `json:"createTime,omitempty"`
}

type notebookSourceMetadata struct {
	Name        string          `json:"name"`
	DisplayName string          `json:"displayName,omitempty"`
	CreateTime  string          `json:"createTime,omitempty"`
	OriginalURL string          `json:"originalUrl,omitempty"`
	MIMEType    string          `json:"mimeType,omitempty"`
	State       string          `json:"state,omitempty"`
	Error       json.RawMessage `json:"error,omitempty"`
}

func notebookID(value string) (string, error) {
	id := strings.TrimPrefix(value, "notebooks/")
	if !notebookResourceID.MatchString(id) {
		return "", usageErr(fmt.Errorf("invalid notebook ID %q; use an ID or notebooks/ID", value))
	}
	return id, nil
}

func notebookSourceID(notebook, value string) (string, error) {
	id := strings.TrimPrefix(value, "notebooks/"+notebook+"/sources/")
	if !notebookResourceID.MatchString(id) {
		return "", usageErr(fmt.Errorf("invalid source ID %q; use an ID or its resource name in the selected notebook", value))
	}
	return id, nil
}

func notebookSourcePath(notebook string) string {
	return notebookListPath + "/" + notebook + "/sources"
}

func readNotebookSources(ctx context.Context, c *client.Client, notebook string, maxPages int) ([]notebookSourceMetadata, error) {
	return readNotebookPages[notebookSourceMetadata](ctx, c, notebookSourcePath(notebook), "sources", "", maxPages)
}

func readNotebookPages[T any](ctx context.Context, c *client.Client, path, key, filter string, maxPages int) ([]T, error) {
	params := map[string]string{"pageSize": "100"}
	if filter != "" {
		params["filter"] = filter
	}
	items := make([]T, 0)
	seen := make(map[string]bool)
	for page := 0; page < maxPages; page++ {
		data, err := c.GetNoCache(ctx, path, params)
		if err != nil {
			return nil, err
		}
		var payload map[string]json.RawMessage
		if err := json.Unmarshal(data, &payload); err != nil || payload == nil {
			return nil, fmt.Errorf("invalid collection response for %s", path)
		}
		if records, exists := payload[key]; exists {
			var more []T
			if err := json.Unmarshal(records, &more); err != nil {
				return nil, fmt.Errorf("invalid %s in collection response: %w", key, err)
			}
			items = append(items, more...)
		}
		var token string
		if next, exists := payload["nextPageToken"]; exists {
			if err := json.Unmarshal(next, &token); err != nil {
				return nil, fmt.Errorf("invalid page token in collection response: %w", err)
			}
		}
		if token == "" {
			return items, nil
		}
		if seen[token] {
			return nil, fmt.Errorf("Google repeated a page token for %s", path)
		}
		seen[token] = true
		params["pageToken"] = token
	}
	return nil, fmt.Errorf("%s exceeded --max-pages-per-collection=%d; increase the limit to obtain a complete result", path, maxPages)
}

func notebookWorkflowClient(flags *rootFlags) (*client.Client, error) {
	c, err := flags.newClient()
	if err != nil {
		return nil, err
	}
	c.NoCache = true
	return c, nil
}

func addNotebookPageBound(cmd *cobra.Command, maxPages *int) {
	cmd.Flags().IntVar(maxPages, "max-pages-per-collection", 20, "Maximum pages to fetch per collection (1–100)")
}

func validateNotebookPageBound(maxPages int) error {
	if maxPages < 1 || maxPages > 100 {
		return usageErr(fmt.Errorf("--max-pages-per-collection must be between 1 and 100"))
	}
	return nil
}
