package icaroclient

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/other/ars-sicilia/internal/cliutil"
)

// DefaultBaseURL points at the production data portal.
const DefaultBaseURL = "https://dati.ars.sicilia.it"

// DefaultUserAgent is sent with every request so the portal team can identify
// the CLI in their logs.
const DefaultUserAgent = "github.com/mvanhorn/printing-press-library/library/other/ars-sicilia/0.1.0 (+https://github.com/aborruso/ars-trasparente)"

// HTTPRateLimitError is returned by the icaroclient when the portal
// responds with HTTP 429 Too Many Requests. Callers can check for this
// type to surface a rate-limit-specific exit code (7) instead of a
// generic error exit (1).
type HTTPRateLimitError struct {
	URL string
}

func (e *HTTPRateLimitError) Error() string {
	return fmt.Sprintf("rate limited (HTTP 429) from ARS portal: %s", e.URL)
}

// QueryFailedError dice che il portale ha RIFIUTATO la ricerca, non che
// l'archivio non ha nulla da rispondere. Le due cose arrivavano indistinguibili
// al chiamante — una lista vuota — e la seconda è una risposta, la prima no.
//
// Si incontra sui range di date ampi (vedi DetectQueryError), dove il motore
// cede oltre un certo numero di documenti: su `ddl` intorno ai 460, su
// `interrogazioni` sul range di legislatura. La soglia dipende dalla densità
// dell'archivio, quindi non è una costante da scrivere qui: si legge l'errore.
// Si incontra anche quando l'espressione non e' costruibile — un carattere che
// il parser non accetta dentro un valore: quello e' un errore di sintassi, non
// di dimensione, e `Malformata` lo dice (vedi QueryNonCostruibile). Le due
// mosse sono opposte: sulla soglia si restringe il periodo, sulla sintassi
// restringere non serve a nulla.
type QueryFailedError struct {
	Archive string
	Query   string
	Code    string
	// Malformata: il portale non ha potuto COSTRUIRE la query (sintassi), non
	// ha ceduto sul numero di documenti.
	Malformata bool
}

func (e *QueryFailedError) Error() string {
	if e.Malformata {
		return fmt.Sprintf("il portale non ha potuto costruire la ricerca sull'archivio %s: %s", e.Archive, e.Query)
	}
	code := e.Code
	if code == "" {
		code = "senza codice"
	}
	return fmt.Sprintf("il portale ha rifiutato la ricerca sull'archivio %s (%s): %s", e.Archive, code, e.Query)
}

// DefaultRateLimit is the per-session request rate applied to the Icaro
// portal unless the caller disables pacing (rateLimit <= 0). The ARS
// portal is a legacy JSP application with no documented rate-limit policy;
// 2 req/s matches the top-level CLI default and is conservative enough
// to avoid session throttling.
const DefaultRateLimit = 2.0

// Client wraps the multi-step Icaro session flow:
//
//  1. GET /icaro/default.jsp?icaDB=NNN&icaQuery=<expr> establishes the session
//     and assigns the next icaQueryId (1, 2, …) server-side.
//  2. GET /icaro/shortList.jsp[?setPage=N] returns paginated rows.
//  3. GET /icaro/doc<NNN>-1.jsp?icaQueryId=Q&icaDocId=M returns the full doc.
//
// Cookies (JSESSIONID) are kept in a jar bound to this Client instance.
type Client struct {
	BaseURL    string
	UserAgent  string
	HTTPClient *http.Client
	limiter    *cliutil.AdaptiveLimiter
}

// Record is one short-list row. Fields are positional + free text — the
// archive's Columns slice names them in display order.
type Record struct {
	DocID int `json:"doc_id"`
	// QueryID è il numero della ricerca che ha dato la riga: DocID vale solo
	// insieme a lui, perché ogni ricerca della sessione riparte da 1.
	QueryID int               `json:"-"`
	Fields  map[string]string `json:"fields"`
	Title   string            `json:"title"`
	Excerpt string            `json:"excerpt,omitempty"`
	URL     string            `json:"url,omitempty"`
}

