package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/capcut/internal/cliutil"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/spf13/cobra"
)

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		auth := capcutGroup(root, "auth", "Manage CapCut authentication")
		capcutReplaceCommand(auth, capcutLoginCmd(flags))
		capcutReplaceCommand(root, capcutLoginCmd(flags))
		for _, cmd := range auth.Commands() {
			if cmd.Name() == "setup" {
				auth.RemoveCommand(cmd)
			}
		}
		capcutGroup(root, "account", "Verify the connected CapCut account").AddCommand(capcutAccountCmd(flags))
		capcutGroup(root, "tools", "Discover the official CapCut MCP tools").AddCommand(capcutToolsCmd(flags))
		capcutGroup(root, "templates", "Search the CapCut template catalog").AddCommand(capcutTemplateFindCmd(flags), capcutTemplateStatusCmd(flags))
		capcutGroup(root, "materials", "Search CapCut creative materials").AddCommand(capcutMaterialsCmd(flags))
		capcutGroup(root, "drafts", "Inspect CapCut drafts").AddCommand(capcutDraftGetCmd(flags))
		capcutGroup(root, "credits", "Inspect CapCut generation quotes").AddCommand(capcutEstimateCmd(flags))
	})
}

func capcutGroup(root *cobra.Command, name, short string) *cobra.Command {
	for _, existing := range root.Commands() {
		if existing.Name() == name {
			return existing
		}
	}
	group := &cobra.Command{Use: name, Short: short}
	root.AddCommand(group)
	return group
}

func capcutReplaceCommand(parent, replacement *cobra.Command) {
	for _, existing := range parent.Commands() {
		if existing.Name() == replacement.Name() {
			parent.RemoveCommand(existing)
			break
		}
	}
	parent.AddCommand(replacement)
}

type capcutRequest func(context.Context, *capcutConnection) (any, error)

func capcutRun(cmd *cobra.Command, flags *rootFlags, protected bool, request capcutRequest) error {
	ctx, cancel := boundCtx(cmd.Context(), flags)
	defer cancel()
	if cliutil.IsDogfoodEnv() {
		var cancelDogfood context.CancelFunc
		ctx, cancelDogfood = context.WithTimeout(ctx, 24*time.Second)
		defer cancelDogfood()
	}
	connection, err := capcutConnect(ctx, flags, protected)
	if err != nil {
		return err
	}
	defer connection.client.Close()
	value, err := request(ctx, connection)
	if err != nil {
		return err
	}
	return flags.printJSON(cmd, value)
}

func capcutLiveAnnotation() map[string]string {
	return map[string]string{"mcp:read-only": "true", "pp:data-source": "live"}
}

// pp:data-source live
func capcutAccountCmd(flags *rootFlags) *cobra.Command {
	return &cobra.Command{
		Use: "status", Short: "Verify OAuth access and read the CapCut profile",
		Example:     "  capcut-pp-cli account status --json",
		Annotations: capcutLiveAnnotation(),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return usageErr(errors.New("account status does not accept arguments"))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "account status")
			}
			return capcutRun(cmd, flags, true, func(ctx context.Context, c *capcutConnection) (any, error) {
				return c.call(ctx, "capcut_get_profile", map[string]any{"OSName": capcutOSName()})
			})
		},
	}
}

// pp:data-source live
func capcutToolsCmd(flags *rootFlags) *cobra.Command {
	var schema string
	cmd := &cobra.Command{
		Use: "list", Short: "List the current CapCut tool catalog and optionally show one schema",
		Example:     "  capcut-pp-cli tools list --json\n  capcut-pp-cli tools list --schema capcut_template_search --json",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return usageErr(errors.New("tools list accepts --schema TOOL_NAME, without positional arguments"))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "tools list")
			}
			return capcutRun(cmd, flags, false, func(ctx context.Context, c *capcutConnection) (any, error) {
				catalog, err := c.client.ListTools(ctx, mcp.ListToolsRequest{})
				if err != nil {
					return nil, capcutMCPError("list CapCut tools", err)
				}
				if schema != "" {
					for _, tool := range catalog.Tools {
						if tool.Name == schema {
							return tool, nil
						}
					}
					return nil, usageErr(fmt.Errorf("unknown CapCut tool %q", schema))
				}
				names := make([]string, 0, len(catalog.Tools))
				for _, tool := range catalog.Tools {
					names = append(names, tool.Name)
				}
				return map[string]any{"server": c.server, "protocol_version": c.protocol, "tools": names, "count": len(names)}, nil
			})
		},
	}
	cmd.Flags().StringVar(&schema, "schema", "", "Show the published input and output schema for this tool")
	return cmd
}

