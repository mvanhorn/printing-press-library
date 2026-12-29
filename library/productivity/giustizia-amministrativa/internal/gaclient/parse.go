// Package gaclient is a hand-written client for the public "Decisioni e Pareri"
// search of the Italian administrative justice portal (giustizia-amministrativa.it).
//
// The site is a Liferay portal: searching requires a session handshake
// (a CSRF p_auth token + affinity cookies obtained from the form page) and the
// results come back as HTML, not JSON. This package performs that handshake,
// replays the search over plain HTTP, parses the result rows, and fetches the
// full text of a single provvedimento. No browser is needed at runtime.
package gaclient

import (
	"bytes"
	"regexp"
	"strconv"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/productivity/giustizia-amministrativa/internal/cliutil"
)

// Provvedimento is a single ruling/opinion (sentenza, ordinanza, decreto, parere).
// JSON tags are snake_case to match the generated store schema.
type Provvedimento struct {
	Idprovv      string `json:"idprovv"`
	Ecli         string `json:"ecli"`
	Tipo         string `json:"tipo"`
	Sede         string `json:"sede"`
	Schema       string `json:"schema"`
	Sezione      string `json:"sezione"`
	Numero       int    `json:"numero"`
	Anno         int    `json:"anno"`
	Nrg          string `json:"nrg"`
	DataDeposito string `json:"data_deposito"`
	Snippet      string `json:"snippet"`
	Formato      string `json:"formato"`
	NomeFile     string `json:"nome_file"`
	URL          string `json:"url"`
	FullText     string `json:"full_text,omitempty"`
	// Duplicati is set (>0) when near-duplicate results sharing the same
	// snippet were folded into this one (ricorsi gemelli: multiple parties
	// challenging the same provvedimento). It holds the total group size;
	// the folded siblings are omitted from the result list.
	Duplicati int `json:"duplicati,omitempty"`
	// MatchCount is set (>0) when the full text was found in the local store
	// and the search terms were counted in it. It distinguishes "1 match in
	// an obiter" from "12 matches in the dispositivo" — the portal's snippet
	// shows only one occurrence, so relevance is invisible without it.
	// Absent when the text is not cached (first search on a fresh store).
	MatchCount int `json:"match_count,omitempty"`
	// Meta holds the registry metadata read from the XML form of the
	// document (see meta.go). Absent unless it was explicitly requested: it
	// costs a second request to the portal.
	Meta *Meta `json:"meta,omitempty"`
}

var (
	reArticle  = regexp.MustCompile(`(?s)<article class="ricerca--item">(.*?)</article>`)
	reIdprovv  = regexp.MustCompile(`data-idprovv="([^"]*)"`)
	reDataSede = regexp.MustCompile(`data-sede="([^"]*)"`)
	reDataNrg  = regexp.MustCompile(`data-nrg="([^"]*)"`)
	reNomeFile = regexp.MustCompile(`nomeFile=([^"&]+)`)
	reHrefDoc  = regexp.MustCompile(`href="(https://mdp\.giustizia-amministrativa\.it/visualizza[^"]*)"`)
	reEcli     = regexp.MustCompile(`ECLI:[A-Z0-9:.\-]+`)
	reNumRic   = regexp.MustCompile(`(?s)Numero ricorso:\s*<b>([^<]+)</b>`)
	reSnippet  = regexp.MustCompile(`(?s)<div class="col-sm-12 snippet">(.*?)</div>`)
	// Since the Liferay upgrade of December 2026 every result is a
	// "service-card" without the data-* attributes: schema and nrg come from
	// the document link, and idprovv is no longer published.
	reCardStart   = regexp.MustCompile(`<div class="service-card col">`)
	reCardSnippet = regexp.MustCompile(`(?s)<div class="[^"]*mdp-provvedimento-card__snippet">(.*?)</div>`)
	reHrefSchema  = regexp.MustCompile(`[?&]schema=([A-Za-z0-9_]+)`)
	reHrefNrg     = regexp.MustCompile(`[?&]nrg=([0-9]+)`)
	// "<b>SENTENZA</b> sede di <b>ROMA</b>, sezione <b>SEZIONE 5T</b>, numero provv.: <b>202611307</b>"
	reDescr = regexp.MustCompile(`(?s)<b>(SENTENZA|ORDINANZA|DECRETO|PARERE|[A-ZÀ-Ù ]+)</b>\s*sede di\s*<b>([^<]*)</b>,\s*sezione\s*<b>([^<]*)</b>,\s*numero provv\.:\s*<b>([^<]*)</b>`)
	// "...202611307 (ROMA, SEZIONE 5T) html" inside the highlighted link text
	reFormato = regexp.MustCompile(`\)\s*(html|pdf)\s*<`)
	reTotal   = regexp.MustCompile(`Trovati\s+([0-9]+)\s+risultati`)
	reRange   = regexp.MustCompile(`Risultati da\s+([0-9]+)\s+a\s+([0-9]+)\s+di\s+([0-9]+)`)
	reTags    = regexp.MustCompile(`<[^>]+>`)
)

