// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"
)

// emitRows prints machine output through the generated filters, or a human
// table built from the same rows. empty is printed only in human mode.
func emitRows(cmd *cobra.Command, flags *rootFlags, rows any, empty string) error {
	if !wantsHumanTable(cmd.OutOrStdout(), flags) {
		return printJSONFiltered(cmd.OutOrStdout(), rows, flags)
	}
	data, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	var items []map[string]any
	if err := json.Unmarshal(data, &items); err != nil {
		return printJSONFiltered(cmd.OutOrStdout(), rows, flags)
	}
	if len(items) == 0 {
		fmt.Fprintln(cmd.OutOrStdout(), empty)
		return nil
	}
	return printAutoTable(cmd.OutOrStdout(), items)
}
