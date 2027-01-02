---
name: pp-ars-sicilia
description: "Cerca e consulta gli atti dell'Assemblea Regionale Siciliana (ARS): disegni di legge e loro iter, leggi e finanziaria regionale, interrogazioni, interpellanze, mozioni, ordini del giorno, resoconti d'aula, lavori delle commissioni, attività di deputati regionali e gruppi parlamentari (Palazzo dei Normanni). Trigger phrases: `ars sicilia`, `assemblea regionale siciliana`, `disegni di legge sicilia`, `interrogazioni ars`, `mozioni siciliane`, `resoconti aula sicilia`, `use ars-sicilia`, `run ars-sicilia`."
author: "aborruso"
license: "Apache-2.0"
argument-hint: "<command> [args] | install cli|mcp"
allowed-tools: "Read Bash"
metadata:
  openclaw:
    requires:
      bins:
        - ars-sicilia-pp-cli
---
<!-- GENERATED FILE — DO NOT EDIT.
     This file is a verbatim mirror of library/other/ars-sicilia/SKILL.md,
     regenerated post-merge by tools/generate-skills/. Hand-edits here are
     silently overwritten on the next regen. Edit the library/ source instead.
     See the repository agent guide, section "Generated artifacts: registry.json, cli-skills/". -->

# ARS Sicilia — Printing Press CLI

## Prerequisites: Install the CLI

This skill drives the `ars-sicilia-pp-cli` binary. **You must verify the CLI is installed before invoking any command from this skill.** If it is missing, install it first:

