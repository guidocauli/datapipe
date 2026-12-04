# Manuale d'uso di DataPipe

## Introduzione

DataPipe costruisce **pipeline**: catene di programmi che si passano testo o file, disegnate come nodi collegati da archi. Ogni nodo è un programma installato nel sistema (grep, sed, awk, jq, python, Rscript, samtools…), uno script scritto nel nodo, oppure un costrutto: condizione, unione, ciclo "per ogni", sotto-pipeline.

Mentre modifichi, DataPipe esegue la pipeline su un **campione** dell'input e mostra l'output di ogni nodo. Quando il risultato è quello giusto, il **run completo** elabora l'input intero e scrive i file.

Una pipeline si salva come file `.pipe.yaml` leggibile, che si può versionare con git, eseguire da riga di comando, pianificare, oppure esportare come script bash o come passi per make, Snakemake e HTCondor DAGMan.

## Installazione

- **Debian e Ubuntu**: `sudo apt install ./datapipe_<versione>_amd64.deb`.
- **RHEL, AlmaLinux, Fedora**: `sudo dnf install ./datapipe-<versione>.x86_64.rpm`.
- **Arch Linux**: `sudo pacman -U datapipe-<versione>-x86_64.pkg.tar.zst`.
- **Altre distribuzioni Linux**: estrai `datapipe-linux.tar.gz` e lancia `./install.sh` (per il tuo utente) o `sudo ./install.sh --system` (per tutti). `./install.sh --uninstall` lo rimuove.
- **Windows**: esegui `datapipe-windows-setup.exe`. Puoi scegliere il collegamento sul desktop, la voce nel PATH per la riga di comando e "Apri con" per i file `.yaml`. DataPipe si disinstalla da Impostazioni → App.
- **macOS**: apri `datapipe-macos.dmg` e trascina DataPipe in Applicazioni. La prima volta usa clic destro → Apri, perché l'app non è notarizzata.

Dopo l'installazione DataPipe è nel menu delle applicazioni, con la sua icona. Su Linux anche il binario del pacchetto portabile, avviato senza installarlo, registra al primo avvio la voce del menu e l'icona per l'utente (in `~/.local/share`); la voce segue il programma se viene spostato e lascia il posto a quella del pacchetto se lo si installa. `DATAPIPE_NO_DESKTOP_ENTRY=1` disattiva la registrazione. Su Linux i file `.pipe.yaml` si aprono in DataPipe con un doppio clic. I programmi usati dai nodi (grep, python…) sono quelli installati nel sistema: DataPipe non li include.

## Primi passi

1. Apri un esempio: **Apri** e scegli `examples/it/accessi-falliti.pipe.yaml` (nella cartella `examples/en` ci sono gli stessi esempi con nomi in inglese).
2. DataPipe mostra i programmi che la pipeline lancia e chiede se fidarsi: scegli **Autorizza ed esegui**.
3. Fai clic su un nodo: l'**Anteprima** in basso ne mostra l'output, l'**ispettore** a destra le impostazioni.
4. Cambia qualcosa, per esempio la variabile `soglia` a sinistra: le anteprime si aggiornano da sole (la casella **Live** nella barra degli strumenti deve essere attiva).
5. Quando il risultato è quello giusto, **▶ Run completo** elabora l'input intero e scrive i file dei nodi Output.
6. **Salva** scrive il file `.pipe.yaml`.

Per costruire una pipeline nuova: **Nuova**, poi aggiungi i nodi dalla palette **Nodi** a sinistra e collegali trascinando da una porta di uscita (lato destro di un nodo) a una porta di ingresso (lato sinistro di un altro nodo).

Per cominciare in fretta: **Importa** trasforma un comando di shell con pipe, come `cat auth.log | grep -i failed | sort | uniq -c`, in una catena di nodi.

## La finestra