// Doc is the parsed body of a single document page.
//
// DocID e URL non identificano il documento: `icaDocId` è la posizione nella
// short list della sessione corrente, quindi lo stesso valore punta a un
// documento diverso appena cambia la query, e fuori sessione l'URL risponde
// 302. Il portale un identificatore stabile ce l'ha — è il `docno(N)` con cui
// costruisce il proprio permalink — e sta in DocNo/Permalink: quelli si
// possono citare, salvare e riaprire.
type Doc struct {
	DocID int `json:"doc_id"`
	// DocNo è il numero di documento interno del portale, stabile nel tempo.
	DocNo int `json:"docno,omitempty"`
	// Permalink riapre il documento in una sessione nuova. È l'unico URL di
	// questo struct che ha senso conservare.
	Permalink string            `json:"permalink,omitempty"`
	Title     string            `json:"title"`
	Fields    map[string]string `json:"fields"`
	Body      string            `json:"body"`
	URL       string            `json:"url"`
}

// SearchOptions tunes a single search run.
type SearchOptions struct {
	// Params is the friendly flag map (legisl/anno/firmatario/...).
	Params map[string]string
	// ISISRaw bypasses BuildQuery and ships the expression verbatim.
	ISISRaw string
	// MaxPages caps the number of shortList pages to fetch. 0 means "fetch
	// the first page only" — typical interactive case.
	MaxPages int
	// Limit is a max-records ceiling honored after collecting pages.
	Limit int
	// Truncated, when non-nil, is set by Search to report whether the archive
	// held more matching records than are being returned — whether because
	// Limit cut the set short or because MaxPages left later pages unread.
	// Callers that render len(records) as a de facto total (deputato profilo,
	// commissione dossier) use this to flag undercounts instead of silently
	// presenting a capped count as complete.
	Truncated *bool
	// Totale, se non nil, riceve quanti documenti la fonte dichiara per questa
	// ricerca. Sta nella pagina che apre la sessione, quindi non costa richieste.
	// Resta 0 quando il dato non c'è: archivi /bd/, che non lo pubblicano, e
	// ricerche spezzate, dove le fette non interrogate non hanno un conteggio e
	// sommare le altre darebbe un numero finto.
	Totale *int
	// Spezzato dice che il portale ha rifiutato il range chiesto e la risposta
	// è stata ricomposta interrogando sottorange. Il risultato è quello giusto,
	// ma l'ordine delle righe è quello delle fette (dalla più recente alla più
	// vecchia) e non quello che il motore avrebbe dato su una query sola: chi
	// mostra le righe lo dichiara, invece di lasciar credere a un ordinamento
	// che non c'è stato.
	Spezzato *bool
	// ForceIcaro pins the search to the legacy Icaro engine even for archives
	// migrated to /bd/. The `get` path needs it: /bd/ rows carry no Icaro DocID
	// and the /bd/ per-document detail is not implemented, so GetDoc must run on
	// the Icaro DocID. On /bd/ archives this only finds records still present in
	// Icaro's (frozen) index; recent records return not-found, which is correct.
	ForceIcaro bool
	// StopWhen, when non-nil, is consulted after each page with everything
	// collected so far: returning true ends pagination. It exists because Limit
	// counts ROWS, and in the leggi archive (indexed per article) the unit the
	// caller wants is the law — a count knowable only after collapsing the rows
	// fetched so far, never in advance. Estimating "10 laws ≈ 100 rows" up front
	// is what made `leggi cerca --anno 2025` answer 4 laws out of 31: the year's
	// first laws are the budget ones, ~25 article-rows each, and they ate the
	// window. With the predicate the window stops on the unit that was asked for,
	// so it also ends EARLIER than the estimate when the laws are short.
	//
	// Only the Icaro loop below honors it: /bd/ archives return from searchBD
	// before it, and none of them is indexed per article.
	StopWhen func([]Record) bool
}

