// Helpers that bridge generated Cobra commands to the hand-rolled icaroclient.
// Each <archivio>_cerca.go / <archivio>_get.go file delegates here so the
// search-engine logic lives in one place.

package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/mvanhorn/printing-press-library/library/other/ars-sicilia/internal/cliutil"
	icaro "github.com/mvanhorn/printing-press-library/library/other/ars-sicilia/internal/icaroclient"
	"github.com/spf13/cobra"
)

// cercaParams collects the cleaned param map the icaroclient expects, plus
// the few search-time tunables the CLI exposes.
type cercaParams struct {
	Params   map[string]string
	ISISRaw  string
	Limit    int
	MaxPages int
	// AggregaLeggi aggrega le righe-articolo dell'archivio 201 per legge, così
	// che Limit conti leggi e non articoli (vedi leggi_collapse.go). LimitLeggi
	// è il limite chiesto dall'utente, mentre Limit porta le righe da scaricare.
	AggregaLeggi bool
	LimitLeggi   int
}

// runCerca executes a search against an archive and emits JSON or table-shaped
// output according to flags. archiveSlug names one of the entries in
// internal/icaroclient/archives.go (e.g. "leggi", "ddl").
func runCerca(cmd *cobra.Command, flags *rootFlags, archiveSlug string, p cercaParams) error {
	arc := icaro.BySlug(archiveSlug)
	if arc == nil {
		return fmt.Errorf("unknown archive slug: %q", archiveSlug)
	}
	// --escludi is registered on every search command; read it centrally so the
	// exclusion (ISIS NOT) is applied uniformly without per-command plumbing.
	if cmd.Flags().Lookup("escludi") != nil {
		if esc, _ := cmd.Flags().GetString("escludi"); strings.TrimSpace(esc) != "" {
			if p.Params == nil {
				p.Params = map[string]string{}
			}
			p.Params["escludi"] = esc
		}
	}
	if flags.dryRun {
		return emitDryRun(cmd, *arc, p)
	}
	if cliIsVerify() {
		return emitDryRun(cmd, *arc, p)
	}
	if err := controllaData(*arc, p.Params["data"]); err != nil {
		return err
	}
	// Default MaxPages: if Limit is set and small, one page is enough; if
	// caller asked for >50, fan out multiple pages (Icaro paginates ~10/pg).
	maxPages := p.MaxPages
	if maxPages == 0 {
		if p.Limit > 10 {
			maxPages = (p.Limit + 9) / 10
		} else {
			maxPages = 1
		}
	}
	c, err := icaro.New(nil)
	if err != nil {
		return err
	}
	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	// Gli archivi /bd/ ricevono i param grezzi: la loro traduzione (codcom/
	// commissione risolti in id, date in AAMMGG o ISO) avviene in searchBD, non
	// con normalizeParams (specifico del motore Icaro).
	searchParams := p.Params
	if !icaro.IsBDArchive(arc.Slug) {
		searchParams = normalizeParams(*arc, p.Params)
	}
	var truncated bool
	var spezzato bool
	var totale int
	// Con l'aggregazione per legge il limite dell'utente è in leggi, non in
	// righe: la paginazione si ferma quando le leggi chieste ci sono tutte,
	// invece di consumare una finestra di righe stimata a priori.
	var stopWhen func([]icaro.Record) bool
	if p.AggregaLeggi && p.LimitLeggi > 0 {
		stopWhen = func(all []icaro.Record) bool {
			return len(collapseLeggi(all)) >= p.LimitLeggi
		}
	}
	recs, err := c.Search(ctx, *arc, icaro.SearchOptions{
		Params:    searchParams,
		ISISRaw:   p.ISISRaw,
		Limit:     p.Limit,
		MaxPages:  maxPages,
		Truncated: &truncated,
		Totale:    &totale,
		Spezzato:  &spezzato,
		StopWhen:  stopWhen,
	})
	if err != nil {
		if rlErr := new(icaro.HTTPRateLimitError); errors.As(err, &rlErr) {
			return rateLimitErr(fmt.Errorf("ricerca %s: %w", arc.Slug, err))
		}
		// Un valore scritto male è un errore d'uso (exit 2), non un guasto
		// generico (exit 1): chi ha uno script che distingue i codici deve poter
		// capire che è il comando da correggere, non il servizio da riprovare.
		if invalido := new(icaro.InvalidParamError); errors.As(err, &invalido) {
			return usageErr(err)
		}
		if h := uniscoHint(rifiutoHint(err), restringiHint(err, arc.Slug, searchParams)); h != "" {
			fmt.Fprintln(os.Stderr, "hint: "+h)
		}
		return fmt.Errorf("ricerca %s: %w", arc.Slug, err)
	}
	maxPagesEsplicito := p.MaxPages > 0
	if p.AggregaLeggi {
		leggi := collapseLeggi(recs)
		// Il troncamento va detto qui e non dopo: se la finestra scaricata si è
		// esaurita sugli articoli delle prime leggi, le successive non sono
		// "assenti", sono "non lette" — ed è la differenza fra una risposta
		// giusta e quella sbagliata che questo aggregato esiste per evitare.
		mancanti := p.LimitLeggi > 0 && len(leggi) < p.LimitLeggi
		if p.LimitLeggi > 0 && len(leggi) > p.LimitLeggi {
			leggi = leggi[:p.LimitLeggi]
		}
		// Due modi di restare corti, e vanno detti tutti e due.
		//
		// `mancanti`: la finestra di righe si è esaurita prima di raccogliere le
		// leggi chieste — l'elenco è incompleto e non si vede.
		//
		// L'altro è il limite raggiunto: le leggi chieste sono arrivate tutte,
		// e proprio per questo la paginazione si è fermata senza sapere quante
		// altre ce ne fossero. Qui il ramo taceva e l'envelope dichiarava
		// `troncato: false`, cioè affermava una completezza che nessuno aveva
		// verificato: `leggi cerca --legisl 18 --anno 2026` rispondeva 10 leggi
		// su 14 e diceva che erano tutte. Ogni altra ricerca di questa CLI in
		// quel caso avvisa; questa era l'unica a non farlo, ed è il percorso
		// naturale della domanda «quali leggi nell'anno X».
		hint := hintLeggiCorte(truncated, mancanti, len(recs), len(leggi), p.LimitLeggi)
		frHint := uniscoHintPrefissato(fraseHint(p.Params), punteggiaturaHint(arc.Slug, p.Params))
		// L'avviso sulla latenza passa anche di qui. Questo ramo usciva prima di
		// arrivarci, e il difetto era invisibile finché l'hint guardava solo
		// `--data`, che su `leggi` non esiste: ora che legge anche `--anno`,
		// saltarlo lascerebbe scoperta la risposta di default dell'archivio più
		// indietro di tutti.
		adessoLeggi := time.Now()
		latHint := latenzaHint(recs, arc.Slug, p.Params, adessoLeggi, sondaLatenza(ctx, recs, *arc, p.Params, adessoLeggi))
		frHint = uniscoHintPrefissato(frHint, latHint)
		// Questo ramo ha un hint tutto suo e ritorna prima di warnTruncated:
		// senza il caso esplicito, `leggi cerca --envelope` sarebbe l'unica
		// ricerca a non avere la busta, e in silenzio. fraseHint va incluso
		// qui: --dry-run e il ramo non aggregato già avvisano, e un --frase
		// con un alias ISIS non scartabile (meno, no, seguito) altrimenti
		// consegnerebbe i risultati senza dire che la locuzione è degradata.
		if envelopeWanted(cmd.OutOrStdout(), flags) {
			warnPertinenza(frHint)
			// Niente totale: la fonte conta righe-articolo, qui si elencano leggi.
			return emitEnvelope(cmd.OutOrStdout(), leggi, truncated, 0, uniscoHint(hint, frHint), flags)
		}
		if err := printJSONFiltered(cmd.OutOrStdout(), leggi, flags); err != nil {
			return err
		}
		warnPertinenza(frHint)
		if hint != "" {
			fmt.Fprintf(cmd.ErrOrStderr(), "hint: %s\n", hint)
		}
		return nil
	}
	var firm map[string][]firmatario
	firmHint := ""
	if conFirmatariRequested(cmd) {
		if _, ok := arc.FieldMap["firmatario"]; ok {
			var nonLetti, senzaFirma []icaro.Record
			firm, nonLetti, senzaFirma = firmatariByDoc(ctx, c, *arc, recs, p.Params["firmatario"])
			firmHint = firmatariHint(numeriCitati(nonLetti, p.Params["legisl"] == ""), numeriCitati(senzaFirma, p.Params["legisl"] == ""), p.Params["firmatario"])
		}
	}
	// Pertinenza: il portale ordina per data, non per attinenza, quindi una
	// ricerca testuale può mettere in cima documenti che citano i termini di
	// sfuggita e relegare in fondo quello che li ha nel titolo.
	termini := terminiRicerca(p.Params)
	recs = ordinaPerPertinenza(recs, termini)
	pertHint := pertinenzaHint(recs, termini, arc.Slug, strings.TrimSpace(p.Params["frase"]) != "")
	frHint := fraseHint(p.Params)
	puntHint := punteggiaturaHint(arc.Slug, p.Params)
	omonHint := omonimiHint(recs, arc.Slug)
	commHint := numeroCommissioneHint(recs, arc.Slug, p.Params)
	spezzHint := spezzatoHint(spezzato)
	sommHint := sommariHint(truncated, arc.Slug, p.Params, termini)
	dateHint := ""
	if strings.TrimSpace(p.ISISRaw) == "" {
		dateHint = dateDiscordantiHint(ctx, *arc, p.Params)
	}
	adesso := time.Now()
	latHint := latenzaHint(recs, arc.Slug, p.Params, adesso, sondaLatenza(ctx, recs, *arc, p.Params, adesso))

	if envelopeWanted(cmd.OutOrStdout(), flags) {
		// L'avviso resta anche su stderr: la busta serve a chi legge il JSON,
		// non a togliere l'informazione a chi usa la CLI a mano.
		warnTruncated(truncated, len(recs), totale, arc.Slug, maxPagesEsplicito)
		warnPertinenza(frHint)
		warnPertinenza(puntHint)
		warnPertinenza(spezzHint)
		warnPertinenza(pertHint)
		warnPertinenza(omonHint)
		warnPertinenza(commHint)
		warnPertinenza(sommHint)
		warnPertinenza(latHint)
		warnPertinenza(firmHint)
		warnPertinenza(dateHint)
		return emitEnvelope(cmd.OutOrStdout(), flatRecords(*arc, recs, firm), truncated, totaleCoerente(totale, len(recs)),
			uniscoHint(truncatedHint(truncated, len(recs), totale, arc.Slug, maxPagesEsplicito), frHint, puntHint, spezzHint, pertHint, omonHint, commHint, sommHint, latHint, firmHint, dateHint), flags)
	}
	if err := emitRecords(cmd, flags, *arc, recs, firm); err != nil {
		return err
	}
	warnTruncated(truncated, len(recs), totale, arc.Slug, maxPagesEsplicito)
	warnPertinenza(frHint)
	warnPertinenza(puntHint)
	warnPertinenza(spezzHint)
	warnPertinenza(pertHint)
	warnPertinenza(omonHint)
	warnPertinenza(commHint)
	warnPertinenza(sommHint)
	warnPertinenza(latHint)
	warnPertinenza(firmHint)
	warnPertinenza(dateHint)
	return nil
}

// costoGuardiaGiorni non è un'affermazione sulla latenza della fonte: è un
// tetto di spesa. Sotto questa distanza da oggi vale la pena spendere una
// richiesta per misurare fin dove arriva davvero l'archivio; più indietro non
// si sonda e non si dice niente, perché lì il vuoto è un vuoto.
//
// Qui prima c'era `latenzaFonteGiorni = 45`, che faceva due mestieri con un
// numero solo: decideva se parlare E dichiarava all'utente «9-45 giorni di
// ritardo». Misurato il 18/09/2026 su tutti e dodici gli archivi, il ritardo
// vero andava da 2 giorni (resoconti, sommari) a 58 (risoluzioni): la banda
// sbagliava da tutt'e due i lati, e il 45 come soglia spegneva l'hint proprio
// su risoluzioni e odg, dove serviva di più. Ora il numero che l'utente legge
// è misurato, e questa costante regola solo la spesa. 120 è il doppio abbondante
// del massimo osservato quel giorno.
const costoGuardiaGiorni = 120

// latenzaMisura è fin dove arriva l'archivio, misurato adesso e con i filtri
// strutturali della ricerca che è tornata vuota.
type latenzaMisura struct {
	Frontiera time.Time
	Giorni    int
}

// filtriStrutturaliLatenza sono i parametri che la sonda si porta dietro.
//
// Sono quelli che scelgono una fetta dell'archivio, non un contenuto. La
// differenza non è accademica: sondare con `testo` o `frase` misurerebbe la
// data dell'ultimo documento che contiene quelle parole e la spaccerebbe per
// la frontiera dell'archivio — un numero falso proprio nell'avviso che esiste
// per non farne credere uno. `commissione` invece è il caso che ha motivato
// tutto questo: il 16/09/2026 i sommari come archivio erano a 2 giorni di
// ritardo, ma la QUARTA era ferma all'08/09, cioè a 10.
var filtriStrutturaliLatenza = []string{"commissione", "codcom", "legisl"}

// finestraLatenza legge il --data della ricerca e dice fin dove arriva il
// periodo chiesto, se c'è motivo di occuparsene. Una finestra tutta nel futuro
// non è latenza (le convocazioni annunciano sedute da tenere, e lì «la fonte è
// in ritardo» sarebbe comunque la diagnosi sbagliata); una finestra a cavallo
// di oggi si valuta come se finisse oggi.
func finestraLatenza(slug string, params map[string]string, now time.Time) (time.Time, bool) {
	v := strings.TrimSpace(params["data"])
	if v == "" && archivioSenzaData(slug) {
		// `leggi` è l'unico archivio misurabile senza `--data`: il suo filtro
		// temporale è `--anno`. Ignorarlo lasciava scoperto proprio l'archivio
		// col ritardo peggiore (45 giorni il 18/09/2026), dove `--anno 2026` su
		// una legge di settembre risponde `[]` senza dire perché. Un anno è una
		// finestra come un'altra: dal 1º gennaio al 31 dicembre, e la regola
		// sulle finestre che finiscono nel futuro fa il resto.
		//
		// Solo lì, però. Quasi tutti gli altri archivi accettano `--anno`
		// accanto a `--data`, e prendere l'anno anche da loro faceva uscire
		// l'avviso su `ddl cerca --anno 2026 --numero 99999`: un anno quasi
		// tutto pubblicato, dove il vuoto è un vuoto, con la frase che
		// dichiarava «il periodo chiesto va oltre dove arriva la fonte» per
		// quattro giorni su dodici mesi.
		if a := strings.TrimSpace(params["anno"]); a != "" {
			v = a + "-01-01:" + a + "-12-31"
		}
	}
	if v == "" {
		return time.Time{}, false
	}
	parti := strings.Split(v, ":")
	inizio, err := time.Parse("2006-01-02", strings.TrimSpace(parti[0]))
	if err != nil {
		return time.Time{}, false
	}
	fine, err := time.Parse("2006-01-02", strings.TrimSpace(parti[len(parti)-1]))
	if err != nil {
		return time.Time{}, false
	}
	oggi := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	if inizio.After(oggi) {
		return time.Time{}, false
	}
	if fine.After(oggi) {
		fine = oggi
	}
	if fine.Before(oggi.AddDate(0, 0, -costoGuardiaGiorni)) {
		return time.Time{}, false
	}
	return fine, true
}

