// Copyright 2026 aborruso. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"fmt"
	"regexp"

	icaro "github.com/mvanhorn/printing-press-library/library/other/ars-sicilia/internal/icaroclient"
)

// legislaturaCorrente è l'unica per cui si propone il feed: i ddl delle
// precedenti sono decaduti e non hanno più passaggi. Da aggiornare al cambio di
// legislatura.
const legislaturaCorrente = 18

// reIterChiuso riconosce i passaggi dopo i quali non se ne attendono altri.
// «Concluso» non basta: 18/717 e 18/1067 si fermano alla pubblicazione in
// Gazzetta, 18/3031 e 18/73811 al ritiro. La sola promulgazione non chiude: manca
// ancora la Gazzetta.
var reIterChiuso = regexp.MustCompile(`(?i)^\s*(concluso\s*$|pubblicazione gurs\b|ritirato\b)`)

// feedRSS dà l'indirizzo del feed con gli ultimi passaggi di un ddl. È un
// servizio non ufficiale, separato dal portale (repo aborruso/ars_sicilia,
// cloudflare/ars-iter-rss), e qui non lo si interroga. Torna "" quando il feed
// non serve o non risponderebbe: iter chiuso, atti distinti sotto lo stesso
// numero (il servizio risponde 409). Con --data le righe sono già filtrate e gli
// altri atti non si vedono, quindi non si può escludere quel caso.
func feedRSS(legisl, numero int, data string, recs []icaro.Record, evs []iterEvent) string {
	if legisl != legislaturaCorrente || data != "" {
		return ""
	}
	titolo := ""
	for _, r := range recs {
		if titoloSegnaposto(r.Title) {
			continue
		}
		t := soloAlfanumerici(r.Title)
		if titolo != "" && t != titolo {
			return ""
		}
		titolo = t
	}
	for _, ev := range evs {
		if reIterChiuso.MatchString(ev.Titolo) {
			return ""
		}
	}
	return fmt.Sprintf("https://ars-iter-rss.andy-pr.workers.dev/ddl/%d/%d/rss", legisl, numero)
}
