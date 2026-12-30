// Implementazione del sync per i 12 archivi ARS Sicilia.
// Usa icaroclient.Search (query su tutto l'archivio) e salva i record nel DB locale via store.Upsert.
// analytics e ddl drift leggono dalla tabella generica `resources`, quindi basta
// store.Upsert (nessun dispatch per-tipo necessario).

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	icaro "github.com/mvanhorn/printing-press-library/library/other/ars-sicilia/internal/icaroclient"
	"github.com/mvanhorn/printing-press-library/library/other/ars-sicilia/internal/store"
	"github.com/spf13/cobra"
)

// runSyncAll sincronizza gli archivi selezionati nel DB SQLite locale.
// Con deep=true, per l'archivio ddl scarica anche la scheda di dettaglio di ogni
// record per estrarre firmatari e stato dell'iter (campi assenti nella short-list).
func runSyncAll(cmd *cobra.Command, flags *rootFlags, dbPath string, maxPages int, resourcesFilter []string, legisl string, deep bool) error {
	if dbPath == "" {
		dbPath = defaultDBPath("ars-sicilia-pp-cli")
	}
	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}

	db, err := store.OpenWithContext(ctx, dbPath)
	if err != nil {
		return fmt.Errorf("aprendo il database: %w", err)
	}
	defer db.Close()

	archives := filterArchives(icaro.All, resourcesFilter)
	if len(archives) == 0 {
		return fmt.Errorf("nessun archivio trovato per il filtro %v", resourcesFilter)
	}

	// 0 = tutte le pagine: mappiamo a un valore alto; il client si ferma a totalPages.
	clientMaxPages := maxPages
	if clientMaxPages == 0 {
		clientMaxPages = 9999
	}

	out := cmd.OutOrStdout()

	type archiveResult struct {
		Archivio string `json:"archivio"`
		Records  int    `json:"records"`
		Errore   string `json:"errore,omitempty"`
	}
	var results []archiveResult

	for _, arc := range archives {
		if ctx.Err() != nil {
			return ctx.Err()
		}

		params := map[string]string{}
		if legisl != "" {
			if _, ok := arc.FieldMap["legisl"]; ok {
				params["legisl"] = legisl
			} else {
				// Senza il campo finirebbe nel testo libero: libri che citano «18».
				fmt.Fprintf(os.Stderr, "  %s non ha legislature: --legisl %s ignorato\n", arc.Slug, legisl)
			}
		}

		if !flags.asJSON {
			fmt.Fprintf(out, "→ %s (%s)…\n", arc.Slug, arc.Description)
		}

		c, err := icaro.New(nil)
		if err != nil {
			fmt.Fprintf(os.Stderr, "  errore client %s: %v\n", arc.Slug, err)
			results = append(results, archiveResult{Archivio: arc.Slug, Errore: err.Error()})
			continue
		}

		recs, err := c.Search(ctx, arc, icaro.SearchOptions{
			Params:   params,
			MaxPages: clientMaxPages,
		})
		if err != nil {
			fmt.Fprintf(os.Stderr, "  errore ricerca %s: %v\n", arc.Slug, err)
			results = append(results, archiveResult{Archivio: arc.Slug, Errore: err.Error()})
			continue
		}

		var kerr error
		if arc.Slug == "leggi" {
			kerr = migraChiaviLeggi(cmd.Context(), db)
		}
		var chiavi []string
		if kerr == nil {
			chiavi, kerr = chiaviSync(cmd.Context(), db, arc, recs)
		}
		if kerr != nil {
			fmt.Fprintf(os.Stderr, "  errore store %s: %v\n", arc.Slug, kerr)
			results = append(results, archiveResult{Archivio: arc.Slug, Errore: kerr.Error()})
			continue
		}
		count, senzaScheda := 0, 0
		for i, r := range recs {
			id := chiavi[i]
			if id == "" {
				continue
			}
			_, flat := flattenRecord(arc, r)
			flat["id"] = id
			// Deep enrichment (ddl only): the short-list carries neither firmatari
			// nor iter state, so fetch each record's detail page and lift them out.
			// This is what makes `analytics --group-by cofirmatari` and `ddl drift`
			// work; without it those fields are never populated. docFirmatari reads
			// the page's labeled block (clean names); currentIterState reads the
			// "Attuale…Storico" status. One extra request per ddl, rate-limited.
			if deep && arc.Slug == "ddl" && r.DocID > 0 {
				if doc, derr := c.GetDoc(ctx, arc, r.DocID); derr == nil {
					if names := firmatariNames(docFirmatari(doc)); names != "" {
						flat["firmatari"] = names
					}
					if iter := currentIterState(doc); iter != "" {
						flat["iter"] = iter
					}
				} else {
					// Senza la scheda mancano firmatari e iter: se il record c'è
					// già si lascia com'è, invece di svuotarlo.
					senzaScheda++
					if _, gerr := db.Get(arc.Slug, id); gerr == nil {
						continue
					}
				}
				if !flags.asJSON && (i+1)%25 == 0 {
					fmt.Fprintf(os.Stderr, "    deep %s: %d/%d schede\n", arc.Slug, i+1, len(recs))
				}
			}
			data, merr := json.Marshal(flat)
			if merr != nil {
				continue
			}
			if uerr := db.Upsert(arc.Slug, id, json.RawMessage(data)); uerr != nil {
				fmt.Fprintf(os.Stderr, "  upsert %s/%s: %v\n", arc.Slug, id, uerr)
				continue
			}
			// Snapshot into resources_history so ddl_drift can compare across syncs.
			if arc.Slug == "ddl" {
				_, _ = db.DB().ExecContext(cmd.Context(),
					`INSERT INTO resources_history (resource_type, resource_id, data, captured_at)
					 VALUES (?, ?, ?, ?)`,
					arc.Slug, id, json.RawMessage(data), time.Now().UTC().Format(time.RFC3339),
				)
			}
			count++
		}
		if senzaScheda > 0 {
			fmt.Fprintf(os.Stderr, "  %s: %d schede non lette, firmatari e iter mancano o restano quelli della sync precedente: ripeti il comando\n", arc.Slug, senzaScheda)
		}

		if serr := db.SaveSyncState(arc.Slug, "", count); serr != nil {
			fmt.Fprintf(os.Stderr, "  sync_state %s: %v\n", arc.Slug, serr)
		}

		if !flags.asJSON {
			fmt.Fprintf(out, "  %d record\n", count)
		}
		results = append(results, archiveResult{Archivio: arc.Slug, Records: count})

		// Pausa cortese tra archivi per non sovraccaricare il portale.
		if len(archives) > 1 {
			time.Sleep(500 * time.Millisecond)
		}
	}

	if flags.asJSON {
		return printJSONFiltered(out, results, flags)
	}
	return nil
}