// New constructs a Client with a fresh cookie jar and a 30 s default timeout.
// Pass nil to use http.DefaultClient parameters with a jar. The client paces
// outbound requests at DefaultRateLimit req/s using an adaptive limiter.
func New(httpClient *http.Client) (*Client, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, fmt.Errorf("creating cookie jar: %w", err)
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 30 * time.Second}
	} else {
		clone := *httpClient
		httpClient = &clone
	}
	httpClient.Jar = jar
	return &Client{
		BaseURL:    DefaultBaseURL,
		UserAgent:  DefaultUserAgent,
		HTTPClient: httpClient,
		limiter:    cliutil.NewAdaptiveLimiter(DefaultRateLimit),
	}, nil
}

// Search runs the bootstrap + shortList loop and returns the parsed records.
// Cancellation propagates via ctx.
func (c *Client) Search(ctx context.Context, arc Archive, opts SearchOptions) ([]Record, error) {
	if c == nil {
		return nil, fmt.Errorf("nil icaroclient.Client")
	}
	// Gli archivi delle sedute migrati al backend /bd/ (sommari, resoconti,
	// convocazioni) hanno l'indice Icaro congelato: instradiamo qui, dove i dati
	// sono correnti. Gli altri archivi restano sul flusso Icaro sotto. Il path
	// `get` passa ForceIcaro perché il dettaglio per-documento su /bd/ non esiste
	// e serve il DocID Icaro (vedi SearchOptions.ForceIcaro).
	if IsBDArchive(arc.Slug) && !opts.ForceIcaro {
		return c.searchBD(ctx, arc, opts)
	}
	recs, err := c.searchIcaro(ctx, arc, opts)
	var rifiutata *QueryFailedError
	if !errors.As(err, &rifiutata) {
		return recs, err
	}
	// Query non costruibile: e' un errore di sintassi, non di dimensione.
	// Spezzare il periodo rigioca la stessa espressione su fette piu' piccole e
	// la fa rifiutare una volta per fetta: una dozzina di richieste per tornare
	// allo stesso errore.
	if rifiutata.Malformata {
		return nil, err
	}
	// Il portale ha rifiutato la ricerca. Se a monte c'è un range di date, il
	// rifiuto dipende da quanti documenti ci stanno dentro: spezzarlo rende la
	// stessa domanda in pezzi che il motore regge, e le risposte si uniscono.
	// Se non c'è un range da spezzare non si inventa niente: l'errore passa.
	sliced, ok, serr := c.searchSpezzato(ctx, arc, opts, profonditaTaglio)
	if !ok {
		return nil, err
	}
	if serr == nil && opts.Spezzato != nil {
		*opts.Spezzato = true
	}
	return sliced, serr
}

// profonditaTaglio limita quanto si insiste a spezzare un range rifiutato: un
// taglio per anno solare, e un secondo a metà sulla fetta che cede ancora. Il
// caso peggiore su un range di 4 anni resta una dozzina di richieste. Senza
// questo limite un range legittimamente vuoto che il motore rifiuta si
// tradurrebbe in una discesa fino al singolo giorno.
const profonditaTaglio = 2

