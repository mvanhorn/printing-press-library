package cli

import (
	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/vista"
	"github.com/spf13/cobra"
)

// Keep generated local learning and resource commands on the same OAuth-scoped
// database as the historical snapshot layer. No token is used as a filename.
func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		previous := root.PersistentPreRunE
		root.PersistentPreRunE = func(cmd *cobra.Command, args []string) error {
			if previous != nil {
				if err := previous(cmd, args); err != nil {
					return err
				}
			}
			if dryRunOK(flags) || cliutil.IsAnyHarness() {
				return nil
			}
			scope, err := vista.ScopeKey(flags.configPath)
			if err != nil {
				return nil
			}
			defaultDBScopeState.Lock()
			defaultDBScopeState.hash = scope
			defaultDBScopeState.legacyHash = ""
			defaultDBScopeState.claimSuppressed = true
			defaultDBScopeState.Unlock()
			return nil
		}
	})
}
