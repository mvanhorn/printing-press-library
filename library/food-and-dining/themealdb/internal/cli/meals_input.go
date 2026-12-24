// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

// mealSelector is one mutually exclusive TheMealDB selector flag and its value.
type mealSelector struct {
	flag  string
	value string
}

// requireOneMealSelector enforces TheMealDB's one-selector rule for
// search.php (name or letter) and filter.php (ingredient, category or area).
// The free API does not combine selectors, so sending two would return rows
// that ignore one of them. Validation runs before any request or dry-run
// preview. Verify and dogfood harnesses may run a bare command, so zero
// selectors is waived there the same way required flags are.
func requireOneMealSelector(cmd *cobra.Command, flags *rootFlags, selectors ...mealSelector) error {
	var set, names []string
	for _, s := range selectors {
		names = append(names, "--"+s.flag)
		if strings.TrimSpace(s.value) != "" {
			set = append(set, "--"+s.flag)
		}
	}
	switch {
	case len(set) > 1:
		return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("%s accepts exactly one of %s; got %s", cmd.CommandPath(), strings.Join(names, ", "), strings.Join(set, " and "))))
	case len(set) == 0 && !requiredInputWaived():
		return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("%s requires exactly one of %s", cmd.CommandPath(), strings.Join(names, ", "))))
	}
	return nil
}