// searchSpezzato riesegue la ricerca su sottorange e ne unisce i risultati.
// Il secondo valore dice se c'era davvero un range da spezzare: quando è false
// il chiamante deve propagare il rifiuto originale, non un risultato vuoto.
func (c *Client) searchSpezzato(ctx context.Context, arc Archive, opts SearchOptions, profondita int) ([]Record, bool, error) {
	// Con ISISRaw i parametri non entrano nella query (vedi BuildQuery): non c'è
	// niente da spezzare senza riscrivere l'espressione dell'utente.
	if profondita <= 0 || strings.TrimSpace(opts.ISISRaw) != "" {
		return nil, false, nil
	}
	chiave, lo, hi, ok := chiaveRange(opts.Params)
	if !ok {
		return nil, false, nil
	}
	fette := spezzaPerAnno(lo, hi)
	if fette == nil {
		fette = spezzaAMeta(lo, hi)
	}
	if len(fette) == 0 {
		return nil, false, nil
	}

	var uniti []Record
	troncato := false
	for _, fetta := range fette {
		if opts.Limit > 0 && len(uniti) >= opts.Limit {
			// Restano fette non interrogate: il taglio è per Limit, e va
			// dichiarato come tale.
			troncato = true
			break
		}
		sub := opts
		sub.Params = conRange(opts.Params, chiave, fetta)
		if opts.Limit > 0 {
			sub.Limit = opts.Limit - len(uniti)
		}
		var fettaTroncata bool
		sub.Truncated = &fettaTroncata
		sub.Totale = nil

		recs, err := c.searchIcaro(ctx, arc, sub)
		var rifiutata *QueryFailedError
		if errors.As(err, &rifiutata) {
			// Un anno solare non basta sempre: la soglia è sul numero di
			// documenti, non sul calendario.
			piuFini, ok, ferr := c.searchSpezzato(ctx, arc, sub, profondita-1)
			if !ok {
				return nil, false, nil
			}
			if ferr != nil {
				return nil, true, ferr
			}
			recs = piuFini
		} else if err != nil {
			return nil, true, err
		}
		if fettaTroncata {
			troncato = true
		}
		uniti = append(uniti, recs...)
		if opts.StopWhen != nil && opts.StopWhen(uniti) {
			break
		}
	}
	if opts.Limit > 0 && len(uniti) > opts.Limit {
		troncato = true
		uniti = uniti[:opts.Limit]
	}
	if opts.Truncated != nil {
		*opts.Truncated = troncato
	}
	return uniti, true, nil
}

// conRange copia i parametri sostituendo il range: la mappa del chiamante non
// va mutata, la stessa SearchOptions viene riusata per ogni fetta.
func conRange(params map[string]string, chiave, valore string) map[string]string {
	out := make(map[string]string, len(params))
	for k, v := range params {
		out[k] = v
	}
	out[chiave] = valore
	return out
}

