// Copyright 2026 Cathryn Lavery and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/payments/mercury/internal/client"
	"github.com/spf13/cobra"
)

const reimbursementsPath = "/spend/reimbursements"
const reimbursementPath = reimbursementsPath + "/{reimbursementId}"

func newReimbursementsCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{Use: "reimbursements", Short: "Manage expense reimbursements"}
	cmd.AddCommand(
		newReimbursementsListCmd(flags), newReimbursementsGetCmd(flags),
		newReimbursementsCreateCmd(flags), newReimbursementsUpdateCmd(flags),
		newReimbursementsCancelCmd(flags),
		newReimbursementsApproveCmd(flags), newReimbursementsDenyCmd(flags),
		newReimbursementsMarkPaidCmd(flags), newReimbursementsUnmarkPaidCmd(flags),
	)
	return cmd
}

func newReimbursementsListCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{Use: "list", Short: "List reimbursements"}
	newSpendListCmd(cmd, flags, "reimbursements", reimbursementsPath)
	return cmd
}

func newReimbursementsGetCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{Use: "get <reimbursementId>", Short: "Get an item from reimbursements"}
	return newSpendGetCmd(cmd, flags, "reimbursements", reimbursementPath, "reimbursementId")
}

func newReimbursementsCreateCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{Use: "create", Short: "Create a reimbursement"}
	newReimbursementsSaveCmd(cmd, flags, http.MethodPost, reimbursementsPath)
	return cmd
}

func newReimbursementsUpdateCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{Use: "update <reimbursementId>", Short: "Update a reimbursement"}
	newReimbursementsSaveCmd(cmd, flags, http.MethodPut, reimbursementPath, "reimbursementId")
	return cmd
}

func newReimbursementsSaveCmd(cmd *cobra.Command, flags *rootFlags, method, path string, pathParams ...string) {
	var amount float64
	var currency, datePaidFor, merchantName, categoryID, notes string
	var stdinBody bool
	update := method == http.MethodPut
	cmd.Flags().Float64Var(&amount, "amount", 0, "Positive amount spent")
	cmd.Flags().StringVar(&currency, "currency", "", "Currency code, such as USD")
	cmd.Flags().StringVar(&datePaidFor, "date-paid-for", "", "Date spent (YYYY-MM-DD)")
	cmd.Flags().StringVar(&merchantName, "merchant-name", "", "Merchant name")
	cmd.Flags().StringVar(&categoryID, "category-id", "", "Expense category ID")
	cmd.Flags().StringVar(&notes, "notes", "", "Reimbursement notes")
	cmd.Flags().BoolVar(&stdinBody, "stdin", false, "Read the full request body as JSON from stdin")
	_ = cmd.Flags().SetAnnotation("stdin", "mcp:hidden", []string{"true"})
	newSpendWriteCmd(cmd, flags, "reimbursements", method, path, func(cmd *cobra.Command, c *client.Client, path string) (any, error) {
		if cmd.Flags().Changed("amount") && (amount <= 0 || math.IsNaN(amount) || math.IsInf(amount, 0)) {
			return nil, fmt.Errorf("--amount must be a finite number greater than 0")
		}
		if cmd.Flags().Changed("date-paid-for") {
			if _, err := time.Parse(time.DateOnly, datePaidFor); err != nil {
				return nil, fmt.Errorf("--date-paid-for must be YYYY-MM-DD: %w", err)
			}
		}
		if stdinBody {
			raw, err := io.ReadAll(cmd.InOrStdin())
			if err != nil {
				return nil, fmt.Errorf("reading stdin: %w", err)
			}
			if !json.Valid(raw) {
				return nil, fmt.Errorf("invalid stdin JSON")
			}
			return json.RawMessage(raw), nil
		}

		var current map[string]json.RawMessage
		if update {
			if flags.dryRun {
				fmt.Fprintln(cmd.ErrOrStderr(), "Unspecified fields are filled from the current reimbursement on a live run.")
			} else {
				// A replacement must preserve the current fields even when a cached response exists.
				c.NoCache = true
				data, err := c.Get(path, nil)
				if err != nil {
					return nil, err
				}
				if err := json.Unmarshal(data, &current); err != nil {
					return nil, fmt.Errorf("reading current reimbursement: %w", err)
				}
				if len(current) == 0 {
					return nil, fmt.Errorf("current reimbursement is empty")
				}
			}
		}
		body := map[string]any{}
		for _, field := range []struct {
			flag, key string
			value     any
			required  bool
		}{
			{"amount", "amount", amount, true},
			{"currency", "currency", currency, true},
			{"date-paid-for", "datePaidFor", datePaidFor, true},
			{"merchant-name", "merchantName", merchantName, true},
			{"category-id", "categoryId", categoryID, false},
			{"notes", "notes", notes, false},
		} {
			if cmd.Flags().Changed(field.flag) {
				body[field.key] = field.value
			} else if value, ok := current[field.key]; ok {
				body[field.key] = value
			} else if field.required && !update && !flags.dryRun {
				return nil, fmt.Errorf("required flag %q not set", field.flag)
			}
		}
		return body, nil
	}, pathParams...)
}