- **Barra degli strumenti**: icone per Nuova, Apri, Salva, Salva come, annulla/ripeti, **Live**, **Run completo** (▶), **Stop**, Importa, Controlla, Export, Pianifica, Storico e questo manuale (?). Passando con il mouse su un'icona compaiono il nome del comando e la sua descrizione.
- **Pannello sinistro**: la palette dei nodi, i **modelli** di nodo (comandi già pronti, con ricerca) e le **variabili** della pipeline.
- **Canvas**: i nodi e i collegamenti. Trascina lo sfondo per spostare la vista, usa la rotella per lo zoom e le icone in basso a destra per zoom e adattamento.
- **Ispettore** (a destra): le impostazioni del nodo selezionato; senza nodi selezionati, le impostazioni della pipeline. Le icone **i** accanto ai campi li spiegano quando ci passi sopra con il mouse.
- **Anteprima** (in basso): l'output del nodo selezionato, con le schede Output, Testo, Errori, Confronto e Dettagli.

La riga di stato in alto a destra riporta l'esito dell'ultima esecuzione; l'indicatore dei core mostra quanti core del processore sono in uso.

## Nodi

| Nodo | Funzione |
| --- | --- |
| **Input** | Legge un file, un testo incollato, l'output di un comando con le sue opzioni o uno stream (device a caratteri, FIFO). |
| **Comando** | Esegue un programma con i suoi argomenti, senza shell. |
| **Script** | Esegue codice scritto nel nodo: bash, sh, python, PowerShell, node, perl, ruby o un altro interprete. |
| **Condizione** | Manda i dati al ramo *vero* o al ramo *falso*. |
| **Unione** | Ricongiunge i rami: il primo attivo, oppure tutti concatenati. |
| **Porta logica** | Combina i flussi come insiemi: unione, intersezione, esclusione, esclusiva, almeno K ingressi, per chiave. |
| **Per ogni** | Esegue un comando, uno script o una sotto-pipeline per ogni riga, blocco o file. |
| **Sotto-pipeline** | Usa un altro file `.pipe.yaml` come un solo nodo. |
| **Output** | Scrive i dati in un file, solo nel run completo. |

**Wizard.** Con un clic su un tipo della palette si apre un breve wizard: pochi passi con le scelte principali del nodo (per l'Input la sorgente, per la Condizione il test, per la Porta logica l'operazione e la chiave…), un riepilogo e **Crea**. **Senza wizard** aggiunge il nodo direttamente; togliendo la spunta **Usa il wizard** (o nelle impostazioni della pipeline, **Wizard per i nuovi nodi**) la palette aggiunge sempre i nodi senza wizard.

**Sorgenti dell'Input.**

- **File**: un file; i percorsi relativi partono dalla cartella della pipeline.
- **Testo incollato**: testo scritto nel nodo.
- **Output di un comando**: un programma con le sue opzioni (`journalctl -u nginx --since today`, `df -h`, `curl -s URL`…); il suo stdout è l'input. Valgono i codici accettati, come per il nodo Comando.
- **Stream (device)**: un device a caratteri (porta seriale `/dev/ttyUSB0`, `/dev/urandom`…) o una FIFO.

Per comandi e stream, **Righe max**, **Byte max** e **Secondi max** fermano la lettura al primo limite raggiunto: la fine per un limite è normale, non un errore, quindi si possono leggere anche comandi senza fine come `tail -f`. Un device a caratteri non finisce mai: nel run completo serve almeno un limite. Nell'anteprima valgono anche i limiti del campione e il timeout dell'anteprima, e il risultato è marcato come campione. Uno stream non va mai in cache. Nel wizard, **Prova** legge subito un breve campione. Per configurare una porta seriale prima di leggerla si usa un comando: `sh -c 'stty -F /dev/ttyUSB0 115200 raw; cat /dev/ttyUSB0'` con un limite.

**Porte.** I dati entrano da sinistra (`in`, `in2`…) ed escono da destra. I nodi Comando e Script hanno due uscite: `stdout` e `stderr`. La Condizione ha `vero` e `falso`.

**Nodo Comando.** Il programma si cerca nel PATH o si indica con il percorso; il campo suggerisce i programmi installati. Gli argomenti si scrivono come in bash, virgolette comprese, ma senza shell: per pipe, redirezioni e glob serve un nodo Script. Altre impostazioni:

