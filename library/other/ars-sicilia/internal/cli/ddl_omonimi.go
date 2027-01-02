// Copyright 2026 aborruso. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"fmt"
	"regexp"
	"slices"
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
	return soloAlfanumerici(t) == "" || reTitoloSegnaposto.MatchString(strings.TrimSpace(t))
}

// soloAlfanumerici riduce un titolo a ciò che lo distingue: il portale scrive lo
// stesso titolo con maiuscole, spazi e punteggiatura diversi da una versione
// all'altra.
func soloAlfanumerici(t string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, t)
}

// apriDdl apre, fra le righe con lo stesso numero, la prima scheda che ha un
// iter, e ne torna la posizione. Prendere la prima e basta dava la finanziaria
// 2027-2029 (ddl 1251) come «Documento n. 1» fermo alla presentazione, mentre
// il ddl vero, esitato per l'Aula, era la riga sotto. Se nessuna ha un iter
// vale la prima che si legge. Le richieste in più ci sono solo quando la prima è
// vuota. Il terzo valore sono le posizioni delle schede che non si sono aperte.
func apriDdl(ctx context.Context, c *icaro.Client, arc icaro.Archive, recs []icaro.Record) (icaro.Doc, int, []int, error) {
	var ripiego icaro.Doc
	var errPrima error
	scelta := -1
	var nonLette []int
	for i, r := range recs {
		doc, err := c.GetDoc(ctx, arc, r)
		if err != nil {
			nonLette = append(nonLette, i)
			if i == 0 {
				ripiego, errPrima = doc, err
			}
			continue
		}
		if len(docIterEvents(doc)) > 0 {
			return doc, i, nonLette, nil
		}
		if scelta < 0 {
			ripiego, scelta = doc, i
		}
	}
	if scelta < 0 {
		return ripiego, 0, nonLette, errPrima
	}
	return ripiego, scelta, nonLette, nil
}

// notaOmonimiDdl dice cos'altro c'è sotto il numero del ddl aperto (posizione
// aperto): schede vuote, atti distinti o versioni della stessa pratica. Torna ""
// se la riga è una sola.
func notaOmonimiDdl(recs []icaro.Record, aperto int, nonLette []int, legisl, numero, docNo int) string {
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
		// Le righe prima di quella aperta sono state guardate, e non hanno iter:
		// tranne quelle che non si sono aperte, di cui non si sa nulla.
		if i == aperto || (i < aperto && !slices.Contains(nonLette, i)) || titoloSegnaposto(r.Title) {
			continue
		}
		altri = append(altri, r)
		if soloAlfanumerici(r.Title) != soloAlfanumerici(recs[aperto].Title) && !titoloSegnaposto(recs[aperto].Title) {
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

// nonLetteHint avvisa che sotto il numero ci sono schede che non si sono aperte:
// fra quelle può esserci il documento con l'iter, e scegliere l'altra in silenzio
// la farebbe passare per l'unica. aperto è la posizione della scheda mostrata.
func nonLetteHint(nonLette []int, aperto int) string {
	n := 0
	for _, i := range nonLette {
		if i != aperto {
			n++
		}
	}
	if n == 0 {
		return ""
	}
	return fmt.Sprintf("sotto questo numero %s: l'iter può stare lì.", plurale(n, "1 altra scheda non si è aperta", "%d altre schede non si sono aperte"))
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
	// dall'output. dataISO guarda la forma, non il calendario: 31.02.26 passerebbe
	// e la ricerca a vuoto direbbe che l'atto non c'è.
	iso := dataISO(v)
	if _, err := time.Parse("2006-01-02", iso); err == nil {
		return iso, nil
	}
	return "", usageErr(fmt.Errorf("--data %q non è una data valida: usa YYYY-MM-DD", v))
}

// controllaData rifiuta un --data che non è una data, o che non esiste nel
// calendario. Il motore Icaro non se ne lamenta: torna zero righe, e chi legge
// conclude che quel giorno non c'è stato niente. Gli archivi /bd/ hanno già il
// loro controllo.
func controllaData(arc icaro.Archive, v string) error {
	v = strings.TrimSpace(v)
	if v == "" || icaro.IsBDArchive(arc.Slug) {
		return nil
	}
	estremi := strings.FieldsFunc(v, func(r rune) bool { return r == ':' || r == '/' })
	valida := len(estremi) == 1+strings.Count(v, ":")+strings.Count(v, "/") && len(estremi) <= 2
	for _, e := range estremi {
		if _, err := time.Parse("060102", aammgg(e)); err != nil {
			valida = false
		}
	}
	if !valida {
		return usageErr(fmt.Errorf("--data %q non è una data valida: usa YYYY-MM-DD, AAMMGG, o un intervallo YYYY-MM-DD:YYYY-MM-DD", v))
	}
	return nil
}