// searchIcaro è la ricerca su una sola espressione, senza tentativi di
// recupero: ritorna *QueryFailedError se il portale rifiuta.
func (c *Client) searchIcaro(ctx context.Context, arc Archive, opts SearchOptions) ([]Record, error) {
	expr := BuildQuery(arc, opts.Params, opts.ISISRaw)
	// Il corpo della pagina di apertura sessione veniva scartato. Dentro c'è la
	// differenza fra «non ho trovato nulla» e «non ho potuto cercare»: senza
	// leggerlo, la seconda usciva da qui come una lista vuota.
	body, err := c.bootstrapSessionBody(ctx, arc.ID, expr)
	if err != nil {
		return nil, err
	}
	if code, failed := DetectQueryError(body); failed {
		return nil, &QueryFailedError{Archive: arc.Slug, Query: expr, Code: code, Malformata: QueryNonCostruibile(body)}
	}
	queryID := 1
	if m := reQueryID.FindStringSubmatch(body); m != nil {
		queryID, _ = strconv.Atoi(m[1])
	}
	dichiarati, contati := ParseResultCount(body)
	if opts.Totale != nil && contati {
		*opts.Totale = dichiarati
	}
	maxPages := opts.MaxPages
	if maxPages <= 0 {
		maxPages = 1
	}
	var all []Record
	lastPage, lastTotalPages := 0, 0
	// droppedByLimit records whether Limit actually cut records off the set we
	// fetched. It is tracked separately from pagination because the two hide
	// different halves of the same question: stopping early leaves whole pages
	// unread (lastPage < lastTotalPages), while Limit can also slice away rows
	// of the LAST page — in which case no page is left unread and pagination
	// alone reports nothing was dropped.
	droppedByLimit := false
	for page := 1; page <= maxPages; page++ {
		rows, totalPages, err := c.fetchPage(ctx, arc, page)
		// Un elenco vuoto è un risultato solo se il portale dichiara zero
		// documenti. Altrimenti la pagina non è arrivata intera: si rilegge, e
		// se resta vuota è un errore. Prima usciva come «nessun documento», e
		// dalla seconda pagina in poi fermava lo scaricamento in silenzio.
		attese := page > 1 || !contati || dichiarati > 0
		for t := 1; err == nil && attese && len(rows) == 0 && t < transientAttempts; t++ {
			select {
			case <-ctx.Done():
				return all, ctx.Err()
			case <-time.After(retryDelay(t)):
			}
			rows, totalPages, err = c.fetchPage(ctx, arc, page)
		}
		if err == nil && attese && len(rows) == 0 {
			err = &EmptyPageError{Archive: arc.Slug, Page: page, Dichiarati: dichiarati, Contati: contati}
		}
		if err != nil {
			return all, err
		}
		for i := range rows {
			if rows[i].DocID > 0 {
				rows[i].QueryID = queryID
				rows[i].URL = docSessionURL(c.BaseURL, arc.ID, queryID, rows[i].DocID)
			}
		}
		all = append(all, rows...)
		lastPage, lastTotalPages = page, totalPages
		if opts.Limit > 0 && len(all) >= opts.Limit {
			droppedByLimit = len(all) > opts.Limit
			all = all[:opts.Limit]
			break
		}
		// Dopo il taglio per Limit, non prima: il predicato deve giudicare le
		// righe che il chiamante riceverà davvero.
		if opts.StopWhen != nil && opts.StopWhen(all) {
			break
		}
		if page >= totalPages {
			break
		}
	}
	if opts.Limit > 0 && len(all) > opts.Limit {
		droppedByLimit = true
		all = all[:opts.Limit]
	}
	if opts.Truncated != nil {
		*opts.Truncated = droppedByLimit || lastPage < lastTotalPages
	}
	return all, nil
}

// Count ritorna quanti documenti soddisfano la ricerca, senza scaricarli tutti.
//
// Serve dove il numero È la risposta (le classifiche di `analytics`) e le righe
// non interessano: contare scaricandole costa una pagina ogni dieci record —
// misurato, le 302 cofirme di un deputato sono 31 richieste e 39 secondi, che
// moltiplicati per i 66 firmatari di una legislatura non stanno in piedi.
//
// Costa UNA richiesta, ed è quella che si pagava comunque: il totale è scritto
// nella pagina che apre la sessione («Lista Documenti (302)»), il cui corpo
// veniva scaricato e buttato via. Nessuna richiesta in più del necessario.
//
// Se quel numero non c'è si ripiega sulle pagine: prima pagina per la dimensione
// e il numero di pagine, ultima pagina per il resto — due richieste, e comunque
// un conteggio esatto. `pagine × 10` sarebbe stato più semplice e avrebbe detto
// 310 dove i documenti sono 302: un numero finto dentro una classifica è peggio
// del dato mancante che questo metodo esiste per dare.
//
// Non vale sugli archivi /bd/: quel backend ha una paginazione propria e non
// passa da qui. Chiederglielo è un errore del chiamante, non un risultato vuoto.
func (c *Client) Count(ctx context.Context, arc Archive, opts SearchOptions) (int, error) {
	if c == nil {
		return 0, fmt.Errorf("nil icaroclient.Client")
	}
	if IsBDArchive(arc.Slug) {
		return 0, fmt.Errorf("Count non è disponibile sull'archivio %s: è servito dal backend /bd/", arc.Slug)
	}
	expr := BuildQuery(arc, opts.Params, opts.ISISRaw)
	body, err := c.bootstrapSessionBody(ctx, arc.ID, expr)
	if err != nil {
		return 0, err
	}
	if code, failed := DetectQueryError(body); failed {
		return 0, &QueryFailedError{Archive: arc.Slug, Query: expr, Code: code, Malformata: QueryNonCostruibile(body)}
	}
	if n, ok := ParseResultCount(body); ok {
		return n, nil
	}
	prima, totalPages, err := c.fetchPage(ctx, arc, 1)
	if err != nil {
		return 0, err
	}
	if len(prima) == 0 {
		return 0, nil
	}
	if totalPages <= 1 {
		return len(prima), nil
	}
	ultima, _, err := c.fetchPage(ctx, arc, totalPages)
	if err != nil {
		return 0, err
	}
	if len(ultima) == 0 {
		// L'ultima pagina esiste e non ha righe: il conto non si chiude, e
		// dedurlo dalle pagine sarebbe inventarlo.
		return 0, fmt.Errorf("conteggio %s non chiuso: la pagina %d, dichiarata esistente, non ha restituito righe", arc.Slug, totalPages)
	}
	return (totalPages-1)*len(prima) + len(ultima), nil
}

