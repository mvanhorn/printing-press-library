// Copyright 2027 aborruso. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/other/ars-sicilia/internal/cliutil"
	icaro "github.com/mvanhorn/printing-press-library/library/other/ars-sicilia/internal/icaroclient"
)

// Il portale scrive la data di presentazione due volte: nel campo su cui filtra
// `--data` e come primo evento dell'iter. Su alcuni atti l'anno non coincide, e
// l'errore sta a volte nel campo (interrogazione 18/140: 2022, iter 2023) a volte
// nell'iter (18/813: registrata 2024, iter 2023, trasmessa al governo nel 2024).
// Quale sia quella giusta non si può decidere qui: si dice che non coincidono.

// maxAnniDiscordanti limita le ricerche in più: una per anno del periodo chiesto.
const maxAnniDiscordanti = 2

var rePresentazioneIter = regexp.MustCompile(`(\d{1,2} \p{L}{3} \d{4}) (?:Presentazione|Deposito)`)

// dataPresentazioneIter è la data di presentazione scritta nell'iter; "" se manca
// (sui ddl l'iter comincia dall'assegnazione).
func dataPresentazioneIter(campi map[string]string) string {
	m := rePresentazioneIter.FindStringSubmatch(campi["Iter Storico"] + " " + campi["Iter Attuale"])
	if m == nil {
		return ""
	}
	return dataISO(m[1])
}

// notaDataDiscordante confronta le due date di una scheda. Qualche giorno di
// scarto è normale; quasi un anno no.
func notaDataDiscordante(campi map[string]string) string {
	registrata, iter := dataISO(campi["Data"]), dataPresentazioneIter(campi)
	a, errA := time.Parse("2006-01-02", registrata)
	b, errB := time.Parse("2006-01-02", iter)
	if errA != nil || errB != nil || a.Sub(b).Abs() < 300*24*time.Hour {
		return ""
	}
	return fmt.Sprintf("la data registrata dal portale (%s) e quella di presentazione nell'iter (%s) non coincidono: una delle due è sbagliata alla fonte. `data_iso` riporta la prima, ed è quella su cui cerca --data.", registrata, iter)
}

// dateDiscordantiHint cerca gli atti che `--data` non trova perché il portale li
// registra in un altro anno, mentre l'iter li colloca nel periodo chiesto. Costa
// una ricerca per anno; se fallisce tace, perché la ricerca principale è riuscita.
func dateDiscordantiHint(ctx context.Context, arc icaro.Archive, params map[string]string) string {
	if !haIterConPresentazione(arc.Slug) {
		return ""
	}
	lo, hi, ok := estremiData(params["data"])
	if !ok || hi.Year()-lo.Year() >= maxAnniDiscordanti {
		return ""
	}
	altri := map[string]string{}
	for k, v := range params {
		if k != "data" {
			altri[k] = v
		}
	}
	base := icaro.BuildQuery(arc, normalizeParams(arc, altri), "")
	var anni []int
	for a := lo.Year(); a <= hi.Year(); a++ {
		anni = append(anni, a)
	}
	letti, _ := cliutil.FanoutRun(ctx, anni,
		func(a int) string { return itoa(a) },
		func(ctx context.Context, anno int) ([]string, error) {
			c, err := icaro.New(nil)
			if err != nil {
				return nil, err
			}
			recs, err := c.Search(ctx, arc, icaro.SearchOptions{ISISRaw: queryAnnoDiscordante(arc, base, anno), Limit: 50, MaxPages: 5})
			if err != nil {
				return nil, err
			}
			var fuori []string
			for _, r := range recs {
				if iso := dataISO(r.Fields["Data"]); cadeNelPeriodo(iso, anno, lo, hi) {
					fuori = append(fuori, fmt.Sprintf("%s: %s", numeroCitato(r, params["legisl"] == ""), iso))
				}
			}
			return fuori, nil
		})
	var atti []string
	for _, l := range letti {
		atti = append(atti, l.Value...)
	}
	if len(atti) == 0 {
		return ""
	}
	return fmt.Sprintf("hint: %s nell'iter una presentazione nel periodo chiesto, ma il portale registra un altro anno (%s): con --data non escono. Una delle due date è sbagliata alla fonte, controlla con `%s get`.",
		plurale(len(atti), "1 atto ha", "%d atti hanno"), strings.Join(atti, ", "), arc.Slug)
}

// numeroCitato è il numero con cui un avviso nomina un atto. Senza --legisl ci
// vuole la legislatura: lo stesso numero esiste in ognuna.
func numeroCitato(r icaro.Record, conLegisl bool) string {
	if l := strings.TrimSpace(r.Fields["Legisl."]); conLegisl && l != "" {
		return l + "/" + r.Fields["Numero"]
	}
	return r.Fields["Numero"]
}

func numeriCitati(recs []icaro.Record, conLegisl bool) []string {
	var out []string
	for _, r := range recs {
		out = append(out, numeroCitato(r, conLegisl))
	}
	return out
}

func haIterConPresentazione(slug string) bool {
	switch slug {
	case "interrogazioni", "interpellanze", "mozioni", "odg", "risoluzioni":
		return true
	}
	return false
}

// queryAnnoDiscordante chiede gli atti presentati nell'anno secondo l'iter ma non
// secondo il campo data. Le risoluzioni e le mozioni scrivono «Deposito».
func queryAnnoDiscordante(arc icaro.Archive, base string, anno int) string {
	return fmt.Sprintf("(%s) E ((%d adj Presentazione) O (%d adj Deposito)) NOT %s.%s",
		base, anno, anno, yearToISISRange(itoa(anno)), arc.FieldMap["data"])
}

// cadeNelPeriodo dice se la data registrata, spostata nell'anno dell'iter, sta nel
// periodo chiesto: negli errori misurati giorno e mese coincidono. A ridosso di
// capodanno tace: 31 dicembre registrato e 2 gennaio nell'iter sono due date vere.
func cadeNelPeriodo(iso string, anno int, lo, hi time.Time) bool {
	t, err := time.Parse("2006-01-02", iso)
	if err != nil || t.Year() == anno || (!t.Before(lo) && !t.After(hi)) {
		return false // nell'ultimo caso --data lo trova già
	}
	const margine = 15 * 24 * time.Hour
	inizio, fine := time.Date(anno, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(anno, 12, 31, 0, 0, 0, 0, time.UTC)
	if t.Sub(fine).Abs() < margine || t.Sub(inizio).Abs() < margine {
		return false
	}
	spostata := time.Date(anno, t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	return !spostata.Before(lo) && !spostata.After(hi)
}

// estremiData legge il periodo in tutte le forme che --data accetta, passando
// dalla stessa conversione della ricerca: `2023-01-23`, `230123`, `230101/231231`.
func estremiData(v string) (lo, hi time.Time, ok bool) {
	a, b, intervallo := strings.Cut(toISISDate(strings.TrimSpace(v)), "/")
	if !intervallo {
		b = a
	}
	lo, errA := icaro.DaAAMMGG(strings.TrimSpace(a))
	hi, errB := icaro.DaAAMMGG(strings.TrimSpace(b))
	return lo, hi, errA == nil && errB == nil
}