- **Ingresso**: `stdin` (i dati arrivano sullo standard input), `file {in}` (i dati vanno in un file il cui percorso sostituisce `{in}` negli argomenti) oppure nessuno.
- **Uscita**: `stdout`, oppure `file {out}` quando il programma scrive in un file indicato negli argomenti.
- **Codici accettati**: gli exit code che valgono come successo (per `grep` 1 vuol dire "nessuna corrispondenza": usa `0, 1`).
- **Ingressi**: quante porte di ingresso ha il nodo (per programmi come `diff` o `join`).
- **Timeout**: secondi dopo i quali l'anteprima ferma il programma.

**Flag dei nodi.**

- **Effetti collaterali**: il nodo scrive, cancella o usa la rete. Non gira mai nell'anteprima live, solo nel run completo.
- **Non deterministico**: il risultato cambia da un'esecuzione all'altra (date, numeri casuali, rete). Il nodo non va mai in cache.
- **Richiede input completo**: il nodo dà risultati sensati solo sull'input intero (`sort`, `wc`, `tail`). Sul campione la sua anteprima è marcata come *parziale*.

## Segnaposto e variabili

I segnaposto si usano negli argomenti, nei percorsi e nelle variabili d'ambiente:

| Segnaposto | Valore |
| --- | --- |
| `{in}`, `{in2}`… | i dati delle porte di ingresso, scritti in file |
| `{out}` | il file che il programma deve scrivere (con uscita `file {out}`) |
| `{dir}` | la cartella del file della pipeline |
| `{tmp}` | una cartella temporanea del nodo, cancellata alla fine |
| `{cpus}` | i core riservati al nodo |
| `{var:nome}` | il valore di una variabile della pipeline |
| `{item}`, `{index}`, `{file}` | nel *Per ogni*: l'elemento, il suo numero, il nome del file |

Le **variabili** si creano con **+** nel pannello sinistro. Una variabile numerica può avere minimo, massimo e passo: compare allora un cursore, e spostandolo le anteprime si aggiornano. **Sweep…** esegue la pipeline per più valori della variabile (per esempio `5, 10, 20` oppure `1:50:5`) e mostra i risultati uno accanto all'altro.

## Anteprima live e run completo

L'**anteprima live** gira a ogni modifica, se **Live** è attivo:

- l'input è un campione: le prime 1000 righe o 1 MB, regolabili nelle impostazioni della pipeline;
- si rieseguono solo i nodi la cui configurazione o il cui input è cambiato; gli altri escono dalla cache;
- i nodi con effetti collaterali non girano (stato *in attesa*) e i nodi Output non scrivono niente;
- ogni nodo ha un timeout (10 s per default).

Il **run completo** (▶ Run completo, Ctrl+R) elabora l'input intero, esegue i nodi con effetti collaterali e scrive i file degli Output. **Stop** (Ctrl+.) lo interrompe. Se un nodo fallisce, **Vai all'errore** lo seleziona.

**Esegui fino a qui**, nell'ispettore di ogni nodo tranne Output, fa il run completo solo di quel nodo e dei nodi da cui dipende: il resto della pipeline non gira e conserva i risultati che aveva. Non viene registrato nello storico. Dalla riga di comando: `datapipe run file.pipe.yaml --until id`, che scrive su stdout i dati del nodo.

Lo **stato dei nodi** compare nella loro intestazione: *ok*, *errore*, *saltato* (il suo ramo non è attivo), *bloccato* (è fallito un nodo a monte), *in attesa* (effetti collaterali, solo nel run completo), *cache*, *parziale*, *congelato*.

**Schede dell'anteprima.**

- **Output**: l'output, con vista a tabella per CSV/TSV, ad albero per JSON e colori per i log.
- **Testo**: l'output semplice.
- **Errori**: lo standard error del programma.
- **Confronto**: le differenze rispetto all'output precedente, o a un riferimento fissato (**Fissa**).
- **Dettagli**: stato, messaggio, exit code, durata e configurazione.