// flattenRecord produce la mappa flat (stessa forma di emitRecords) e l'ID stabile.
func flattenRecord(arc icaro.Archive, r icaro.Record) (id string, flat map[string]any) {
	flat = map[string]any{
		"title":   r.Title,
		"excerpt": r.Excerpt,
		"url":     r.URL,
	}
	// Gli archivi migrati al backend /bd/ non hanno un DocID Icaro: memorizzare
	// lo zero lo farebbe riemergere in `search` e nelle query SQL sullo store
	// come se fosse un identificativo vero (vedi emitRecords). deriveSyncID non
	// usa doc_id per nessun archivio, quindi la chiave del record non cambia.
	if r.DocID > 0 {
		flat["doc_id"] = r.DocID
	}
	if p := permalinkRiga(arc, r); p != "" {
		flat["permalink"] = p
	}
	for k, v := range r.Fields {
		flat[strings.ToLower(strings.TrimSuffix(k, "."))] = v
	}
	id = deriveSyncID(arc.Slug, flat)
	// Inietta "id" nel JSON così è presente per eventuali query future.
	flat["id"] = id
	return
}

// deriveSyncID costruisce una chiave stabile per ogni archivio.
func deriveSyncID(slug string, flat map[string]any) string {
	get := func(k string) string {
		if v, ok := flat[k]; ok {
			s := fmt.Sprint(v)
			return strings.TrimSpace(s)
		}
		return ""
	}
	switch slug {
	case "leggi":
		// Columns: Legisl., Atto, Docum., Data, Titolo. Una riga per articolo,
		// e il numero riparte ogni anno.
		return fmt.Sprintf("%s-%s-%s-%s", get("legisl"), get("atto"), dataISO(get("data")), get("docum"))
	case "convocazioni":
		// Columns: Legisl., Data, Numero (N.Foglio), <blank>, ODG e Commissione.
		// N.Foglio isn't confirmed globally unique across commissions, so
		// pair it with data for a stable key.
		return fmt.Sprintf("%s-%s-%s", get("legisl"), get("numero"), get("data"))
	case "sommari":
		// Columns: Legisl., Numero (N.Seduta), Data, <blank>, ODG e Commissione.
		return fmt.Sprintf("%s-%s-%s", get("legisl"), get("numero"), get("data"))
	case "biblioteca":
		// Columns: Autore, Titolo, Anno
		return fmt.Sprintf("%s-%s", get("autore"), get("titolo"))
	default:
		// ddl, resoconti, pareri, interrogazioni, interpellanze, mozioni, odg, risoluzioni
		// Hanno tutte Legisl. + Numero
		return fmt.Sprintf("%s-%s", get("legisl"), get("numero"))
	}
}

// archivioSoloSuRichiesta è l'archivio che `sync` non scarica se non è nominato.
const archivioSoloSuRichiesta = "biblioteca"

// filterArchives restituisce gli archivi il cui slug compare nel filtro (case-insensitive).
// Se il filtro è vuoto, restituisce tutti tranne la biblioteca: è un catalogo di
// libri, non di atti, e si scarica solo nominandola.
func filterArchives(all []icaro.Archive, filter []string) []icaro.Archive {
	if len(filter) == 0 {
		atti := make([]icaro.Archive, 0, len(all))
		for _, arc := range all {
			if arc.Slug != archivioSoloSuRichiesta {
				atti = append(atti, arc)
			}
		}
		return atti
	}
	set := make(map[string]struct{}, len(filter))
	for _, f := range filter {
		set[strings.ToLower(strings.TrimSpace(f))] = struct{}{}
	}
	var result []icaro.Archive
	for _, arc := range all {
		if _, ok := set[arc.Slug]; ok {
			result = append(result, arc)
		}
	}
	return result
}
