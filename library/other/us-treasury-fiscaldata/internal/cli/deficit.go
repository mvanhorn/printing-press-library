// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"github.com/spf13/cobra"
)

func newNovelDeficitCmd(flags *rootFlags) *cobra.Command {

	cmd := &cobra.Command{
		Use:         "deficit",
		Short:       "Federal deficit answers from the Monthly Treasury Statement",
		Example:     "  us-treasury-fiscaldata-pp-cli deficit ytd --agent",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:parent-group": "true", "pp:typed-exit-codes": "0,2"},
		RunE:        parentNoSubcommandRunE(flags),
	}
	addNovelCommandIfAbsent(cmd, newNovelDeficitYtdCmd(flags))
	return cmd
}