// paramsSonda costruisce i filtri della sonda: la finestra sull'anno in corso
// più i soli filtri strutturali della ricerca. Ritorna nil quando l'archivio
// non ha alcuna dimensione temporale interrogabile (`biblioteca`): lì non c'è
// niente da misurare.
func paramsSonda(arc icaro.Archive, params map[string]string, anno int) map[string]string {
	finestra := finestraAnno(arc, anno)
	if finestra == nil {
		return nil
	}
	out := make(map[string]string, len(finestra)+len(filtriStrutturaliLatenza))
	for k, v := range finestra {
		out[k] = v
	}
	for _, k := range filtriStrutturaliLatenza {
		if v := strings.TrimSpace(params[k]); v != "" {
			out[k] = v
		}
	}
	return out
}

// sondaLatenza misura fin dove arriva l'archivio, e solo quando serve: la
// ricerca è tornata vuota e il periodo chiesto è abbastanza recente da valere
// una richiesta. Ritorna nil quando non si è potuto misurare — l'avviso esce
// lo stesso, senza cifra, invece di inventarne una.
func sondaLatenza(ctx context.Context, recs []icaro.Record, arc icaro.Archive, params map[string]string, now time.Time) *latenzaMisura {
	if len(recs) > 0 {
		return nil
	}
	if _, ok := finestraLatenza(arc.Slug, params, now); !ok {
		return nil
	}
	if paramsSonda(arc, params, now.Year()) == nil {
		// Nessuna dimensione temporale interrogabile: `biblioteca`.
		return nil
	}
	// Il tempo è limitato perché questo è un avviso, non il risultato: se il
	// portale è lento, si rinuncia alla cifra e si consegna comunque la risposta.
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	// L'anno in corso, e se è vuoto quelli prima. Un archivio molto indietro a
	// gennaio ha il suo record più recente a dicembre: fermarsi all'anno in
	// corso vuol dire perdere la cifra proprio a cavallo d'anno, cioè quando il
	// ritardo è più grande. Si torna indietro quanto `sync coverage`, che è il
	// comando a cui questo avviso rimanda: se i due numeri divergessero, chi
	// legge non saprebbe a quale credere. Le richieste in più si pagano solo
	// quando l'anno in corso è davvero senza documenti.
	for indietro := 0; indietro <= annoIndietroMax; indietro++ {
		anno := now.Year() - indietro
		max, esaurito := frontieraDellAnno(ctx, arc, params, anno)
		if max == "" {
			if !esaurito {
				// L'anno c'è ma non si è potuto misurare (errore, finestra
				// troncata su un archivio in ordine sparso): tornare indietro
				// darebbe la frontiera dell'anno prima spacciata per l'ultima.
				return nil
			}
			continue
		}
		frontiera, err := time.Parse("2006-01-02", max)
		if err != nil {
			return nil
		}
		oggi := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
		return &latenzaMisura{Frontiera: frontiera, Giorni: int(oggi.Sub(frontiera).Hours() / 24)}
	}
	return nil
}

// frontieraDellAnno misura la data più alta di un anno solo. Ritorna la data e
// se l'anno è stato letto fino in fondo: un anno vuoto letto per intero si
// salta e si guarda quello prima, un anno che non si è saputo leggere no.
func frontieraDellAnno(ctx context.Context, arc icaro.Archive, params map[string]string, anno int) (string, bool) {
	sonde := paramsSonda(arc, params, anno)
	if sonde == nil {
		return "", false
	}
	// Una sessione nuova, non il client della ricerca: `sync_coverage.go`
	// documenta che una sessione riusata non ripete la ricerca, la continua, e
	// qui il danno sarebbe una frontiera calcolata su righe già scorse.
	prime, troncato, err := sondaNuova().cerca(ctx, arc, sonde, 20, 1)
	if err != nil {
		return "", false
	}
	return massimoDellaPagina(dateInOrdine(prime), troncato)
}

// massimoDellaPagina decide, dalle sole righe della prima pagina, se la
// frontiera dell'anno è già in mano. È la parte che si prova senza rete.
//
// Il secondo valore distingue «anno vuoto, e lo so perché l'ho letto tutto» da
// «non ho saputo leggerlo»: solo il primo autorizza a guardare l'anno prima,
// perché il secondo darebbe la frontiera di un anno più vecchio spacciandola
// per l'ultima.
func massimoDellaPagina(date []string, troncato bool) (string, bool) {
	if len(date) == 0 {
		return "", !troncato
	}
	if decrescente(date) {
		return date[0], true
	}
	// L'ordine non scende: il massimo può stare in fondo, e la prima riga non è
	// la frontiera. Quanto costa saperlo lo dice `troncato`: se la prima pagina
	// ha esaurito la finestra, quelle righe sono tutte le righe dell'anno e il
	// massimo si calcola qui, senza chiedere altro — è `risoluzioni`, 3 righe
	// nel 2026 in ordine sparso. Se invece è troncata, l'anno è grande e
	// leggerlo tutto vorrebbe dire decine di richieste per una riga di avviso:
	// si rinuncia alla cifra. È `leggi`, 262 righe, dove una versione
	// precedente di questo codice spendeva 16 secondi per poi buttare via il
	// risultato.
	if troncato {
		return "", false
	}
	return massimo(date), true
}

// latenzaHint avvisa quando una ricerca con --data che arriva a ridosso di oggi
// non trova nulla. Il vuoto e la copertura della fonte viaggiano su due comandi:
// chi cerca l'interrogazione di due giorni fa ottiene `[]` e non sa che
// l'archivio si ferma a un mese prima.
//
// Resta senza rete e senza stato: la misura, se c'è, arriva già fatta da
// `sondaLatenza`. Così la decisione di parlare o tacere si prova offline, che è
// dove servono i casi limite.
func latenzaHint(recs []icaro.Record, slug string, params map[string]string, now time.Time, m *latenzaMisura) string {
	if len(recs) > 0 {
		return ""
	}
	fine, ok := finestraLatenza(slug, params, now)
	if !ok {
		return ""
	}
	if m == nil {
		if !archivioMisurabile(slug, now.Year()) {
			// Su questi archivi la misura non esiste e non esisterà: rimandare a
			// `sync coverage` vorrebbe dire mandare l'utente a leggere lo stesso
			// «non misurabile» che abbiamo già in mano. Un avviso che non porta
			// da nessuna parte è rumore, e si tace.
			return ""
		}
		return fmt.Sprintf("hint: nessun risultato, ma il periodo chiesto arriva a ridosso di oggi e non si è potuto misurare fin dove arriva la fonte: il vuoto può essere latenza, non assenza. `sync coverage --resources %s` dice l'ultima data che l'archivio ha davvero.", slug)
	}
	if !fine.After(m.Frontiera) {
		// La fonte ha documenti più recenti del periodo chiesto: la latenza da
		// sola non spiega questo vuoto, quindi l'avviso non esce. Non si
		// dichiara però che l'atto non esiste: la frontiera è la data più alta
		// fra le righe lette, non una prova di completezza all'indietro.
		return ""
	}
	return fmt.Sprintf("hint: nessun risultato, ma il periodo chiesto va oltre dove arriva la fonte: l'archivio %s%s si ferma al %s, %d giorni fa. Il vuoto può essere latenza, non assenza.", slug, clausolaSonda(params), m.Frontiera.Format("2006-01-02"), m.Giorni)
}

// archivioSenzaData dice se l'archivio non ha affatto un filtro per data, e
// quindi esprime le finestre temporali solo per anno. È `leggi`.
func archivioSenzaData(slug string) bool {
	arc := icaro.BySlug(slug)
	if arc == nil {
		return false
	}
	_, ok := arc.FieldMap["data"]
	return !ok
}

// archivioMisurabile dice se su questo archivio una frontiera si può misurare.
//
// `biblioteca` non ha colonna data, `pareri` scrive le date a parole e spesso
// tagliate («17 luglio 2»): su tutti e due `sync coverage` risponde «non
// misurabile», e la sonda non può fare meglio. Qui la differenza che conta non
// è fra misura riuscita e fallita, è fra «stavolta non ci siamo riusciti», dove
// l'avviso senza cifra serve ancora, e «qui non c'è niente da misurare», dove
// l'avviso manderebbe soltanto a sbattere.
func archivioMisurabile(slug string, anno int) bool {
	arc := icaro.BySlug(slug)
	if arc == nil {
		return false
	}
	return finestraAnno(*arc, anno) != nil
}

// clausolaSonda nomina i filtri con cui la frontiera è stata misurata, e solo
// quelli.
//
// Qui prima c'era «con i filtri di questa ricerca», che era falso ogni volta
// che la ricerca ne aveva altri: `paramsSonda` lascia fuori `testo`, `frase` e
// `firmatario`, quindi su `--testo bilancio` la frase prometteva la data
// dell'ultima interrogazione sul bilancio e consegnava quella dell'archivio.
// È lo stesso difetto che questa modifica è nata per togliere - un messaggio
// che dichiara una misura diversa da quella fatta - e ricomparso nella prosa
// invece che nel numero.
func clausolaSonda(params map[string]string) string {
	// I nomi dei flag non si scrivono come sono: gli altri avvisi di questa CLI
	// sono frasi italiane, e «per legisl 18» stonerebbe in mezzo a loro.
	etichette := map[string]string{
		"commissione": "la commissione",
		"codcom":      "la commissione",
		"legisl":      "la legislatura",
	}
	var parti []string
	for _, k := range filtriStrutturaliLatenza {
		if v := strings.TrimSpace(params[k]); v != "" {
			parti = append(parti, etichette[k]+" "+v)
		}
	}
	if len(parti) == 0 {
		return ""
	}
	if len(parti) == 1 {
		return ", per " + parti[0] + ","
	}
	return ", per " + strings.Join(parti[:len(parti)-1], ", ") + " e " + parti[len(parti)-1] + ","
}

// spezzatoHint dichiara che la risposta è stata ricomposta da sottorange.
//
// Sull'ordine si dice il vero e nient'altro: le fette escono dalla più recente
// alla più vecchia, ma `ordinaPerPertinenza` rimescola dopo, quindi promettere
// un ordine per sottoperiodo sarebbe una seconda affermazione non verificata al
// posto di quella che questo lavoro ha tolto. Si dichiara che l'ordine può
// differire, che è ciò che si sa.
func spezzatoHint(spezzato bool) string {
	if !spezzato {
		return ""
	}
	return "il portale ha rifiutato il periodo chiesto in un colpo solo: la ricerca è stata rifatta su sottoperiodi e i risultati uniti. Le righe sono complete; l'ordine può differire da quello di una ricerca unica."
}

// rifiutoHint traduce il rifiuto del portale in una mossa. Senza, l'utente legge
// un codice del motore e non sa che la strada è restringere il periodo — che è
// l'unica cosa che qui funziona, perché la soglia è sul numero di documenti.
func rifiutoHint(err error) string {
	rifiutata := new(icaro.QueryFailedError)
	if !errors.As(err, &rifiutata) {
		return ""
	}
	// Due rifiuti, due mosse. Sulla sintassi restringere il periodo non serve:
	// la stessa espressione viene rifiutata su nove mesi come su un giorno, e
	// mandarci l'utente e' mandarlo in un vicolo cieco (misurato il 2026-09-06
	// su `--iter "Approvato dall'Assemblea"`).
	if rifiutata.Malformata {
		return "il portale non ha potuto costruire la ricerca: c'è un carattere che il suo motore non accetta dentro un valore. Restringere il periodo non cambia nulla. Il motore accetta lettere, cifre, spazio e il troncamento `$`: togli la punteggiatura dal valore, oppure scrivi l'espressione a mano con --isis-query."
	}
	return "il portale ha rifiutato la ricerca: cede oltre un certo numero di documenti, e la soglia cambia da archivio ad archivio. Restringi il periodo (--data su una finestra più corta) o aggiungi un filtro che riduca i documenti."
}

// punteggiaturaHint dichiara la riscrittura fatta da icaro.ValoreRipulito.
//
// Il valore che parte non e' quello scritto dall'utente, e chi legge deve poter
// rifare la query a mano: senza questo avviso la CLI consegnerebbe i risultati
// di una domanda leggermente diversa da quella posta, in silenzio — lo stesso
// difetto che fraseHint esiste per chiudere.
//
// Muto sugli archivi /bd/. La riscrittura vive dentro BuildQuery, e quel
// backend BuildQuery non lo attraversa: `resoconti cerca --testo
// "dell'ambiente"` spedisce il valore intatto nella POST del form e torna
// righe. Dire li' che il valore e' partito diverso e' un avviso che afferma il
// falso, che e' peggio dell'avviso mancante: manda a rifare a mano una query
// che era gia' quella giusta.
func punteggiaturaHint(slug string, params map[string]string) string {
	if icaro.IsBDArchive(slug) {
		return ""
	}
	rimossi, presenti := icaro.ValoriRipuliti(params)
	if !presenti {
		return ""
	}
	flag := make([]string, 0, len(rimossi))
	for k := range rimossi {
		flag = append(flag, k)
	}
	sort.Strings(flag)

	// Due avvisi, non uno, perche' descrivono due cose diverse. Sui campi
	// normali la punteggiatura diventa uno spazio. Su un identificativo no: la
	// fonte lo tiene sia unito sia a token separati, dalle cifre il
	// raggruppamento non si deduce, e partono tutte le segmentazioni possibili
	// in OR. Infilare il secondo caso nella frase del primo direbbe
	// «sostituiti da spazio» di una riscrittura che non e' quella — ed e' lo
	// stesso difetto, un messaggio che afferma qualcosa di non vero della
	// corsa che descrive.
	var spazi, identificativi []string
	rimossiSpazi := map[string][]string{}
	for _, k := range flag {
		pulito, _ := icaro.ValoreRipulito(k, params[k])
		if icaro.CampoIdentificativo(k) {
			// Il NUMERO, non l'espressione: sono quasi mille caratteri, e un
			// avviso che riversa la query nel terminale non lo legge nessuno.
			// Chi la vuole vedere ha --dry-run.
			identificativi = append(identificativi, fmt.Sprintf("--%s «%s» è partito in %d grafie",
				k, strings.TrimSpace(params[k]), icaro.NumeroGrafie(pulito)))
			continue
		}
		spazi = append(spazi, fmt.Sprintf("--%s «%s» è partito come «%s»", k, strings.TrimSpace(params[k]), pulito))
		rimossiSpazi[k] = rimossi[k]
	}

	var frasi []string
	if len(spazi) > 0 {
		frasi = append(frasi, fmt.Sprintf(
			"il motore del portale rifiuta la punteggiatura dentro un valore, quindi %s (%s sostituiti da spazio). Non è una resa: il portale indicizza la punteggiatura come separatore di parole, e in un valore di campo lo spazio vale adiacenza.",
			strings.Join(spazi, "; "), caratteriHint(rimossiSpazi)))
	}
	if len(identificativi) > 0 {
		frasi = append(frasi, fmt.Sprintf(
			"%s: l'archivio tiene lo stesso identificativo sia unito sia a gruppi separati, e dalle cifre il raggruppamento non si deduce (dipende dal registrante), quindi partono tutte le segmentazioni possibili. `--dry-run` mostra l'espressione.",
			strings.Join(identificativi, "; ")))
	}
	return "hint: " + strings.Join(frasi, " ") + " Per scrivere l'espressione a mano usa --isis-query."
}