// ParseTotal returns the total number of results reported by the search page.
func ParseTotal(htmlBody string) int {
	if m := reTotal.FindStringSubmatch(htmlBody); m != nil {
		n, _ := strconv.Atoi(m[1])
		return n
	}
	if m := reRange.FindStringSubmatch(htmlBody); m != nil {
		n, _ := strconv.Atoi(m[3])
		return n
	}
	return 0
}

// ParseResults extracts the provvedimenti rows from a search results HTML page.
func ParseResults(htmlBody string) []Provvedimento {
	if cards := reCardStart.FindAllStringIndex(htmlBody, -1); len(cards) > 0 {
		return parseCards(htmlBody, cards)
	}
	var out []Provvedimento
	for _, m := range reArticle.FindAllStringSubmatch(htmlBody, -1) {
		block := m[1]
		// Skip the pagination footer article (no result row markers).
		if !strings.Contains(block, "data-idprovv") {
			continue
		}
		p := parseItem(block)
		if p.Ecli != "" || p.Idprovv != "" {
			out = append(out, p)
		}
	}
	return out
}

// parseCards reads the result cards of the current markup. Cards nest divs,
// so each block runs from one card start to the next, the last one up to the
// pagination footer.
func parseCards(htmlBody string, starts [][]int) []Provvedimento {
	var out []Provvedimento
	for i, st := range starts {
		end := len(htmlBody)
		if i+1 < len(starts) {
			end = starts[i+1][0]
		} else if j := strings.Index(htmlBody[st[1]:], "mdp-provvedimenti-pagination"); j >= 0 {
			end = st[1] + j
		}
		block := htmlBody[st[0]:end]
		p := parseItem(block)
		if p.URL != "" {
			if m := reHrefSchema.FindStringSubmatch(p.URL); m != nil {
				p.Schema = m[1]
			}
			if m := reHrefNrg.FindStringSubmatch(p.URL); m != nil {
				p.Nrg = m[1]
			}
		}
		if m := reCardSnippet.FindStringSubmatch(block); m != nil {
			p.Snippet = cliutil.CleanText(reTags.ReplaceAllString(m[1], ""))
		}
		// Not every card carries an ECLI: the document coordinates are
		// enough to identify and fetch it.
		if p.Ecli != "" || p.NomeFile != "" {
			out = append(out, p)
		}
	}
	return out
}

func parseItem(block string) Provvedimento {
	var p Provvedimento
	if m := reIdprovv.FindStringSubmatch(block); m != nil {
		p.Idprovv = m[1]
	}
	if m := reDataSede.FindStringSubmatch(block); m != nil {
		p.Schema = m[1]
	}
	if m := reDataNrg.FindStringSubmatch(block); m != nil {
		p.Nrg = m[1]
	}
	if m := reNomeFile.FindStringSubmatch(block); m != nil {
		p.NomeFile = m[1]
	}
	if m := reHrefDoc.FindStringSubmatch(block); m != nil {
		// Normalize to the highlighted full-text endpoint for a stable public URL.
		p.URL = normalizeDocURL(m[1])
	}
	if m := reEcli.FindString(block); m != "" {
		p.Ecli = strings.TrimSpace(m)
	}
	if m := reDescr.FindStringSubmatch(block); m != nil {
		p.Tipo = normalizeTipo(strings.TrimSpace(m[1]))
		p.Sede = cliutil.CleanText(m[2])
		p.Sezione = cliutil.CleanText(m[3])
		numero := strings.TrimSpace(m[4])
		p.Anno, p.Numero = splitAnnoNumero(numero)
	}
	if p.Anno == 0 && p.Nrg != "" {
		// Fall back to deriving the year from the NRG (YYYYNNNNN).
		p.Anno, _ = splitAnnoNumero(p.Nrg)
	}
	if m := reFormato.FindStringSubmatch(block); m != nil {
		p.Formato = m[1]
	}
	if m := reSnippet.FindStringSubmatch(block); m != nil {
		p.Snippet = cliutil.CleanText(reTags.ReplaceAllString(m[1], ""))
	}
	if m := reNumRic.FindStringSubmatch(block); m != nil && p.Nrg == "" {
		p.Nrg = strings.TrimSpace(m[1])
	}
	return p
}

