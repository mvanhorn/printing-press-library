// pp:client-call
package cli

import "github.com/spf13/cobra"

// supportiMultimediali sono le voci di "Tipo supporto multimediale" nella
// maschera 205multimedia.jsp. Le opere multimediali non hanno un archivio loro:
// stanno nel catalogo 205, e a distinguerle dai libri è solo questo campo.
const supportiMultimediali = "CD O DVD O VIDEO O FLOPPY O AUDIO"

// soloMultimediali aggiunge il filtro sul supporto. Un'espressione grezza
// scavalca i parametri, quindi il filtro va messo dentro l'espressione.
func soloMultimediali(params map[string]string, isisRaw string) (map[string]string, string) {
	if isisRaw != "" {
		return params, "(" + isisRaw + ") E ((" + supportiMultimediali + ").SEGNAT)"
	}
	params["supporto"] = supportiMultimediali
	return params, ""
}

func newBibliotecaMultimedialiCmd(flags *rootFlags) *cobra.Command {
	var (
		flagTitolo   string
		flagAutore   string
		flagISIS     string
		flagLimit    int
		flagMaxPages int
	)
	cmd := &cobra.Command{
		Use:         "multimediali",
		Args:        rejectPositionalArgs,
		Short:       "Cerca nelle opere multimediali della biblioteca: CD, DVD, video, floppy, audio.",
		Example:     "  ars-sicilia-pp-cli biblioteca multimediali --titolo sicilia --json",
		Annotations: map[string]string{"pp:endpoint": "biblioteca.multimediali", "mcp:read-only": "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			params := map[string]string{}
			if flagTitolo != "" {
				params["titolo"] = flagTitolo
			}
			if flagAutore != "" {
				params["autore"] = flagAutore
			}
			params, isisRaw := soloMultimediali(params, flagISIS)
			return runCerca(cmd, flags, "biblioteca", cercaParams{
				Params: params, ISISRaw: isisRaw,
				Limit: flagLimit, MaxPages: flagMaxPages,
			})
		},
	}
	cmd.Flags().StringVar(&flagTitolo, "titolo", "", "Titolo dell'opera: le parole di seguito, come nel titolo (es. giorno della civetta).")
	cmd.Flags().StringVar(&flagAutore, "autore", "", "Autore: solo il cognome o «Cognome Nome».")
	cmd.Flags().StringVar(&flagISIS, "isis-query", "", "Espressione ISIS grezza (escape hatch).")
	cmd.Flags().IntVar(&flagLimit, "limit", 10, "Max risultati da scaricare.")
	cmd.Flags().IntVar(&flagMaxPages, "max-pages", 0, "Pagine massime (0 = auto).")
	cmd.Flags().String("escludi", "", "Escludi i documenti che contengono questo termine (ISIS NOT).")
	return cmd
}
