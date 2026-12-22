package cli

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/spf13/cobra"
)

const tagsQuery = `query GetHouseholdTransactionTags($search: String, $limit: Int, $bulkParams: BulkTransactionDataParams) {
  householdTransactionTags(search: $search, limit: $limit, bulkParams: $bulkParams) {
    id
    name
    color
    order
    transactionCount
  }
}`

func newTagsCmd() *cobra.Command {
	var jsonOut bool
	var search string
	var limit int
	cmd := &cobra.Command{
		Use:   "tags",
		Short: "List household transaction tags and transaction counts.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			vars := map[string]any{"limit": limit}
			if search != "" {
				vars["search"] = search
			}
			data, err := graphql("GetHouseholdTransactionTags", tagsQuery, vars)
			if err != nil {
				return err
			}
			if jsonOut {
				return printJSON(data)
			}
			rows := [][]string{}
			for _, v := range asSlice(data["householdTransactionTags"]) {
				tag := asMap(v)
				rows = append(rows, []string{str(tag["name"]), str(tag["transactionCount"]), str(tag["id"])})
			}
			sortRows(rows, 0)
			return table([]string{"Tag", "Transactions", "ID"}, rows)
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "Output raw JSON")
	cmd.Flags().StringVar(&search, "search", "", "Search tags by name")
	cmd.Flags().IntVar(&limit, "limit", 200, "Maximum tags to fetch")
	cmd.AddCommand(newTagCreateCmd())
	return cmd
}

const createTagMutation = `mutation Common_CreateTransactionTag($input: CreateTransactionTagInput!) {
  createTransactionTag(input: $input) {
    tag { id }
    errors { message }
  }
}`

var tagColorPattern = regexp.MustCompile("^#[0-9a-fA-F]{6}$")

const householdTagLimit = 1000

func readHouseholdTags() ([]any, error) {
	data, err := graphql("GetHouseholdTransactionTags", tagsQuery, map[string]any{"limit": householdTagLimit})
	if err != nil {
		return nil, err
	}
	tags, ok := data["householdTransactionTags"].([]any)
	if !ok {
		return nil, fmt.Errorf("cannot verify a complete household tag list")
	}
	return tags, nil
}

func checkTagName(tags []any, name string) error {
	if len(tags) >= householdTagLimit {
		return fmt.Errorf("cannot check for duplicates with a potentially truncated tag list")
	}
	for _, row := range tags {
		existing, _ := asMap(row)["name"].(string)
		if strings.TrimSpace(existing) == "" {
			return fmt.Errorf("missing household tag name")
		}
		if strings.EqualFold(strings.TrimSpace(existing), name) {
			return fmt.Errorf("tag %q already exists", name)
		}
	}
	return nil
}

func verifyCreatedTag(tags []any, id, name, color string) (map[string]any, error) {
	for _, row := range tags {
		tag := asMap(row)
		if tag["id"] == id && tag["name"] == name && strings.EqualFold(str(tag["color"]), color) {
			return tag, nil
		}
	}
	return nil, fmt.Errorf("could not verify tag %s by ID, name and color. Check tags before retrying", id)
}

func newTagCreateCmd() *cobra.Command {
	var name, color string
	var yes bool
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Preview a new household transaction tag.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			name = strings.TrimSpace(name)
			if name == "" || !tagColorPattern.MatchString(color) {
				return fmt.Errorf("provide a nonempty name and a color in #RRGGBB format")
			}
			tags, err := readHouseholdTags()
			if err != nil {
				return err
			}
			if err := checkTagName(tags, name); err != nil {
				return err
			}
			const op = "Common_CreateTransactionTag"
			vars := map[string]any{"input": map[string]any{"name": name, "color": color}}
			if !yes {
				return printDryRun(op, vars)
			}
			result, err := graphql(op, createTagMutation, vars)
			if err != nil {
				return fmt.Errorf("check tags before retrying creation: %w", err)
			}
			root := asMap(result["createTransactionTag"])
			if msg := payloadErrors(root["errors"]); msg != "" {
				return fmt.Errorf("create tag: %s", msg)
			}
			id, _ := asMap(root["tag"])["id"].(string)
			if id == "" {
				return fmt.Errorf("creation unconfirmed, check tags before retrying")
			}
			tags, err = readHouseholdTags()
			if err != nil {
				return fmt.Errorf("created tag %s, verification failed: %w", id, err)
			}
			tag, err := verifyCreatedTag(tags, id, name, color)
			if err != nil {
				return err
			}
			return printJSON(tag)
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "Unique tag name")
	cmd.Flags().StringVar(&color, "color", "#1348A5", "Tag color in #RRGGBB format")
	cmd.Flags().BoolVar(&yes, "yes", false, "Create the tag after reviewing the preview")
	return cmd
}