// normalizeDocURL rewrites the printable "/visualizza/" variant to the
// "/visualizzah2/" highlighted full-text endpoint. The two serve the same
// public document only when it is HTML: visualizzah2 renders the document as
// a highlighted page and cannot do that for a PDF, where it answers with a
// 159-byte "net::ERR_ABORTED" string instead of the file. The portal's own
// result rows already carry the working /visualizza/ URL, so for a PDF the
// rewrite is what breaks it — leave those alone.
func normalizeDocURL(u string) string {
	if isPDFPath(u) {
		return u
	}
	return strings.Replace(u, "/visualizza/?", "/visualizzah2/?", 1)
}

// isPDFPath reports whether a document URL or file name refers to a PDF.
func isPDFPath(s string) bool {
	low := strings.ToLower(s)
	return strings.HasSuffix(low, ".pdf") || strings.Contains(low, ".pdf&") || strings.Contains(low, ".pdf?")
}

// isErrorPage reports whether the mdp subdomain answered with its own error
// page instead of the document. A stale nomeFile/nrg does not produce a 404:
// the response is HTTP 200 carrying a styled "404 - Pagina non trovata" page,
// which converts to a short, plausible-looking Markdown body and would be
// stored, exported and quoted as if it were the provvedimento.
//
// The check trusts the body, not the status or the file extension: the
// document endpoint is polymorphic (XML for the HTML rulings, the file itself
// for the PDF ones), so anything that begins as XML or PDF is a real document.
func isErrorPage(body []byte) bool {
	head := body
	if len(head) > 4096 {
		head = head[:4096]
	}
	trimmed := bytes.TrimLeft(head, " \t\r\n")
	if bytes.HasPrefix(trimmed, []byte("%PDF-")) ||
		bytes.HasPrefix(trimmed, []byte("<?xml")) ||
		bytes.HasPrefix(trimmed, []byte("<GA")) {
		return false
	}
	low := bytes.ToLower(trimmed)
	// A real provvedimento served as HTML opens with the portal's own markup:
	// the body class and the registry lines. Checking for them first keeps a
	// ruling that happens to discuss a missing web page from being discarded
	// as the error page.
	for _, marker := range [][]byte{
		[]byte(`class="corpo"`),
		[]byte("reg.prov"),
		[]byte("reg.ric"),
	} {
		if bytes.Contains(low, marker) {
			return false
		}
	}
	for _, marker := range [][]byte{
		[]byte("pagina non trovata"),
		[]byte("documento che stai cercando non esiste"),
	} {
		if bytes.Contains(low, marker) {
			return true
		}
	}
	return false
}

func normalizeTipo(t string) string {
	t = strings.ToUpper(strings.TrimSpace(t))
	switch t {
	case "SENTENZA":
		return "Sentenza"
	case "ORDINANZA":
		return "Ordinanza"
	case "DECRETO":
		return "Decreto"
	case "PARERE":
		return "Parere"
	}
	// Adunanza Plenaria / Generale and others: title-case-ish.
	return strings.Title(strings.ToLower(t)) //nolint:staticcheck // simple display title for Italian label
}

// splitAnnoNumero splits a portal number string "YYYYNNNNN" into year and
// sequential number (e.g. "202611307" -> 2026, 11307).
func splitAnnoNumero(s string) (anno int, numero int) {
	s = strings.TrimSpace(s)
	if len(s) < 5 {
		n, _ := strconv.Atoi(s)
		return 0, n
	}
	anno, _ = strconv.Atoi(s[:4])
	numero, _ = strconv.Atoi(strings.TrimLeft(s[4:], "0"))
	return anno, numero
}