// GetDoc fetches and parses the document body for a previously-searched item.
// The session established by Search MUST still be valid when GetDoc runs;
// callers that just want one record should call Search with a query that
// narrows to that record, then GetDoc on it.
func (c *Client) GetDoc(ctx context.Context, arc Archive, rec Record) (Doc, error) {
	docID := rec.DocID
	docURL := fmt.Sprintf("%s&_=%d", docSessionURL(c.BaseURL, arc.ID, rec.QueryID, docID), time.Now().UnixMilli())
	body, err := c.get(ctx, docURL)
	if err != nil {
		return Doc{}, fmt.Errorf("fetching document %d (%s): %w", docID, arc.Slug, err)
	}
	doc, err := ParseDoc(body, arc, docID)
	if err != nil {
		return Doc{}, err
	}
	doc.URL = docURL
	if doc.DocNo == 0 && len(doc.Fields) == 0 && doc.Title == "" && doc.Body == "" {
		return doc, &UnreadableDocError{Archive: arc.Slug, DocID: docID, Vuota: strings.TrimSpace(body) == ""}
	}
	if doc.DocNo > 0 {
		doc.Permalink = PermalinkURL(c.BaseURL, arc.ID, doc.DocNo)
	}
	return doc, nil
}

// docSessionURL è la scheda nella sessione che l'ha trovata. Scrivere sempre
// icaQueryId=1 apriva le schede della PRIMA ricerca della sessione: quando un
// periodo è rifiutato e si spezza (searchSpezzato) la prima è quella rifiutata,
// e nessuna scheda si apriva (misurato il 2027-01-01 su ddl, 2022-2023).
func docSessionURL(baseURL, archiveID string, queryID, docID int) string {
	return fmt.Sprintf("%s/icaro/doc%s-1.jsp?icaQueryId=%d&icaDocId=%d", baseURL, archiveID, max(queryID, 1), docID)
}

// reQueryID legge il numero che il portale ha dato alla ricerca appena aperta.
var reQueryID = regexp.MustCompile(`icaQueryId=(\d+)`)

// UnreadableDocError dice che il portale ha risposto 200 ma senza la scheda: una
// pagina d'errore senza il blocco `message ko` che DetectQueryError cerca
// (interrogazioni 18/1025 e 18/1060, misurate il 2027-01-01) o un corpo vuoto.
// Si riconosce da ciò che manca, non dalla frase: nessun `docno`, campo, titolo o testo.
// GetDoc torna comunque la Doc, con l'URL e Fields vuoto ma scrivibile.
type UnreadableDocError struct {
	Archive string
	DocID   int
	Vuota   bool // corpo vuoto invece della pagina d'errore
}

