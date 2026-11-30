package cli

// pp:data-source live
// pp:client-call

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/vista"
	"github.com/spf13/cobra"
)

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		root.AddCommand(newVistaRemote(flags))
	})
}

func vistaInput(raw string) (map[string]any, error) {
	var input map[string]any
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber()
	if !json.Valid([]byte(raw)) {
		return nil, fmt.Errorf("--input must be a JSON object")
	}
	if err := dec.Decode(&input); err != nil {
		return nil, fmt.Errorf("--input must be a JSON object: %w", err)
	}
	if input == nil {
		return nil, fmt.Errorf("--input must be a JSON object, not null")
	}
	return input, nil
}

func newVistaAPICallCmd(flags *rootFlags) *cobra.Command {
	var raw string
	var confirm, week, month bool
	cmd := &cobra.Command{
		Use: "call [operation]", Short: "Call a typed Vista Social operation; writes preview by default",
		Long:        "Call an operation by its OpenAPI operation ID, path or MCP capability name. Read operations use the configured REST key or official OAuth MCP. Writes print a preview until --confirm is explicitly supplied. Facebook Groups support planning and reminders only; public comment replies depend on the network and account permissions.",
		Example:     "  vistasocial-pp-cli api call me --agent\n  vistasocial-pp-cli api call profilesSearch --input '{}' --agent\n  vistasocial-pp-cli api call inboxActions --input '{\"action\":\"reply\",\"inbox_id\":\"resolved-from-inbox\",\"conversation_id\":\"resolved-from-inbox\",\"message\":\"Gracias\"}' --agent",
		Annotations: map[string]string{"pp:data-source": "live", "pp:preview-happy-path": "true", "pp:happy-args": "operation=me"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "api call")
			}
			if len(args) != 1 {
				return usageErr(fmt.Errorf("provide one operation; run 'api operations --agent' to discover IDs"))
			}
			op, ok := vista.Lookup(args[0])
			if !ok {
				return usageErr(fmt.Errorf("unknown operation %q; run 'api operations --agent'", args[0]))
			}
			input, err := vistaInput(raw)
			if err != nil {
				return usageErr(err)
			}
			if week && month {
				return usageErr(fmt.Errorf("choose only one of --last-7-days or --last-30-days"))
			}
			if week || month {
				days := 7
				if month {
					days = 30
				}
				props, _ := op.Schema["properties"].(map[string]any)
				from, to := "from_date", "to_date"
				if _, ok := props[from]; !ok {
					from, to = "date_from", "date_to"
				}
				if _, ok := props[from]; !ok {
					return usageErr(fmt.Errorf("operation %s has no supported date-window fields; pass its documented fields through --input", op.OperationID))
				}
				today := time.Now().UTC()
				input[from] = today.AddDate(0, 0, -days+1).Format("2006-01-02")
				input[to] = today.Format("2006-01-02")
			}
			if err := vista.ValidateInput(op, input); err != nil {
				return usageErr(err)
			}
			if !op.ReadOnly && !(confirm || flags.yes) {
				return flags.printJSON(cmd, map[string]any{"preview": true, "operation": op.OperationID, "tool": op.Tool, "input": input, "requires_confirmation": true})
			}
			if !op.ReadOnly && cliutil.IsAnyHarness() {
				return usageErr(fmt.Errorf("write execution is disabled under verification and dogfood harnesses"))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			var data json.RawMessage
			if op.ReadOnly {
				data, _, err = c.PostQueryWithParams(ctx, op.Path, nil, input)
			} else {
				data, _, err = c.Post(ctx, op.Path, input)
			}
			if err != nil {
				return classifyAPIError(cmd.ErrOrStderr(), err, flags)
			}
			return flags.printJSON(cmd, data)
		},
	}
	cmd.Flags().StringVar(&raw, "input", "{}", "JSON object using the operation's documented request fields")
	cmd.Flags().BoolVar(&confirm, "confirm", false, "Execute the exact state-changing request after reviewing its preview")
	cmd.Flags().BoolVar(&week, "last-7-days", false, "Use the last seven UTC calendar dates for a supported report operation")
	cmd.Flags().BoolVar(&month, "last-30-days", false, "Use the last thirty UTC calendar dates for a supported report operation")
	return cmd
}

