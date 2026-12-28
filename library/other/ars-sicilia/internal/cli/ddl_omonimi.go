// Copyright 2026 aborruso. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"

	icaro "github.com/mvanhorn/printing-press-library/library/other/ars-sicilia/internal/icaroclient"
)

// maxOmonimi è quante righe con lo stesso numero si guardano. Stanno tutte nella
// prima pagina, già scaricata: chiederne più di una non costa richieste.
const maxOmonimi = 5

var reTitoloSegnaposto = regexp.MustCompile(`(?i)^documento n\. ?\d+$`)

// titoloSegnaposto riconosce le schede che il portale tiene accanto al ddl vero,
// sotto lo stesso numero e senza contenuto: «Documento n. 1», «*», nessun titolo.
func titoloSegnaposto(t string) bool {
	return soloLettere(t) == "" || reTitoloSegnaposto.MatchString(strings.TrimSpace(t))
}

// soloLettere riduce un titolo a ciò che lo distingue: il portale scrive lo
// stesso titolo con maiuscole, spazi e punteggiatura diversi da una versione
// all'altra.
func soloLettere(t string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, t)
}

// apriDdl apre, fra le righe con lo stesso numero, la prima scheda che ha un
// iter, e ne torna la posizione. Prendere la prima e basta dava la finanziaria
// 2027-2029 (ddl 1251) come «Documento n. 1» fermo alla presentazione, mentre
// il ddl vero, esitato per l'Aula, era la riga sotto. Se nessuna ha un iter
// vale la prima. Le richieste in più ci sono solo quando la prima è vuota.
func apriDdl(ctx context.Context, c *icaro.Client, arc icaro.Archive, recs []icaro.Record) (icaro.Doc, int, error) {
	prima, err := c.GetDoc(ctx, arc, recs[0].DocID)
	if len(recs) == 1 || (err == nil && len(docIterEvents(prima)) > 0) {
		return prima, 0, err
	}
	for i := 1; i < len(recs); i++ {
		if doc, derr := c.GetDoc(ctx, arc, recs[i].DocID); derr == nil && len(docIterEvents(doc)) > 0 {
			return doc, i, nil
		}
	}
	return prima, 0, err
}

// notaOmonimiDdl dice cos'altro c'è sotto il numero del ddl aperto (posizione
// aperto): schede vuote, atti distinti o versioni della stessa pratica. Torna ""
// se la riga è una sola.
func notaOmonimiDdl(recs []icaro.Record, aperto, legisl, numero, docNo int) string {
	if len(recs) < 2 {
		return ""
	}
	questo := "questo"
	if docNo > 0 {
		questo = fmt.Sprintf("questo (docno %d)", docNo)
	}
	elenco := fmt.Sprintf("`ddl cerca --legisl %d --numero %d`", legisl, numero)
	var altri []icaro.Record
	distinti := []string{}
	dataDistinto := ""
	for i, r := range recs {
		// Le righe prima di quella aperta sono state guardate, e non hanno iter.
		if i == aperto || i < aperto || titoloSegnaposto(r.Title) {
			continue
		}
		altri = append(altri, r)
		if soloLettere(r.Title) != soloLettere(recs[aperto].Title) && !titoloSegnaposto(recs[aperto].Title) {
			distinti = append(distinti, fmt.Sprintf("«%s» (%s)", r.Title, r.Fields["Data"]))
			if dataDistinto == "" {
				dataDistinto = dataISO(r.Fields["Data"])
			}
		}
	}
	switch {
	case len(distinti) > 0:
		return fmt.Sprintf("sotto il numero %d della legislatura %d il portale tiene atti distinti: %s è «%s» (%s), l'altro è %s. Per aprirlo aggiungi `--data` con la sua data di presentazione, es. `--data %s`; si vedono tutti con %s.",
			numero, legisl, questo, recs[aperto].Title, recs[aperto].Fields["Data"], strings.Join(distinti, ", "), dataDistinto, elenco)
	case len(altri) == 0:
		return fmt.Sprintf("sotto il numero %d della legislatura %d il portale tiene anche una scheda senza iter o senza titolo, scartata: %s è il documento con il contenuto. Si vedono tutti con %s.",
			numero, legisl, questo, elenco)
	default:
		return fmt.Sprintf("il portale ha più di un documento per legisl=%d numero=%d, di norma versioni diverse della stessa pratica: %s è uno, gli altri si vedono con %s.",
			legisl, numero, questo, elenco)
	}
}

// senzaSegnaposto toglie le schede vuote il cui numero ha anche un ddl vero.
// Nello store la chiave è legislatura+numero: salvandole entrambe vince l'ultima
// arrivata, e quando è la scheda vuota il ddl sparisce.
func senzaSegnaposto(recs []icaro.Record) []icaro.Record {
	chiave := func(r icaro.Record) string { return r.Fields["Legisl."] + "/" + r.Fields["Numero"] }
	veri := map[string]bool{}
	for _, r := range recs {
		if !titoloSegnaposto(r.Title) {
			veri[chiave(r)] = true
		}
	}
	out := make([]icaro.Record, 0, len(recs))
	for _, r := range recs {
		if titoloSegnaposto(r.Title) && veri[chiave(r)] {
			continue
		}
		out = append(out, r)
	}
	return out
}

// suffissiDistinti dà la coda da aggiungere alla chiave dello store quando sotto
// lo stesso numero ci sono atti distinti: senza, ne resta uno solo. La chiave
// nuda va all'ultimo della lista, il più vecchio: è quello che la teneva già,
// perché vince chi scrive per ultimo, e un omonimo che arriva dopo non la sposta.
func suffissiDistinti(recs []icaro.Record) map[int]string {
	ultimo := map[string]string{}
	for _, r := range recs {
		ultimo[r.Fields["Legisl."]+"/"+r.Fields["Numero"]] = soloLettere(r.Title)
	}
	out := map[int]string{}
	for i, r := range recs {
		iso := dataISO(r.Fields["Data"])
		if soloLettere(r.Title) != ultimo[r.Fields["Legisl."]+"/"+r.Fields["Numero"]] && iso != "" {
			out[i] = "-" + iso
		}
	}
	return out
}

// dataPresentazione legge il valore di --data e lo torna in ISO; "" se il flag
// non c'è.
func dataPresentazione(v string) (string, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return "", nil
	}
	if _, err := time.Parse("2006-01-02", v); err == nil {
		return v, nil
	}
	// Anche come la scrive il portale («3.06.26»): è quella che si copia
	// dall'output.
	if iso := dataISO(v); len(iso) == 10 {
		return iso, nil
	}
	return "", usageErr(fmt.Errorf("--data %q non è una data valida: usa YYYY-MM-DD", v))
}
