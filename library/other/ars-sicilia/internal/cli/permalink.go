// Copyright 2026 aborruso. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"strconv"
	"strings"

	icaro "github.com/mvanhorn/printing-press-library/library/other/ars-sicilia/internal/icaroclient"
)

// permalinkRiga dà il link che riapre in una sessione nuova l'atto di una riga
// di ricerca. `url` vale solo nella sessione che lo ha prodotto e la riga non
// porta il `docno`, quindi il link è la ricerca che individua l'atto:
// legislatura e numero, più l'anno per le leggi (il numero riparte ogni anno) e
// la data per ddl e risoluzioni (lo stesso numero può coprire atti distinti). Si compone dai campi
// già letti, senza richieste. Torna "" quando la riga non basta a individuarlo:
// nessun link è meglio di uno che apre altro.
func permalinkRiga(arc icaro.Archive, r icaro.Record) string {
	if icaro.IsBDArchive(arc.Slug) || arc.FieldMap["numero"] == "" {
		return "" // /bd/ ha già url stabili; biblioteca non ha un numero
	}
	params := map[string]string{
		"legisl": strings.TrimSpace(r.Fields["Legisl."]),
		"numero": strings.TrimSpace(r.Fields["Numero"]),
	}
	iso := dataISO(r.Fields["Data"])
	switch arc.Slug {
	case "leggi":
		params["numero"] = numeroDaAtto(r.Fields["Atto"])
		if len(iso) != 10 {
			return ""
		}
		params["anno"] = iso[:4]
	case "ddl":
		// Il numero di norma basta, ma sotto alcuni il portale tiene atti
		// distinti con date diverse (18/1145): dove c'è, la data li separa.
		if len(iso) == 10 {
			params["data"] = aammgg(iso)
		}
	case "risoluzioni":
		if len(iso) != 10 {
			return ""
		}
		params["data"] = aammgg(iso)
	}
	for _, k := range []string{"legisl", "numero"} {
		if _, err := strconv.Atoi(params[k]); err != nil {
			return ""
		}
	}
	return icaro.QueryURL(icaro.DefaultBaseURL, arc.ID, icaro.BuildQuery(arc, params, ""))
}