func newVistaOperationsCmd(flags *rootFlags) *cobra.Command {
	return &cobra.Command{Use: "operations", Short: "List the embedded operation IDs, MCP names and read/write effects", Example: "  vistasocial-pp-cli api operations --agent", Annotations: map[string]string{"pp:data-source": "computed", "mcp:read-only": "true"}, RunE: func(cmd *cobra.Command, args []string) error {
		if dryRunOK(flags) {
			return writeDryRun(cmd.OutOrStdout(), flags, "api operations")
		}
		return flags.printJSON(cmd, vista.Operations())
	}}
}

func newVistaRemote(flags *rootFlags) *cobra.Command {
	group := &cobra.Command{Use: "remote", Short: "Discover and call the official hosted Vista Social MCP", Example: "  vistasocial-pp-cli remote tools --agent", Annotations: map[string]string{"pp:parent-group": "true"}, RunE: parentNoSubcommandRunE(flags)}
	tools := &cobra.Command{Use: "tools", Short: "Discover the complete live MCP tool catalog with request schemas", Example: "  vistasocial-pp-cli remote tools --agent", Annotations: map[string]string{"pp:data-source": "live", "mcp:read-only": "true"}, RunE: func(cmd *cobra.Command, args []string) error {
		if dryRunOK(flags) {
			return writeDryRun(cmd.OutOrStdout(), flags, "remote tools")
		}
		rt, err := vista.NewRuntime(flags.configPath)
		if err != nil {
			return authErr(err)
		}
		ctx, cancel := boundCtx(cmd.Context(), flags)
		defer cancel()
		list, err := rt.Tools(ctx)
		if err != nil {
			return classifyAPIErrorOnly(err)
		}
		return flags.printJSON(cmd, list)
	}}
	var raw string
	var confirm bool
	call := &cobra.Command{Use: "call [tool]", Short: "Call a remote MCP tool; unknown and writable tools preview first", Long: "Known read-only catalog tools can execute directly. Other tools preview without contacting the server until --confirm is supplied. No OAuth credential or external write is created by a preview.", Example: "  vistasocial-pp-cli remote call whoami --input '{}' --agent", Annotations: map[string]string{"pp:data-source": "live", "pp:preview-happy-path": "true", "pp:happy-args": "tool=whoami"}, RunE: func(cmd *cobra.Command, args []string) error {
		if dryRunOK(flags) {
			return writeDryRun(cmd.OutOrStdout(), flags, "remote call")
		}
		if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
			return usageErr(fmt.Errorf("provide one tool name from 'remote tools --agent'"))
		}
		input, err := vistaInput(raw)
		if err != nil {
			return usageErr(err)
		}
		op, known := vista.Lookup(args[0])
		read := known && op.ReadOnly
		if known {
			if err := vista.ValidateInput(op, input); err != nil {
				return usageErr(err)
			}
		}
		if !read && !(confirm || flags.yes) {
			return flags.printJSON(cmd, map[string]any{"preview": true, "tool": args[0], "input": input, "requires_confirmation": true})
		}
		if !read && cliutil.IsAnyHarness() {
			return usageErr(fmt.Errorf("write execution is disabled under verification and dogfood harnesses"))
		}
		rt, err := vista.NewRuntime(flags.configPath)
		if err != nil {
			return authErr(err)
		}
		ctx, cancel := boundCtx(cmd.Context(), flags)
		defer cancel()
		data, err := rt.Call(ctx, args[0], input)
		if err != nil {
			return classifyAPIErrorOnly(err)
		}
		return flags.printJSON(cmd, data)
	}}
	call.Flags().StringVar(&raw, "input", "{}", "JSON object matching the live MCP tool's input schema")
	call.Flags().BoolVar(&confirm, "confirm", false, "Execute the exact tool call after reviewing its preview")
	group.AddCommand(tools, call)
	return group
}