## Porte logiche

Il nodo **Porta logica** confronta i record (le righe) dei suoi ingressi per **chiave** e li combina come insiemi:

| Operazione | Risultato |
| --- | --- |
| **Unione (OR)** | i record di tutti gli ingressi, in ordine |
| **Intersezione (AND)** | i record del primo ingresso la cui chiave è in tutti gli altri |
| **Esclusione** | i record del primo ingresso la cui chiave non è in nessuno degli altri |
| **Esclusiva (XOR)** | i record la cui chiave è in un solo ingresso |
| **In almeno K ingressi** | i record la cui chiave è in almeno K ingressi |

La **chiave** è la riga intera, uno o più **campi** (`2`, `1,3`, `2-4`, `3-`: più campi formano una chiave composta; separatore letterale come `,` `;` `:`, oppure spazi e tabulazioni) o la parte trovata da un'**espressione regolare** (ERE POSIX, la corrispondenza più lunga a sinistra; le righe senza corrispondenza si ignorano). **Ignora maiuscole** confronta in minuscolo (con l'espressione regolare la riga va in minuscolo: scrivere l'espressione in minuscolo), **Togli spazi** toglie gli spazi ai bordi della chiave, **Tieni duplicati** emette ogni record e non solo il primo di ogni chiave.

Gli ingressi sono 2 o più (fino a 8). Un ingresso il cui ramo non è attivo vale come vuoto. Esempio: accessi falliti nell'ingresso 1, IP bannati nell'ingresso 2, chiave il campo con l'IP: l'intersezione dà gli accessi da IP già bannati, l'esclusione quelli ancora da bannare. Nell'export bash la porta diventa un programma `awk` equivalente; verso Galaxy un tool wrapper (server personalizzati).

## Tester delle espressioni regolari

**Prova…** accanto alle espressioni regolari (Condizione, chiave della Porta logica, argomenti di `grep` ed `sed` nel nodo Comando) apre il tester: l'espressione si prova sui dati che arrivano al nodo (il campione si può modificare), le corrispondenze sono evidenziate riga per riga, con il conteggio e i gruppi della prima corrispondenza. Il **dialetto** segue il nodo: RE2 per le Condizioni (`\d`, `(?i)`), ERE POSIX per le porte logiche e awk, `grep -E`, `grep -P` e grep di base (BRE, come sed) provati con il grep del sistema. **Usa** riporta l'espressione nel nodo.

## Condizioni e rami

Un nodo **Condizione** verifica il suo input e lo passa intatto all'uscita *vero* o *falso*; i nodi dell'altro ramo vengono saltati. Test disponibili:

- **espressione regolare**: vero se almeno una riga corrisponde (sintassi RE2);
- **exit code del nodo a monte**, confrontato con un valore;
- **numero di righe**, confrontato con un valore;
- **input vuoto**;
- **comando**: un programma che legge l'input; exit code 0 vuol dire vero.

Un nodo **Unione** ricongiunge i rami: *primo ramo attivo* si comporta come un if/else, *concatena* unisce in ordine tutti i rami attivi.

## Per ogni e sotto-pipeline

**Per ogni** ripete un corpo per ogni elemento del suo input:

- **elementi**: ogni riga, ogni blocco (separato da righe vuote) oppure ogni file di un pattern (`{dir}/*.log`);
- **corpo**: un comando, uno script o una sotto-pipeline;
- **paralleli**: quanti elementi girano contemporaneamente.

Gli output degli elementi si uniscono nell'ordine degli elementi. Nell'anteprima si elaborano solo i primi 20 file.

Un nodo **Sotto-pipeline** esegue un altro file `.pipe.yaml`: i dati vanno al suo primo nodo Input e l'output è quello che arriva ai suoi nodi Output o, se non ne ha, quello dei suoi nodi finali (o del nodo indicato in *Nodo di uscita*). Le variabili si passano una per riga come `nome=valore`. **Apri** apre la sotto-pipeline per modificarla.

## Core multipli