func newReimbursementsApproveCmd(flags *rootFlags) *cobra.Command {
	var requireApproval bool
	cmd := &cobra.Command{Use: "approve <reimbursementId>", Short: "Approve a reimbursement"}
	cmd.Flags().BoolVar(&requireApproval, "require-approval", false, "Request confirmation in Mercury")
	newSpendWriteCmd(cmd, flags, "reimbursements", http.MethodPost, reimbursementPath+"/approve", func(*cobra.Command, *client.Client, string) (any, error) {
		body := map[string]bool{}
		if requireApproval {
			body["requireApproval"] = true
		}
		return body, nil
	}, "reimbursementId")
	// Hide review-state commands from MCP because self-approval can trigger a payout in single-admin orgs.
	cmd.Annotations["mcp:hidden"] = "true"
	return cmd
}

func newReimbursementsDenyCmd(flags *rootFlags) *cobra.Command {
	var reason string
	cmd := &cobra.Command{Use: "deny <reimbursementId>", Short: "Deny a reimbursement"}
	cmd.Flags().StringVar(&reason, "reason", "", "Reason for denying the reimbursement")
	newSpendWriteCmd(cmd, flags, "reimbursements", http.MethodPost, reimbursementPath+"/deny", func(cmd *cobra.Command, _ *client.Client, _ string) (any, error) {
		if cmd.Flags().Changed("reason") {
			return map[string]string{"reason": reason}, nil
		}
		if !flags.dryRun {
			return nil, fmt.Errorf("required flag %q not set", "reason")
		}
		return map[string]string{}, nil
	}, "reimbursementId")
	cmd.Annotations["mcp:hidden"] = "true"
	return cmd
}

func newReimbursementsCancelCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{Use: "cancel <reimbursementId>", Short: "Cancel a reimbursement"}
	return newSpendWriteCmd(cmd, flags, "reimbursements", http.MethodPost, reimbursementPath+"/cancel", nil, "reimbursementId")
}

func newReimbursementsMarkPaidCmd(flags *rootFlags) *cobra.Command {
	var note string
	cmd := &cobra.Command{Use: "mark-paid <reimbursementId>", Short: "Record a reimbursement paid outside Mercury"}
	cmd.Flags().StringVar(&note, "note", "", "Note describing the payment")
	newSpendWriteCmd(cmd, flags, "reimbursements", http.MethodPost, reimbursementPath+"/mark-paid", func(cmd *cobra.Command, _ *client.Client, _ string) (any, error) {
		body := map[string]string{}
		if cmd.Flags().Changed("note") {
			body["note"] = note
		}
		return body, nil
	}, "reimbursementId")
	cmd.Annotations["mcp:hidden"] = "true"
	return cmd
}

func newReimbursementsUnmarkPaidCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{Use: "unmark-paid <reimbursementId>", Short: "Undo a reimbursement payment recorded outside Mercury"}
	newSpendWriteCmd(cmd, flags, "reimbursements", http.MethodPost, reimbursementPath+"/unmark-paid", nil, "reimbursementId")
	cmd.Annotations["mcp:hidden"] = "true"
	return cmd
}

func newSpendListCmd(cmd *cobra.Command, flags *rootFlags, resource, path string) {
	var limit int
	var order, startAt, startAfter, endBefore string
	var all bool
	cmd.Args = cobra.ExactArgs(0)
	cmd.Annotations = map[string]string{"pp:method": http.MethodGet, "pp:path": path, "mcp:read-only": "true"}
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		if cmd.Flags().Changed("order") && order != "asc" && order != "desc" {
			return fmt.Errorf("invalid --order %q: must be asc or desc", order)
		}
		c, err := flags.newClient()
		if err != nil {
			return err
		}
		params := map[string]string{
			"limit": strconv.Itoa(limit), "order": order,
			"start_at": startAt, "start_after": startAfter, "end_before": endBefore,
		}
		data, prov, err := resolvePaginatedRead(cmd.Context(), c, flags, resource, path, params, nil, all, "", "", "")
		if err != nil {
			return classifyAPIError(err, flags)
		}
		return printSpendRead(cmd, flags, extractResponseData(data), prov, resource)
	}
	cmd.Flags().IntVar(&limit, "limit", 0, "Maximum results per page (0 uses the API default)")
	cmd.Flags().StringVar(&order, "order", "", "Sort order (asc or desc)")
	cmd.Flags().StringVar(&startAt, "start-at", "", "Start the page at this ID (inclusive)")
	cmd.Flags().StringVar(&startAfter, "start-after", "", "Start the page after this ID")
	cmd.Flags().StringVar(&endBefore, "end-before", "", "End the page before this ID")
	cmd.Flags().BoolVar(&all, "all", false, "Fetch all pages")
}