type capcutSearchState struct {
	SearchID   string `json:"search_id"`
	Status     string `json:"status"`
	Terminal   *bool  `json:"terminal"`
	Total      int    `json:"total"`
	NextPollMS int    `json:"next_poll_after_ms"`
	Error      string `json:"error"`
}

// pp:data-source live
func capcutTemplateFindCmd(flags *rootFlags) *cobra.Command {
	var count int
	var wait bool
	cmd := &cobra.Command{
		Use: "find [query]", Short: "Find templates for a text brief and retrieve matching results",
		Example: "  capcut-pp-cli templates find 'Minimal vertical product showcase' --count 3 --json",
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "<query>=Minimal vertical product showcase;--count=3",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "templates find")
			}
			query := strings.TrimSpace(strings.Join(args, " "))
			if query == "" || count < 1 || count > 10 {
				return usageErr(errors.New("templates find requires a text query and --count between 1 and 10"))
			}
			return capcutRun(cmd, flags, true, func(ctx context.Context, c *capcutConnection) (any, error) {
				started, err := c.call(ctx, "capcut_template_search", capcutToolArguments(map[string]any{"query": query, "count": count}))
				if err != nil {
					return nil, err
				}
				if !wait {
					return started, nil
				}
				var state capcutSearchState
				if err := json.Unmarshal(started, &state); err != nil {
					return nil, fmt.Errorf("parse CapCut search state: %w", err)
				}
				if !capcutTemplateID(state.SearchID) {
					return nil, errors.New("CapCut returned a missing or invalid search ID")
				}
				return c.followTemplateSearch(ctx, state, true)
			})
		},
	}
	cmd.Flags().IntVar(&count, "count", 5, "Maximum number of templates requested, from 1 through 10")
	cmd.Flags().BoolVar(&wait, "wait", true, "Wait for results; use --wait=false to return the search ID immediately")
	return cmd
}

// pp:data-source live
func capcutTemplateStatusCmd(flags *rootFlags) *cobra.Command {
	var wait bool
	cmd := &cobra.Command{
		Use: "status [search-id]", Short: "Check a CapCut template search and retrieve completed results",
		Example:     `  capcut-pp-cli templates status "$CAPCUT_SEARCH_ID" --wait --json`,
		Annotations: map[string]string{"pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "templates status")
			}
			if len(args) != 1 || !capcutTemplateID(args[0]) {
				return usageErr(errors.New("templates status requires the search UUID returned by templates find"))
			}
			return capcutRun(cmd, flags, true, func(ctx context.Context, c *capcutConnection) (any, error) {
				return c.followTemplateSearch(ctx, capcutSearchState{SearchID: args[0]}, wait)
			})
		},
	}
	cmd.Flags().BoolVar(&wait, "wait", false, "Wait for an in-progress search to finish")
	return cmd
}

func (c *capcutConnection) followTemplateSearch(ctx context.Context, state capcutSearchState, wait bool) (json.RawMessage, error) {
	searchID := state.SearchID
	args := capcutToolArguments(map[string]any{"search_id": searchID})
	for {
		delay := time.Duration(state.NextPollMS) * time.Millisecond
		if delay > 0 {
			timer := time.NewTimer(max(300*time.Millisecond, min(30*time.Second, delay)))
			select {
			case <-ctx.Done():
				timer.Stop()
				return nil, fmt.Errorf("search %s is pending; resume with templates status %s: %w", searchID, searchID, ctx.Err())
			case <-timer.C:
			}
		}
		polled, err := c.call(ctx, "capcut_template_search_poll_v2", args)
		if err != nil {
			return nil, fmt.Errorf("search %s: %w", searchID, err)
		}
		if err := json.Unmarshal(polled, &state); err != nil {
			return nil, fmt.Errorf("search %s: %w", searchID, err)
		}
		switch state.Status {
		case "failed":
			return nil, fmt.Errorf("CapCut search %s failed: %s", searchID, cliutil.SanitizeErrorBody(state.Error))
		case "succeeded":
			if state.Total == 0 {
				var payload map[string]json.RawMessage
				if err := json.Unmarshal(polled, &payload); err != nil {
					return nil, err
				}
				payload["templates"] = json.RawMessage(`[]`)
				return json.Marshal(payload)
			}
			return c.call(ctx, "templates_preview_v2", args)
		case "running":
			if !wait {
				return polled, nil
			}
			state.NextPollMS = max(300, state.NextPollMS)
		default:
			return nil, fmt.Errorf("CapCut returned an unexpected search status for %s", searchID)
		}
	}
}