DataPipe esegue insieme i nodi indipendenti e distribuisce i core della macchina:

- **Core del programma**: quanti core usa un programma da solo (`sort --parallel`, `samtools -@`). Lo scheduler li riserva, e il valore è disponibile come `{cpus}` e nella variabile `DATAPIPE_CPUS`.
- **Dividi l'input**: un filtro riga per riga (grep, sed, awk, `jq -c`) può dividere l'input ai confini di riga e far girare le parti in parallelo; i risultati si riuniscono in ordine. Sotto i 256 KB l'input non si divide.
- **Ricomposizione**: per i nodi che richiedono l'input completo, un comando ricompone le parti: `sort -m {parts}` per `sort`, `awk '{s+=$1} END {print s}'` per `wc -l`.
- **Core massimi** (impostazioni della pipeline) limita i core usati dalla pipeline; da riga di comando `--jobs N`.

Quando i core non bastano, parte prima il nodo con più lavoro a valle.

## Nodi remoti e container

Nel campo **Esecuzione** di un nodo Comando o Script:

- **su un host remoto (SSH)**: il nodo gira sull'host indicato (`utente@server` o un alias di `~/.ssh/config`), in BatchMode, quindi serve l'autenticazione a chiave. Stdin e stdout passano sulla connessione. Se il comando usa `{in}`, `{out}` o `{tmp}`, i file vengono copiati in una cartella temporanea sull'host e ritorno, in un archivio tar sulla stessa connessione: sull'host bastano `sh` e `tar`. Le variabili d'ambiente del nodo valgono sull'host.
- **in un container**: il nodo gira con `podman` o `docker run --rm -i`. La cartella della pipeline è montata in sola lettura su `/work`, i file del nodo su `/pd`. La rete è spenta salvo **Rete abilitata**.

Il risultato di un nodo remoto dipende dallo stato dell'host: valuta il flag *Non deterministico*, oppure **Congela output** per non eseguirlo a ogni modifica.

## Cache e output congelati

**Cache.** I risultati restano in memoria durante la sessione. Quelli dei nodi locali che impiegano almeno un quarto di secondo restano anche su disco tra una sessione e l'altra (tetto di 2 GB, durata 7 giorni). Un risultato non vale più quando cambiano la configurazione, l'input, l'eseguibile del programma o un file citato negli argomenti. I nodi remoti o in container, quelli con variabili segrete e quelli non deterministici non vanno mai su disco. Nelle impostazioni della pipeline, **Cache su disco** la attiva o disattiva e **Svuota** la cancella.

**Congela output.** Per un nodo lento o remoto, **Congela output** salva l'output attuale in `.datapipe/frozen/`: i nodi a valle lavorano su quei dati e il nodo non viene più eseguito, fino a **Scongela**. Non è disponibile per un nodo il cui output non è stato conservato (run in streaming).

## Export e pianificazione

**Export** produce:

- **Script bash**: uno script autonomo equivalente al run completo;
- **Makefile**, **Snakemake** o **HTCondor DAGMan**: una cartella con uno script per nodo in `steps/` e il file di orchestrazione. Condizioni e unioni funzionano tramite file di stato in `work/`. DAGMan richiede un filesystem condiviso;
- **Workflow Galaxy**: vedere *Export verso Galaxy*.

Le variabili segrete non finiscono nei file esportati: lo script le chiede nell'ambiente.

