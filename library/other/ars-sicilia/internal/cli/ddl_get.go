// pp:client-call
// Replaces generator-emitted stub: real implementation in internal/icaroclient.

package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

func newDdlGetCmd(flags *rootFlags) *cobra.Command {
	var flagData string
	cmd := &cobra.Command{
		Use:     "get <legisl> <numero>",
		Short:   "Scarica un singolo documento da ddl.",
		Example: "  ars-sicilia-pp-cli ddl get 18 1500 --json",
		Args:    cobra.MaximumNArgs(2),
		Annotations: map[string]string{
			"pp:endpoint":   "ddl.get",
			"mcp:read-only": "true",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) < 2 {
				if dryRunOK(flags) || cliIsVerify() {
					return cmd.Help()
				}
				return usageErr(fmt.Errorf("richiesti 2 argomenti: <legisl> e <numero>"))
			}
			legisl, err := atoiArg(args[0], "legisl")
			if err != nil {
				return err
			}
			numero, err := atoiArg(args[1], "numero")
			if err != nil {
				return err
			}
			// Sotto alcuni numeri il portale tiene atti distinti (18/1145):
			// --data ne sceglie uno, come --anno su `leggi get`.
			data, err := dataPresentazione(flagData)
			if err != nil {
				return err
			}
			var extra map[string]string
			if data != "" {
				extra = map[string]string{"data": data}
			}
			return runGetExtra(cmd, flags, "ddl", legisl, numero, extra)
		},
	}
	cmd.Flags().StringVar(&flagData, "data", "", "Data di presentazione (YYYY-MM-DD), per scegliere fra atti distinti con lo stesso numero.")
	return cmd
}
