package cli

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/spf13/cobra"
)

type notebookSelection struct {
	Ownership string   `json:"ownership"`
	Notebooks []string `json:"notebooks,omitempty"`
}

type notebookInventoryRecord struct {
	Notebook notebookMetadata         `json:"notebook"`
	Counts   map[string]int           `json:"counts"`
	Sources  []notebookSourceMetadata `json:"sources"`
}

type notebookInventory struct {
	Version   int                       `json:"version"`
	Complete  bool                      `json:"complete"`
	Selection notebookSelection         `json:"selection"`
	Notebooks []notebookInventoryRecord `json:"notebooks"`
}

func notebookInventorySelection(ownership string, ids []string) (notebookSelection, string, error) {
	selection := notebookSelection{Ownership: ownership}
	var filter string
	switch ownership {
	case "all":
	case "owned":
		filter = "notebook.is_owner = true"
	case "shared":
		filter = "notebook.is_owner = false"
	default:
		return selection, "", usageErr(fmt.Errorf("--ownership must be all, owned, or shared"))
	}
	if len(ids) > 0 && filter != "" {
		return selection, "", usageErr(fmt.Errorf("--notebook and an ownership filter cannot be combined"))
	}
	for _, id := range ids {
		notebook, err := notebookID(id)
		if err != nil {
			return selection, "", err
		}
		selection.Notebooks = append(selection.Notebooks, notebook)
	}
	slices.Sort(selection.Notebooks)
	selection.Notebooks = slices.Compact(selection.Notebooks)
	return selection, filter, nil
}

// pp:data-source live
func newNovelNotebooksInventoryCmd(flags *rootFlags) *cobra.Command {
	var ownership string
	var ids []string
	var maxPages, maxNotebooks int
	cmd := &cobra.Command{
		Use:     "inventory",
		Short:   "Export a complete metadata inventory of notebooks and sources (--ownership, --notebook)",
		Long:    "Fetch selected notebooks and their sources. Use notebooks inventory-diff to compare saved scans.",
		Example: "  gemini-notebook-pp-cli notebooks inventory --ownership owned --json",
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
		},
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "notebooks inventory")
			}
			if err := validateNotebookPageBound(maxPages); err != nil {
				return err
			}
			if maxNotebooks < 1 || maxNotebooks > 500 {
				return usageErr(fmt.Errorf("--max-notebooks must be between 1 and 500"))
			}
			selection, filter, err := notebookInventorySelection(ownership, ids)
			if err != nil {
				return err
			}
			if len(selection.Notebooks) > maxNotebooks {
				return usageErr(fmt.Errorf("notebook selection exceeds --max-notebooks=%d", maxNotebooks))
			}
			c, err := notebookWorkflowClient(flags)
			if err != nil {
				return err
			}
			var notebooks []notebookMetadata
			if len(selection.Notebooks) == 0 {
				notebooks, err = readNotebookPages[notebookMetadata](cmd.Context(), c, notebookListPath, "notebooks", filter, maxPages)
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
			} else {
				for _, id := range selection.Notebooks {
					raw, err := c.GetNoCache(cmd.Context(), notebookListPath+"/"+id, nil)
					if err != nil {
						return classifyAPIError(cmd.OutOrStdout(), err, flags)
					}
					var notebook notebookMetadata
					if err := json.Unmarshal(raw, &notebook); err != nil || notebook.Name != "notebooks/"+id {
						return apiErr(fmt.Errorf("invalid notebook response for the requested notebook"))
					}
					notebooks = append(notebooks, notebook)
				}
			}
			if len(notebooks) > maxNotebooks {
				return usageErr(fmt.Errorf("found %d notebooks, exceeding --max-notebooks=%d; narrow the selection or increase the bound", len(notebooks), maxNotebooks))
			}
			inventory := notebookInventory{
				Version: 1, Complete: true, Selection: selection,
				Notebooks: make([]notebookInventoryRecord, 0, len(notebooks)),
			}
			for _, notebook := range notebooks {
				id, err := notebookID(notebook.Name)
				if err != nil || notebook.Name != "notebooks/"+id {
					return apiErr(fmt.Errorf("Google returned an invalid notebook resource name"))
				}
				sources, err := readNotebookSources(cmd.Context(), c, id, maxPages)
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				for index := range sources {
					sources[index].Error = nil
				}
				inventory.Notebooks = append(inventory.Notebooks, notebookInventoryRecord{
					Notebook: notebook, Counts: notebookSourceStateCounts(sources), Sources: sources,
				})
			}
			if _, err := inventoryVersions(inventory); err != nil {
				return apiErr(err)
			}
			return flags.printJSON(cmd, inventory)
		},
	}
	cmd.Flags().StringVar(&ownership, "ownership", "all", "Select all, owned, or shared notebooks")
	cmd.Flags().StringArrayVar(&ids, "notebook", nil, "Select a notebook by ID or resource name (repeatable)")
	cmd.Flags().IntVar(&maxNotebooks, "max-notebooks", 50, "Maximum number of notebooks in the inventory (1–500)")
	addNotebookPageBound(cmd, &maxPages)
	return cmd
}