func (e *UnreadableDocError) Error() string {
	if e.Vuota {
		return "il portale ha risposto con una pagina vuota al posto della scheda"
	}
	return "il portale ha risposto con una pagina d'errore al posto della scheda"
}

// PermalinkURL costruisce il link stabile a un documento: è la stessa query
// `docno(N)` che il portale mette dietro il proprio bottone «Link diretto al
// documento», e riapre quel documento in una sessione nuova.
func PermalinkURL(baseURL, archiveID string, docNo int) string {
	return QueryURL(baseURL, archiveID, fmt.Sprintf("docno(%d)", docNo))
}

// QueryURL costruisce il link che riesegue una ricerca in una sessione nuova.
// Serve da permalink dove il portale non dà un `docno`: la scheda di una legge
// non lo porta, ma legislatura, numero e anno la individuano da soli.
func QueryURL(baseURL, archiveID, expr string) string {
	q := url.Values{}
	q.Set("icaDB", archiveID)
	q.Set("icaQuery", expr)
	return baseURL + "/icaro/default.jsp?" + q.Encode()
}

// bootstrapSessionBody apre la sessione e RITORNA il corpo della pagina. Quel
// corpo veniva scartato, e dentro c'è il totale dei documenti trovati — il dato
// per cui altrimenti si pagano richieste in più (vedi Count).
func (c *Client) bootstrapSessionBody(ctx context.Context, archiveID, queryExpr string) (string, error) {
	q := url.Values{}
	q.Set("icaDB", archiveID)
	q.Set("icaQuery", queryExpr)
	q.Set("_", strconv.FormatInt(time.Now().UnixMilli(), 10))
	bootURL := c.BaseURL + "/icaro/default.jsp?" + q.Encode()
	body, err := c.get(ctx, bootURL)
	if err != nil {
		return "", fmt.Errorf("bootstrap session (archive %s): %w", archiveID, err)
	}
	return body, nil
}

// fetchPage requests one shortList page and parses its rows; also extracts
// the total page count from the pagination block.
func (c *Client) fetchPage(ctx context.Context, arc Archive, page int) ([]Record, int, error) {
	q := url.Values{}
	if page > 1 {
		q.Set("setPage", strconv.Itoa(page))
	}
	q.Set("_", strconv.FormatInt(time.Now().UnixMilli(), 10))
	pageURL := c.BaseURL + "/icaro/shortList.jsp?" + q.Encode()
	body, err := c.get(ctx, pageURL)
	if err != nil {
		return nil, 0, fmt.Errorf("fetch shortList page %d: %w", page, err)
	}
	rows, totalPages, err := ParseShortList(body, arc, c.BaseURL)
	if err != nil {
		return nil, totalPages, err
	}
	return rows, totalPages, nil
}

// EmptyPageError dice che il portale ha risposto con un elenco senza righe dove
// ne aveva dichiarate. Il vuoto vero porta sempre «Lista Documenti (0)»
// (misurato il 2026-12-29 su cinque archivi).
type EmptyPageError struct {
	Archive    string
	Page       int
	Dichiarati int
	Contati    bool // false: il portale non ha dichiarato nessun totale
}

func (e *EmptyPageError) Error() string {
	totale := "senza dichiarare quanti documenti ci sono"
	if e.Contati {
		totale = fmt.Sprintf("ma dichiara %d documenti", e.Dichiarati)
	}
	return fmt.Sprintf("il portale ha risposto con la pagina %d di %s vuota, %s: è un guasto temporaneo, non un'assenza. Riprova", e.Page, e.Archive, totale)
}

// transientAttempts è quante volte una singola lettura HTTP viene tentata prima
// di arrendersi. Il portale tronca le risposte a intermittenza — misurato il
// 2026-08-12: 6 corpi tagliati a metà su 20 GET dello stesso URL, identico su
// HTTP/2 e su HTTP/1.1, quindi non è un problema di protocollo — e senza
// ritentare un comando su tre falliva per nulla. Tre tentativi portano il
// fallimento di una lettura singola sotto il 3%. Alzare ancora questo numero
// non è la risposta per i comandi che fanno decine di richieste in fila: lì
// serve tollerare i buchi, non moltiplicare i tentativi.
const transientAttempts = 3