// caratteriHint nomina i caratteri tolti, una volta ciascuno e in ordine.
func caratteriHint(rimossi map[string][]string) string {
	visto := map[string]bool{}
	var uniq []string
	for _, cs := range rimossi {
		for _, c := range cs {
			if !visto[c] {
				visto[c] = true
				uniq = append(uniq, c)
			}
		}
	}
	sort.Strings(uniq)
	return strings.Join(virgolette(uniq), ", ")
}

// uniscoHint concatena gli avvisi non vuoti in un unico campo `hint`: la busta
// ne espone uno solo, e due frasi separate da spazio si leggono meglio di una
// struttura annidata che ogni consumatore dovrebbe imparare.
func uniscoHint(parts ...string) string {
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(strings.TrimPrefix(p, "hint: ")); p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, " ")
}

// uniscoHintPrefissato unisce avvisi gia' pronti per stderr tenendo un solo
// prefisso `hint: `. Serve dove lo stesso valore va sia su stderr sia dentro
// uniscoHint (che il prefisso lo toglie): due avvisi concatenati devono
// leggersi come una riga sola, non come «hint: ... hint: ...».
func uniscoHintPrefissato(parts ...string) string {
	unito := uniscoHint(parts...)
	if unito == "" {
		return ""
	}
	return "hint: " + unito
}

func warnPertinenza(hint string) {
	if hint != "" {
		fmt.Fprintln(os.Stderr, hint)
	}
}

// fraseHint avvisa quando `--frase` non ha potuto esprimere l'adiacenza.
//
// I titoli delle manovre sono fatti così: «Coesione e crescita». La
// congiunzione è anche l'operatore AND di ISIS, quindi la locuzione non è
// esprimibile parola-per-parola: il comando scarta la congiunzione e allarga
// la distanza (`coesione adj2 crescita`), che è una prossimità, non la
// locuzione esatta promessa dal flag. Il flag consegnava già qualcosa di
// diverso da quel che prometteva; la differenza fra prima e adesso è che
// adesso lo dice, e dice dove sta la via esatta.
func fraseHint(params map[string]string) string {
	// Il valore da cui partire e' quello RIPULITO, non quello scritto: la
	// punteggiatura viene tolta prima che adjJoinWords costruisca
	// l'espressione, e descrivere la degradazione sul valore grezzo
	// annuncerebbe una query che nessuno ha eseguito.
	v, _ := icaro.ValoreRipulito("frase", params["frase"])
	if v == "" {
		return ""
	}
	expr, scartati, collisioni := icaro.FraseDegradata(v)
	// Collisione non risolvibile: la parola e' piena e toglierla falsificherebbe
	// la ricerca, quindi la frase e' partita intatta — e il portale la legge
	// come un'espressione booleana. Prima questo caso era muto.
	if len(collisioni) > 0 {
		verbo, cosa := "è", "un operatore di ricerca"
		if len(collisioni) > 1 {
			verbo, cosa = "sono", "operatori di ricerca"
		}
		return fmt.Sprintf(
			"hint: %s in «%s» %s anche %s del portale: la locuzione non è esprimibile e la ricerca è partita così com'era, cioè letta come un'espressione booleana. Per scrivere l'espressione a mano usa --isis-query.",
			paroleHint(collisioni), v, verbo, cosa)
	}
	if len(scartati) == 0 {
		return ""
	}
	// --testo prima di --isis-query, ed è l'ordine giusto: quando la distanza
	// non basta perché il titolo vero infila fra le due parole più articoli di
	// quanti se ne possano prevedere, la via che trova l'atto è la ricerca a
	// testo libero, non l'espressione scritta a mano — che è la più cara delle
	// due e chiede di conoscere la sintassi del portale.
	return fmt.Sprintf(
		"hint: %s in «%s» collide con il vocabolario di ricerca del portale e non può stare dentro una locuzione: la ricerca è partita come `%s`, cioè le parole vicine entro quella distanza, non la locuzione esatta. Se torna vuota, riprova con --testo (le stesse parole, senza vincolo di ordine); per scrivere l'espressione a mano usa --isis-query.",
		paroleHint(scartati), v, expr)
}

// paroleHint nomina uno o piu' token nell'avviso, con l'articolo giusto.
func paroleHint(tok []string) string {
	if len(tok) == 1 {
		return "la parola " + virgolette(tok)[0]
	}
	return "le parole " + strings.Join(virgolette(tok), " e ")
}

// terminiRicerca estrae le parole cercate a testo libero (--testo, --frase).
// Gli operatori ISIS espliciti passati con --isis-query non entrano: lì
// l'utente ha costruito la query e non vogliamo riordinargliela sotto i piedi.
func terminiRicerca(params map[string]string) []string {
	var out []string
	for _, k := range []string{"testo", "frase"} {
		v := strings.TrimSpace(params[k])
		if v == "" {
			continue
		}
		// Una query con parentesi o operatori è roba costruita a mano: si
		// riordina solo il testo libero.
		if strings.ContainsAny(v, "()*$") {
			continue
		}
		for _, w := range strings.Fields(strings.ToLower(v)) {
			if len(w) > 2 && !isOperatoreISIS(w) {
				out = append(out, w)
			}
		}
	}
	return out
}

func isOperatoreISIS(w string) bool {
	switch w {
	case "e", "o", "non", "and", "or", "not", "adj":
		return true
	}
	return false
}

// titoloCapFonte è il numero di caratteri a cui la lista dei risultati del
// portale tronca i titoli: oltre non si va in nessun archivio (ddl, mozioni,
// interrogazioni, leggi).
const titoloCapFonte = 256

// titoloSospetto è la lunghezza da cui un titolo va considerato tagliato. È il
// cap meno uno perché quando il taglio cade su uno spazio la coda viene
// ripulita: in `mozioni cerca --legisl 18` convivono titoli da 256 e da 255,
// entrambi interrotti a metà frase. Alzarla a titoloCapFonte rimetterebbe i
// secondi fra i fuori tema.
const titoloSospetto = titoloCapFonte - 1

// titoloTroncato riporta se il titolo è arrivato al tetto della fonte, cioè se
// quello che vediamo può non essere il titolo intero.
//
// Perché conta: il ddl 199 della XVII si intitola «…riconoscimento degli
// svantaggi derivanti dalla condizione di insularità», ma la lista lo taglia su
// «…svantaggi deriva». Cercando `--frase "condizione di insularità"` il titolo
// visibile non matcha, e senza questo controllo l'atto finiva in coda con
// l'avviso «nessun risultato ha i termini nel titolo»: un falso negativo
// proprio sui titoli lunghi (schemi di progetto di legge, disegni di legge
// voto), che sono i più difficili da trovare.
func titoloTroncato(titolo string) bool {
	return utf8.RuneCountInString(titolo) >= titoloSospetto
}

// ordinaPerPertinenza porta davanti i record che hanno TUTTI i termini nel
// titolo, lasciando invariato l'ordine relativo dentro ciascun gruppo (il
// portale ordina per data, e dentro il gruppo quell'ordine resta leggibile).
//
// I gruppi sono tre, non due: in mezzo stanno i titoli troncati dalla fonte,
// dove il termine può esserci nella parte non mostrata. Non sono un match
// dimostrato, ma nemmeno un no: metterli in coda insieme ai fuori tema
// nasconderebbe l'atto giusto sotto quelli sbagliati.
//
// Limite dichiarato: agisce sulla finestra già scaricata. Se il documento
// pertinente sta oltre --limit, nessun riordino lo fa comparire — per quello
// c'è pertinenzaHint, che dice di alzare il limite invece di lasciar
// concludere che il documento non esista.
func ordinaPerPertinenza(recs []icaro.Record, termini []string) []icaro.Record {
	if len(termini) == 0 || len(recs) < 2 {
		return recs
	}
	testa := make([]icaro.Record, 0, len(recs))
	incerti := make([]icaro.Record, 0, len(recs))
	coda := make([]icaro.Record, 0, len(recs))
	for _, r := range recs {
		switch {
		case titoloMatcha(r.Title, termini):
			testa = append(testa, r)
		case titoloTroncato(r.Title):
			incerti = append(incerti, r)
		default:
			coda = append(coda, r)
		}
	}
	return append(append(testa, incerti...), coda...)
}

// titoloMatcha riporta se il titolo contiene tutti i termini cercati.
func titoloMatcha(titolo string, termini []string) bool {
	t := strings.ToLower(titolo)
	for _, w := range termini {
		if !strings.Contains(t, w) {
			return false
		}
	}
	return true
}

// pertinenzaHint avvisa quando una ricerca testuale ha prodotto risultati in
// cui NESSUN titolo contiene i termini: è il sintomo che il documento cercato
// sta oltre la finestra. Su `--testo "gestione rifiuti"` i primi dieci sono
// debiti fuori bilancio e leggi di stabilità, mentre il ddl con quelle parole
// nel titolo è il 75° — e chi si ferma al limite di default conclude che non
// esista.
//
// Se però fra i risultati ci sono titoli troncati dalla fonte, «nessuno ha i
// termini nel titolo» sarebbe una bugia: il termine può stare nei caratteri
// tagliati. In quel caso l'avviso cambia e dice dove guardare, invece di
// mandare a cercare più in basso un atto che è già sotto gli occhi.
//
// Il rimedio suggerito dipende dall'archivio: `--frase` esiste solo sul flusso
// Icaro, e sui tre serviti da /bd/ (resoconti, sommari, convocazioni) non è
// nemmeno un flag. Consigliarlo lì manderebbe in un vicolo cieco chi segue
// l'avviso alla lettera, che è esattamente chi l'avviso deve aiutare.
func pertinenzaHint(recs []icaro.Record, termini []string, slug string, fraseUsata bool) string {
	if len(termini) == 0 || len(recs) == 0 {
		return ""
	}
	rimedio := "alza --limit, oppure usa --frase per la locuzione esatta"
	// Consigliare --frase a chi ha gia' passato --frase manda in un cerchio:
	// e' l'avviso a cui e' arrivato proprio seguendo il flag. Stesso motivo del
	// ramo /bd/, dove il flag non esiste.
	if icaro.IsBDArchive(slug) || fraseUsata {
		rimedio = "alza --limit"
	}
	troncati := 0
	for _, r := range recs {
		if titoloMatcha(r.Title, termini) {
			return ""
		}
		if titoloTroncato(r.Title) {
			troncati++
		}
	}
	quali := strings.Join(virgolette(termini), " e ")
	if troncati > 0 {
		apri := "apri il documento per il titolo intero"
		if g := comandoGet(slug); g != "" {
			apri = fmt.Sprintf("apri il documento per il titolo intero (`%s`)", g)
		}
		return fmt.Sprintf(
			"hint: nessuno dei %d risultati mostrati ha %s nel titolo visibile, ma %s al limite di %d caratteri della lista del portale: il termine può stare nella parte non mostrata, quindi l'assenza dal titolo non prova nulla. Quei risultati sono stati portati in cima: %s. Altrimenti %s.",
			len(recs), quali, plurale(troncati, "1 titolo è tagliato", "%d titoli sono tagliati"), titoloCapFonte, apri, rimedio)
	}
	return fmt.Sprintf(
		"hint: nessuno dei %d risultati mostrati ha %s nel titolo: la ricerca a testo libero aggancia anche i documenti che citano i termini nel corpo, e il portale ordina per data, non per pertinenza. L'atto che cerchi può stare più in basso: %s.",
		len(recs), quali, rimedio)
}

// comandoGet è il sottocomando che apre il documento intero di un archivio, o
// "" per i tre che non ne hanno (convocazioni, sommari, biblioteca).
//
// Serve agli avvisi. «Apri il documento» senza dire con quale comando lascia il
// lavoro proprio a chi l'avviso deve aiutare: chi legge un hint sul titolo
// tagliato di solito non sa che il titolo intero sta in `<archivio> get`, e non
// c'è motivo di fargli cercare il comando.
func comandoGet(slug string) string {
	switch slug {
	case "leggi":
		// Le leggi riusano il numero ogni anno: senza --anno il comando apre la
		// legge di un altro anno. È la stessa ragione per cui esiste
		// runGetExtra, e un avviso che la ignora manda alla legge sbagliata.
		return "leggi get <legisl> <numero> --anno <anno>"
	case "ddl", "resoconti", "pareri", "interrogazioni", "interpellanze", "mozioni", "odg", "risoluzioni":
		return slug + " get <legisl> <numero>"
	}
	return ""
}

// unDocPerNumero riporta se in quell'archivio legislatura+numero identificano
// UN documento. Vale quasi ovunque, ma non su due archivi:
//
//   - leggi (201) è indicizzato per articolo: una legge di venti articoli sono
//     venti righe con lo stesso numero (vedi leggi_collapse.go);
//   - resoconti (217) su Icaro è indicizzato per punto dell'ordine del giorno,
//     quindi una seduta sono più frammenti.
//
// Lì più righe con lo stesso numero sono la norma e segnalarle sarebbe rumore
// a ogni ricerca. Altrove sono una cosa che chi legge deve sapere.
func unDocPerNumero(slug string) bool {
	switch slug {
	case "leggi", "resoconti":
		return false
	}
	return true
}