**Pianifica** genera un servizio e un timer systemd (ogni ora, ogni giorno, ogni settimana o un'espressione OnCalendar) e la riga crontab equivalente. **Installa** scrive le unità in `~/.config/systemd/user`. Si può aggiungere un indirizzo per le notifiche email, anche solo in caso di errori, e una cartella da osservare: la pipeline gira allora a ogni file nuovo.

## Export verso Galaxy

**Export → Workflow Galaxy (gxformat2)** traduce la pipeline in un workflow [Galaxy](https://galaxyproject.org) che usa i tool installati sul server. Il server predefinito è **usegalaxy.it**; **Server…** aggiunge server personalizzati (il Galaxy del proprio istituto, un'istanza locale) e conserva la chiave API di ciascuno nel portachiavi di sistema. DataPipe legge l'elenco dei tool installati sul server scelto (in cache per un giorno; **Ricarica tool** lo rilegge) e usa solo i tool presenti.

Come si traducono i nodi:

| DataPipe | Galaxy |
|---|---|
| Input | input del workflow (dataset); il testo incollato si salva in `data/` per caricarlo |
| Comando, Script | `grep`, `sed`, `awk`, `head`, `tail`, `tac` diventano i tool *Text processing*; `sort`, `uniq`, `wc`, `cut`, `tr` diventano programmi `awk`; gli script bash di una riga con pipe diventano una catena di passi |
| Condizione (righe, vuoto, regex) | un booleano calcolato dai dati che abilita i passi del ramo (`when`, Galaxy 23.0 o successivo) |
| Unione | *primo ramo attivo* → `pick_value`; *concatena* → `tp_cat` |
| Per ogni (file) | input collection di tipo list, passi mappati sulla collection, poi `tp_cat` |
| Sotto-pipeline | sottoworkflow |
| Output (o i nodi finali) | output del workflow |

Le variabili prendono il valore attuale; **le variabili segrete non vengono mai scritte** in un workflow. Non sono esportabili i nodi SSH e container, `{dir}` e `{tmp}`, la porta `.err` e le condizioni annidate. Il rapporto elenca, nodo per nodo, la traduzione e le eventuali approssimazioni (per esempio `sort` emulato con `gawk` nella locale C).

**Wrapper** (server personalizzati): un nodo senza un tool equivalente diventa un tool Galaxy scritto apposta (`tools/datapipe_….xml`, con lo script e i codici di uscita accettati), più `tools/datapipe_tool_conf.xml` da aggiungere a `tool_config_file` in `galaxy.yml`. Su un server che si amministra così ogni pipeline è esportabile, comprese le condizioni sul codice di uscita. Sui server pubblici come usegalaxy.it non si possono installare tool: lasciare l'opzione disattivata.

**Salva…** scrive una cartella con il workflow (`.gxwf.yml`), i dati da caricare, i wrapper e `REPORT.txt`. Il workflow si importa da *Workflows → Import* in Galaxy. **Invia a Galaxy** lo importa direttamente nel proprio account tramite l'API: la chiave è in *User → Preferences → Manage API Key*.

Dalla riga di comando:

```
datapipe export file.pipe.yaml --format galaxy [--galaxy-url URL] [--wrappers] [--offline] [--push] [-o cartella]
datapipe galaxy servers | add URL [nome] | remove URL | key URL | tools URL
```

`--offline` usa l'elenco dei tool di usegalaxy.it senza contattare il server; la chiave API si può dare anche in `DATAPIPE_GALAXY_KEY`.

## Storico e provenance

Ogni run completo viene registrato in `.datapipe/runs/<id>/`: la pipeline usata, host, utente, variabili (le segrete oscurate) e, per ogni nodo, stato, durata, comando, versione del programma, hash SHA-256 e output (fino a 16 MB).

**Storico** elenca i run. Per ogni run si vedono gli output salvati, **Verifica** ricontrolla gli hash, **Confronta** mette un output a confronto con l'anteprima attuale, **Ripristina** apre la pipeline di quel run. La registrazione si disattiva nelle impostazioni della pipeline.

## Variabili segrete e sicurezza

**Autorizzare una pipeline.** Una pipeline è codice eseguibile. Quando apri un file, DataPipe elenca i programmi che lancia e non esegue niente finché non lo autorizzi.

**Variabili segrete.** Attiva **segreta** su una variabile: il valore viene salvato nel portachiavi di sistema (Secret Service su Linux, Keychain su macOS, Credential Manager su Windows), mai nel file `.pipe.yaml`, e viene oscurato nelle anteprime e nello storico. Si può anche fornire come `DATAPIPE_SECRET_<NOME>`.

**Sandbox.** Su Linux, con bubblewrap installato, l'impostazione **Sandbox** esegue i comandi dell'anteprima con il filesystem in sola lettura, una `/tmp` privata e senza rete; a scelta anche nel run completo.

## Editor nel browser

`datapipe serve file.pipe.yaml` apre l'editor nel browser, in ascolto solo su 127.0.0.1 con un token casuale. Si può usare su un server remoto con un tunnel SSH (`ssh -L 8080:127.0.0.1:8080 server`, poi `datapipe serve --port 8080` sul server). L'editor nel browser copre modifica, anteprima live, run completo, controllo, export bash ed export Galaxy; storico, sweep, pianificazione e impostazioni della cache sono nell'interfaccia nativa e nella riga di comando.

## Riga di comando

```
datapipe run      file.pipe.yaml [-i input] [--set var=valore]... [--sample] [--stream] [--jobs N] [--cache] [--until id] [-q]
datapipe check    file.pipe.yaml
datapipe export   file.pipe.yaml [--format bash|makefile|snakemake|dagman|galaxy] [-o destinazione]
datapipe galaxy   servers | add URL [nome] | remove URL | key URL | tools URL
datapipe import   'cmd | cmd ...' [-o nuova.pipe.yaml]
datapipe sweep    file.pipe.yaml --var nome --values 5,10,20|min:max:passo [--node id] [--full]
datapipe watch    file.pipe.yaml --dir cartella [--pattern '*.log'] [--interval 10s] [--input-new]
datapipe schedule file.pipe.yaml --every hourly|daily|weekly|OnCalendar [--install]
datapipe history  file.pipe.yaml [--show id] [--verify id]
datapipe cache    [--clear] [--prune]
datapipe manual
```

`run` esce con un codice diverso da zero se un nodo fallisce. Notifiche: `--mail-to a@b,c@d`, `--mail-on error`, `--smtp host:porta --smtp-user utente` (password in `DATAPIPE_SMTP_PASSWORD`).

## Scorciatoie da tastiera

| Tasti | Azione |
| --- | --- |
| Ctrl+S / Ctrl+O | Salva / Apri |
| Ctrl+Z, Ctrl+Maiusc+Z o Ctrl+Y | Annulla, Ripeti |
| Ctrl+C, Ctrl+V, Ctrl+D | Copia, incolla, duplica i nodi |
| Ctrl+A | Seleziona tutti i nodi |
| Maiusc+clic, Maiusc+trascinamento | Aggiunge alla selezione, seleziona un'area |
| Canc | Elimina il nodo o l'arco selezionato |
| Ctrl+F | Cerca un nodo |
| Ctrl+R / Ctrl+. | Run completo / Stop |
| F1 | Questo manuale |

Su macOS si usa Cmd al posto di Ctrl.

## Lingua

L'interfaccia segue la lingua del sistema: italiano su un sistema italiano, inglese altrimenti. Per sceglierla: impostazioni della pipeline → **Lingua** (applicata al prossimo avvio), oppure la variabile `DATAPIPE_LANG=it` o `DATAPIPE_LANG=en`. L'editor nel browser segue la lingua del browser.

## Problemi frequenti

- **"programma non trovato"**: il programma non è nel PATH. Indica il percorso completo, o verifica con **Controlla**.
- **Un nodo è "parziale"**: richiede l'input completo e l'anteprima lavora su un campione. Il run completo dà il risultato reale.
- **grep fallisce quando non trova niente**: aggiungi 1 ai codici accettati (`0, 1`).
- **Dopo l'apertura di un file non gira niente**: la pipeline non è ancora autorizzata; attiva **Live**.
- **Un nodo SSH fallisce con codice 255**: la connessione non è riuscita. Prova `ssh -o BatchMode=yes host true` in un terminale; serve l'autenticazione a chiave.
- **L'output è tagliato**: nell'anteprima degli output grandi si conserva solo la parte iniziale; il run completo conserva tutto.
- **Linux, la finestra non si apre**: mancano le librerie OpenGL, X11 o Wayland; vedi le note Linux nel README.