func newSpendGetCmd(cmd *cobra.Command, flags *rootFlags, resource, path, idParam string) *cobra.Command {
	cmd.Args = cobra.ExactArgs(1)
	cmd.Annotations = map[string]string{"pp:method": http.MethodGet, "pp:path": path, "mcp:read-only": "true"}
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		c, err := flags.newClient()
		if err != nil {
			return err
		}
		requestPath := replacePathParam(path, idParam, args[0])
		data, prov, err := resolveRead(cmd.Context(), c, flags, resource, false, requestPath, nil, nil)
		if err != nil {
			return classifyAPIError(err, flags)
		}
		return printSpendRead(cmd, flags, data, prov, "")
	}
	return cmd
}

func printSpendRead(cmd *cobra.Command, flags *rootFlags, data json.RawMessage, prov DataProvenance, listField string) error {
	if flags.quiet {
		return nil
	}
	itemsData := data
	unwrapped := false
	if listField != "" {
		var page map[string]json.RawMessage
		if json.Unmarshal(data, &page) == nil && page[listField] != nil {
			itemsData = page[listField]
			unwrapped = true
		}
	}
	var items []json.RawMessage
	count := 1
	if json.Unmarshal(itemsData, &items) == nil {
		count = len(items)
	}
	printProvenance(cmd, count, prov)

	out := cmd.OutOrStdout()
	if flags.csv || wantsHumanTable(out, flags) {
		if unwrapped && flags.selectFields != "" {
			original := flags.selectFields
			defer func() { flags.selectFields = original }()
			selectors := strings.Split(original, ",")
			for i, selector := range selectors {
				prefix, field, ok := strings.Cut(strings.TrimSpace(selector), ".")
				if ok && strings.EqualFold(prefix, listField) {
					selectors[i] = field
				}
			}
			flags.selectFields = strings.Join(selectors, ",")
		}
		return printOutputWithFlags(out, itemsData, flags)
	}
	if flags.asJSON || !isTerminal(out) {
		wrapped, err := wrapWithProvenance(filterSpendResponse(data, flags), prov)
		if err != nil {
			return err
		}
		return printOutput(out, wrapped, true)
	}
	return printOutputWithFlags(out, data, flags)
}

func filterSpendResponse(data json.RawMessage, flags *rootFlags) json.RawMessage {
	if flags.selectFields != "" {
		return filterFields(data, flags.selectFields)
	}
	if flags.compact {
		return compactFields(data)
	}
	return data
}

func newSpendWriteCmd(cmd *cobra.Command, flags *rootFlags, resource, method, path string,
	requestBody func(*cobra.Command, *client.Client, string) (any, error), pathParams ...string,
) *cobra.Command {
	var idempotencyKey string
	cmd.Flags().StringVar(&idempotencyKey, "idempotency-key", "", "Reuse this key to replay a request")
	cmd.Args = cobra.ExactArgs(len(pathParams))
	cmd.Annotations = map[string]string{"pp:method": method, "pp:path": path}
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		c, err := flags.newClient()
		if err != nil {
			return err
		}
		requestPath := path
		for i, param := range pathParams {
			requestPath = replacePathParam(requestPath, param, args[i])
		}
		var body any
		if requestBody != nil {
			body, err = requestBody(cmd, c, requestPath)
			if err != nil {
				var apiError *client.APIError
				if errors.As(err, &apiError) {
					return classifyAPIError(err, flags)
				}
				return err
			}
		}
		key := idempotencyKey
		if key == "" {
			key = "pp-" + randomHex(16)
			if !flags.dryRun && !cmd.Flags().Changed("idempotency-key") {
				fmt.Fprintf(cmd.ErrOrStderr(), "idempotency key: %s (pass --idempotency-key %s to retry safely)\n", key, key)
			}
		}
		headers := map[string]string{"Idempotency-Key": key}
		send := c.PostWithHeaders
		if method == http.MethodPut {
			send = c.PutWithHeaders
		}
		data, status, err := send(requestPath, body, headers)
		if err != nil {
			return classifyAPIError(err, flags)
		}
		if flags.quiet {
			return nil
		}
		out := cmd.OutOrStdout()
		if !flags.asJSON && isTerminal(out) && !flags.dryRun && len(data) > 0 {
			return printOutputWithFlags(out, data, flags)
		}
		envelope := map[string]any{
			"action": strings.ToLower(method), "resource": resource, "path": requestPath,
			"status": status, "success": status >= 200 && status < 300, "idempotency_key": key,
		}
		if flags.dryRun {
			envelope["dry_run"] = true
			envelope["status"] = 0
			envelope["success"] = false
		}
		if filtered := filterSpendResponse(data, flags); json.Valid(filtered) {
			envelope["data"] = filtered
		}
		return flags.printJSON(cmd, envelope)
	}
	return cmd
}