// retryDelay è l'attesa prima del tentativo successivo. Corta di proposito: il
// troncamento è istantaneo e indipendente da un tentativo all'altro, non è
// congestione da smaltire. Attese lunghe raddoppierebbero i tempi dei comandi
// senza alzare la probabilità di successo.
func retryDelay(attempt int) time.Duration { return time.Duration(attempt) * 200 * time.Millisecond }

// readOnce esegue una richiesta e ne legge il corpo. Il secondo valore dice se
// vale la pena ritentare: sì per gli errori di trasporto (connessione caduta,
// corpo troncato a metà), no per le risposte che il server ha completato e che
// dicono qualcosa di definitivo — un 404 ritentato resta un 404.
func (c *Client) readOnce(req *http.Request, rawURL string) (body string, retryable bool, err error) {
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return "", true, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == 429 {
		c.limiter.OnRateLimit()
		return "", false, &HTTPRateLimitError{URL: rawURL}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 400 {
		return "", false, fmt.Errorf("unexpected status %d for %s", resp.StatusCode, rawURL)
	}
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		// Qui cade il troncamento: gli header e lo status sono arrivati, il
		// corpo no. È l'errore che si vedeva come «stream error … INTERNAL_ERROR».
		return "", true, err
	}
	return string(raw), false, nil
}

// read esegue una lettura HTTP ritentandola se il portale la tronca. build
// costruisce una richiesta nuova a ogni tentativo: una *http.Request consumata
// non si può rigiocare. Il limiter viene interpellato prima di ogni tentativo,
// perché ognuno è una richiesta vera verso il portale, e avvisato del successo
// una volta sola, alla fine.
func (c *Client) read(ctx context.Context, rawURL string, build func() (*http.Request, error)) (string, error) {
	var lastErr error
	for attempt := 1; attempt <= transientAttempts; attempt++ {
		if attempt > 1 {
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(retryDelay(attempt - 1)):
			}
		}
		c.limiter.Wait()
		req, err := build()
		if err != nil {
			return "", err
		}
		body, retryable, err := c.readOnce(req, rawURL)
		if err == nil {
			c.limiter.OnSuccess()
			return body, nil
		}
		lastErr = err
		// Un ctx scaduto o annullato non è il portale che sbaglia: è chi chiama
		// che non aspetta più. Ritentare allungherebbe soltanto l'attesa.
		if !retryable || ctx.Err() != nil {
			return "", err
		}
	}
	return "", lastErr
}

// get issues a GET against the URL using the client's session jar.
// The adaptive limiter paces requests and backs off on 429 responses.
func (c *Client) get(ctx context.Context, rawURL string) (string, error) {
	return c.read(ctx, rawURL, func() (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			return nil, err
		}
		if c.UserAgent != "" {
			req.Header.Set("User-Agent", c.UserAgent)
		}
		req.Header.Set("Accept-Language", "it-IT,it;q=0.9")
		req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9")
		return req, nil
	})
}

// Source returns the URL that would have been used as the entry point in a
// browser, useful for `url` fields on records (so users can click through).
func (c *Client) Source(archiveID, queryExpr string) string {
	q := url.Values{}
	q.Set("icaDB", archiveID)
	q.Set("icaQuery", queryExpr)
	return c.BaseURL + "/icaro/default.jsp?" + q.Encode()
}

// JoinFields is a tiny helper to make a CSV string out of selected record
// fields, useful when building human-friendly summaries.
func JoinFields(r Record, keys ...string) string {
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		if v, ok := r.Fields[k]; ok {
			out = append(out, v)
		}
	}
	return strings.Join(out, " · ")
}
