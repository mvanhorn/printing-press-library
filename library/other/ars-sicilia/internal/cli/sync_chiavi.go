// Copyright 2026 aborruso. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	icaro "github.com/mvanhorn/printing-press-library/library/other/ars-sicilia/internal/icaroclient"
	"github.com/mvanhorn/printing-press-library/library/other/ars-sicilia/internal/store"
)

// rigaSalvata è un record già nello store sotto una certa chiave di base.
type rigaSalvata struct{ ID, Titolo, Data, Excerpt string }

// numeroRipetuto riporta se in quell'archivio righe diverse con lo stesso numero
// sono la norma: il parere 121 della XVIII sono nove nomine, la risoluzione 1 otto
// atti di commissioni diverse. Altrove è un'eccezione, e una riga nuova con la
// stessa data di una salvata è la stessa, corretta dalla fonte.
func numeroRipetuto(slug string) bool {
	switch slug {
	case "risoluzioni", "pareri", "sommari", "biblioteca":
		return true
	}
	return false
}

// firmaRiga è ciò che rende una riga distinguibile dalle altre con la stessa
// chiave di base. Sui ddl conta il solo titolo: due documenti con lo stesso
// titolo sono versioni della stessa pratica, e nello store ne resta una.
func firmaRiga(slug, titolo, data, excerpt string) string {
	if slug == "ddl" {
		return soloAlfanumerici(titolo)
	}
	return strings.Join([]string{titolo, data, excerpt}, "\x00")
}

// assegnaChiavi dà a ogni riga la chiave con cui salvarla, "" se non va salvata.
// Le righe hanno tutte la stessa chiave di base, che da sola non basta: chi
// arrivava dopo sovrascriveva chi c'era, e di 48 risoluzioni ne restavano 19.
//
// Prima si ritrovano le righe già salvate, poi si danno chiavi nuove alle altre.
// Così il risultato non dipende da quante pagine si scaricano: una sync breve
// ritrova le sue righe e non tocca quelle che non ha visto. Una chiave salvata
// vale per una riga sola a ogni giro.
func assegnaChiavi(slug, base string, righe []icaro.Record, salvati []rigaSalvata) []string {
	chiavi := make([]string, len(righe))
	prese := map[string]bool{}
	perFirma := map[string]string{}
	firma := func(r icaro.Record) string { return firmaRiga(slug, r.Title, r.Fields["Data"], r.Excerpt) }
	vuota := func(titolo string) bool { return slug == "ddl" && titoloSegnaposto(titolo) }

	haVero := false
	for _, r := range righe {
		haVero = haVero || !vuota(r.Title)
	}
	for _, s := range salvati {
		haVero = haVero || !vuota(s.Titolo)
	}

	// ritrova assegna le chiavi salvate alle righe che soddisfano il criterio.
	// Se più d'una lo soddisfa e il criterio è debole, non si sceglie a caso.
	ritrova := func(unica bool, uguali func(r icaro.Record, s rigaSalvata) bool) {
		for i, r := range righe {
			if chiavi[i] != "" || vuota(r.Title) {
				continue
			}
			if id, ok := perFirma[firma(r)]; ok {
				chiavi[i] = id
				continue
			}
			var trovate []string
			for _, s := range salvati {
				if !prese[s.ID] && uguali(r, s) {
					trovate = append(trovate, s.ID)
				}
			}
			if len(trovate) == 0 || (unica && len(trovate) > 1) {
				continue
			}
			chiavi[i], prese[trovate[0]], perFirma[firma(r)] = trovate[0], true, trovate[0]
		}
	}
	ritrova(false, func(r icaro.Record, s rigaSalvata) bool {
		return firma(r) == firmaRiga(slug, s.Titolo, s.Data, s.Excerpt)
	})
	if slug == "leggi" {
		// La chiave porta già anno e articolo: se è la stessa, lo è la riga.
		ritrova(true, func(r icaro.Record, s rigaSalvata) bool { return s.ID == base })
	} else {
		ritrova(false, func(r icaro.Record, s rigaSalvata) bool { return r.Title != "" && r.Title == s.Titolo })
	}
	if !numeroRipetuto(slug) && slug != "leggi" {
		ritrova(true, func(r icaro.Record, s rigaSalvata) bool {
			iso := dataISO(r.Fields["Data"])
			return iso != "" && iso == dataISO(s.Data) && !vuota(s.Titolo)
		})
	}
	// Un ddl prende il posto della scheda vuota salvata prima di lui.
	ritrova(false, func(r icaro.Record, s rigaSalvata) bool { return vuota(s.Titolo) })

	occupate := map[string]bool{}
	for _, s := range salvati {
		occupate[s.ID] = true
	}
	for i, r := range righe {
		if chiavi[i] != "" {
			continue
		}
		if vuota(r.Title) {
			if !haVero {
				chiavi[i] = base
			}
			continue
		}
		if id, ok := perFirma[firma(r)]; ok {
			chiavi[i] = id
			continue
		}
		radice := base
		if iso := dataISO(r.Fields["Data"]); iso != "" && occupate[base] {
			radice = base + "-" + iso
		}
		id := radice
		for n := 2; occupate[id]; n++ {
			id = fmt.Sprintf("%s-%d", radice, n)
		}
		chiavi[i], occupate[id], perFirma[firma(r)] = id, true, id
	}
	return chiavi
}