1. Install via the Printing Press installer. It defaults binaries to `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows:
   ```bash
   npx -y @mvanhorn/printing-press-library install ars-sicilia --cli-only
   ```
2. Verify: `ars-sicilia-pp-cli --version`
3. Ensure the reported install directory is on `$PATH` for the agent/runtime that will invoke this skill.

If the `npx` install fails (no Node, offline, etc.), fall back to a direct Go install (requires Go 1.26.11 or newer). This installs into `$GOPATH/bin` (default `$HOME/go/bin`), so add that directory to `$PATH` instead:

```bash
go install github.com/mvanhorn/printing-press-library/library/other/ars-sicilia/cmd/ars-sicilia-pp-cli@latest
```

If `--version` reports "command not found" after install, the runtime cannot see the binary directory on `$PATH`. Do not proceed with skill commands until verification succeeds.

## Quando usarla

Per cercare, leggere e collegare atti dell'Assemblea Regionale Siciliana (ARS): disegni di legge, leggi regionali, interrogazioni, interpellanze, mozioni, ordini del giorno, risoluzioni, pareri, resoconti d'aula, lavori di commissione, deputati, gruppi. Legge il portale pubblico in diretta e non modifica nulla. Non serve per Camera, Senato o altre regioni, né per gli atti della Giunta.

## Regole che cambiano la risposta

1. **Usa sempre `--agent`** (JSON compatto), e sulle ricerche aggiungi **`--envelope`**: `{"risultati": [...], "troncato": true, "totale": 24, "hint": "..."}`. Senza, gli avvisi escono solo su stderr. Non unire stderr a stdout prima di `jq`.
2. **Un elenco corto o vuoto non prova che un atto non esista.** Guarda `troncato` e `hint`; poi controlla il ritardo della fonte con `sync coverage --resources <archivio>`, perché il portale pubblica in ritardo, da pochi giorni a oltre un mese secondo l'archivio.
3. **Cita `permalink`**, che si apre in ogni browser. `url` e `doc_id` valgono solo dentro la ricerca che li ha prodotti. Eccezione: `resoconti`, `commissioni sommari` e `commissioni convocazioni`, dove `url` è stabile e `permalink` non c'è. Negli eventi di `ddl iter` vale il `permalink` della radice, tranne per l'Aula, dove `url` è il resoconto della seduta.
4. **Leggi `note`, `nota`, `non_raggiunti`**: dicono cosa manca o quale atto è stato aperto. Una sezione in `non_raggiunti` non è vuota: ripeti il comando.
5. **Un errore di backend non è un'assenza.** «Il backend /bd/ non ha risposto» vuol dire riprovare, restringendo. «Nessun documento trovato» invece è affidabile.
6. **La data della notizia è quasi sempre il giorno dopo la seduta.** Parti dalla `seduta` o dalla data dell'evento, non da quella dell'articolo.
7. **Distingui ciò che non è pubblicato da ciò che sta nel testo.** Non ci sono: come ha votato ciascun deputato, chi era presente o assente, un archivio degli emendamenti, le spese. Ci sono invece **l'esito e i numeri di un voto** (favorevoli, contrari, astenuti): stanno nel testo del resoconto della seduta. Prima di dire che un dato non c'è, chiedi `which "<domanda>" --agent` e leggi `non_coperto`.
8. **Prima di dire che un dato manca da una scheda, leggi `body`.** `fields` non contiene tutto: le note sull'iter, per esempio la risposta scritta anticipata a un'interrogazione, possono stare solo in `body`. Se usi `--select` su un `get`, includi `body`.

## Dalla domanda al comando

`<L>` è la legislatura: 18 in corso, 17 (2017-2022), 16 (2012-2017).

| Domanda | Comando |
|---|---|
| A che punto è il ddl N? | `ddl iter <L> N` |
| Testo, firmatari, scheda di un atto | `<archivio> get <L> N` |
| Da dove nasce la legge N dell'anno A? | `legge cronologia <L> N --anno A` (il link al ddl è il `permalink` dell'evento `ddl_originario`) |
| Quali stralci sono usciti dal ddl N? | `ddl stralci <L> N` |
| Cosa ha fatto il deputato X? | `deputato profilo "X" --legisl <L> --data INIZIO:FINE` |
| In quale gruppo sta X? Chi c'è in un gruppo? | `gruppi elenco --legisl <L> --deputato "X"`, `gruppi get "<nome>" --legisl <L>` |
| Di cosa si occupa una commissione? | `commissione dossier SESTA --legisl <L>`; un periodo: `commissioni sommari --legisl <L> --codcom 6 --data INIZIO:FINE`, e lo stesso con `convocazioni` (il dossier non filtra per data) |
| Cosa è successo nella seduta d'aula N? Chi ha parlato? | `resoconti get <L> N`; il testo: `--con-testo` |
| Com'è finito un voto? Quanti sì e quanti no? | se hai solo il tema, prima il numero con `ddl cerca --testo`; poi la seduta da `ddl iter` o da `fields` di `mozioni get`, poi `resoconti get <L> <seduta> --con-testo`, cercando `favorevoli` nel testo |
| C'è un'interrogazione, mozione, legge su un tema? | `<archivio> cerca --legisl <L> --testo "..."` |
| Un'interrogazione ha avuto risposta? | `interrogazioni get <L> N --agent --select numero,fields,body,permalink`: in `fields` l'iter («Svolgimento», «Annuncio risposta»), in `body` le note («ha anticipato il testo scritto della risposta»). «Chiedono risposta scritta» è la richiesta, non la risposta |
| Quanti atti di un tipo? | `<archivio> cerca --legisl <L> --limit 1 --envelope`, e leggi `totale`. `leggi` e le sedute non lo danno (assente vuol dire ignoto, non zero): alza `--limit` finché `troncato` è `false` e conta le righe |
| Cosa è uscito di nuovo? | `novita --since 7d` (`m` sono mesi) |
| Fin dove arriva il portale? | `sync coverage --resources ddl` |
| Chi presenta più ddl? Quale gruppo? | `analytics --type ddl --group-by proponente` (o `gruppo`) |
| Chi parla di più in aula? | `analytics --type resoconti --group-by oratore --legisl <L>` (~40 s) |
| Chi cofirma di più? | `analytics --type ddl --group-by cofirme --legisl <L>` (~80 s) |
| Non so quale comando | `which "<domanda>"` |

Archivi con `cerca` e `get`: `ddl`, `leggi`, `interrogazioni`, `interpellanze`, `mozioni`, `odg`, `risoluzioni`, `pareri`, `resoconti`. Solo ricerca: `commissioni sommari`, `commissioni convocazioni`, `biblioteca cerca`, `biblioteca multimediali` (CD, DVD, video, floppy, audio: 109 opere al 30/12/2026; fino alla versione 2026.12.3 restituiva anche i libri).

Commissioni permanenti, codice per `--codcom` e ordinale per `--commissione`: 1 PRIMA Affari istituzionali, 2 SECONDA Bilancio, 3 TERZA Attività produttive, 4 QUARTA Ambiente, territorio e mobilità, 5 QUINTA Cultura, formazione e lavoro, 6 SESTA Salute, servizi sociali e sanitari.

```bash
ars-sicilia-pp-cli ddl iter 18 1153 --agent
ars-sicilia-pp-cli mozioni cerca --legisl 17 --testo "sfiducia" --agent --envelope
ars-sicilia-pp-cli legge cronologia 18 26 --anno 2025 --agent
ars-sicilia-pp-cli resoconti get 17 207 --con-testo --agent --select testo | jq -r .testo | grep -iE "favorevoli|contrari"
```

## Cercare

- **Ogni criterio è un flag**: i comandi `cerca` non prendono argomenti posizionali.
- **Se conosci il numero usa `--numero`**, mai `--testo`: come testo aggancia ogni atto che lo cita.
- **`--testo "a b"`** vuole le due parole ovunque nel documento; **`--frase "a b"`** le vuole vicine e in ordine. Se escono risultati fuori tema prova `--frase`. Su `resoconti`, `sommari` e `convocazioni` c'è solo `--testo`.
- **Il nome di un deputato** va scritto come lo registra il portale, che può differire da quello d'uso: Antonello Cracolici è `Cracolici Antonino`. Cognome prima del nome: `Antonino Cracolici` dà zero. Prendilo da `ddl firmatari --legisl <L> --search "Cognome"` prima di `deputato profilo` o `--firmatario`; il solo cognome funziona ma mescola gli omonimi. «Nessun atto trovato» su un nome non verificato non vuol dire che non abbia fatto nulla.
- **I valori dei filtri si chiedono, non si indovinano**: uno inventato dà zero risultati, non un errore. `ddl materie`, `ddl firmatari --legisl <L> --search "Cognome"`, `ddl iniziative`. I ddl del Governo: `ddl cerca --firmatario Governativa`.
- **`ddl cerca --iter "..."`** trova i ddl *passati* da quello stato, anche se ora sono oltre. Scrivi lo stato come lo scrive il portale (`"Approvato dall'Assemblea"`). Sui ddl recenti l'indice è in ritardo: controlla con `ddl iter`.
- **`--commissione`**: `SESTA`, `VI`, `6` o una parola della denominazione. Fino alla versione 2026.12.3 i numeri romani davano un'altra commissione su `sommari` e `convocazioni`, e zero su `pareri` e `risoluzioni`: lì usa `SESTA`.
- **`--rubrica`** (interrogazioni, interpellanze, mozioni, odg) è l'assessorato, non la materia: `Salute` trova, `Sanità` dà zero. Altri valori: `Infrastrutture`, `Territorio`, `Energia`, `Famiglia`, `Autonomie`, `Agricoltura`, `Istruzione`, `Economia`, `"Beni culturali"`.
- **`--escludi <termine>`** scarta gli atti che lo contengono; non c'è su `resoconti`, `sommari` e `convocazioni`. **`--con-firmatari`** (solo `ddl`, interrogazioni, interpellanze, mozioni, odg, risoluzioni) dà tutti i firmatari di ogni riga, invece del primo: una richiesta in più per riga, quindi con un `--limit` basso.
- **`--firmatario` trova anche le firme decadute**: l'indice del portale le tiene, la scheda no (mozione 17/45, De Luca). Prima di contare gli atti di un deputato aggiungi `--con-firmatari --envelope`: `hint` elenca i numeri la cui scheda non riporta quel nome. Fino alla versione 2026.12.4, se il periodo era lungo e la ricerca veniva spezzata, `firmatari` mancava in tutte le righe senza avviso.
- **Date**: `--data AAAA-MM-GG` o `INIZIO:FINE` su quasi tutti gli archivi. `leggi` ha solo `--anno`; `pareri` e `biblioteca` nessuno dei due. Su `ddl` non usare insieme `--data` e `--anno`. Per ordinare usa `data_iso`. È la data registrata dal portale, a volte con l'anno sbagliato (interrogazioni 18/140, 167 e 168: 2022 invece di 2023): `get` lo dice in `nota`. Con `--data` su un periodo fino a due anni solari, `hint` elenca gli atti che l'iter colloca nel periodo ma il portale registra in un altro anno: non sono fra le righe. Prima di aggiungerli apri la scheda: spesso è sbagliato l'iter (18/813), e decidono i passaggi successivi e le date dei numeri vicini.
- **Sedute (`resoconti`, `sommari`, `convocazioni`)**: chiedi poche righe, perché il portale taglia le risposte grandi. Su `resoconti` e `sommari` parti da `--numero`, poi `--data` o `--anno`. Su `convocazioni` `--numero` non c'è: usa `--data`, `--anno` o la commissione.
- **Hai la data di una seduta ma non il numero dell'atto?** `commissioni sommari --legisl <L> --data <giorno>` nomina gli atti discussi; poi `ddl iter`.
- **I titoli negli elenchi sono tagliati a 256 caratteri**: se il termine non compare, apri l'atto prima di scartarlo.
- **`leggi cerca`** dà una riga per legge e può metterci fino a 100 s per un anno intero. Con `--articoli` dice in quale articolo ricorre il termine.

## Quando il numero non basta

- **Leggi**: il numero riparte ogni anno. Metti sempre `--anno`, o si apre la legge sbagliata.
- **Risoluzioni e sedute di commissione**: il numero riparte in ogni commissione. Aggiungi `--commissione PRIMA`..`SESTA` (non `I`) o, sulle sedute, `--codcom 1`-`6`. In `ddl iter` la commissione sta in `sede`.
- **Seguire un ddl nel tempo**: se `ddl iter` dà `feed_rss`, proponilo a chi vuole restare aggiornato: è un feed RSS con gli ultimi passaggi, servizio non ufficiale e separato dal portale ARS. Manca se l'iter è chiuso (legge in Gazzetta o ddl ritirato), sulle legislature passate, con `--data` e sui numeri con atti distinti.
- **Ddl**: sotto un numero possono stare una scheda vuota (la CLI la scarta) o due atti distinti. La `note` lo dice; per aprire l'altro aggiungi `--data` con la sua data di presentazione: `ddl iter 18 1145 --data 2026-06-03`. Controlla sempre che il titolo sia quello che cerchi.
- **Commissioni speciali** (Antimafia, Statuto, Unione Europea): si trovano per una parola della denominazione, `commissione dossier "inchiesta e vigilanza"`. Un nome sbagliato dà errore con l'elenco di quelle valide.
- **Testo emendato `N/A`**: si cerca con il numero base, senza `/A`.

## Leggere un iter

- `fase` dice dove è avvenuto l'evento. «Esitato per Aula» è l'uscita dalla commissione, **non** il voto: l'approvazione è «Approvato dall'Assemblea».
- Con `--select` tieni sempre `titolo`: è ciò che è successo.
- **Un iter che si ferma** è l'ultimo passaggio *pubblicato*, non per forza l'ultimo avvenuto. Se è recente, dillo insieme al ritardo della fonte (`sync coverage --resources ddl,resoconti`).
- **Approvato ma senza «Pubblicazione Gurs»** non vuol dire non promulgato: può essere ritardo della fonte.
- `seduta_pluri_giorno`: la seduta è stata aperta un giorno e ripresa in un altro. Il resoconto si apre per numero, non per la data del voto.
- `anomalia: true`: la fonte si contraddice sul numero di seduta. Fidati della data.
- Uno stralcio può avere eventi precedenti alla sua presentazione: sono i lavori sul ddl da cui è stato ricavato.

## Leggere i conteggi

- In `commissione dossier` `conteggio` è quanto è stato scaricato, `totale` quanti ce ne sono. Il totale di `ddl_assegnati` è una ricerca testuale, non l'elenco degli assegnati.
- `deputato profilo` scarica fino a 30 atti per archivio: se c'è `troncato`, alza `--limit` o restringi `--data` prima di dare numeri. `conteggio` comprende gli atti con firma decaduta: sottrai quelli elencati in `firma_non_in_scheda` (`mozioni 45`, o `mozioni 17/45` senza `--legisl`), e leggi `nota` per quelli non verificati.
- Nelle classifiche, i nomi elencati su stderr sono **non misurati**, non a zero.
- `get` restituisce anche il testo integrale, decine di KB: chiedi solo ciò che serve, per esempio `--select titolo,data_iso,firmatari,permalink,fields.Iter`. I campi della scheda stanno sotto `fields`.
- **`nota` con «scheda non letta»**: il portale non ha aperto la scheda (interrogazioni 18/1024, 1025, 1027, 1059, 1060), riprovare non serve e ci sono solo i dati dell'elenco. Testo, iter e firmatari sono ignoti, non assenti. Con `--select` chiedi anche `nota`.
- `--select` accetta percorsi con il punto (`fields.Iter`, `stralci.numero`). Con `--envelope` i nomi valgono già dentro `risultati`: scrivi `numero`, non `risultati.numero`. Se tutti i campi chiesti esistono in radice, gli elenchi non escono: aggiungi il percorso delle righe (`eventi.titolo`).

## Resoconti d'aula

`resoconti get` dà `pdf_url`, `presidenza`, `oratori` con il gruppo, `odg` e `allegati`. `--con-testo` aggiunge il testo della seduta, senza altre richieste ma lungo decine di migliaia di caratteri: salvalo o filtralo. Per le sedute degli ultimi mesi il campo `testo` spesso manca, e la `nota` lo dice: il contenuto sta solo nel PDF di `pdf_url`. Rimanda lì, o scaricalo e leggilo se puoi. `--oratore` vuole il nome come nell'anagrafica: se sbaglia, l'errore propone quelli vicini.

## Dati locali

Quasi tutto è in diretta. Il `sync` serve solo a `search` (una parola in tutti gli archivi, ma solo in titolo e descrizione: per il testo degli atti usa `cerca --testo` in diretta), `ddl drift` (ddl che si sono mossi) e `analytics --group-by cofirmatari` (chi firma insieme a chi). Gli ultimi due vogliono `--deep`.

```bash
ars-sicilia-pp-cli sync --resources ddl --legisl 18 --max-pages 0 --deep
```

Metti sempre `--legisl`, o scarica tutto dal 1947, e `--max-pages 0`, o si ferma a 5 pagine per archivio. La biblioteca resta fuori: si scarica solo con `--resources biblioteca`. La copia non si aggiorna da sola: `sync stale` ne dice l'età. Se `search` non trova un atto, cercalo in diretta prima di dire che non c'è. Uno store riempito fino alla versione 2026.12.1 è incompleto: va rifatto.

## Codici di uscita

`0` riuscito, `1` errore generico o del portale, `2` comando scritto male, `3` non trovato (ma un `get` senza risultato esce con `1`: leggi il messaggio), `7` troppe richieste (aspetta e riprova), `10` configurazione.

## Uso diretto

Con `$ARGUMENTS`: vuoto o `help`, mostra `ars-sicilia-pp-cli --help`; `install`, vedi i prerequisiti; `install mcp`, prima `go install github.com/mvanhorn/printing-press-library/library/other/ars-sicilia/cmd/ars-sicilia-pp-mcp@latest`, poi `claude mcp add ars-sicilia-pp-mcp -- ars-sicilia-pp-mcp`; altrimenti scegli il comando dalla tabella ed eseguilo con `--agent`. Nel dubbio su un flag: `ars-sicilia-pp-cli <comando> --help`.
