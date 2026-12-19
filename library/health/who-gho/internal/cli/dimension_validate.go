// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

// The GHO API answers an unknown dimension code with HTTP 200 and an empty
// list, so `dimensions values TYPO` would look like a dimension with no
// values. This hook checks the code against /Dimension first and returns a
// usage error (exit 2) naming the valid lookup command.

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		parent, _, err := root.Find([]string{"dimensions"})
		if err != nil || parent == nil || parent.Name() != "dimensions" {
			return
		}
		for _, sub := range parent.Commands() {
			if sub.Name() != "values" || sub.RunE == nil {
				continue
			}
			inner := sub.RunE
			sub.RunE = func(cmd *cobra.Command, args []string) error {
				if len(args) > 0 && args[0] != "" && !dryRunOK(flags) {
					if err := validateDimensionCode(cmd, flags, args[0]); err != nil {
						return err
					}
				}
				return inner(cmd, args)
			}
		}
	})
}

// validateDimensionCode returns a usage error when code is not a GHO dimension.
// Lookup failures are not treated as invalid input: the wrapped command runs
// and reports the API error itself.
func validateDimensionCode(cmd *cobra.Command, flags *rootFlags, code string) error {
	c, err := flags.newClient()
	if err != nil {
		return nil
	}
	data, err := c.Get(cmd.Context(), "/Dimension", map[string]string{"$select": "Code"})
	if err != nil {
		return nil
	}
	var rows []struct {
		Code string `json:"Code"`
	}
	if decodeODataRows(data, &rows) != nil || len(rows) == 0 {
		return nil
	}
	for _, r := range rows {
		if strings.EqualFold(r.Code, code) {
			return nil
		}
	}
	return usageErr(fmt.Errorf("unknown dimension %q: list valid codes with: who-gho-pp-cli dimensions list", code))
}