// righeSalvate legge dallo store i record con quella chiave di base, nuda o con
// una coda. È un intervallo e non un LIKE perché così usa l'indice: si chiama per
// ogni numero scaricato. Il punto è il carattere dopo il trattino e prima delle
// cifre, quindi prende 18-1145 e 18-1145-2026-06-03 ma non 18-11450.
func righeSalvate(ctx context.Context, db *store.Store, slug, base string) ([]rigaSalvata, error) {
	rows, err := db.DB().QueryContext(ctx,
		`SELECT id, COALESCE(json_extract(data, '$.title'), ''), COALESCE(json_extract(data, '$.data'), ''),
		        COALESCE(json_extract(data, '$.excerpt'), '')
		 FROM resources WHERE resource_type = ? AND (id = ? OR (id >= ? AND id < ?)) ORDER BY id`,
		slug, base, base+"-", base+".")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []rigaSalvata
	for rows.Next() {
		var s rigaSalvata
		if err := rows.Scan(&s.ID, &s.Titolo, &s.Data, &s.Excerpt); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// chiaviSync dà la chiave di ogni riga scaricata, "" per quelle da saltare.
func chiaviSync(ctx context.Context, db *store.Store, arc icaro.Archive, recs []icaro.Record) ([]string, error) {
	gruppi := map[string][]int{}
	var ordine []string
	for i, r := range recs {
		base, _ := flattenRecord(arc, r)
		if base == "" || base == "-" {
			continue
		}
		if _, ok := gruppi[base]; !ok {
			ordine = append(ordine, base)
		}
		gruppi[base] = append(gruppi[base], i)
	}
	out := make([]string, len(recs))
	for _, base := range ordine {
		salvati, err := righeSalvate(ctx, db, arc.Slug, base)
		if err != nil {
			return nil, err
		}
		righe := make([]icaro.Record, 0, len(gruppi[base]))
		for _, i := range gruppi[base] {
			righe = append(righe, recs[i])
		}
		for k, id := range assegnaChiavi(arc.Slug, base, righe, salvati) {
			out[gruppi[base][k]] = id
		}
	}
	return out, nil
}

// migraChiaviLeggi sposta sotto la chiave nuova le leggi salvate fino alla
// 2026.12.1, che avevano per chiave legislatura+atto, senza anno né articolo.
// Ogni riga si sposta da sé, qualunque cosa la sync stia scaricando: toglierla
// all'arrivo di un altro articolo della stessa legge la perderebbe.
func migraChiaviLeggi(ctx context.Context, db *store.Store) error {
	rows, err := db.DB().QueryContext(ctx,
		`SELECT id, data FROM resources WHERE resource_type = 'leggi'
		 AND id = json_extract(data, '$.legisl') || '-' || json_extract(data, '$.atto')`)
	if err != nil {
		return err
	}
	vecchie := map[string]string{}
	for rows.Next() {
		var id, data string
		if err := rows.Scan(&id, &data); err != nil {
			rows.Close()
			return err
		}
		vecchie[id] = data
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for vecchia, data := range vecchie {
		var flat map[string]any
		if err := json.Unmarshal([]byte(data), &flat); err != nil {
			return err
		}
		nuova := deriveSyncID("leggi", flat)
		// Se quell'articolo c'è già con la chiave nuova, è più recente.
		if _, err := db.Get("leggi", nuova); errors.Is(err, sql.ErrNoRows) {
			flat["id"] = nuova
			agg, err := json.Marshal(flat)
			if err != nil {
				return err
			}
			if err := db.Upsert("leggi", nuova, agg); err != nil {
				return err
			}
		} else if err != nil {
			return err
		}
		if _, err := db.DB().ExecContext(ctx, `DELETE FROM resources WHERE resource_type = 'leggi' AND id = ?`, vecchia); err != nil {
			return err
		}
	}
	return nil
}