// pp:data-source live
func capcutMaterialsCmd(flags *rootFlags) *cobra.Command {
	var materialType string
	var count int
	cmd := &cobra.Command{
		Use: "find [query]", Short: "Find CapCut music, effects and other creative material",
		Example: "  capcut-pp-cli materials find 'subtle warm cinematic' --type filter --count 2 --json",
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "<query>=subtle warm cinematic;--type=filter;--count=2",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "materials find")
			}
			query := strings.TrimSpace(strings.Join(args, " "))
			if !supportedMaterial(materialType) || count < 1 || count > 20 || query == "" {
				return usageErr(errors.New("materials find requires a query, a supported --type and --count between 1 and 20"))
			}
			return capcutRun(cmd, flags, true, func(ctx context.Context, c *capcutConnection) (any, error) {
				return c.call(ctx, "search_capcut_material", capcutToolArguments(map[string]any{"prompt": query, "type": materialType, "top_n": count}))
			})
		},
	}
	cmd.Flags().StringVar(&materialType, "type", "", "Catalog type: music, sound_effect, font, text_effect, text_template, video_effect, face_effect, transition or filter")
	cmd.Flags().IntVar(&count, "count", 5, "Maximum materials requested, from 1 through 20")
	return cmd
}

func supportedMaterial(value string) bool {
	switch value {
	case "music", "sound_effect", "font", "text_effect", "text_template", "video_effect", "face_effect", "transition", "filter":
		return true
	default:
		return false
	}
}

// pp:data-source live
func capcutDraftGetCmd(flags *rootFlags) *cobra.Command {
	return &cobra.Command{
		Use: "get [session-id]", Short: "Retrieve a CapCut cloud draft snapshot",
		Example:     `  capcut-pp-cli drafts get "$CAPCUT_DRAFT_SESSION_ID" --json`,
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "drafts get")
			}
			if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
				return usageErr(errors.New("drafts get requires an existing CapCut draft session ID"))
			}
			return capcutRun(cmd, flags, true, func(ctx context.Context, c *capcutConnection) (any, error) {
				return c.call(ctx, "get_stdraft_snapshot", capcutToolArguments(map[string]any{"session_id": args[0]}))
			})
		},
	}
}

// pp:data-source live
func capcutEstimateCmd(flags *rootFlags) *cobra.Command {
	var input string
	cmd := &cobra.Command{
		Use: "estimate", Short: "Ask CapCut for the current credit quote for a generation request",
		Example:     "  capcut-pp-cli credits estimate --input examples/estimate-request.json --json",
		Annotations: map[string]string{"mcp:hidden": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "credits estimate")
			}
			if len(args) != 0 || input == "" {
				return usageErr(errors.New("credits estimate requires --input with CapCut quote parameters"))
			}
			var quote map[string]any
			if err := capcutReadJSON(input, &quote); err != nil {
				return usageErr(err)
			}
			if quote == nil {
				return usageErr(errors.New("credit quote parameters must contain a JSON object"))
			}
			if err := capcutValidateInput("capcut_estimate_generation_credits", capcutToolArguments(quote)); err != nil {
				return usageErr(err)
			}
			return capcutRun(cmd, flags, true, func(ctx context.Context, c *capcutConnection) (any, error) {
				pricing, err := c.call(ctx, "capcut_estimate_generation_credits", quote)
				if err != nil {
					return nil, err
				}
				delete(quote, "OSName")
				delete(quote, "platform")
				return map[string]any{"request": quote, "quote": pricing}, nil
			})
		},
	}
	cmd.Flags().StringVar(&input, "input", "", "JSON file containing media_type, parameters and reference_assets")
	return cmd
}
