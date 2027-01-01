# ARS Sicilia CLI

*Command-line tool and MCP server to search and read the acts of the Sicilian Regional Assembly (Italy). Documentation is in Italian.*

Cerca e leggi gli atti dell'Assemblea Regionale Siciliana dal terminale o tramite un assistente AI: disegni di legge, leggi, interrogazioni, mozioni, resoconti e lavori delle commissioni. Ogni atto ha il link alla fonte.

I dati vengono dal portale pubblico dell'Assemblea. Per vederlo nel browser: [ricerca dei disegni di legge](https://dati.ars.sicilia.it/home/cerca/221.jsp), [ricerca delle leggi regionali](https://dati.ars.sicilia.it/home/cerca/201.jsp), [sito dell'ARS](https://www.ars.sicilia.it).

Printed by [@aborruso](https://github.com/aborruso) (aborruso).
Contributors: [@cathrynlavery](https://github.com/cathrynlavery) (Cathryn Lavery).

## Inizia con un assistente AI

Copia questo prompt nel tuo agente per consultare un primo atto dell’Assemblea regionale siciliana.

```text
Aiutami a consultare gli atti dell’ARS con ars-sicilia-pp-cli.
1. Prova `ars-sicilia-pp-cli --help`. Se mostra i comandi, la CLI è pronta: passa al punto 3.
2. Se manca, chiedimi il permesso prima di installare qualsiasi cosa.
   - Se ci sono sia `npx` sia Go (`go version`), usa `npx -y @mvanhorn/printing-press-library install ars-sicilia --cli-only`: compila la CLI, può richiedere qualche minuto.
   - Se manca uno dei due, proponimi il binario precompilato per il mio sistema: https://github.com/mvanhorn/printing-press-library/releases/tag/ars-sicilia-current
   Poi verifica con `ars-sicilia-pp-cli --help`. Se il comando non si trova, la cartella di installazione non è nel PATH: usa il percorso completo stampato dall’installer, anche nei comandi successivi, e dimmi come aggiungerla al PATH.
3. Leggi `ars-sicilia-pp-cli ddl iter --help`, poi esegui `ars-sicilia-pp-cli ddl iter 18 1153 --agent`. Se nel risultato manca `permalink`, la CLI è una versione precedente: ricavalo con `ars-sicilia-pp-cli ddl get 18 1153 --agent --select permalink`.
4. Mostrami di cosa tratta il disegno di legge, quando è stato presentato e a quali commissioni è stato assegnato, distinguendo esame e parere. Come link alla fonte usa solo `permalink`: i campi `url` di questo disegno di legge valgono solo nella sessione della CLI e nel browser danno errore.
5. Chiedimi quale atto o argomento voglio cercare. Se fra le tue skill non c’è già `pp-ars-sicilia` (facoltativa) e `npx` è disponibile, offrimi di aggiungerla con `npx -y @mvanhorn/printing-press-library install ars-sicilia --skill-only`, solo con il mio consenso.
```

## Come funziona, in parole semplici

Questo strumento fa le ricerche sul sito dell'ARS al posto tuo. Gli chiedi una cosa, lui va a leggerla sul portale e ti riporta il risultato, con il link per controllare la fonte.

**Per quasi tutto non devi preparare niente.** Installi e chiedi. Funzionano subito, con i dati del portale in quel momento:

- cercare disegni di legge, leggi, interrogazioni, mozioni, resoconti e gli altri atti;
- seguire la storia di un disegno di legge o risalire da una legge al disegno di legge da cui nasce;
- vedere cosa ha fatto un deputato, chi sta in un gruppo, cosa ha in mano una commissione;
- sapere cosa è uscito di nuovo negli ultimi giorni.

Per esempio puoi chiedere subito:

- «A che punto è il disegno di legge 1153?»
- «Quali interrogazioni di questa legislatura parlano di termovalorizzatori?»
- «Da quale disegno di legge nasce la legge regionale 26 del 2025?»
- «Cosa ha presentato quest'anno il deputato Cracolici?»

**Per qualche domanda serve prima una copia sul tuo computer.** Alcune domande riguardano molti atti insieme, e chiederli al portale uno per uno sarebbe troppo lento. Per queste si scarica prima una copia degli atti, con il comando `sync`:

| Domanda | Cosa scaricare prima | Comando |
|---|---|---|
| «In quali atti, di qualunque tipo, si parla di rifiuti nel titolo o nella descrizione?» | la copia | `search` |
| «Quali deputati firmano più spesso insieme?» | la copia con `--deep` | `analytics --type ddl --group-by cofirmatari` |
| «Quali disegni di legge si sono mossi dall'ultima volta?» | la copia con `--deep`, in due momenti diversi | `ddl drift` |

Mentre la copia si scarica puoi già fare tutte le altre domande: leggono il portale, non la copia.

Per scaricare leggi e disegni di legge della legislatura in corso, la XVIII:

```bash
ars-sicilia-pp-cli sync --resources leggi,ddl --legisl 18 --max-pages 0
```

Per cercare anche in altri archivi, aggiungili dopo `--resources`, separati da virgole: per esempio `leggi,ddl,interrogazioni,mozioni`.

**Sei cose utili da sapere sulla copia:**

- **Non contiene il testo degli atti**, ma una scheda breve per ognuno: numero, data, titolo, una descrizione e il link. Per cercare una parola dentro i testi usa la ricerca sul portale, per esempio `ddl cerca --testo rifiuti --legisl 18`, che non ha bisogno della copia.
- **Non si aggiorna da sola.** È una fotografia del giorno in cui l'hai fatta. Per aggiornarla ripeti lo stesso comando: i dati nuovi si aggiungono, quelli cambiati si correggono.
- **Contiene solo ciò che hai scaricato.** Se `search` non trova un atto, può essere che manchi dalla copia. Prima di concludere che non esiste, cercalo sul portale con il comando del suo archivio, per esempio `ddl cerca`.
- **Indica sempre la legislatura**, con `--legisl 18`. Senza, scarica tutto dal 1947 e ci vuole molto di più.
- **Non comprende la biblioteca**, che è un catalogo di oltre 80.000 libri e non di atti. Se ti serve, chiedila per nome: `ars-sicilia-pp-cli sync --resources biblioteca --max-pages 0`.
- **Senza `--max-pages 0` ne scarichi solo una parte**, le prime 5 pagine di ogni archivio.

Con `--deep` legge anche la scheda di ogni disegno di legge, per avere firmatari e stato di avanzamento: ci mette di più, qualche minuto in più per una legislatura.

**Se un atto recente non si trova**, spesso è il portale che non l'ha ancora pubblicato. `ars-sicilia-pp-cli sync coverage` dice fino a che giorno arriva ogni archivio.

## Installazione

Il modo consigliato installa insieme il programma `ars-sicilia-pp-cli` e la skill `pp-ars-sicilia`, cioè le istruzioni che insegnano a un assistente AI a usarlo. Servono Node e Go 1.26.12 o successivo.

```bash
npx -y @mvanhorn/printing-press-library install ars-sicilia
```

Così la skill va a tutti gli assistenti supportati che trova. Per installarla solo nel tuo, aggiungi `--agent`:

| Usi... | Comando |
|---|---|
| Claude Code (Anthropic) | `npx -y @mvanhorn/printing-press-library install ars-sicilia --agent claude-code` |
| Codex (OpenAI) | `npx -y @mvanhorn/printing-press-library install ars-sicilia --agent codex` |
| Gemini CLI (Google) | `npx -y @mvanhorn/printing-press-library install ars-sicilia --agent gemini-cli` |
| Pi | `npx -y @mvanhorn/printing-press-library install ars-sicilia --agent pi` |

Per gli altri cambia solo il nome: `github-copilot`, `cursor`, `opencode`, `windsurf`, `openclaw`, `hermes-agent` e [tutti quelli supportati](https://github.com/vercel-labs/skills). Per più assistenti ripeti `--agent`.

Poi apri il tuo assistente e chiedi, per esempio: «a che punto è il ddl 1153 all'ARS?».

Per installare o aggiornare una cosa sola, il programma o la skill:

```bash
npx -y @mvanhorn/printing-press-library install ars-sicilia --cli-only
npx -y @mvanhorn/printing-press-library install ars-sicilia --skill-only
```

Se dopo l'installazione il comando non si trova, aggiungi al `PATH` la cartella indicata dall'installer (di solito `~/.local/bin`).

<!-- pp-hermes-install-anchor -->
### Senza Node

Con Go 1.26.12 o successivo. Installa solo il programma, senza skill:

```bash
go install github.com/mvanhorn/printing-press-library/library/other/ars-sicilia/cmd/ars-sicilia-pp-cli@latest
```

### Senza Node né Go

Scarica il programma già pronto per il tuo sistema dall'[ultima versione pubblicata](https://github.com/mvanhorn/printing-press-library/releases/tag/ars-sicilia-current). Su macOS sbloccalo con `xattr -d com.apple.quarantine <file>`; su macOS e Linux rendilo eseguibile con `chmod +x <file>`.

## Collegarlo come server MCP

Serve per i programmi con finestra, come Claude Desktop, Cursor o VS Code, e per chi preferisce i server MCP alle skill. Si fanno domande a parole («quali ddl sulla sanità nella XVIII legislatura?») e l'assistente chiama i comandi. Se da terminale hai già installato la skill, puoi saltare questa parte.

**1. Installa il server**, un programma separato (serve Go 1.26.12 o successivo):

```bash
go install github.com/mvanhorn/printing-press-library/library/other/ars-sicilia/cmd/ars-sicilia-pp-mcp@latest
```

Finisce in `$(go env GOPATH)/bin`, che deve essere nel `PATH`.

**2. Collegalo al tuo programma.** Da riga di comando:

| Usi... | Comando |
|---|---|
| Claude Code | `claude mcp add --scope user ars-sicilia -- ars-sicilia-pp-mcp` |
| Codex | `codex mcp add ars-sicilia -- ars-sicilia-pp-mcp` |
| Gemini CLI | `gemini mcp add --scope user ars-sicilia ars-sicilia-pp-mcp` |
| Pi | `pi mcp add ars-sicilia -- ars-sicilia-pp-mcp` |

Quasi tutti gli altri accettano questa configurazione:

```json
{
  "mcpServers": {
    "ars-sicilia": {
      "command": "ars-sicilia-pp-mcp"
    }
  }
}
```

Il file in cui metterla cambia: `claude_desktop_config.json` per Claude Desktop, `.cursor/mcp.json` per Cursor, `mcp.json` per VS Code. Istruzioni ufficiali: [guida MCP](https://modelcontextprotocol.io/docs/develop/connect-local-servers), [Claude Code](https://docs.claude.com/en/docs/claude-code/mcp), [Cursor](https://docs.cursor.com/context/model-context-protocol), [VS Code](https://code.visualstudio.com/docs/copilot/chat/mcp-servers). Se il programma non trova il comando, scrivi il percorso completo del file in `command`.

Non servono password né chiavi: il portale dell'ARS è pubblico.

## Primi comandi

```bash
# Funziona tutto? Prova il collegamento con il portale
ars-sicilia-pp-cli doctor

# La storia del disegno di legge 1153 della XVIII legislatura
ars-sicilia-pp-cli ddl iter 18 1153

# I disegni di legge del 2024 che parlano di rifiuti
ars-sicilia-pp-cli ddl cerca --legisl 18 --anno 2024 --testo rifiuti

# Cosa ha fatto un deputato
ars-sicilia-pp-cli deputato profilo "Abbate Ignazio" --legisl 18

# Cosa è uscito negli ultimi 30 giorni
ars-sicilia-pp-cli novita --since 30d

# Non sai quale comando usare? Chiedilo
ars-sicilia-pp-cli which "chi firma più interrogazioni"
```

## Cosa si può chiedere

La legislatura in corso è la 18; la 17 va dal 2017 al 2022.

| Domanda | Comando |
|---|---|
| A che punto è un disegno di legge? | `ddl iter 18 1153` |
| Come seguo un disegno di legge nel tempo? | `ddl iter 18 1153 --agent --select feed_rss`: un feed RSS con gli ultimi passaggi (servizio non ufficiale, separato dal portale ARS), solo per gli iter in corso |
| Da dove nasce una legge? | `legge cronologia 18 26 --anno 2025` |
| Quali disegni di legge sono stati staccati da un altro? | `ddl stralci 18 1030` |
| Cosa ha fatto un deputato? | `deputato profilo "Abbate Ignazio" --legisl 18` |
| In quale gruppo sta? Chi c'è in un gruppo? | `gruppi elenco --deputato "Cracolici"`, `gruppi get "Partito Democratico"` |
| Di cosa si occupa una commissione? | `commissione dossier SESTA --legisl 18` |
| Chi ha parlato in una seduta? Cosa si è detto? | `resoconti get 18 125`, con `--con-testo` per il testo |
| Chi presenta più disegni di legge? | `analytics --type ddl --group-by proponente` (o `gruppo`) |
| Chi parla di più in aula? | `analytics --type resoconti --group-by oratore --legisl 18` |
| Chi cofirma di più? | `analytics --type ddl --group-by cofirme --legisl 18` |
| Quali deputati firmano spesso insieme? | `analytics --type ddl --group-by cofirmatari` (serve la copia, con `--deep`) |
| Cosa è uscito di nuovo? | `novita --since 7d` |
| Fino a che giorno arriva il portale? | `sync coverage` |

Tutti i comandi iniziano con `ars-sicilia-pp-cli`. Le opzioni di ciascuno si leggono con `--help`.

## Gli archivi

| Archivio | Cosa contiene | Cerca | Apre un atto |
|---|---|---|---|
| `ddl` | disegni di legge | `ddl cerca` | `ddl get` |
| `leggi` | leggi regionali | `leggi cerca` | `leggi get` |
| `interrogazioni` | interrogazioni | `interrogazioni cerca` | `interrogazioni get` |
| `interpellanze` | interpellanze | `interpellanze cerca` | `interpellanze get` |
| `mozioni` | mozioni | `mozioni cerca` | `mozioni get` |
| `odg` | ordini del giorno | `odg cerca` | `odg get` |
| `risoluzioni` | risoluzioni | `risoluzioni cerca` | `risoluzioni get` |
| `pareri` | pareri chiesti dal Governo regionale | `pareri cerca` | `pareri get` |
| `resoconti` | sedute d'aula | `resoconti cerca` | `resoconti get` |
| `commissioni` | lavori delle commissioni | `commissioni sommari`, `commissioni convocazioni` | |
| `biblioteca` | catalogo della biblioteca: libri e, con `multimediali`, CD, DVD, video, floppy e audio | `biblioteca cerca`, `biblioteca multimediali` | |

## Cercare bene

- **Conosci il numero dell'atto?** Usa `--numero`. Scritto come testo troveresti ogni atto che lo cita.
- **`--testo "aree idonee"`** trova gli atti che contengono le due parole, anche lontane. **`--frase "aree idonee"`** le vuole vicine e in quell'ordine. Resoconti e lavori delle commissioni hanno solo `--testo`.
- **Materie e deputati** vanno scritti come fa il portale. Gli elenchi: `ddl materie`, `ddl firmatari --legisl 18 --search Cracolici`. Il nome registrato può essere diverso da quello d'uso: Antonello Cracolici è «Cracolici Antonino». Prima il cognome, poi il nome: al contrario non trova nulla.
- **Una commissione** si indica con `SESTA`, `VI`, `6` o una parola del nome, per esempio `Salute`.
- **I disegni di legge del Governo**: `ddl cerca --legisl 18 --firmatario Governativa`.
- **Un periodo**: `--data 2026-01-01:2026-06-30`. È la data di presentazione dell'atto, non quella di approvazione. Le leggi si cercano solo per `--anno`.
- **Togliere risultati fuori tema**: `--escludi amianto` scarta gli atti che contengono quella parola. Non c'è su resoconti e lavori delle commissioni.
- **Tutti i firmatari**: gli elenchi mostrano solo il primo. Con `--con-firmatari` ci sono tutti, ma è più lento perché apre ogni atto. Vale per disegni di legge, interrogazioni, interpellanze, mozioni, ordini del giorno e risoluzioni.
- **Gli atti firmati da un deputato**: `--firmatario` trova anche quelli in cui la firma è poi decaduta, perché il portale non la toglie dall'elenco. Con `--con-firmatari` un avviso indica gli atti la cui scheda non riporta più quel nome. `deputato profilo` li elenca in `firma_non_in_scheda`.
- **Gli atti rivolti a un assessorato**: `interrogazioni cerca --legisl 18 --rubrica Salute`. Vale anche per interpellanze, mozioni e ordini del giorno. Si scrive il nome dell'assessorato: «Salute» trova, «Sanità» no.
- **I disegni di legge passati da uno stato**: `ddl cerca --legisl 18 --iter "Approvato dall'Assemblea"`. Trova anche quelli che oggi sono più avanti: per lo stato attuale usa `ddl iter`.
- **Ricerche avanzate**: la [guida alla sintassi del portale](docs/isis-query-syntax.md) spiega `--isis-query`.

## Citare la fonte

Ogni atto ha un campo **`permalink`**: è il link da mettere in un articolo o in una nota, e si apre in ogni browser. Il campo `url` di molti atti invece funziona solo dentro la ricerca appena fatta, e nel browser dà errore. Per resoconti, sommari e convocazioni è `url` il link giusto. I libri della biblioteca non hanno un link stabile.

Il link di una legge apre l'elenco dei suoi articoli.

## Limiti da conoscere

**Del portale**

- **Pubblica in ritardo**, da pochi giorni a oltre un mese secondo l'archivio. Un atto recente che non si trova può esserci e non essere ancora online: `sync coverage` dice a che data è arrivato ogni archivio.
- **Non pubblica** come ha votato ciascun deputato, chi era presente, un archivio degli emendamenti, le spese dell'Assemblea. Il risultato di un voto, con i numeri, si legge nel testo del resoconto.
- **Taglia a 256 caratteri i titoli lunghi** negli elenchi: se una parola non compare, apri l'atto prima di scartarlo.
- **A volte non risponde per intero**, soprattutto su sedute e commissioni quando si chiede troppo. Il programma riprova da solo; se non basta lo dice, e conviene restringere per numero, data o commissione.
- **Alcune schede non si aprono**: il portale risponde con un errore, per esempio sulle interrogazioni 1024, 1025, 1027, 1059 e 1060 della XVIII. Nel browser restano su «Caricamento in corso...». Il programma dà i dati dell'elenco e lo scrive in `nota`.
- **Alcune date hanno l'anno sbagliato**: l'interrogazione 140 della XVIII risulta del 2022, ma è stata presentata nel 2023. `--data` cerca la data registrata. Su periodi fino a due anni solari un avviso elenca gli atti che secondo l'iter cadono nel periodo ma sono registrati in un altro anno, e `get` lo scrive in `nota`. A volte è sbagliato l'iter: il programma segnala, non corregge.
- **Il testo delle sedute d'aula più recenti** spesso manca: resta il PDF, indicato in `pdf_url`.

**Dei numeri**

- **Una legge si identifica con numero e anno**: indica sempre `--anno`, o puoi aprire quella di un altro anno.
- **Risoluzioni e sedute di commissione** ripartono da 1 in ogni commissione: aggiungi `--commissione`.
- **Sotto un numero di disegno di legge possono stare più documenti**. Il programma scarta le schede vuote e segnala se c'è un atto diverso, che si apre con `--data`: `ddl iter 18 1145 --data 2026-06-03`.

**Dei risultati**

- **Un elenco breve non è per forza completo**: le ricerche mostrano i primi 10 risultati. Per vederne di più usa `--limit`. L'avviso «risultati troncati» dice quando ce ne sono altri.
- **Se una parte manca, viene detto**, nei campi `note` e `non_raggiunti` o in un avviso. Vuol dire «non letto», non «non esiste»: ripeti il comando.
- **I dati scaricati con `sync` fino alla versione 2026.12.1 sono incompleti**: rifai lo scaricamento.

## Per script e agenti

```bash
ars-sicilia-pp-cli ddl get 18 1153 --json                                   # JSON
ars-sicilia-pp-cli ddl get 18 1153 --agent --select titolo,data_iso,permalink   # solo alcuni campi
ars-sicilia-pp-cli mozioni cerca --legisl 18 --csv                          # CSV
ars-sicilia-pp-cli resoconti cerca --legisl 18 --agent --envelope           # con gli avvisi dentro il JSON
ars-sicilia-pp-cli ddl get 18 1153 --dry-run                                # mostra la richiesta senza inviarla
```

- `--agent` equivale a `--json --compact --no-input --no-color --yes`.
- Gli avvisi escono su stderr: non unirlo a stdout prima di `jq`. Con `--envelope`, o dai tool MCP, arrivano dentro il JSON insieme a `troncato` e, dove il portale lo dichiara, a `totale`.
- Le date del portale hanno quattro formati diversi: per ordinare usa `data_iso`.
- `search --json` restituisce `{"meta": ..., "results": [...]}`; gli altri comandi di ricerca un elenco.
- `--csv` senza risultati può restituire `[]`.
- Il programma legge soltanto: non modifica nulla sul portale. Fa al massimo 2 richieste al secondo.

**Codici di uscita:** `0` riuscito, `1` errore generico o del portale, `2` comando scritto male, `3` non trovato (un `get` senza risultato esce però con `1`), `7` troppe richieste, `10` configurazione.

**File:** configurazione in `~/.config/ars-sicilia-pp-cli/config.toml`, dati scaricati in `~/.local/share/ars-sicilia-pp-cli/data.db`.

## Se qualcosa non va

- **Zero risultati, ma sul sito ci sono**: controlla la legislatura (`--legisl`) e come sono scritti nomi e materie.
- **Un comando non trova un deputato, una legge o una commissione**: controlla nome, numero e anno. Per le commissioni l'errore elenca i nomi validi.
- **Errore del portale**: riprova dopo poco, poi prova `ars-sicilia-pp-cli doctor`.
- **`search` o `analytics` sono vuoti**: serve prima la copia locale, come spiegato in «Come funziona, in parole semplici».

## Da dove nasce

Costruito studiando [RSSdisegniLeggeAssembleaRegionaleSiciliana](https://github.com/opendatasicilia/RSSdisegniLeggeAssembleaRegionaleSiciliana) di opendatasicilia e [ars_sicilia](https://github.com/aborruso/ars_sicilia) di aborruso. Generato con [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press).