// numeroPerCommissione riporta se in quell'archivio il numero riparte da 1 in
// ogni commissione. Misurato il 2026-10-11:
//
//   - sommari: la seduta 200 della XVIII esiste nella I, nella II, nella IV e
//     nella V, quattro sedute diverse;
//   - risoluzioni: il numero è `1/I`, `1/II`…, e sotto 18/1 ci sono otto atti
//     con titoli e date diversi.
//
// Lì due righe con lo stesso numero non sono versioni della stessa pratica, e
// un `--numero` senza commissione può consegnare la seduta o l'atto di
// un'altra commissione senza che niente lo faccia notare: la seduta 240 della
// II (06/10/2026) non era ancora pubblicata, e `--numero 240` dava la 240
// della I come unica risposta.
func numeroPerCommissione(slug string) bool {
	switch slug {
	case "sommari", "risoluzioni":
		return true
	}
	return false
}

// campoRecord legge un campo della riga con la stessa normalizzazione che usa
// flatRecords ("Legisl." → "legisl"), così l'avviso ragiona sulle chiavi che
// chi legge l'output ha davanti.
func campoRecord(r icaro.Record, chiave string) string {
	for k, v := range r.Fields {
		if strings.ToLower(strings.TrimSuffix(k, ".")) == chiave {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// omonimiHint avvisa che nella finestra ci sono più righe con lo stesso
// legislatura+numero.
//
// Non sono duplicati da scartare: sul ddl 6030 il portale tiene due documenti
// distinti — docno 9513, con il testo del ddl e l'iter aggiornato, e docno
// 9390, la sola scheda ferma a due settimane prima. Nei campi della lista sono
// identici in tutto, titolo e data comprese, quindi senza questo avviso chi
// legge crede di vedere la stessa riga due volte e ne scarta una a caso.
//
// Limite dichiarato, come per pertinenzaHint: conta dentro la finestra già
// scaricata. Con `--limit 1` sul 6030 la seconda riga non c'è e l'avviso tace —
// lì a dire che manca qualcosa è `troncato`/truncatedHint, che in quel caso
// parla sempre. Il silenzio di questo avviso non è la prova che il numero
// agganci un documento solo.
func omonimiHint(recs []icaro.Record, slug string) string {
	// Sulle risoluzioni la lista non dice di quale commissione sia la riga,
	// quindi righe con lo stesso numero non si possono distinguere da qui: ne
	// parla numeroCommissioneHint, che non le chiama versioni.
	if !unDocPerNumero(slug) || slug == "risoluzioni" || len(recs) < 2 {
		return ""
	}
	visti := map[string]int{}
	var doppi []string
	for _, r := range recs {
		n := campoRecord(r, "numero")
		if n == "" {
			continue
		}
		k := campoRecord(r, "legisl") + "/" + n
		// Sui sommari la commissione sta nel titolo della riga: la seduta 200
		// della I e quella della II sono due sedute, non due versioni.
		if slug == "sommari" {
			k += "/" + titoloAlias(r)
		}
		visti[k]++
		if visti[k] == 2 {
			doppi = append(doppi, n)
		}
	}
	if len(doppi) == 0 {
		return ""
	}
	apri := ""
	if g := comandoGet(slug); g != "" {
		apri = fmt.Sprintf(" `%s` ne apre uno e ne riporta il `docno`, che è l'identificatore stabile del documento.", g)
	}
	return fmt.Sprintf(
		"hint: %s con più di una riga (%s): il portale tiene documenti distinti sotto lo stesso numero — di norma versioni diverse della stessa pratica, a volte atti distinti o una scheda vuota accanto a quella vera: guarda titoli e date prima di scartarne una.%s",
		plurale(len(doppi), "1 numero compare", "%d numeri compaiono"), strings.Join(doppi, ", "), apri)
}

var (
	reOrdinaleCommissione = regexp.MustCompile(`Commissione (PRIMA|SECONDA|TERZA|QUARTA|QUINTA|SESTA)\b`)
	reSiglaRisoluzione    = regexp.MustCompile(`(?i)risoluzione\s+n\.\s*(\d+\s*/\s*[IVX]+)\b`)
)

// commissioneRisoluzione dice di quale commissione sia la risoluzione aperta.
// Nei campi della lista e della scheda la commissione non c'è: la si legge
// nell'iter («Seduta n. 26 0200 Commissione SECONDA»), che dà l'ordinale da
// ripassare a --commissione, e in mancanza nella sigla del testo, che il
// portale scrive in più forme («RISOLUZIONE N. 1/I», «Risoluzione n. 1/V»).
func commissioneRisoluzione(fields map[string]string, body string) string {
	for _, k := range []string{"Iter Attuale", "Iter Storico"} {
		if m := reOrdinaleCommissione.FindStringSubmatch(fields[k]); m != nil {
			return "Commissione " + m[1]
		}
	}
	if m := reSiglaRisoluzione.FindStringSubmatch(body); m != nil {
		return strings.Join(strings.Fields(m[1]), "")
	}
	return ""
}

// numeroCommissioneHint avvisa che sugli archivi numerati per commissione un
// numero senza commissione non identifica niente. Parla anche su una riga sola,
// perché è lì il tranello: `ddl iter` dà «seduta 240, Commissione SECONDA», chi
// cerca `--numero 240` riceve la 240 della I come unica risposta e la legge
// come quella che voleva.
//
// Sui sommari tace senza `--numero`: la commissione sta nel titolo di ogni
// riga, e una lista per anno con numeri ripetuti si legge da sé. Sulle
// risoluzioni la lista non la porta, quindi parla anche quando i numeri
// ripetuti compaiono in una ricerca senza `--numero`.
func numeroCommissioneHint(recs []icaro.Record, slug string, params map[string]string) string {
	if !numeroPerCommissione(slug) ||
		strings.TrimSpace(params["commissione"]) != "" || strings.TrimSpace(params["codcom"]) != "" {
		return ""
	}
	numero := strings.TrimSpace(params["numero"])
	switch slug {
	case "sommari":
		if numero == "" {
			return ""
		}
		return fmt.Sprintf(
			"hint: i numeri di seduta ripartono in ogni commissione: `--numero %s` senza commissione restituisce le sedute %s di tutte le commissioni che l'hanno pubblicata (la commissione sta in `titolo`), e quella che cerchi può non esserci ancora. Per fissarla aggiungi `--codcom 1-6` o `--commissione` (es. SECONDA o Bilancio): `ddl iter` la riporta in `sede` accanto al numero della seduta.",
			numero, numero)
	case "risoluzioni":
		var ripetuti []string
		if numero == "" {
			visti := map[string]int{}
			for _, r := range recs {
				n := campoRecord(r, "numero")
				k := campoRecord(r, "legisl") + "/" + n
				visti[k]++
				if n != "" && visti[k] == 2 {
					ripetuti = append(ripetuti, n)
				}
			}
			if len(ripetuti) == 0 {
				return ""
			}
		}
		chi := "righe con lo stesso numero"
		if len(ripetuti) > 0 {
			chi = fmt.Sprintf("righe con lo stesso numero (%s)", strings.Join(ripetuti, ", "))
		}
		return fmt.Sprintf(
			"hint: le risoluzioni sono numerate per commissione (la 1/I e la 1/II sono atti diversi) e la lista non dice di quale commissione sia ogni riga: %s sono atti distinti, non versioni. Per restringere aggiungi `--commissione` con l'ordinale (PRIMA..SESTA; «I» non aggancia nulla) o una parola della denominazione (es. Affari).",
			chi)
	}
	return ""
}

// plurale sceglie fra le due forme e formatta il conteggio: un avviso che dice
// «1 titoli» si legge come un bug e toglie credito al resto del messaggio.
func plurale(n int, uno, molti string) string {
	if n == 1 {
		return uno
	}
	return fmt.Sprintf(molti, n)
}

func virgolette(termini []string) []string {
	out := make([]string, 0, len(termini))
	for _, t := range termini {
		out = append(out, "«"+t+"»")
	}
	return out
}

// warnTruncated avvisa su stderr quando la ricerca ha restituito solo una
// finestra dei risultati disponibili. Senza questo avviso l'assenza di un
// documento dalla lista è indistinguibile dalla sua assenza dall'archivio: è
// l'equivoco che ha fatto dare per "non ancora indicizzata" una legge che era
// regolarmente presente, ma oltre i primi 10 risultati.
// L'ordinamento del portale non è per pertinenza, quindi la finestra non
// contiene necessariamente i documenti più attinenti alla ricerca.
//
// Con --envelope l'avviso viaggia anche dentro il JSON (vedi emitEnvelope):
// su stderr resta comunque, perché è lì che lo legge chi usa la CLI a mano.
func warnTruncated(truncated bool, shown, totale int, slug string, maxPagesEsplicito bool) {
	if msg := truncatedHint(truncated, shown, totale, slug, maxPagesEsplicito); msg != "" {
		fmt.Fprintln(os.Stderr, msg)
	}
}

// emitEnvelope stampa i risultati avvolti in {risultati, troncato, hint}.
//
// Esiste perché l'avviso di troncamento nasceva su stderr e basta: in --agent
// il payload è un array puro, quindi chi consuma JSON non lo vedeva mai e
// leggeva una finestra troncata come "il documento non esiste". L'hint c'era,
// stampato accanto, e restava fuori dal dato.
//
// --select viene applicato DENTRO risultati, non alla busta: filtrare il
// livello esterno cancellerebbe i risultati (nessun record ha un campo
// "risultati") e lascerebbe le chiavi di servizio, cioè l'opposto di ciò che
// chiede chi scrive --select data,titolo. Le chiavi della busta restano
// sempre, che è il motivo per cui la busta esiste.
//
// `totale` è il numero dichiarato dalla fonte; 0 lo lascia fuori dalla busta,
// quando non c'è o non conta le stesse cose delle righe.
func emitEnvelope(w io.Writer, payload any, troncato bool, totale int, hint string, flags *rootFlags) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	// La busta ha un percorso di uscita suo (writeJSON, non
	// printOutputWithFlags), quindi l'iniezione di data_iso va rifatta qui:
	// senza, le stesse righe avevano data_iso senza --envelope e non l'avevano
	// con --envelope.
	raw = iniettaDataISO(raw)
	if flags.selectFields != "" {
		warnUnknownSelectFields(raw, flags.selectFields)
		// Stessa regola di printOutputWithFlags: nomi tutti sconosciuti →
		// selettore ignorato davvero, non righe ridotte a `{}`.
		if !selettoreTuttoIgnoto(raw, flags.selectFields) {
			raw = filterFields(raw, flags.selectFields)
		}
	} else if flags.compact {
		raw = compactFields(raw)
	}
	env := struct {
		Risultati json.RawMessage `json:"risultati"`
		Troncato  bool            `json:"troncato"`
		Totale    int             `json:"totale,omitempty"`
		Hint      string          `json:"hint,omitempty"`
	}{Risultati: raw, Troncato: troncato, Totale: totale, Hint: hint}
	if flags.quiet {
		return nil
	}
	return writeJSON(w, env)
}

// envelopeWanted riporta se l'output va avvolto. La busta è JSON: con --csv
// (che rende una tabella) e nelle viste a terminale non ha significato, quindi
// il flag viene ignorato invece di produrre un ibrido.
func envelopeWanted(w io.Writer, flags *rootFlags) bool {
	if !flags.envelope || flags.csv {
		return false
	}
	return flags.asJSON || !isTerminal(w)
}

// truncatedHint torna il testo dell'avviso, o "" quando non c'è nulla da dire.
// Separato da warnTruncated per poterlo verificare senza catturare stderr.
// hintLeggiCorte dice perché l'elenco aggregato può non essere tutto.
//
// Separato dal chiamante per poterlo verificare senza rete, come
// truncatedHint. Torna "" quando non c'è nulla da dire.
func hintLeggiCorte(truncated, mancanti bool, righe, leggi, limite int) string {
	switch {
	case !truncated:
		return ""
	case mancanti:
		return fmt.Sprintf(
			"lette %d righe-articolo e trovate solo %d delle %d leggi chieste: l'elenco può essere incompleto. Alza --limit, oppure restringi con --anno/--numero.",
			righe, leggi, limite)
	default:
		return fmt.Sprintf(
			"mostrate %d leggi, il massimo chiesto: l'archivio ne ha altre e la ricerca si è fermata qui. Alza --limit (es. --limit 50) prima di leggere questo elenco come completo.",
			leggi)
	}
}

// sommariHint nomina la strada che arriva all'atto quando la ricerca testuale
// sui ddl non ci arriva.
//
// Il caso è quello di una notizia che racconta una seduta senza dare il numero
// del disegno di legge: `ddl cerca --frase "enti locali" --anno 2024` esce
// troncato e ordinato per data, e il ddl 780 — quello della maratona di
// emendamenti del 17 settembre 2024 — non entra nella finestra. Il sommario
// della commissione di quel giorno lo nomina per esteso, e da lì `ddl iter`
// chiude la storia.
//
// L'avviso di troncamento già dice che l'ordinamento non è per pertinenza, cioè
// che l'atto può stare oltre la finestra; qui si aggiunge l'unica cosa che
// mancava, dove andarlo a prendere. Esce solo sui ddl (è l'archivio che i
// sommari di commissione citano per numero) e solo su una ricerca a testo
// libero: chi cerca per numero l'atto ce l'ha già.
//
// `--commissione` non si chiede, si offre: chi parte da una notizia la data ce
// l'ha e la commissione quasi mai, e mandarlo a compilare proprio il valore che
// gli manca rimanda al punto di partenza. La sola data risponde — `commissioni
// sommari --legisl 18 --data 2024-09-17` dà le 7 sedute di quel giorno,
// `troncato: false` — perché la troncatura del backend /bd/ dipende dalla
// dimensione della risposta e una giornata sola è piccola.
func sommariHint(truncated bool, slug string, params map[string]string, termini []string) string {
	if !truncated || slug != "ddl" || len(termini) == 0 {
		return ""
	}
	legisl := strings.TrimSpace(params["legisl"])
	if legisl == "" {
		legisl = "<legisl>"
	}
	return fmt.Sprintf(
		"hint: se parti da una notizia che dà la data di una seduta ma non il numero dell'atto, la ricerca testuale sui ddl non è la strada più corta: `commissioni sommari --legisl %s --data AAAA-MM-GG` nomina i disegni di legge esaminati quel giorno (aggiungi `--commissione <nome>` solo se la sai), e `ddl iter %s <numero>` ne chiude l'iter.",
		legisl, legisl)
}

func truncatedHint(truncated bool, shown, totale int, slug string, maxPagesEsplicito bool) string {
	if !truncated {
		return ""
	}
	const finestra = "La finestra la decide l'ordine della fonte, non la pertinenza, e il riordino della CLI lavora solo sulle righe scaricate: un documento che stai cercando può stare oltre."
	totale = totaleCoerente(totale, shown)
	switch {
	case totale == 0:
		alza := "alza --limit (es. --limit 50)"
		if maxPagesEsplicito {
			alza = "alza --limit e --max-pages (es. --limit 50 --max-pages 5)"
		}
		return fmt.Sprintf("hint: risultati troncati: mostrati %d, l'archivio %s ne ha altri. %s Prima di concludere che non esiste, %s o restringi la ricerca.",
			shown, slug, finestra, alza)
	case totale > tettoLimitProposto:
		return fmt.Sprintf("hint: risultati troncati: mostrati %d di %d nell'archivio %s. %s Sono troppi da scorrere: prima di concludere che non esiste, restringi la ricerca con altri filtri (vedi --help).",
			shown, totale, slug, finestra)
	}
	limite := fmt.Sprintf("--limit %d", totale)
	if maxPagesEsplicito {
		limite += fmt.Sprintf(" --max-pages %d", (totale+9)/10)
	}
	return fmt.Sprintf("hint: risultati troncati: mostrati %d di %d nell'archivio %s. %s Prima di concludere che non esiste, leggili tutti con %s o restringi la ricerca.",
		shown, totale, slug, finestra, limite)
}

// tettoLimitProposto è il totale oltre il quale l'avviso non propone più di
// scaricare tutto: la fonte dà 10 righe a pagina, quindi sono 20 richieste. Sopra
// (1259 interrogazioni di un solo firmatario, misurato) serve un filtro in più.
const tettoLimitProposto = 200

// totaleCoerente scarta un totale che non può essere vero rispetto alle righe
// in mano: meglio nessun numero di «mostrati 10 di 9».
func totaleCoerente(totale, righe int) int {
	if totale < righe {
		return 0
	}
	return totale
}

// conFirmatariRequested reports whether --con-firmatari was set. Like
// --escludi, the flag is registered per-command and read centrally here so
// the behavior stays uniform without per-command plumbing.
func conFirmatariRequested(cmd *cobra.Command) bool {
	if cmd.Flags().Lookup("con-firmatari") == nil {
		return false
	}
	v, _ := cmd.Flags().GetBool("con-firmatari")
	return v
}

// firmatariByDoc opens each record's document and parses its full signatory
// list. The portal's short list carries only the FIRST signatory (the column
// is literally "Titolo e Primo Firmatario") or none at all for ddl, so a
// --firmatario hit cannot be verified from the list alone. Resolving that
// costs one extra request per row — paced by the client's rate limiter —
// which is why this is opt-in behind --con-firmatari rather than always on.
// A document that fails to load does not sink the whole result set: its row
// goes in the second value, so the caller can say which rows lack the list.
// The third value holds the rows whose page no longer lists `cercato`.
// The map is keyed by URL: DocID restarts from 1 in every slice of a split range.
func firmatariByDoc(ctx context.Context, c *icaro.Client, arc icaro.Archive, recs []icaro.Record, cercato string) (out map[string][]firmatario, nonLetti, senzaFirma []icaro.Record) {
	out = make(map[string][]firmatario, len(recs))
	for _, r := range recs {
		doc, err := c.GetDoc(ctx, arc, r)
		if err != nil {
			nonLetti = append(nonLetti, r)
			continue
		}
		f := docFirmatari(doc)
		if len(f) == 0 {
			continue
		}
		out[r.URL] = f
		if firmaAssente(doc, f, cercato) {
			senzaFirma = append(senzaFirma, r)
		}
	}
	return out, nonLetti, senzaFirma
}

// firmaAssente dice se la scheda non riporta fra i firmatari il nome cercato:
// l'indice del portale tiene anche le firme decadute (mozione 17/45, De Luca).
// Tace dove l'assenza non prova nulla: elenco troncato dal portale, o valore che
// non è un nome: un tipo di iniziativa (`--firmatario Governativa`) o
// un'espressione di ricerca (`Cracol$`, `Cracolici O Catanzaro`).
func firmaAssente(doc icaro.Doc, firm []firmatario, cercato string) bool {
	parole := paroleNome(cercato)
	if len(parole) == 0 || espressioneRicerca(cercato) || reFirmTrunc.MatchString(doc.Fields["Firmatari"]) {
		return false
	}
	testi := []string{doc.Fields["Iniziativa"]}
	for _, f := range firm {
		testi = append(testi, f.Nome)
	}
	for _, t := range testi {
		nome := paroleNome(t)
		if !slices.ContainsFunc(parole, func(p string) bool { return !slices.Contains(nome, p) }) {
			return false
		}
	}
	return true
}

// espressioneRicerca dice se il valore contiene operatori o caratteri che il
// motore interpreta, e quindi non si può confrontare come un nome.
func espressioneRicerca(s string) bool {
	return slices.ContainsFunc(strings.Fields(s), icaro.IsISISOperator) ||
		strings.ContainsFunc(s, func(r rune) bool {
			return !unicode.IsLetter(r) && !unicode.IsSpace(r) && !strings.ContainsRune("'’-.", r)
		})
}

// paroleNome spezza un nome in parole minuscole: il portale scrive «D Agostino»
// nella scheda e accetta «D'Agostino» nella ricerca. Gli accenti si tolgono: chi
// cerca «Nicolo» e chi cerca «Nicolò» intende lo stesso nome.
func paroleNome(s string) []string {
	senzaAccenti := strings.NewReplacer("à", "a", "è", "e", "é", "e", "ì", "i", "ò", "o", "ù", "u")
	return strings.FieldsFunc(senzaAccenti.Replace(strings.ToLower(s)), func(r rune) bool { return !unicode.IsLetter(r) })
}

// firmatariHint riunisce gli avvisi di --con-firmatari; "" se non c'è nulla da dire.
func firmatariHint(nonLetti, senzaFirma []string, cercato string) string {
	var h []string
	if n := len(nonLetti); n > 0 {
		h = append(h, fmt.Sprintf("%s (%s): in quelle righe `firmatari` manca perché non è stato letto, non perché l'atto non ne abbia.",
			plurale(n, "1 scheda non si è aperta", "%d schede non si sono aperte"), strings.Join(nonLetti, ", ")))
	}
	if n := len(senzaFirma); n > 0 {
		h = append(h, fmt.Sprintf("%s «%s» tra i firmatari (%s): la ricerca del portale trova anche le firme decadute. Controlla l'iter con `get` prima di contarli.",
			plurale(n, "1 scheda non riporta", "%d schede non riportano"), strings.TrimSpace(cercato), strings.Join(senzaFirma, ", ")))
	}
	if len(h) == 0 {
		return ""
	}
	return "hint: " + strings.Join(h, " ")
}

// notaSenzaScheda accompagna un `get` che ha solo i dati dell'elenco. L'estratto
// dell'elenco (di norma il primo firmatario) sta qui e non in `body`, dove
// passava per il testo dell'atto.
func notaSenzaScheda(err error, estratto string) string {
	nota := fmt.Sprintf("scheda non letta: %v. Qui ci sono solo i dati dell'elenco, mancano il testo e gli altri campi.", err)
	if e := strings.TrimSpace(estratto); e != "" {
		nota += fmt.Sprintf(" L'elenco riporta anche: «%s».", e)
	}
	return nota
}

// runGet fetches and emits a single document. Get needs a fresh session, so
// we Search first with a narrow query that pins the record, then GetDoc on
// the returned docID. For the typical case where the caller passes legisl
// and numero, the query is `<legisl>.LEGISL E <numero>.<KEY>` where KEY is
// the archive-specific id field.
// bdScheda cerca il record sul backend /bd/ e ne restituisce la scheda con
// l'URL del documento allegato. È il percorso principale di `get` sugli archivi
// /bd/, non un ripiego: l'indice Icaro, per questi archivi, tiene frammenti.
// Ritorna (nil, nil) se /bd/ ha risposto e il record non c'è, così il chiamante
// può provare Icaro e poi emettere il not-found consueto.
//
// Il PDF non viene scaricato né convertito: pesa qualche MB (una seduta d'Aula
// sfiora i 5) e il testo estratto supera i 200.000 caratteri, che non ha senso
// far transitare per default. L'URL è stabile e citabile, quindi chi vuole il
// testo lo prende con lo strumento che preferisce.
func bdScheda(ctx context.Context, c *icaro.Client, arc icaro.Archive, params map[string]string, legisl, numero int, opts getOpts) (map[string]any, error) {
	recs, err := c.Search(ctx, arc, icaro.SearchOptions{
		Params: params, // grezzi: gli archivi /bd/ non passano da normalizeParams
		Limit:  1,
	})
	if err != nil || len(recs) == 0 {
		return nil, err
	}
	r := recs[0]
	out := map[string]any{
		"legisl": legisl,
		"numero": numero,
		"titolo": r.Title,
		"url":    r.URL,
		"fonte":  "bd",
	}
	if d := strings.TrimSpace(r.Fields["Data"]); d != "" {
		out["data"] = d
	}
	// Senza questa nota il record /bd/ mente per omissione: `get` su un record
	// servito da Icaro ha il campo `body`, qui il campo non c'è e basta. Chi
	// legge il JSON — un agente, soprattutto — conclude «testo non disponibile»,
	// mentre il testo c'è ed è nel PDF. È lo stesso principio dell'avviso su
	// `--group-by cofirmatari`: quando il dato non si può dare, si dice dov'è.
	nota := "questo record è la scheda del backend /bd/, la fonte del documento per questo archivio: non ha il campo `body`. Il testo integrale non manca, sta nel PDF."
	// Una richiesta sola per tutto: la pagina della scheda si scaricava già per
	// tenerne il solo href del PDF, e dentro il portale dichiara anche chi ha
	// presieduto, chi ha parlato con quale gruppo, e i documenti della seduta.
	// Sono campi che la CLI non aveva da nessun'altra parte: «chi ha parlato
	// nella seduta N» si poteva chiedere solo ad `analytics --group-by oratore`,
	// che è per legislatura e costa una novantina di richieste.
	scheda, err := c.Scheda(ctx, r.URL)
	if err != nil {
		// L'errore si propaga, non si trasforma in un successo coi soli
		// metadati. Finché questo era un ripiego per le sedute che Icaro non
		// aveva, restituire la riga di short-list era il meglio disponibile;
		// da quando la scheda è il percorso principale, quel `nil` direbbe
		// «documento trovato» proprio quando il backend è caduto — senza
		// `pdf_url`, senza testo, con exit 0, e scavalcando in silenzio il
		// ramo Icaro, che a quel punto avrebbe almeno un frammento da dare.
		// Chi legge non distinguerebbe un documento senza allegato da una
		// caduta di rete. Il chiamante lo riceve come bdErr: prova Icaro, e se
		// nemmeno lì c'è nulla esce con l'errore che dice «non ha risposto».
		return nil, err
	}
	if scheda == nil {
		return nil, fmt.Errorf("scheda /bd/ non indirizzabile per legisl=%d numero=%d in %s: la riga non porta un URL", legisl, numero, arc.Slug)
	}
	// I blocchi si espongono anche quando il PDF non c'è: sono quello che la
	// scheda ha comunque detto, e su una seduta senza allegato sono l'unica cosa
	// che si porta a casa.
	if len(scheda.Presidenza) > 0 {
		out["presidenza"] = scheda.Presidenza
	}
	if len(scheda.Oratori) > 0 {
		out["oratori"] = scheda.Oratori
	}
	if len(scheda.ODG) > 0 {
		out["odg"] = scheda.ODG
	}
	if len(scheda.Allegati) > 0 {
		out["allegati"] = scheda.Allegati
	}
	if opts.conTesto {
		if scheda.Testo != "" {
			out["testo"] = scheda.Testo
			nota = "questo record è la scheda del backend /bd/, la fonte del documento per questo archivio: il testo integrale è nel campo `testo`, e il PDF è il documento ufficiale."
		} else {
			// Il campo non esce vuoto: `testo: ""` si legge come «la seduta non
			// ha detto niente». Esce invece la ragione, che è una proprietà
			// della fonte e non della richiesta.
			nota += " La versione testuale di questa seduta il portale non la pubblica (il 2026-09-12 arrivava fino alla seduta 232 del 25.02.2026, e la frontiera si muove): resta il PDF."
		}
	}
	if scheda.PDFURL == "" {
		out["nota"] = nota + " Questa volta però la scheda non ha restituito l'allegato: apri `url` a mano."
		return out, nil
	}
	out["pdf_url"] = scheda.PDFURL
	out["nota"] = nota + " Scaricalo da `pdf_url`."
	return out, nil
}

// restringiHint suggerisce di stringere la ricerca quando il backend /bd/ non
// consegna la risposta. Il portale tronca a metà le pagine grandi e consegna
// intere quelle piccole — misurato il 2026-08-12 su `sommari`: la ricerca di una
// singola seduta (24 KB) è arrivata 8 volte su 8, quella senza filtri (44 KB)
// zero volte su 8. Quindi «riprova» da solo è un consiglio scadente: quello che
// cambia davvero l'esito è chiedere meno righe. Il suggerimento esce solo se
// c'è ancora un filtro da mettere: dirlo a chi ha già ristretto tutto sarebbe
// dare la colpa all'utente di un guasto che non è suo.
//
// Per lo stesso motivo tace su UnresolvedFilterError: lì la ricerca non è caduta
// per la dimensione della risposta ma perché il valore chiesto non esiste in
// anagrafica, e restringere per numero o anno non farebbe comparire un oratore
// che non c'è. L'hint uscirebbe sopra il messaggio d'errore vero, che è quello
// che spiega cosa correggere.
func restringiHint(err error, slug string, params map[string]string) string {
	if !icaro.IsBDArchive(slug) {
		return ""
	}
	if irrisolto := new(icaro.UnresolvedFilterError); errors.As(err, &irrisolto) {
		return ""
	}
	var mancanti []string
	for _, f := range bdFiltriStretti[slug] {
		if strings.TrimSpace(params[f.chiave]) == "" && strings.TrimSpace(params[f.chiaveAlt]) == "" {
			mancanti = append(mancanti, f.flag)
		}
	}
	if len(mancanti) == 0 {
		return ""
	}
	return "il portale tronca le risposte grandi e consegna intere quelle piccole: una ricerca più stretta ha molte più probabilità di riuscire. Aggiungi " +
		strings.Join(mancanti, " o ") + " e riprova."
}

// bdFiltriStretti elenca, per archivio /bd/, i filtri che riducono davvero il
// numero di righe, dal più selettivo al meno. Sono i campi del form del portale:
// convocazioni non ha un numero di seduta (il suo form non lo espone), quindi
// per quell'archivio si può solo suggerire l'anno e la commissione.
var bdFiltriStretti = map[string][]struct{ chiave, chiaveAlt, flag string }{
	"sommari":      {{"numero", "", "--numero"}, {"anno", "data", "--anno"}, {"commissione", "codcom", "--commissione"}},
	"resoconti":    {{"numero", "", "--numero"}, {"anno", "data", "--anno"}},
	"convocazioni": {{"anno", "data", "--anno"}, {"commissione", "codcom", "--commissione"}},
}

// notaRamoIcaro spiega un record che su un archivio /bd/ arriva invece
// dall'indice Icaro, e dice perché si è finiti lì.
//
// Quello che il ramo Icaro consegna non è il documento che chi scrive il
// comando ha in mente: è un frammento per punto dell'ordine del giorno, che può
// parlare di un'altra seduta — `resoconti get 17 208` rendeva l'ordine del
// giorno della 209. E la causa cambia cosa farne: se /bd/ non ha risposto
// (tronca le risposte a intermittenza) basta riprovare per avere la scheda, se
// il record su /bd/ non c'è riprovare non serve. È la stessa distinzione che
// getMissingErr tiene fra «non esiste» e «non ha risposto»: collassarle
// farebbe rendere allo stesso comando la scheda un minuto e il frammento
// quello dopo, senza che si capisca quale dei due si sta leggendo.
func notaRamoIcaro(bdErr error) string {
	comune := "l'indice Icaro, che di questo archivio tiene frammenti per punto dell'ordine del giorno: `body` è uno di quei frammenti, non il testo del documento, e può riferirsi a un'altra seduta."
	if bdErr != nil {
		return "il backend /bd/ non ha risposto (tronca le risposte a intermittenza) e questo record arriva da " + comune + " Riprova per avere la scheda /bd/ con `pdf_url`."
	}
	// Con bdErr nil il backend ha risposto, ma «ha risposto» non vuol dire «il
	// record non c'è»: /bd/ tronca le risposte a intermittenza e una pagina
	// tagliata torna come zero righe, non come errore. Al punto di chiamata i
	// due casi sono indistinguibili, quindi la nota li tiene entrambi invece di
	// affermare l'assenza, che sarebbe una deduzione e non una misura.
	return "il backend /bd/ non ha restituito la scheda di questo documento — o non ce l'ha, o ha risposto vuoto, che su questo backend capita — e il record arriva da " + comune + " Se la scheda esiste, riprovando compare con `pdf_url`."
}

// getMissingErr traduce in errore l'esito di un `get` che non ha prodotto il
// documento. Sono due fatti diversi e finivano nella stessa frase: «il record
// non c'è» e «il backend non ha risposto». Il secondo travestito da primo è la
// bugia peggiore che questa CLI possa dire — chi legge, giornalista o agente,
// conclude che la seduta non è mai esistita, mentre il portale semplicemente
// tronca le risposte a intermittenza e il tentativo dopo la restituisce.
// bdErr nil significa che il backend ha risposto e non aveva il record.
func getMissingErr(slug string, legisl, numero int, bdErr error) error {
	if bdErr == nil {
		return fmt.Errorf("nessun documento trovato per legisl=%d numero=%d in %s", legisl, numero, slug)
	}
	// Il 429 ha già il suo codice di uscita e la sua ricetta (attendere): non va
	// confuso con un backend che cade, che invece si ritenta subito.
	if rlErr := new(icaro.HTTPRateLimitError); errors.As(bdErr, &rlErr) {
		return rateLimitErr(fmt.Errorf("backend /bd/ (%s): %w", slug, bdErr))
	}
	return fmt.Errorf("il backend /bd/ non ha risposto per legisl=%d numero=%d in %s: %w; "+
		"non vuol dire che il documento non esista — riprova", legisl, numero, slug, bdErr)
}

// rejectPositionalArgs rifiuta gli argomenti posizionali sui comandi di ricerca,
// che prendono ogni criterio da un flag. Senza, cobra li accetta e li scarta in
// silenzio: `commissioni sommari cerca --commissione X` restituisce lo stesso
// risultato di `commissioni sommari --commissione X`, e chi lo scrive crede di
// aver invocato un sottocomando che non esiste. È così che una gap analysis ha
// concluso che due comandi si comportassero diversamente: era lo stesso comando.
func rejectPositionalArgs(cmd *cobra.Command, args []string) error {
	if len(args) == 0 {
		return nil
	}
	return usageErr(fmt.Errorf("argomento inatteso %q: %s non prende argomenti posizionali, i criteri di ricerca sono flag (vedi --help)",
		args[0], cmd.CommandPath()))
}

func runGet(cmd *cobra.Command, flags *rootFlags, archiveSlug string, legisl, numero int) error {
	return runGetExtra(cmd, flags, archiveSlug, legisl, numero, nil)
}

// getOpts raccoglie le scelte che valgono per un solo archivio, così la firma
// comune di `get` non cresce di un parametro per ogni caso particolare.
type getOpts struct {
	// conTesto chiede la versione testuale della seduta, che la scheda /bd/
	// porta ma che non esce per default: sono decine di migliaia di caratteri,
	// e chi apre una scheda per sapere chi ha parlato non li vuole addosso.
	conTesto bool
}

// runGetExtra is runGet with additional pinning params (e.g. --anno) so callers
// can disambiguate records that share legisl+numero (leggi reuse a number per
// year). The extra keys are translated through the archive FieldMap like any
// other criterion.
func runGetExtra(cmd *cobra.Command, flags *rootFlags, archiveSlug string, legisl, numero int, extra map[string]string) error {
	return runGetOpts(cmd, flags, archiveSlug, legisl, numero, extra, getOpts{})
}

func runGetOpts(cmd *cobra.Command, flags *rootFlags, archiveSlug string, legisl, numero int, extra map[string]string, opts getOpts) error {
	arc := icaro.BySlug(archiveSlug)
	if arc == nil {
		return fmt.Errorf("unknown archive slug: %q", archiveSlug)
	}
	// I parametri si costruiscono PRIMA del ramo d'anteprima, cosi' l'anteprima
	// descrive la ricerca che partirebbe davvero invece di comporne una propria.
	params := getSearchParams(legisl, numero, extra)
	if flags.dryRun || cliIsVerify() {
		return emitGetDryRun(cmd, *arc, legisl, numero, params)
	}
	// `get` va in rete e basta: il documento non sta nello store, che delle
	// righe sincronizzate non tiene né `body` né `pdf_url`. Dirlo qui, perché
	// senza questa riga `--data-source local` — che promette «solo dati
	// sincronizzati» — veniva ignorato in silenzio: la richiesta partiva lo
	// stesso e la risposta usciva con exit 0, senza un modo per accorgersi che
	// il vincolo non era stato rispettato. La macchina per rifiutare c'era già,
	// nessun `get` la chiamava.
	if err := validateDataSourceStrategy(flags, "live"); err != nil {
		return err
	}
	c, err := icaro.New(nil)
	if err != nil {
		return err
	}
	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	// Sugli archivi serviti da /bd/ la scheda vince sempre, anche quando l'indice
	// Icaro il record ce l'ha. Icaro tiene i resoconti spezzati in un documento
	// per punto dell'ordine del giorno, e `get` apriva il primo della lista
	// presentandolo come la seduta: `resoconti get 17 208 --select body` rendeva
	// l'ordine del giorno DELLA SEDUTA 209, sotto numero 208, con exit 0 e senza
	// una nota — chi legge crede di leggere la seduta che ha chiesto. Il
	// discriminante non può essere il titolo o la dimensione del frammento (la
	// 18/232 sono 15 KB e non è un ordine del giorno, la 17/100 sono 35 KB):
	// su questo archivio OGNI record Icaro è un frammento, quindi la scheda,
	// dove sta il PDF del resoconto integrale, va servita quando esiste. Le
	// schede /bd/ arrivano fino alla XIII legislatura (seduta 1 del 25.07.2001),
	// quindi il ramo Icaro resta per i pochi casi in cui /bd/ non ha il record.
	var bdErr error
	if icaro.IsBDArchive(arc.Slug) {
		out, err := bdScheda(ctx, c, *arc, params, legisl, numero, opts)
		if err == nil && out != nil {
			// Anche su stderr, non solo nel campo `nota`: la ricetta
			// documentata è `resoconti get ... --select pdf_url`, e --select
			// il campo lo filtra via. L'avviso servirebbe a niente proprio
			// nel comando che la documentazione suggerisce di scrivere.
			if n, ok := out["nota"].(string); ok {
				fmt.Fprintln(os.Stderr, "hint: "+n)
			}
			return printJSONFiltered(cmd.OutOrStdout(), out, flags)
		}
		bdErr = err
	}
	recs, err := c.Search(ctx, *arc, icaro.SearchOptions{
		Params: normalizeParams(*arc, params),
		// Più di uno: serve a sapere se il numero ne aggancia più d'uno,
		// e non costa una richiesta in più (Limit taglia la pagina già
		// scaricata). Con uno solo `get` sceglieva in silenzio la prima riga, e
		// sul ddl 6030 — dove il portale tiene due documenti diversi sotto lo
		// stesso numero — chi leggeva non sapeva nemmeno che ci fosse una scelta.
		Limit: maxOmonimi,
		// Il dettaglio (GetDoc) richiede il DocID Icaro; le righe /bd/ non lo
		// hanno e la scheda /bd/ non è implementata. ForceIcaro tiene `get` sul
		// flusso Icaro (trova i record nell'indice Icaro; not-found sui recenti).
		ForceIcaro: true,
	})
	if err != nil {
		if rlErr := new(icaro.HTTPRateLimitError); errors.As(err, &rlErr) {
			return rateLimitErr(fmt.Errorf("locating document: %w", err))
		}
		return fmt.Errorf("locating document: %w", err)
	}
	if len(recs) == 0 {
		// bdErr distingue i due esiti che il ramo sopra può avere avuto: nil
		// significa che /bd/ ha risposto e il record non c'è, non-nil che il
		// backend non ha risposto. getMissingErr tiene separate le due frasi,
		// perché «non esiste» detto di un backend che tronca le risposte è la
		// bugia peggiore che questa CLI possa dire.
		return getMissingErr(arc.Slug, legisl, numero, bdErr)
	}
	var doc icaro.Doc
	aperto := 0
	var nonLette []int
	if arc.Slug == "ddl" {
		doc, aperto, nonLette, err = apriDdl(ctx, c, *arc, recs)
	} else {
		doc, err = c.GetDoc(ctx, *arc, recs[0])
	}
	// La scheda che il portale non apre non azzera la risposta: l'elenco ha già
	// dato titolo e data. Si danno quelli, dicendo che manca il resto.
	illeggibile := new(icaro.UnreadableDocError)
	if err != nil && !errors.As(err, &illeggibile) {
		return err
	}
	senzaScheda := err != nil
	rec := recs[aperto]
	// Merge the short-list fields into the doc so callers see legisl, atto, etc.
	for k, v := range rec.Fields {
		if _, exists := doc.Fields[k]; !exists {
			doc.Fields[k] = v
		}
	}
	// Leggi e pareri non portano il `docno` nella scheda: senza, il link che
	// riapre l'atto è quello della riga.
	if doc.Permalink == "" {
		doc.Permalink = permalinkRiga(*arc, rec)
	}
	if rec.Excerpt != "" && doc.Body == "" && !senzaScheda {
		doc.Body = rec.Excerpt
	}
	// For every archive with signatories (same gate as --con-firmatari in
	// runCerca: ddl, interrogazioni, interpellanze, mozioni, odg, risoluzioni
	// all share the FIRMAT field and the portal's "Nome (Gruppo)." doc
	// format), surface them as a structured field instead of leaving the
	// caller to parse fields.Firmatari by hand. Was ddl-only: interrogazioni
	// get et al. left the raw string in place, forcing a second parsing path
	// for any consumer iterating across atto types.
	var firm []firmatario
	if _, ok := arc.FieldMap["firmatario"]; ok {
		firm = docFirmatari(doc)
	}
	// Sui ddl il portale dichiara nel campo "Riferimenti" se il documento è lo
	// stralcio di un altro ddl, e di quale: si espone come dato strutturato
	// invece di lasciarlo dentro una stringa (vedi ddl_stralci.go).
	var stralcio *stralcioOut
	if arc.Slug == "ddl" {
		stralcio = stralcioDaTesti(numero, doc.Fields["Riferimenti"], rec.Excerpt)
	}
	// Il numero aggancia più di un documento: si dice quale si è aperto invece
	// di scegliere in silenzio. Su stderr oltre che nel campo, perché `get` non
	// ha busta e --select il campo lo filtra via.
	nota := ""
	if senzaScheda {
		nota = notaSenzaScheda(illeggibile, rec.Excerpt)
		fmt.Fprintln(os.Stderr, "hint: "+nota)
	}
	if avviso := notaDataDiscordante(doc.Fields); avviso != "" {
		fmt.Fprintln(os.Stderr, "hint: "+avviso)
		nota = uniscoNote(nota, avviso)
	}
	// Il ramo Icaro su un archivio /bd/ è l'eccezione, e quello che consegna non
	// è il documento che chi scrive il comando ha in mente: è un frammento per
	// punto dell'ordine del giorno, che può parlare di un'altra seduta. Dirlo, e
	// dire anche PERCHÉ si è finiti qui: se /bd/ non ha risposto basta riprovare
	// per avere la scheda, se il record non c'è riprovare non serve. Senza questa
	// distinzione lo stesso comando renderebbe la scheda un minuto e il frammento
	// quello dopo, senza che si capisca quale dei due si sta leggendo.
	if icaro.IsBDArchive(arc.Slug) {
		ramo := notaRamoIcaro(bdErr)
		if opts.conTesto {
			// Il flag sta sul comando, quindi ci si arriva anche qui. Tacere
			// lascerebbe credere che la seduta non abbia testo, mentre è questo
			// ramo a non averne: la versione testuale vive sulla scheda /bd/.
			ramo += " --con-testo non ha niente da aggiungere su questo percorso: la versione testuale sta sulla scheda /bd/, che qui non ha risposto."
		}
		fmt.Fprintln(os.Stderr, "hint: "+ramo)
		nota = uniscoNote(nota, ramo)
	}
	if len(recs) > 1 && unDocPerNumero(arc.Slug) {
		var multi string
		if numeroPerCommissione(arc.Slug) && strings.TrimSpace(extra["commissione"]) == "" {
			// Qui le righe sono atti di commissioni diverse, non versioni:
			// `risoluzioni get 18 1` ne apriva uno su otto e chiamava gli
			// altri versioni della stessa pratica. Si dice quale si è aperto
			// (la commissione sta nell'iter o nel testo, non nei campi) e come
			// sceglierne uno.
			multi = fmt.Sprintf("il numero %d delle %s della legislatura %d esiste in più commissioni, e sono atti distinti. Questo è il primo", numero, arc.Slug, legisl)
			var quale []string
			if sigla := commissioneRisoluzione(doc.Fields, doc.Body); sigla != "" {
				quale = append(quale, sigla)
			}
			if doc.DocNo > 0 {
				quale = append(quale, fmt.Sprintf("docno %d", doc.DocNo))
			}
			if len(quale) > 0 {
				multi += " (" + strings.Join(quale, ", ") + ")"
			}
			multi += fmt.Sprintf("; per aprire quello di una commissione aggiungi `--commissione` con l'ordinale (es. `%s get %d %d --commissione SECONDA`), l'elenco è `%s cerca --legisl %d --numero %d`.", arc.Slug, legisl, numero, arc.Slug, legisl, numero)
		} else if arc.Slug == "ddl" {
			multi = uniscoNote(notaOmonimiDdl(recs, aperto, nonLette, legisl, numero, doc.DocNo), nonLetteHint(nonLette, aperto))
		} else {
			multi = fmt.Sprintf("il portale ha più di un documento per legisl=%d numero=%d — di norma versioni diverse della stessa pratica. Questo è il primo", legisl, numero)
			if doc.DocNo > 0 {
				multi += fmt.Sprintf(" (docno %d)", doc.DocNo)
			}
			multi += fmt.Sprintf("; gli altri si vedono con `%s cerca --legisl %d --numero %d`.", arc.Slug, legisl, numero)
		}
		fmt.Fprintln(os.Stderr, "hint: "+multi)
		nota = uniscoNote(nota, multi)
	}
	// Le leggi riusano lo stesso numero ogni anno e l'archivio ne restituisce
	// una sola: senza --anno `leggi get 17 9` apriva la L.R. 9/2018 («Bilancio
	// di previsione 2018-2020») al posto della 9/2020, con stderr vuoto e
	// nessuna nota — cioè con l'aria di aver risposto alla domanda. L'avviso
	// del ramo sopra non copre il caso: unDocPerNumero tace sulle leggi, dove
	// più righe per numero sono la norma (una per articolo) e segnalarle
	// sarebbe rumore. È la stessa ambiguità su cui `legge cronologia` avverte
	// già, quindi si riusa il suo testo: dire quale legge si è aperta basta,
	// chi legge la data riconosce subito l'atto sbagliato.
	//
	// Va calcolato qui e non prima: la data arriva dalla riga di short-list e
	// sta in doc.Fields solo dopo il merge, e annoNonPinnatoHint su data vuota
	// tace.
	if arc.Slug == "leggi" && strings.TrimSpace(extra["anno"]) == "" {
		if msg := annoNonPinnatoHint(0, numero, strings.TrimSpace(doc.Fields["Data"])); msg != "" {
			fmt.Fprintln(os.Stderr, msg)
			nota = uniscoNote(nota, strings.TrimPrefix(msg, "hint: "))
		}
	}
	// printJSONFiltered (not the bare writeJSON) so --select/--compact/--csv
	// behave the same as on generator-emitted commands — writeJSON always
	// dumped the full payload regardless of --select.
	return printJSONFiltered(cmd.OutOrStdout(), getOut{
		Doc:       doc,
		Legisl:    legisl,
		Numero:    numero,
		Data:      strings.TrimSpace(doc.Fields["Data"]),
		Titolo:    titoloDoc(doc),
		Fonte:     "icaro",
		Firmatari: firm,
		Stralcio:  stralcio,
		Nota:      nota,
	}, flags)
}

// getOut è la forma di `<archivio> get`, ed esiste per farne UNA sola.
//
// I tre archivi migrati a /bd/ hanno due percorsi: se l'indice Icaro il record
// ce l'ha si risponde con la scheda Icaro, altrimenti con la scheda /bd/
// (bdScheda). Le due uscite avevano forme diverse — la prima teneva
// numero e data dentro `fields` (`fields.Numero`, `fields.Data`), la seconda in
// radice — quindi lo stesso `--select numero,data_iso,titolo` rendeva sulla
// seduta 268 e tornava `{}` sulla 147. Con exit 0: chi legge solo stdout
// conclude che il documento non ha quei dati, o che non esiste.
//
// E il confine fra i due percorsi non è una proprietà del documento: è dove si
// è fermato l'indice Icaro (il 2026-08-22, sui resoconti, alla seduta 232 del
// 25.02.2026 — misurato: 232 annidata, 233 piatta). Si sposta quando il portale
// aggiorna l'indice, quindi non è nemmeno una regola che si possa documentare:
// la stessa seduta può cambiare forma da un giorno all'altro.
//
// Le coordinate stanno quindi in radice su entrambi i rami, con gli stessi nomi
// e gli stessi tipi della scheda /bd/. `legisl` e `numero` vengono dagli
// argomenti del comando, che sono interi e autorevoli, non da un campo di testo
// da riparsare. `data` esce grezza come la scrive la fonte, così `data_iso` la
// affianca il passaggio che lo fa già per tutti gli altri payload
// (iniettaDataISO). `fields` resta dov'è: chi lo legge continua a funzionare,
// perché questa è un'aggiunta, non uno spostamento.
type getOut struct {
	icaro.Doc
	Legisl int    `json:"legisl,omitempty"`
	Numero int    `json:"numero,omitempty"`
	Data   string `json:"data,omitempty"`
	Titolo string `json:"titolo,omitempty"`
	// Fonte dice quale dei due percorsi ha risposto, come già faceva la scheda
	// /bd/. Ora che la forma è una sola servirebbe a poco distinguere a occhio,
	// e senza il marcatore non si distinguerebbe affatto: `body` presente o
	// assente è un indizio, non una risposta.
	Fonte     string       `json:"fonte,omitempty"`
	Firmatari []firmatario `json:"firmatari,omitempty"`
	Stralcio  *stralcioOut `json:"stralcio,omitempty"`
	Nota      string       `json:"nota,omitempty"`
}

// titoloDoc sceglie il titolo dell'atto: la fonte lo mette nel titolo della
// scheda su alcuni archivi e solo nel campo `Titolo` su altri — sui resoconti
// la scheda ha titolo vuoto e il campo pieno («Ordine del giorno della seduta
// successiva»), sui ddl è il contrario.
func titoloDoc(doc icaro.Doc) string {
	if t := strings.TrimSpace(doc.Title); t != "" {
		return t
	}
	return strings.TrimSpace(doc.Fields["Titolo"])
}

// getSearchParams sono i parametri con cui `get` aggancia il documento, in un
// posto solo: l'anteprima --dry-run e la ricerca vera devono partire dagli
// stessi, o la prima smette di descrivere la seconda.
func getSearchParams(legisl, numero int, extra map[string]string) map[string]string {
	params := map[string]string{}
	if legisl > 0 {
		params["legisl"] = fmt.Sprintf("%d", legisl)
	}
	if numero > 0 {
		params["numero"] = fmt.Sprintf("%d", numero)
	}
	for k, v := range extra {
		if v = strings.TrimSpace(v); v != "" {
			params[k] = v
		}
	}
	return params
}

// emitGetDryRun mostra la ricerca che aggancia il documento.
//
// Prima stampava un URL composto a mano: `doc221-1.jsp?icaDocId=N&legisl=18&numero=1185`
// — con una `N` letterale al posto dell'id, e due parametri che quell'URL non
// porta. Non era una richiesta diversa da quella vera: non era una richiesta.
// E taceva che `get` fa due passi, di cui il secondo dipende dal primo.
func emitGetDryRun(cmd *cobra.Command, arc icaro.Archive, legisl, numero int, params map[string]string) error {
	target, err := dryRunTargetBySlug(arc.Slug, normalizeParams(arc, params))
	if err != nil {
		return err
	}
	if target == nil {
		return fmt.Errorf("archivio %s non disponibile", arc.Slug)
	}
	nota := "aggancia il documento, poi ne scarica la scheda: l'URL della scheda contiene l'id che questa ricerca restituisce, quindi non e' anteprimabile."
	if icaro.IsBDArchive(arc.Slug) {
		nota += " Su questo archivio `get` interroga prima il backend /bd/ e restituisce la scheda con `pdf_url`; solo se /bd/ non ha il record ripiega sull'indice Icaro, che ne tiene frammenti per punto dell'ordine del giorno."
	}
	// Stessa avvertenza che emitLeggeCronologiaDryRun dà gia' sulla stessa
	// ambiguita': dal vivo `leggi get` senza --anno avverte, e un'anteprima che
	// tace su cio' su cui il percorso vivo parla non lo sta descrivendo.
	if arc.Slug == "leggi" && strings.TrimSpace(params["anno"]) == "" {
		nota += " Senza --anno l'archivio restituisce una sola delle leggi con questo numero, e puo' essere quella di un altro anno della stessa legislatura."
	}
	return emitDryRunRequests(cmd, []map[string]any{target}, nota)
}

// normalizeParams rewrites a few flag inputs to the shape the portal expects:
//   - dates given as YYYY-MM-DD become AAMMGG (the 6-digit numeric form the
//     ISIS date fields store, e.g. DATPRE/DATSED); a range YYYY-MM-DD:YYYY-MM-DD
//     becomes AAMMGG/AAMMGG (ISIS interval syntax)
//   - on ddl, a bare --anno year becomes a DATPRE Jan-1..Dec-31 AAMMGG range
//     (ddl has no year field to qualify a plain year against)
//   - a numeric commission code (--codcom 1..6) is rerouted to the COMMIS field
//     as its Roman ordinal name, since the upstream CODCOM field is not indexed
//   - whitespace is trimmed
func normalizeParams(arc icaro.Archive, in map[string]string) map[string]string {
	if in == nil {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		switch {
		case k == "data":
			v = toISISDate(v)
		case k == "anno" && arc.Slug == "ddl":
			// ddl has no year field (unlike leggi.LEGANN/resoconti.ANNSED):
			// --anno is qualified on DATPRE (presentation date) as a
			// Jan-1..Dec-31 range. See archives.go's ddl.FieldMap["anno"].
			v = yearToISISRange(v)
		case k == "commissione":
			// COMMIS holds the spelled-out ordinal: "VI" and "6" match nothing.
			if code := commissioneCodice(v); code != "" {
				v = commissioneOrdinale(code)
			}
		}
		out[k] = v
	}
	// --codcom 1..6 has no working upstream field; reroute to COMMIS by name.
	if code, ok := out["codcom"]; ok {
		if name := commissioneOrdinale(code); name != "" {
			delete(out, "codcom")
			if out["commissione"] == "" {
				out["commissione"] = name
			}
		}
	}
	return out
}

// toISISDate converts a date (or a date range) to the 6-digit AAMMGG form the
// ISIS engine stores. Accepts YYYY-MM-DD and ranges as YYYY-MM-DD:YYYY-MM-DD.
// Values it cannot parse are returned unchanged (so already-AAMMGG input or
// raw expressions still pass through).
func toISISDate(v string) string {
	// Emit a range only when BOTH bounds convert to a valid AAMMGG date.
	// Otherwise (empty, non-numeric, or one-sided bound) fall through to the
	// single-value path so we never produce a malformed "260225/" or
	// "260225/garbage" range expression.
	if lo, hi, isRange := strings.Cut(v, ":"); isRange {
		loC, hiC := aammgg(lo), aammgg(hi)
		if isAAMMGG(loC) && isAAMMGG(hiC) {
			return loC + "/" + hiC
		}
		return aammgg(v)
	}
	return aammgg(v)
}

// yearToISISRange converts a bare 4-digit year to a DATPRE-style AAMMGG range
// spanning the whole year (Jan 1 to Dec 31), e.g. "2024" -> "240101/241231".
// Anything else (already-AAMMGG input, a range from --isis-query, garbage)
// passes through unchanged rather than producing a malformed expression.
func yearToISISRange(v string) string {
	if len(v) != 4 || !isDigits(v) {
		return v
	}
	yy := v[2:]
	return yy + "0101/" + yy + "1231"
}

func aammgg(v string) string {
	v = strings.TrimSpace(v)
	iso := strings.SplitN(v, "-", 3)
	if len(iso) == 3 && len(iso[0]) == 4 && len(iso[1]) == 2 && len(iso[2]) == 2 {
		// Verify all components are numeric before accepting as a date, so the
		// documented pass-through guarantee holds for non-date input.
		if isDigits(iso[0]) && isDigits(iso[1]) && isDigits(iso[2]) {
			return iso[0][2:] + iso[1] + iso[2]
		}
	}
	return v
}

// isAAMMGG reports whether s is the 6-digit numeric date form the ISIS engine
// stores (e.g. "260225").
func isAAMMGG(s string) bool { return len(s) == 6 && isDigits(s) }

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// commissioneOrdinale maps a numeric commission code to its Roman ordinal name
// as stored in the COMMIS field. Returns "" for unknown codes.
func commissioneOrdinale(code string) string {
	switch strings.TrimSpace(code) {
	case "1":
		return "PRIMA"
	case "2":
		return "SECONDA"
	case "3":
		return "TERZA"
	case "4":
		return "QUARTA"
	case "5":
		return "QUINTA"
	case "6":
		return "SESTA"
	}
	return ""
}

// dryRunTarget descrive, nella lingua del backend che serve davvero
// l'archivio, la richiesta che il comando farebbe.
//
// Gli archivi delle sedute (sommari, resoconti, convocazioni) sono migrati al
// backend /bd/ e Search ce li instrada (vedi icaroclient.Client.Search), ma
// l'anteprima li descriveva tutti come query Icaro: `resoconti cerca --dry-run`
// annunciava `/icaro/default.jsp?icaDB=217&icaQuery=(18.LEGISL)`, un URL che
// quel comando non interroga. Su un flag che esiste per diagnosticare, un
// endpoint sbagliato detto con sicurezza è peggio del silenzio: manda a
// cercare il guasto sul backend che non c'entra.
func dryRunTarget(arc icaro.Archive, params map[string]string, isisRaw string) (map[string]any, error) {
	out := map[string]any{"archive": arc.Slug, "archive_id": arc.ID}
	if bd, ok := icaro.BDPreview(icaro.DefaultBaseURL, arc.Slug, params); ok {
		// Un filtro che non si parsa fa fallire searchBD prima di qualunque
		// richiesta: l'anteprima esce con lo stesso errore invece di stampare
		// una richiesta che non partirebbe.
		if bd.Invalid != nil {
			return nil, usageErr(bd.Invalid)
		}
		// Su /bd/ non c'è una query ISIS: i filtri viaggiano come campi di una
		// POST. Ma non viaggiano come li scrive l'utente — i nomi cambiano, i
		// selettori di modalità si aggiungono, e tre filtri si risolvono solo
		// al momento della richiesta. Stamparli come sono arrivati sarebbe la
		// stessa bugia dell'endpoint sbagliato, un livello più giù: vedi
		// icaroclient.BDPreview.
		out["backend"] = "bd"
		out["would_post"] = bd.Endpoint
		out["post_fields"] = bd.PostFields
		if len(bd.Anni) > 0 {
			// Con --data non parte una richiesta: ne parte una per anno, e
			// dentro ciascuna una per pagina. Enumerarli e' l'unico modo perche'
			// da un dry run si capisca quante ne partono e come rifarle a mano.
			out["anni"] = bd.Anni
			out["richieste"] = fmt.Sprintf("almeno %d, una per anno con `page` a 1; dentro ciascun anno `page` cresce fino al numero di pagine che la risposta dichiara, o finché --limit è pieno", len(bd.Anni))
		}
		if len(bd.Deferred) > 0 {
			out["deferred"] = bd.Deferred
		}
		return out, nil
	}
	expr := icaro.BuildQuery(arc, params, isisRaw)
	out["backend"] = "icaro"
	out["isis_query"] = expr
	// L'anteprima e' l'artefatto con cui si diagnostica una ricerca storta: se
	// la frase e' stata degradata e qui non si dice, --dry-run mostra
	// un'espressione giusta senza dire che non e' quella chiesta.
	if h := fraseHint(params); h != "" {
		out["nota_frase"] = strings.TrimPrefix(h, "hint: ")
	}
	out["would_fetch"] = fmt.Sprintf("%s/icaro/default.jsp?icaDB=%s&icaQuery=%s", icaro.DefaultBaseURL, arc.ID, expr)
	return out, nil
}

// dryRunTargetBySlug è dryRunTarget per i comandi che conoscono l'archivio per
// slug; torna nil sugli slug sconosciuti, così il chiamante li salta come li
// salterebbe a runtime.
//
// I parametri NON vengono normalizzati qui: normalizeParams riscrive i valori
// (fra l'altro dirotta `codcom: 6` su `commissione: SESTA`) e non tutti i
// chiamanti ci passano — `commissione dossier` manda `codcom` grezzo al
// backend /bd/. Applicarlo d'ufficio farebbe annunciare all'anteprima un
// parametro diverso da quello che parte davvero, cioè il difetto che questa
// anteprima esiste per non avere. Chi normalizza a runtime lo fa anche qui.
func dryRunTargetBySlug(slug string, params map[string]string) (map[string]any, error) {
	arc := icaro.BySlug(slug)
	if arc == nil {
		return nil, nil
	}
	return dryRunTarget(*arc, params, "")
}

// emitDryRunRequests stampa l'anteprima dei comandi che interrogano più di un
// archivio: una riga per richiesta, nell'ordine in cui partirebbero.
func emitDryRunRequests(cmd *cobra.Command, requests []map[string]any, note string) error {
	out := map[string]any{"dry_run": true, "action": dryRunAction(cmd), "requests": requests}
	if note != "" {
		out["note"] = note
	}
	return writeJSON(cmd.OutOrStdout(), out)
}

// emitDryRun prints the would-be query without hitting the network, useful
// for --dry-run flows and Printing Press verify checks.
func emitDryRun(cmd *cobra.Command, arc icaro.Archive, p cercaParams) error {
	// Stessa condizione di runCerca, e per lo stesso motivo: gli archivi /bd/
	// ricevono i parametri grezzi, la loro traduzione avviene dentro searchBD.
	// Applicare normalizeParams qui faceva annunciare all'anteprima un
	// parametro diverso da quello che il comando processa — `--codcom 6`
	// riscritto in `commissione: SESTA`, che su /bd/ non e' cio' che viaggia.
	// Se questa riga e quella di runCerca divergono di nuovo, l'anteprima
	// ricomincia a mentire: vanno lette insieme.
	searchParams := p.Params
	if !icaro.IsBDArchive(arc.Slug) {
		searchParams = normalizeParams(arc, p.Params)
	}
	out, err := dryRunTarget(arc, searchParams, p.ISISRaw)
	if err != nil {
		return err
	}
	out["dry_run"] = true
	out["action"] = dryRunAction(cmd)
	return writeJSON(cmd.OutOrStdout(), out)
}

// emitRecords prints search records honoring --json/--csv/table formats.
// When the user did not pass --json explicitly and stdout is a TTY, we
// produce a small table; otherwise we default to JSON for pipe friendliness.
// firmatari, when non-nil, carries the full signatory list per doc ID (see
// firmatariByDoc); a nil map simply leaves the field out.
func emitRecords(cmd *cobra.Command, flags *rootFlags, arc icaro.Archive, recs []icaro.Record, firmatari map[string][]firmatario) error {
	out := cmd.OutOrStdout()
	asJSON := flags.asJSON || (!isTerminal(out) && !flags.csv && !flags.quiet && !flags.plain)
	if asJSON {
		// printJSONFiltered (not the bare writeJSON) so --select/--compact
		// behave the same as on generator-emitted commands — writeJSON
		// always dumped the full array regardless of --select.
		return printJSONFiltered(out, flatRecords(arc, recs, firmatari), flags)
	}
	if flags.csv {
		return writeRecordsCSV(out, arc, recs, firmatari)
	}
	// Table view (default for TTY).
	if len(recs) == 0 {
		fmt.Fprintln(out, "Nessun risultato.")
		return nil
	}
	for _, r := range recs {
		if r.DocID > 0 {
			fmt.Fprintf(out, "#%d  %s\n", r.DocID, r.Title)
		} else {
			// Righe /bd/: nessun DocID Icaro da mostrare (vedi emitRecords).
			fmt.Fprintf(out, "%s\n", r.Title)
		}
		for i, col := range arc.Columns {
			if i == len(arc.Columns)-1 {
				continue // last col is the title block, already printed
			}
			if v, ok := r.Fields[col]; ok {
				fmt.Fprintf(out, "  %-10s %s\n", col, v)
			}
		}
		if r.Excerpt != "" {
			fmt.Fprintf(out, "  %s\n", r.Excerpt)
		}
		if f, ok := firmatari[r.URL]; ok {
			fmt.Fprintf(out, "  %-10s %s\n", "Firmatari", firmatariLine(f))
		}
		fmt.Fprintln(out)
	}
	return nil
}

// titoloAlias torna il titolo del record nel nome con cui lo chiamano gli
// altri archivi (`titolo`, non `title`). Sugli archivi Icaro il campo ISIS
// "Titolo" arriva già dentro Fields e coincide con Record.Title; sui tre
// archivi /bd/ (resoconti, sommari, convocazioni) quel campo non esiste nel
// parsing e senza fallback la colonna/chiave "titolo" resterebbe vuota
// mentre "title" è popolato — vedi docs/news-agent/2026-08-07_08-43.md.
func titoloAlias(r icaro.Record) string {
	if v := r.Fields["Titolo"]; v != "" {
		return v
	}
	return r.Title
}

// flatRecords converts records to the flat JSON shape
// {doc_id, title, titolo, excerpt, url, <fields...>}. Estratta da emitRecords
// perché la serve anche il percorso --envelope, che deve filtrare i
// risultati dentro la busta invece di stamparli direttamente.
func flatRecords(arc icaro.Archive, recs []icaro.Record, firmatari map[string][]firmatario) []map[string]any {
	flat := make([]map[string]any, 0, len(recs))
	for _, r := range recs {
		row := map[string]any{
			"title":   r.Title,
			"excerpt": r.Excerpt,
			"url":     r.URL,
		}
		// Le righe del backend /bd/ non hanno un DocID Icaro (vedi
		// parseBDRow): esporre lo zero come identificativo farebbe
		// credere che ogni record sia il documento #0. Meglio assente.
		if r.DocID > 0 {
			row["doc_id"] = r.DocID
		}
		if p := permalinkRiga(arc, r); p != "" {
			row["permalink"] = p
		}
		for k, v := range r.Fields {
			row[strings.ToLower(strings.TrimSuffix(k, "."))] = v
		}
		row["titolo"] = titoloAlias(r)
		if f, ok := firmatari[r.URL]; ok {
			row["firmatari"] = f
		}
		flat = append(flat, row)
	}
	return flat
}

// firmatariLine renders a signatory list as "Nome (Gruppo); Nome (Gruppo)"
// for the flat table and CSV views.
func firmatariLine(f []firmatario) string {
	parts := make([]string, 0, len(f))
	for _, x := range f {
		if x.Gruppo != "" {
			parts = append(parts, x.Nome+" ("+x.Gruppo+")")
			continue
		}
		parts = append(parts, x.Nome)
	}
	return strings.Join(parts, "; ")
}

func writeRecordsCSV(out io.Writer, arc icaro.Archive, recs []icaro.Record, firmatari map[string][]firmatario) error {
	// Header. Unnamed columns are portal placeholders (see Archive.Columns)
	// and get no CSV column of their own.
	cols := make([]string, 0, len(arc.Columns))
	for _, c := range arc.Columns {
		if c != "" {
			cols = append(cols, c)
		}
	}
	hdr := []string{"doc_id", "title", "excerpt", "url"}
	for _, c := range cols {
		nome := strings.ToLower(strings.TrimSuffix(c, "."))
		hdr = append(hdr, nome)
		// Il CSV è la forma con cui questi dati finiscono in duckdb o in un
		// foglio, ed è lì che le quattro grafie di data della fonte costano di
		// più: la colonna normalizzata viaggia accanto all'originale.
		if nome == "data" {
			hdr = append(hdr, "data_iso")
		}
	}
	if firmatari != nil {
		hdr = append(hdr, "firmatari")
	}
	// In coda, così le colonne che c'erano restano al loro posto. Sugli archivi
	// dove non esce mai la colonna sarebbe vuota: non si dichiara.
	conPermalink := !icaro.IsBDArchive(arc.Slug) && arc.FieldMap["numero"] != ""
	if conPermalink {
		hdr = append(hdr, "permalink")
	}
	for i, h := range hdr {
		if i > 0 {
			fmt.Fprint(out, ",")
		}
		fmt.Fprint(out, csvEscape(h))
	}
	fmt.Fprintln(out)
	for _, r := range recs {
		docID := ""
		if r.DocID > 0 { // righe /bd/: colonna vuota, non uno zero fittizio
			docID = strconv.Itoa(r.DocID)
		}
		row := []string{docID, r.Title, r.Excerpt, r.URL}
		for _, c := range cols {
			if c == "Titolo" {
				row = append(row, titoloAlias(r))
				continue
			}
			row = append(row, r.Fields[c])
			if strings.ToLower(strings.TrimSuffix(c, ".")) == "data" {
				row = append(row, dataISO(r.Fields[c]))
			}
		}
		if firmatari != nil {
			row = append(row, firmatariLine(firmatari[r.URL]))
		}
		if conPermalink {
			row = append(row, permalinkRiga(arc, r))
		}
		for i, v := range row {
			if i > 0 {
				fmt.Fprint(out, ",")
			}
			fmt.Fprint(out, csvEscape(v))
		}
		fmt.Fprintln(out)
	}
	return nil
}

func csvEscape(s string) string {
	if strings.ContainsAny(s, ",\"\n\r") {
		return "\"" + strings.ReplaceAll(s, "\"", "\"\"") + "\""
	}
	return s
}

func writeJSON(out io.Writer, v any) error {
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

// cliIsVerify mirrors cliutil.IsVerifyEnv so callers can short-circuit
// outbound network calls during Printing Press verify runs.
func cliIsVerify() bool {
	return cliutil.IsVerifyEnv()
}

// itoa is a tiny shorthand so cerca-wrapper commands don't need strconv.
func itoa(n int) string {
	return fmt.Sprintf("%d", n)
}

// atoiArg parses a positional CLI argument as an int, returning a
// human-friendly Italian error when the input is malformed.
//
// strconv.Atoi e non Sscanf("%d"): Sscanf legge le cifre iniziali e scarta il
// resto senza errore, quindi `ddl stralci 18 1030/A` diventava `1030` in
// silenzio e rispondeva su un documento che non era quello chiesto. Il portale
// numera davvero i testi emendati con la barra («ddl n. 1030/A Stralcio IV»),
// quindi quella forma arriva dalla lettura di un sommario o di un articolo, non
// da un errore di battitura: va detto che è stata ignorata, non lasciata
// passare per buona.
func atoiArg(s, name string) (int, error) {
	t := strings.TrimSpace(s)
	n, err := strconv.Atoi(t)
	if err != nil {
		if base, suffisso, ok := numeroConSuffisso(t); ok {
			return 0, fmt.Errorf("argomento %q non valido: %s. Il suffisso %q indica il testo emendato, ma l'archivio indicizza per numero base: ripeti con %d",
				name, s, suffisso, base)
		}
		// Coda dopo la barra che non è la variante nota: non si dice che cosa
		// significhi, perché non lo sappiamo. Il numero base però si nomina.
		if m := reCodaDopoBarra.FindStringSubmatch(t); m != nil {
			if base, cerr := strconv.Atoi(m[1]); cerr == nil && base > 0 {
				return 0, fmt.Errorf("argomento %q non valido: %s. Il suffisso %q non è una variante che il portale usi per numerare un ddl (l'unica è la forma «/A», il testo emendato): se cercavi il ddl %d, ripeti con %d",
					name, s, "/"+m[2], base, base)
			}
		}
		return 0, fmt.Errorf("argomento %q non valido (atteso numero intero): %s", name, s)
	}
	return n, nil
}

// reNumeroConSuffisso riconosce la forma con cui il portale numera il testo
// emendato di un atto: il numero base, una barra e la lettera A («1030/A»). Non
// è un numero d'atto a sé: l'archivio indicizza per numero base, e la barra per
// giunta rompe la query ISIS.
//
// Solo «/A», non una lettera qualunque: misurato sui riferimenti dei ddl nelle
// legislature XVI-XVIII, è l'unica variante che il portale scriva in quella
// posizione (24 occorrenze, nessun'altra forma). Accettare «/B» perché è
// plausibile sarebbe di nuovo dire per vero qualcosa che non è stato
// verificato — il difetto che questa modifica sta togliendo — e per giunta in
// contraddizione col messaggio d'errore, che quella misura la dichiara.
// Se un giorno il portale usasse «/B», il costo è un errore che nomina
// comunque il numero base, non una risposta sbagliata data per buona.
var reNumeroConSuffisso = regexp.MustCompile(`^(\d+)\s*/\s*[Aa]$`)

// numeroConSuffisso scompone «1030/A» in (1030, "/A", true). Su qualunque altra
// forma torna ok=false, così chi la chiama distingue il suffisso del portale da
// un argomento semplicemente sbagliato e può dire due cose diverse.
//
// reCodaDopoBarra è il caso intermedio: una coda che non è la variante nota. Non
// si accetta, ma il numero base si nomina lo stesso — chi ha scritto «1030/XYZ»
// il ddl 1030 lo sta comunque cercando.
var reCodaDopoBarra = regexp.MustCompile(`^(\d+)\s*/\s*(\S+)$`)

func numeroConSuffisso(s string) (int, string, bool) {
	m := reNumeroConSuffisso.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return 0, "", false
	}
	n, err := strconv.Atoi(m[1])
	if err != nil || n <= 0 {
		return 0, "", false
	}
	return n, "/A", true
}
