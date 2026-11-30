package cli

import (
	"encoding/json"
	"fmt"
	"github.com/spf13/cobra"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type inventoryVersion struct {
	Kind        string `json:"kind"`
	Name        string `json:"name"`
	DisplayName string `json:"displayName,omitempty"`
	State       string `json:"state,omitempty"`
}

type inventoryChange struct {
	Kind   string            `json:"kind"`
	Name   string            `json:"name"`
	Change string            `json:"change"`
	Before *inventoryVersion `json:"before,omitempty"`
	After  *inventoryVersion `json:"after,omitempty"`
}

// pp:data-source local
func newNovelNotebooksInventoryDiffCmd(flags *rootFlags) *cobra.Command {
	var beforePath, afterPath string
	cmd := &cobra.Command{
		Use:     "inventory-diff",
		Short:   "Compare two saved notebook metadata inventories (--before, --after) offline for added, removed, or updated items",
		Long:    "Compare two saved scans made with the same Google account and notebook selection. Use notebooks inventory to capture current metadata.",
		Example: "  gemini-notebook-pp-cli notebooks inventory-diff --before notebooks-monday.json --after notebooks-friday.json --agent",
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "local",
			"mcp:hidden":     "true",
			"pp:happy-args":  "--before=testdata/inventory-before.json;--after=testdata/inventory-after.json",
		},
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "notebooks inventory-diff")
			}
			before, err := loadNotebookInventory(beforePath, "--before")
			if err != nil {
				return err
			}
			after, err := loadNotebookInventory(afterPath, "--after")
			if err != nil {
				return err
			}
			if before.Selection.Ownership != after.Selection.Ownership || !slices.Equal(before.Selection.Notebooks, after.Selection.Notebooks) {
				return usageErr(fmt.Errorf("the inventory selections differ; compare snapshots captured with the same selection"))
			}
			changes, err := diffNotebookInventories(before, after)
			if err != nil {
				return usageErr(err)
			}
			return printJSONFilteredKeep(cmd.OutOrStdout(), map[string]any{"selection": after.Selection, "changeCount": len(changes), "changes": changes}, flags, "before", "after", "state")
		},
	}
	cmd.Flags().StringVar(&beforePath, "before", "", "Path to the earlier complete inventory JSON")
	cmd.Flags().StringVar(&afterPath, "after", "", "Path to the later complete inventory JSON")
	return cmd
}

func loadNotebookInventory(path, flag string) (notebookInventory, error) {
	var snapshot notebookInventory
	if path == "" {
		return snapshot, usageErr(fmt.Errorf("%s is required", flag))
	}
	cleanPath := filepath.Clean(path)
	file, err := os.Open(cleanPath) // #nosec G304 -- user-supplied --before/--after inventory snapshot path, bounded to 32 MiB
	if err != nil {
		return snapshot, usageErr(fmt.Errorf("open %s: %w", flag, err))
	}
	defer file.Close()
	const maxInventoryBytes = 32 * 1024 * 1024
	data, err := io.ReadAll(io.LimitReader(file, maxInventoryBytes+1))
	if err != nil || len(data) > maxInventoryBytes {
		return snapshot, usageErr(fmt.Errorf("read %s: inventory must be readable and at most 32 MiB", flag))
	}
	var envelope struct {
		Results json.RawMessage `json:"results"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		return snapshot, usageErr(fmt.Errorf("%s must contain an inventory JSON object", flag))
	}
	if len(envelope.Results) > 0 {
		data = envelope.Results
	}
	if err := json.Unmarshal(data, &snapshot); err != nil || snapshot.Version != 1 || !snapshot.Complete || snapshot.Notebooks == nil {
		return snapshot, usageErr(fmt.Errorf("%s must contain a complete version 1 inventory (use notebooks inventory --json without field filters)", flag))
	}
	selection, _, err := notebookInventorySelection(snapshot.Selection.Ownership, snapshot.Selection.Notebooks)
	if err != nil {
		return snapshot, err
	}
	snapshot.Selection = selection
	return snapshot, nil
}

func inventoryVersions(snapshot notebookInventory) (map[string]inventoryVersion, error) {
	entries := make(map[string]inventoryVersion)
	for _, record := range snapshot.Notebooks {
		n := record.Notebook
		id, err := notebookID(n.Name)
		if err != nil || n.Name != "notebooks/"+id || record.Sources == nil {
			return nil, fmt.Errorf("inventory has an invalid or incomplete notebook record")
		}
		if _, exists := entries[n.Name]; exists {
			return nil, fmt.Errorf("inventory repeats notebook %q", n.Name)
		}
		entries[n.Name] = inventoryVersion{Kind: "notebook", Name: n.Name, DisplayName: n.DisplayName}
		for _, source := range record.Sources {
			if !strings.HasPrefix(source.Name, n.Name+"/sources/") {
				return nil, fmt.Errorf("inventory has a source outside its notebook")
			}
			if _, err := notebookSourceID(id, source.Name); err != nil {
				return nil, err
			}
			if _, exists := entries[source.Name]; exists {
				return nil, fmt.Errorf("inventory repeats source %q", source.Name)
			}
			entries[source.Name] = inventoryVersion{Kind: "source", Name: source.Name, DisplayName: source.DisplayName, State: source.State}
		}
	}
	if len(snapshot.Selection.Notebooks) > 0 {
		if len(snapshot.Notebooks) != len(snapshot.Selection.Notebooks) {
			return nil, fmt.Errorf("inventory is missing selected notebooks")
		}
		for _, id := range snapshot.Selection.Notebooks {
			if _, exists := entries["notebooks/"+id]; !exists {
				return nil, fmt.Errorf("inventory is missing a selected notebook")
			}
		}
	}
	return entries, nil
}

func diffNotebookInventories(before, after notebookInventory) ([]inventoryChange, error) {
	previous, err := inventoryVersions(before)
	if err != nil {
		return nil, err
	}
	current, err := inventoryVersions(after)
	if err != nil {
		return nil, err
	}
	changes := make([]inventoryChange, 0)
	for name, old := range previous {
		now, exists := current[name]
		switch {
		case !exists:
			changes = append(changes, inventoryChange{Kind: old.Kind, Name: name, Change: "removed", Before: &old})
		case old != now:
			changes = append(changes, inventoryChange{Kind: old.Kind, Name: name, Change: "updated", Before: &old, After: &now})
		}
	}
	for name, now := range current {
		if _, exists := previous[name]; !exists {
			changes = append(changes, inventoryChange{Kind: now.Kind, Name: name, Change: "added", After: &now})
		}
	}
	slices.SortFunc(changes, func(a, b inventoryChange) int { return strings.Compare(a.Name, b.Name) })
	return changes, nil
}
