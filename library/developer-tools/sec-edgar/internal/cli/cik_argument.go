// Copyright 2026 Chris Drit and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

// resolveCIKArgument accepts a positional CIK or --cik and rejects ambiguity
// before a client is created. Both forms use the SEC commands' normalization.
func resolveCIKArgument(cmd *cobra.Command, args []string, flags *rootFlags) (string, error) {
	fail := func(reason string) (string, error) {
		usage := cmd.CommandPath() + " <cik> | " + cmd.CommandPath() + " --cik <cik>"
		if flags.asJSON {
			if err := printJSONFiltered(cmd.OutOrStdout(), map[string]string{"error": reason, "usage": usage}, flags); err != nil {
				return "", err
			}
		}
		return "", usageErr(fmt.Errorf("%s\nUsage: %s", reason, usage))
	}
	if len(args) > 1 {
		return fail("expected at most one positional cik")
	}
	flagValue, err := cmd.Flags().GetString("cik")
	if err != nil {
		return "", err
	}
	flagSet := cmd.Flags().Changed("cik")
	if len(args) == 0 && !flagSet {
		return fail("cik is required")
	}
	normalize := func(raw string) (string, error) {
		digits := strings.TrimPrefix(strings.ToUpper(strings.TrimSpace(raw)), "CIK")
		if digits == "" || strings.IndexFunc(digits, func(r rune) bool { return r < '0' || r > '9' }) >= 0 {
			return "", fmt.Errorf("CIK must contain digits, optionally prefixed with CIK")
		}
		return padCIK(raw)
	}
	var cik string
	if flagSet {
		cik, err = normalize(flagValue)
		if err != nil {
			return fail(err.Error())
		}
	}
	if len(args) == 1 {
		positional, err := normalize(args[0])
		if err != nil {
			return fail(err.Error())
		}
		if flagSet && positional != cik {
			return fail("positional cik conflicts with --cik")
		}
		cik = positional
	}
	return cik, nil
}
