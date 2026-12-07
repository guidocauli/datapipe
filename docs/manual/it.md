# Manuale d'uso di PipeNode Studio

## Introduzione

PipeNode Studio costruisce **pipeline**: catene di programmi che si passano testo o file, disegnate come nodi collegati da archi. Ogni nodo è un programma installato nel sistema (grep, sed, awk, jq, python, Rscript, samtools…), uno script scritto nel nodo, oppure un costrutto: condizione, unione, ciclo "per ogni", sotto-pipeline.

Mentre modifichi, PipeNode Studio esegue la pipeline su un **campione** dell'input e mostra l'output di ogni nodo. Quando il risultato è quello giusto, il **run completo** elabora l'input intero e scrive i file.

Una pipeline si salva come file `.pipe.yaml` leggibile, che si può versionare con git, eseguire da riga di comando, pianificare, oppure esportare come script bash o come passi per make, Snakemake e HTCondor DAGMan.

### Concetti

- **Nodo**: un passo della pipeline (un programma, uno script, un costrutto). Ha un identificatore (`id`), un'etichetta e una posizione nel canvas.
- **Porta**: un punto di ingresso (a sinistra) o di uscita (a destra) di un nodo. Un nodo Comando ha l'ingresso `in` e le uscite `out` (stdout) ed `err` (stderr).
- **Arco**: collega una porta di uscita a una porta di ingresso; i dati scorrono lungo l'arco. Un'uscita può alimentare più ingressi, mentre un ingresso riceve un solo arco.
- **Campione**: la parte iniziale dell'input usata dall'anteprima live.
- **Run completo**: l'esecuzione sull'input intero, che scrive i file dei nodi Output e registra il run nello storico.
- **Ramo**: la parte di pipeline a valle di un'uscita *vero* o *falso* di una Condizione; un ramo non attivo viene saltato.
- **Variabile**: un valore con nome (`{var:nome}`) usato negli argomenti, modificabile dal pannello, da `--set` e dagli sweep.

La pipeline è un grafo aciclico: i nodi girano nell'ordine delle dipendenze, quelli indipendenti in parallelo.

## Installazione

- **Debian e Ubuntu**: `sudo apt install ./pipenode_<versione>_amd64.deb`.
- **RHEL, AlmaLinux, Fedora**: `sudo dnf install ./pipenode-<versione>.x86_64.rpm`.
- **Arch Linux**: `sudo pacman -U pipenode-<versione>-x86_64.pkg.tar.zst`.
- **Altre distribuzioni Linux**: estrai `pipenode-linux.tar.gz` e lancia `./install.sh` (per il tuo utente) o `sudo ./install.sh --system` (per tutti). `./install.sh --uninstall` lo rimuove.
- **Windows**: esegui `pipenode-windows-setup.exe`. Puoi scegliere il collegamento sul desktop, la voce nel PATH per la riga di comando e "Apri con" per i file `.yaml`. PipeNode Studio si disinstalla da Impostazioni → App.
- **macOS**: esegui `pipenode-macos.pkg`, che installa l'app in Applicazioni ed esempi e manuali in `Library/PipeNodeStudio`, oppure apri `pipenode-macos.dmg` e trascina PipeNode Studio in Applicazioni. La prima volta usa clic destro → Apri, perché l'app non è notarizzata.

Da terminale il comando è `pipenode`; su Linux c'è anche la scorciatoia `pns`.

Fino alla versione 2026.12.5 il programma si chiamava **DataPipe**. I nuovi pacchetti sostituiscono quello vecchio, e tutto ciò che DataPipe ha scritto continua a valere: i file con `datapipe:` (salvati di nuovo diventano `pipenode:`), lo storico in `.datapipe/runs`, le variabili `DATAPIPE_*`, i moduli, i modelli, gli ambienti conda, i segreti nel portachiavi e le impostazioni dell'interfaccia.

Dopo l'installazione PipeNode Studio è nel menu delle applicazioni, con la sua icona. Su Linux anche il binario del pacchetto portabile, avviato senza installarlo, registra al primo avvio la voce del menu e l'icona per l'utente (in `~/.local/share`); la voce segue il programma se viene spostato e lascia il posto a quella del pacchetto se lo si installa. `PNS_NO_DESKTOP_ENTRY=1` disattiva la registrazione. Su Linux i file `.pipe.yaml` si aprono in PipeNode Studio con un doppio clic. I programmi usati dai nodi (grep, python…) sono quelli installati nel sistema: PipeNode Studio non li include.

### Librerie di sistema su Linux

I pacchetti `.deb`, `.rpm` e Arch installano da soli le dipendenze. Per il pacchetto portabile servono le librerie grafiche (OpenGL, X11 o Wayland), normalmente già presenti su un desktop:

- **Debian / Ubuntu**: `sudo apt install libgl1 libxcursor1 libxrandr2 libxinerama1 libxi6 libxxf86vm1 libwayland-client0 libxkbcommon0`
- **RedHat / Fedora / AlmaLinux**: `sudo dnf install mesa-libGL libXcursor libXrandr libXinerama libXi libXxf86vm libwayland-client libxkbcommon`
- **Arch**: `sudo pacman -S mesa libxcursor libxrandr libxinerama libxi libxxf86vm wayland libxkbcommon`

Facoltativi: `bubblewrap` (sandbox dell'anteprima), `podman` o `docker` (nodi in container), `openssh` (nodi remoti), un provider Secret Service come gnome-keyring o KeePassXC (variabili segrete), `gawk` (porte logiche nell'export bash). La sola riga di comando (`run`, `check`, `export`…) non richiede librerie grafiche.

Per compilare PipeNode Studio dai sorgenti servono Go, gcc e le librerie di sviluppo elencate nelle note Linux del README.

## Primi passi

Il modo più rapido per imparare è il **tutorial interattivo**: PipeNode Studio lo propone al primo avvio, e si apre poi dal manuale (pulsante **Tutorial interattivo**), con Maiusc+F1 o, nell'editor nel browser, con il pulsante a forma di tocco. In una pipeline nuova guida a costruire, provare, eseguire e salvare una piccola pipeline; ogni passo si completa da solo quando fai quello che chiede, e la zona dell'interfaccia da usare ha una cornice ambra.

1. Apri un esempio: **File → Apri esempio…** (Ctrl+Maiusc+E) e scegli *Tentativi di accesso falliti*. PipeNode Studio lo copia nella tua cartella degli esempi (`~/PipeNodeStudio/examples`) e lo apre da lì, già autorizzato: puoi eseguirlo, modificarlo e salvarlo.
2. Una pipeline aperta con **File → Apri…** invece mostra prima i programmi che lancia e chiede se fidarsi: **Autorizza ed esegui** la esegue.
3. Fai clic su un nodo: l'**Anteprima** in basso ne mostra l'output, l'**ispettore** a destra le impostazioni.
4. Cambia qualcosa, per esempio la variabile `soglia` a sinistra: le anteprime si aggiornano da sole (la casella **Live** nella barra degli strumenti deve essere attiva).
5. Quando il risultato è quello giusto, **▶ Run completo** elabora l'input intero e scrive i file dei nodi Output.
6. **Salva** scrive il file `.pipe.yaml`.

Per costruire una pipeline nuova: **Nuova**, poi aggiungi i nodi dalla palette **Nodi** a sinistra e collegali trascinando da una porta di uscita (lato destro di un nodo) a una porta di ingresso (lato sinistro di un altro nodo).

Per cominciare in fretta: **Importa** trasforma un comando di shell con pipe, come `cat auth.log | grep -i failed | sort | uniq -c`, in una catena di nodi.

Le modifiche non salvate si copiano da sole ogni 20 secondi (nell'editor nel browser ogni 5 secondi, nella memoria del browser). Se PipeNode Studio si chiude senza salvare, per un crash o uno spegnimento, al prossimo avvio la finestra **Recupero** elenca le pipeline da riaprire, con la data della copia; **Recupera e confronta** la riapre e la mette a confronto con il file su disco, utile se il file è stato modificato dopo. Una pipeline recuperata va autorizzata di nuovo prima di eseguirla.

## La finestra

- **Barra dei menu**: tutte le funzioni, raggruppate, con icone e scorciatoie da tastiera.
  - **File**: Nuova pipeline (Ctrl+N), Apri… (Ctrl+O), Apri esempio… (Ctrl+Maiusc+E), Salva (Ctrl+S), Salva con nome… (Ctrl+Maiusc+S), Importa comando di shell…, Export… (Ctrl+E), Esci (Ctrl+Q).
  - **Modifica**: Annulla (Ctrl+Z), Ripeti (Ctrl+Y), Copia, Incolla, Duplica (Ctrl+D), Elimina, Seleziona tutto (Ctrl+A), Trova nodo… (Ctrl+F). Con il cursore in un campo di testo, copia, incolla, annulla e seleziona tutto agiscono sul testo.
  - **Visualizza**: zoom avanti e indietro, Adatta alla finestra.
  - **Pipeline**: Aggiungi nodo (sottomenu con tutti i tipi), Aggiungi variabile, Controlla, Vai all'errore, Impostazioni della pipeline.
  - **Esegui**: Anteprima live, Run completo (Ctrl+R), Riprendi run, Stop (Ctrl+.), Profilo del run…, Storico dei run…, Pianifica….
  - **Versioni**: Confronta versioni…, Cronologia git…, Pubblica come modulo…, Server Galaxy….
  - **Aiuto**: Manuale d'uso (F1), Tutorial (Maiusc+F1), Esempi…, Sito web, Codice sorgente, Informazioni sul programma.

  Le voci che non si possono usare in quel momento (Annulla senza modifiche, Copia senza nodi selezionati, Stop senza run in corso) sono disattivate.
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

### Wizard

Con un clic su un tipo della palette si apre un breve wizard: pochi passi con le scelte principali del nodo (per l'Input la sorgente, per la Condizione il test, per la Porta logica l'operazione e la chiave…), un riepilogo e **Crea**. **Senza wizard** aggiunge il nodo direttamente; togliendo la spunta **Usa il wizard** (o nelle impostazioni della pipeline, **Wizard per i nuovi nodi**) la palette aggiunge sempre i nodi senza wizard.

### Sorgenti dell'Input


- **File**: un file; i percorsi relativi partono dalla cartella della pipeline.
- **Testo incollato**: testo scritto nel nodo.
- **Output di un comando**: un programma con le sue opzioni (`journalctl -u nginx --since today`, `df -h`, `curl -s URL`…); il suo stdout è l'input. Valgono i codici accettati, come per il nodo Comando.
- **Stream (device)**: un device a caratteri (porta seriale `/dev/ttyUSB0`, `/dev/urandom`…) o una FIFO.

Per comandi e stream, **Righe max**, **Byte max** e **Secondi max** fermano la lettura al primo limite raggiunto: la fine per un limite è normale, non un errore, quindi si possono leggere anche comandi senza fine come `tail -f`. Un device a caratteri non finisce mai: nel run completo serve almeno un limite. Nell'anteprima valgono anche i limiti del campione e il timeout dell'anteprima, e il risultato è marcato come campione. Uno stream non va mai in cache. Nel wizard, **Prova** legge subito un breve campione. Per configurare una porta seriale prima di leggerla si usa un comando: `sh -c 'stty -F /dev/ttyUSB0 115200 raw; cat /dev/ttyUSB0'` con un limite.

### Porte

I dati entrano da sinistra (`in`, `in2`…) ed escono da destra. I nodi Comando e Script hanno due uscite: `stdout` e `stderr`. La Condizione ha `vero` e `falso`.

### Nodo Comando

Il programma si cerca nel PATH o si indica con il percorso; il campo suggerisce i programmi installati. Gli argomenti si scrivono come in bash, virgolette comprese, ma senza shell: per pipe, redirezioni e glob serve un nodo Script. Altre impostazioni:

- **Ingresso**: `stdin` (i dati arrivano sullo standard input), `file {in}` (i dati vanno in un file il cui percorso sostituisce `{in}` negli argomenti) oppure nessuno.
- **Uscita**: `stdout`, oppure `file {out}` quando il programma scrive in un file indicato negli argomenti.
- **Codici accettati**: gli exit code che valgono come successo (per `grep` 1 vuol dire "nessuna corrispondenza": usa `0, 1`).
- **Ingressi**: quante porte di ingresso ha il nodo (per programmi come `diff` o `join`).
- **Timeout**: secondi dopo i quali l'anteprima ferma il programma.

### Flag dei nodi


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

Con **⚙** una variabile diventa un **parametro tipizzato**: tipo (*stringa*, *intero*, *numero*, *booleano*, *scelta*, *file*, *cartella*), scelte ammesse, descrizione e obbligatorietà. Il pannello mostra il controllo adatto (casella per i booleani, elenco per le scelte) e segnala subito un valore non valido; `--set`, i nodi Sotto-pipeline e il run completo rifiutano i valori del tipo sbagliato, e `pipenode check` segnala anche i file e le cartelle che non esistono.

## Anteprima live e run completo

L'**anteprima live** gira a ogni modifica, se **Live** è attivo:

- l'input è un campione: le prime 1000 righe o 1 MB, regolabili nelle impostazioni della pipeline;
- si rieseguono solo i nodi la cui configurazione o il cui input è cambiato; gli altri escono dalla cache;
- i nodi con effetti collaterali non girano (stato *in attesa*) e i nodi Output non scrivono niente;
- ogni nodo ha un timeout (10 s per default).

Il **run completo** (▶ Run completo, Ctrl+R) elabora l'input intero, esegue i nodi con effetti collaterali e scrive i file degli Output. **Stop** (Ctrl+.) lo interrompe. Se un nodo fallisce, **Vai all'errore** lo seleziona.

Quando un nodo fallisce, l'anteprima spiega la **causa probabile** in un riquadro sopra l'output e, quando c'è, propone la **correzione** con un pulsante: per esempio grep che esce con 1 perché non trova righe (accetta il codice 1), un timeout o un limite di memoria troppo bassi, uno script con gli a capo di Windows. Riconosce anche programmi, moduli Python e pacchetti R mancanti, file inesistenti, permessi, errori di sintassi di awk, JSON non valido per jq, problemi di SSH, immagini dei container e ambienti conda. Le stesse spiegazioni compaiono nell'editor nel browser e, precedute da →, nell'output di `pipenode run`.

**Esegui fino a qui**, nell'ispettore di ogni nodo tranne Output, fa il run completo solo di quel nodo e dei nodi da cui dipende: il resto della pipeline non gira e conserva i risultati che aveva. Non viene registrato nello storico. Dalla riga di comando: `pipenode run file.pipe.yaml --until id`, che scrive su stdout i dati del nodo.

Lo **stato dei nodi** compare nella loro intestazione: *ok*, *errore*, *saltato* (il suo ramo non è attivo), *bloccato* (è fallito un nodo a monte), *in attesa* (effetti collaterali, solo nel run completo), *cache*, *parziale*, *congelato*.

### Schede dell'anteprima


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

Un nodo **Sotto-pipeline** esegue un altro file `.pipe.yaml` o un modulo della libreria (capitolo *Moduli, versioni e collaborazione*): i dati vanno al suo primo nodo Input e l'output è quello che arriva ai suoi nodi Output o, se non ne ha, quello dei suoi nodi finali (o del nodo indicato in *Nodo di uscita*). Se la sotto-pipeline dichiara variabili, l'ispettore mostra un campo per ognuna, con il default come suggerimento; altrimenti le variabili si passano una per riga come `nome=valore`. **Apri** apre la sotto-pipeline per modificarla.

## Core multipli

PipeNode Studio esegue insieme i nodi indipendenti e distribuisce i core della macchina:

- **Core del programma**: quanti core usa un programma da solo (`sort --parallel`, `samtools -@`). Lo scheduler li riserva, e il valore è disponibile come `{cpus}` e nella variabile `PNS_CPUS`.
- **Dividi l'input**: un filtro riga per riga (grep, sed, awk, `jq -c`) può dividere l'input ai confini di riga e far girare le parti in parallelo; i risultati si riuniscono in ordine. Sotto i 256 KB l'input non si divide.
- **Ricomposizione**: per i nodi che richiedono l'input completo, un comando ricompone le parti: `sort -m {parts}` per `sort`, `awk '{s+=$1} END {print s}'` per `wc -l`.
- **Core massimi** (impostazioni della pipeline) limita i core usati dalla pipeline; da riga di comando `--jobs N`.

Quando i core non bastano, parte prima il nodo con più lavoro a valle.

## Run lunghi: ripresa, profilo e memoria

### Riprendere un run interrotto

Nel run completo il risultato di ogni nodo riuscito si salva in un *checkpoint* (nella cache utente, `~/.cache/pipenode/checkpoints`). Se il run si ferma per un errore, un annullamento o la macchina spenta, **Riprendi run** (accanto a **Esegui**, visibile solo quando c'è qualcosa da riprendere) riparte da dove si era fermato: i nodi già completati non si rieseguono, neppure quelli con effetti collaterali.

Un nodo si riprende solo se configurazione, variabili usate e nodi a monte sono gli stessi e se anche tutti i nodi a monte sono stati ripresi; per gli Input da file e per i file citati negli argomenti contano dimensione e data. Gli Input da comando o da stream ripresi non si rileggono: si usano i dati catturati allora. Basta quindi correggere il nodo che ha fallito (o i dati) e riprendere: si riesegue solo ciò che dipende dalla modifica. Quando un run completo finisce senza errori il checkpoint si cancella.

- La ripresa vale per le pipeline salvate su file; i nodi con variabili segrete non si salvano su disco e si rieseguono.
- Nelle impostazioni della pipeline, **Salva i risultati per la ripresa** disattiva il checkpoint (`no_checkpoint: true`): utile quando gli output sono enormi e lo spazio su disco conta.
- Da riga di comando: `pipenode run file --resume`; `pipenode checkpoint file` mostra cosa è salvato, `--clear` lo cancella.

### Profilo del run

**Profilo** (barra degli strumenti) mostra l'ultimo run come diagramma di Gantt: per ogni nodo inizio e durata, tempo di CPU, picco di memoria (RSS) e core concessi. In cima ci sono la durata totale, la CPU complessiva e i core occupati in media: un valore vicino a 1 su una macchina con molti core dice che la pipeline è in gran parte sequenziale. Le barre chiare sono nodi presi dalla cache o ripresi. Un clic sul nome seleziona il nodo.

- Il profilo si registra anche nello storico: **Profilo** nella finestra dello storico, `pipenode history file --show id`.
- `pipenode run file --profile` stampa la tabella con la sequenza temporale in testo.
- CPU e memoria sono quelle dei processi avviati dal nodo (sommate per CPU, il massimo per la memoria); per i nodi remoti o in container si riferiscono al client locale. Su Linux la memoria si legge durante il run completo; su macOS e Windows è quella riportata dal sistema alla fine del processo.

### Limite di memoria

**Limite di memoria (MB)**, nei nodi Comando, Script e Per ogni, ferma il nodo con l'errore *superato il limite di memoria* quando i suoi processi (con i loro figli) superano la soglia, prima che rallentino o blocchino la macchina. Su Linux e macOS PipeNode Studio controlla la memoria del gruppo di processi del nodo; su Windows il limite è quello del job object (le allocazioni oltre la soglia falliscono).

Il limite passa anche agli export: `resources: mem_mb` in Snakemake e `request_memory` in HTCondor DAGMan, insieme ai core del programma (`threads`, `request_cpus`).

## Nodi remoti e container

Nel campo **Esecuzione** di un nodo Comando o Script:

- **su un host remoto (SSH)**: il nodo gira sull'host indicato (`utente@server` o un alias di `~/.ssh/config`), in BatchMode, quindi serve l'autenticazione a chiave. Stdin e stdout passano sulla connessione. Se il comando usa `{in}`, `{out}` o `{tmp}`, i file vengono copiati in una cartella temporanea sull'host e ritorno, in un archivio tar sulla stessa connessione: sull'host bastano `sh` e `tar`. Le variabili d'ambiente del nodo valgono sull'host.
- **in un container**: il nodo gira con `podman` o `docker run --rm -i`. La cartella della pipeline è montata in sola lettura su `/work`, i file del nodo su `/pd`. La rete è spenta salvo **Rete abilitata**.

Il risultato di un nodo remoto dipende dallo stato dell'host: valuta il flag *Non deterministico*, oppure **Congela output** per non eseguirlo a ogni modifica.

## Esecuzione su cluster e cache condivisa

### Slurm e HTCondor

Nelle impostazioni della pipeline, **Gestore di code** sceglie Slurm o HTCondor. Nel run completo i nodi Comando, Script e Per ogni diventano job del gestore; Input, Condizione, Unione, Porta logica e Output girano sulla macchina di PipeNode Studio, come l'intera anteprima live. Ogni elemento di un *Per ogni* e ogni parte di un input diviso è un job a sé, quindi il lavoro si distribuisce sui nodi di calcolo.

Per ogni job PipeNode Studio scrive dati in ingresso e script nella **cartella dei job** (default `{dir}/.pipenode/cluster`), lo sottomette (`sbatch` o `condor_submit`), ne segue lo stato e alla fine legge output, errori e codice di uscita; la cartella del job si cancella. Nel canvas il nodo mostra **in coda** finché il job aspetta e *in corso* quando gira; nell'anteprima compare il numero del job (*slurm 4242*). Annullare il run cancella i job (`scancel`, `condor_rm`).

- **Core del programma** e **Limite di memoria** del nodo diventano `--cpus-per-task` e `--mem` (Slurm) o `request_cpus` e `request_memory` (HTCondor); il timeout del nodo diventa `--time`.
- **Opzioni del gestore**: una per riga, opzioni di `sbatch` (`--partition=short`, `--account=progetto`, `--qos=…`) o righe aggiunte al file di submit di HTCondor (`requirements = …`, `+AccountingGroup = "gruppo"`).
- **Mai sul cluster** (nel nodo) lascia un nodo su questa macchina: programmi leggeri, licenze o risorse presenti solo qui.
- Da riga di comando `pipenode run file --cluster slurm|htcondor|none` cambia il gestore per quel run.

Requisiti: i comandi del gestore sulla macchina di PipeNode Studio (`sbatch`, `squeue`, `scancel`, e `sacct` per il profilo; oppure `condor_submit`, `condor_q`, `condor_rm`, `condor_history`), la cartella della pipeline e quella dei job su un filesystem visibile dai nodi di calcolo, e gli stessi programmi e interpreti agli stessi percorsi (o un ambiente conda condiviso, vedi *Bioinformatica*). `pipenode check` verifica comandi e cartella. Il profilo del run riporta CPU e memoria dei job quando il gestore le registra (`sacct`, `condor_history`).

Se un job finisce senza codice di uscita (ucciso per tempo o memoria, nodo guasto) il nodo va in errore con lo stato finale del job; un job sospeso in HTCondor (*held*) ferma il nodo con il motivo. Con la ripresa (*Run lunghi*) si riprende senza risottomettere i job già riusciti.

### Cache condivisa

La cache dei risultati su disco è personale (`~/.cache/pipenode`). In un gruppo che lavora sugli stessi dati si può usare una **cache condivisa**: una cartella su un filesystem comune, indicata in **Cache condivisa** (impostazioni della pipeline) o con la variabile `PNS_SHARED_CACHE`. Le voci si scrivono con permessi di gruppo (cartelle 2775, file 664), così un risultato calcolato da un utente vale anche per gli altri: stesso nodo, stessi dati in ingresso e stesso programma (percorso, dimensione e data dell'eseguibile).

```bash
sudo mkdir /shared/pipenode-cache
sudo chgrp bioinfo /shared/pipenode-cache
sudo chmod 2775 /shared/pipenode-cache
```

La cache condivisa ha un tetto di 20 GB e una durata di 30 giorni. Chi può scrivere nella cartella può anche alterare i risultati degli altri: va condivisa solo tra utenti di cui ci si fida, come qualsiasi cartella di lavoro comune.

## Riproducibilità: ambienti, versioni e provenance

Una pipeline è riproducibile quando chi la riesegue, anche altrove e mesi dopo, usa gli stessi programmi nelle stesse versioni e può dimostrare da dove vengono i risultati. PipeNode Studio lo fa con tre strumenti: un ambiente conda per nodo con il suo lockfile, le immagini dei container fissate con il digest, e l'export di un run come RO-Crate o W3C PROV.

### Ambiente conda per nodo

Nei nodi Comando, Script e Per ogni, **Ambiente conda (.yml)** indica un file `environment.yml` (percorso relativo alla cartella della pipeline). Il nodo gira in un ambiente creato da quel file: programma e interprete si cercano lì dentro, quindi `seqkit`, `samtools` o un `python` con pandas non devono essere installati sul sistema.

- PipeNode Studio crea l'ambiente alla prima esecuzione con **micromamba**, **mamba** o **conda**, nell'ordine; `PNS_CONDA` sceglie l'eseguibile. Nel canvas il nodo mostra l'avanzamento della creazione, che può durare qualche minuto.
- Gli ambienti stanno in `~/.cache/pipenode/conda` (`PNS_CONDA_DIR` per un'altra cartella) e sono condivisi tra le pipeline che usano lo stesso file: nodi diversi con lo stesso `.yml` usano un solo ambiente.
- Un nodo con ambiente conda non può girare anche su un host SSH o in un container: per quei casi l'ambiente va preparato sull'host o nell'immagine.
- `pipenode check` segnala un file `.yml` mancante o l'assenza di micromamba, mamba e conda.

### Lockfile

Alla prima creazione PipeNode Studio scrive accanto al file `.yml` il **lockfile** della piattaforma, per esempio `environment.linux-64.lock` (o `osx-arm64`, `linux-aarch64`…): l'elenco esplicito dei pacchetti con versione, build e hash MD5. Da quel momento l'ambiente si ricrea sempre dal lockfile, su ogni macchina della stessa piattaforma, con le stesse versioni esatte, anche quando i canali pubblicano versioni nuove. Il lockfile va messo sotto controllo di versione insieme alla pipeline.

Il campo del nodo mostra se il lockfile c'è; **Aggiorna lockfile** ricrea l'ambiente dal `.yml` (le versioni più recenti compatibili) e riscrive il lockfile. Cambiare l'ambiente o il lockfile invalida cache e ripresa dei nodi che lo usano.

### Fissare le versioni

**Fissa le versioni** (impostazioni della pipeline, sezione *Riproducibilità*) o da riga di comando

```
pipenode lock analisi.pipe.yaml
```

rigenera i lockfile di tutti gli ambienti conda della pipeline e fissa le immagini dei container con il loro digest: `quay.io/biocontainers/samtools:1.21--h50ea8bc_0` diventa `quay.io/biocontainers/samtools:1.21--h50ea8bc_0@sha256:…`, così un tag spostato dal registro non cambia l'immagine usata. Per un singolo nodo c'è **Fissa immagine** accanto al campo dell'immagine. Il digest si legge con `podman` o `docker`, che scaricano l'immagine se manca.

### RO-Crate e W3C PROV

Dallo **Storico**, per il run selezionato:

- **RO-Crate** esporta il run come *Workflow Run Crate* (RO-Crate 1.1, profili Process/Workflow Run Crate 0.5): uno zip con la pipeline, gli output salvati e `ro-crate-metadata.json` in JSON-LD, con un'azione per nodo (comando, programma e versione, inizio e fine, ingressi e uscite con hash SHA-256). È il formato accettato da WorkflowHub e leggibile da Zenodo e dagli strumenti `ro-crate-py`.
- **PROV** esporta la stessa provenance in **W3C PROV-JSON**: attività (i nodi), entità (i dati con il loro hash), agenti (utente e PipeNode Studio) e le relazioni *used*, *wasGeneratedBy*, *wasAssociatedWith*.

Da riga di comando: `pipenode history file --crate id [-o run.zip]` (con `-o cartella/` scrive la cartella invece dello zip) e `pipenode history file --prov id [-o prov.json]`.

## Moduli, versioni e collaborazione

Una pipeline ben fatta diventa un pezzo riusabile: un **modulo** con una versione, parametri tipizzati e una descrizione, che altre pipeline usano come sotto-pipeline. Le versioni si confrontano visivamente e si tengono in git.

### Parametri

I parametri di un modulo sono le sue variabili (capitolo *Segnaposto e variabili*). Una pipeline che dichiara almeno un parametro tipizzato, descritto o obbligatorio è trattata come modulo: un nodo che la usa può passare solo i parametri dichiarati, con valori del tipo giusto, e deve dare un valore a quelli obbligatori. Un percorso relativo passato a un parametro *file* o *cartella* vale rispetto alla pipeline che usa il modulo.

### Versione e pubblicazione

Nell'ispettore della pipeline, sezione **Modulo e versioni**, si indicano la **versione** (semver `major.minor.patch`: major per i cambiamenti incompatibili di parametri o uscite, minor per le aggiunte, patch per le correzioni) e la **descrizione**.

**Pubblica come modulo** copia la pipeline salvata nella libreria come nuova versione: `<libreria>/<nome>/<versione>/module.pipe.yaml`, insieme ai file locali che usa (ambienti conda con i lockfile, file di input, script citati come `{dir}/…`, sotto-pipeline). Una versione pubblicata non si modifica più: una correzione è una nuova versione, così chi usa la 1.2.0 ottiene sempre lo stesso risultato. Da riga di comando:

```
pipenode module publish qc.pipe.yaml                  # versione successiva (patch) o quella della pipeline
pipenode module publish qc.pipe.yaml --bump minor --lib /shared/pipenode-modules
pipenode module list
pipenode module show qc@^1
```

### La libreria

La libreria è l'insieme di queste cartelle, nell'ordine:

1. `modules/` accanto alla pipeline (moduli del progetto, nel suo repository);
2. le cartelle di `PNS_MODULES`, separate come nel PATH (una libreria di gruppo su un filesystem condiviso);
3. la libreria personale, `~/.config/pipenode/modules`.

In una cartella va bene anche un file `<nome>.pipe.yaml` con il campo `version`, scritto a mano. I moduli compaiono nel pannello **Modelli**, nella categoria *Moduli*: un clic aggiunge un nodo Sotto-pipeline con l'ultima versione.

### Usare un modulo

Nel campo **Pipeline** del nodo Sotto-pipeline (o del corpo di un *Per ogni*):

| Valore | Significato |
| --- | --- |
| `module:qc` | l'ultima versione del modulo `qc` |
| `module:qc@^1.2` | la più recente compatibile: 1.2.0 o successive, con major 1 |
| `module:qc@~1.2` | la più recente con lo stesso minor: 1.2.x |
| `module:qc@1.2.3` | solo quella versione |
| `module:qc@>=1.2, <2` | un intervallo |
| `analisi/qc.pipe.yaml@^1` | un file, che deve avere una versione compatibile |

Le pre-release (`2.0.0-rc1`) si usano solo se il vincolo le nomina. **Moduli…** sceglie modulo, versione e vincolo da un elenco con descrizione e parametri; sotto il campo compare la versione effettivamente usata. Cambiare versione di un modulo invalida cache e ripresa dei nodi che lo usano. Negli export (bash, make, Snakemake, DAGMan, Nextflow, CWL, Galaxy) il modulo diventa il file della versione scelta al momento dell'export. Anche `pipenode run module:qc@^1 -i dati.fastq` esegue direttamente un modulo.

### Confronto tra versioni

**Confronta…** mette a confronto la pipeline nell'editor, con le modifiche non salvate, con la versione salvata su disco, con l'ultimo commit o un altro commit git, o con un altro file. Il confronto elenca, campo per campo, i nodi aggiunti, tolti e modificati, gli archi, le variabili e le impostazioni; **Evidenzia nel canvas** contorna i nodi aggiunti (verde), modificati (ambra) e solo spostati (azzurro). L'evidenziazione sparisce alla prima modifica o con Esc.

Da riga di comando:

```
pipenode diff vecchia.pipe.yaml nuova.pipe.yaml
pipenode diff analisi.pipe.yaml                 # rispetto all'ultimo commit
pipenode diff analisi.pipe.yaml --rev v1.0      # rispetto a un tag o a un commit
```

`pipenode diff` esce con 1 se ci sono differenze. Per vedere il confronto per nodi anche in `git diff` e `git log -p`:

```
echo '*.pipe.yaml diff=pipenode' >> .gitattributes
git config diff.pipenode.command 'pipenode diff'
```

### Git

**Storia git** (sezione *Modulo e versioni*) elenca i commit che hanno toccato il file, con ramo e stato. Per un commit: **Confronta con l'editor** e **Ripristina nell'editor**, che apre quella versione senza salvarla (va salvata per ripristinarla, e va autorizzata di nuovo prima di eseguirla). **Commit** salva la pipeline e la registra con il messaggio indicato, insieme ai file `.yml` degli ambienti conda dei nodi e ai loro lockfile. Da riga di comando: `pipenode git log file` e `pipenode git commit file -m "messaggio"`. Serve il comando `git` di sistema; il repository va creato e collegato al remoto con git.

## Cache e output congelati

### Cache

I risultati restano in memoria durante la sessione. Quelli dei nodi locali che impiegano almeno un quarto di secondo restano anche su disco tra una sessione e l'altra (tetto di 2 GB, durata 7 giorni). Un risultato non vale più quando cambiano la configurazione, l'input, l'eseguibile del programma o un file citato negli argomenti. I nodi remoti o in container, quelli con variabili segrete e quelli non deterministici non vanno mai su disco. Nelle impostazioni della pipeline, **Cache su disco** la attiva o disattiva e **Svuota** la cancella.

### Congela output

Per un nodo lento o remoto, **Congela output** salva l'output attuale in `.pipenode/frozen/`: i nodi a valle lavorano su quei dati e il nodo non viene più eseguito, fino a **Scongela**. Non è disponibile per un nodo il cui output non è stato conservato (run in streaming).

## Export e pianificazione

**Export** produce:

- **Script bash**: uno script autonomo equivalente al run completo;
- **Makefile**, **Snakemake**, **HTCondor DAGMan** o **Nextflow**: una cartella con uno script per nodo in `steps/` e il file di orchestrazione. Condizioni e unioni funzionano tramite file di stato nella cartella di lavoro (`work/`, per Nextflow `work-pipenode/`). DAGMan richiede un filesystem condiviso. Nextflow (DSL2) ha un processo per nodo, `main.nf` e un `nextflow.config` con i profili `standard`, `slurm` e `htcondor` (`nextflow run main.nf -profile slurm`); core e memoria dei nodi diventano `cpus` e `memory` dei processi;
- **CWL v1.2**: `workflow.cwl` (un `CommandLineTool` per nodo, in forma *packed*), `inputs.yml` con file e variabili, e `README.txt` con le note sui nodi tradotti in modo approssimato. Si esegue con `cwltool workflow.cwl inputs.yml` o con Toil, Arvados e gli altri motori CWL. Le condizioni diventano passi con `when`, i *Per ogni* uno `scatter`, le sotto-pipeline un workflow annidato; l'ambiente conda del nodo diventa un `SoftwareRequirement` (`cwltool --beta-conda-dependencies`), il container un `DockerRequirement`, core e memoria un `ResourceRequirement`;
- **Workflow Galaxy**: vedere *Export verso Galaxy*.

Le variabili segrete non finiscono nei file esportati: lo script le chiede nell'ambiente. Nei nodi con ambiente conda gli script esportati usano la funzione `dp_env_run`, che crea l'ambiente dal lockfile (o dal `.yml`) con micromamba, mamba o conda dove lo script gira; il file `.yml` e il lockfile devono essere raggiungibili dagli stessi percorsi. Nell'editor nel browser i formati a cartella si scaricano come zip.

**Pianifica** genera un servizio e un timer systemd (ogni ora, ogni giorno, ogni settimana o un'espressione OnCalendar) e la riga crontab equivalente. **Installa** scrive le unità in `~/.config/systemd/user`. Si può aggiungere un indirizzo per le notifiche email, anche solo in caso di errori, e una cartella da osservare: la pipeline gira allora a ogni file nuovo.

## Export verso Galaxy

**Export → Workflow Galaxy (gxformat2)** traduce la pipeline in un workflow [Galaxy](https://galaxyproject.org) che usa i tool installati sul server. Il server predefinito è **usegalaxy.it**; **Server…** aggiunge server personalizzati (il Galaxy del proprio istituto, un'istanza locale) e conserva la chiave API di ciascuno nel portachiavi di sistema. PipeNode Studio legge l'elenco dei tool installati sul server scelto (in cache per un giorno; **Ricarica tool** lo rilegge) e usa solo i tool presenti.

Come si traducono i nodi:

| PipeNode Studio | Galaxy |
|---|---|
| Input | input del workflow (dataset); il testo incollato si salva in `data/` per caricarlo |
| Comando, Script | `grep`, `sed`, `awk`, `head`, `tail`, `tac` diventano i tool *Text processing*; `sort`, `uniq`, `wc`, `cut`, `tr` diventano programmi `awk`; gli script bash di una riga con pipe diventano una catena di passi |
| Condizione (righe, vuoto, regex) | un booleano calcolato dai dati che abilita i passi del ramo (`when`, Galaxy 23.0 o successivo) |
| Unione | *primo ramo attivo* → `pick_value`; *concatena* → `tp_cat` |
| Per ogni (file) | input collection di tipo list, passi mappati sulla collection, poi `tp_cat` |
| Sotto-pipeline | sottoworkflow |
| Output (o i nodi finali) | output del workflow |

Le variabili prendono il valore attuale; **le variabili segrete non vengono mai scritte** in un workflow. Non sono esportabili i nodi SSH e container, `{dir}` e `{tmp}`, la porta `.err` e le condizioni annidate. Il rapporto elenca, nodo per nodo, la traduzione e le eventuali approssimazioni (per esempio `sort` emulato con `gawk` nella locale C).

**Wrapper** (server personalizzati): un nodo senza un tool equivalente diventa un tool Galaxy scritto apposta (`tools/pipenode_….xml`, con lo script e i codici di uscita accettati), più `tools/pipenode_tool_conf.xml` da aggiungere a `tool_config_file` in `galaxy.yml`. Su un server che si amministra così ogni pipeline è esportabile, comprese le condizioni sul codice di uscita. Sui server pubblici come usegalaxy.it non si possono installare tool: lasciare l'opzione disattivata.

**Salva…** scrive una cartella con il workflow (`.gxwf.yml`), i dati da caricare, i wrapper e `REPORT.txt`. Il workflow si importa da *Workflows → Import* in Galaxy. **Invia a Galaxy** lo importa direttamente nel proprio account tramite l'API: la chiave è in *User → Preferences → Manage API Key*.

Dalla riga di comando:

```
pipenode export file.pipe.yaml --format galaxy [--galaxy-url URL] [--wrappers] [--offline] [--push] [-o cartella]
pipenode galaxy servers | add URL [nome] | remove URL | key URL | tools URL
```

`--offline` usa l'elenco dei tool di usegalaxy.it senza contattare il server; la chiave API si può dare anche in `PNS_GALAXY_KEY`.

## Storico e provenance

Ogni run completo viene registrato in `.pipenode/runs/<id>/`: la pipeline usata, host, utente, variabili (le segrete oscurate) e, per ogni nodo, stato, durata, comando, versione del programma, hash SHA-256 e output (fino a 16 MB).

**Storico** elenca i run. Per ogni run si vedono gli output salvati, **Verifica** ricontrolla gli hash, **Confronta** mette un output a confronto con l'anteprima attuale, **Ripristina** apre la pipeline di quel run, **Profilo** mostra tempi e risorse dei nodi, **RO-Crate** e **PROV** esportano il run (vedi *Riproducibilità*). La registrazione si disattiva nelle impostazioni della pipeline.

## Variabili segrete e sicurezza

### Autorizzare una pipeline

Una pipeline è codice eseguibile. Quando apri un file, PipeNode Studio elenca i programmi che lancia e non esegue niente finché non lo autorizzi.

### Variabili segrete

Attiva **segreta** su una variabile: il valore viene salvato nel portachiavi di sistema (Secret Service su Linux, Keychain su macOS, Credential Manager su Windows), mai nel file `.pipe.yaml`, e viene oscurato nelle anteprime e nello storico. Si può anche fornire come `PNS_SECRET_<NOME>`.

### Sandbox

Su Linux, con bubblewrap installato, l'impostazione **Sandbox** esegue i comandi dell'anteprima con il filesystem in sola lettura, una `/tmp` privata e senza rete; a scelta anche nel run completo.

## Editor nel browser

`pipenode serve file.pipe.yaml` apre l'editor nel browser, in ascolto solo su 127.0.0.1 con un token casuale. Si può usare su un server remoto con un tunnel SSH (`ssh -L 8080:127.0.0.1:8080 server`, poi `pipenode serve --port 8080` sul server). L'editor nel browser copre modifica, anteprima live, run completo, controllo, export bash ed export Galaxy; storico, sweep, pianificazione e impostazioni della cache sono nell'interfaccia nativa e nella riga di comando.

## Riga di comando

```
pipenode run      file.pipe.yaml [-i input] [--set var=valore]... [--sample] [--stream] [--jobs N] [--cache] [--until id]
                  [--resume] [--no-checkpoint] [--profile] [--cluster slurm|htcondor|none] [-q]
pipenode check    file.pipe.yaml
pipenode export   file.pipe.yaml [--format bash|makefile|snakemake|dagman|nextflow|cwl|galaxy] [-o destinazione]
pipenode galaxy   servers | add URL [nome] | remove URL | key URL | tools URL
pipenode import   'cmd | cmd ...' [-o nuova.pipe.yaml]
pipenode sweep    file.pipe.yaml --var nome --values 5,10,20|min:max:passo [--node id] [--full]
pipenode watch    file.pipe.yaml --dir cartella [--pattern '*.log'] [--interval 10s] [--input-new]
pipenode schedule file.pipe.yaml --every hourly|daily|weekly|OnCalendar [--install]
pipenode history  file.pipe.yaml [--show id] [--verify id] [--crate id [-o run.zip]] [--prov id [-o prov.json]]
pipenode cache    [--clear] [--prune]
pipenode checkpoint file.pipe.yaml [--clear]
pipenode lock     file.pipe.yaml
pipenode diff     a.pipe.yaml b.pipe.yaml | file.pipe.yaml [--rev revisione] [--moved]
pipenode module   list | show nome[@vincolo] | publish file.pipe.yaml [--name n] [--version v | --bump patch|minor|major] [--lib cartella]
pipenode git      log file.pipe.yaml [-n N] | commit file.pipe.yaml -m messaggio
pipenode manual
```

`run` esce con un codice diverso da zero se un nodo fallisce. Notifiche: `--mail-to a@b,c@d`, `--mail-on error`, `--smtp host:porta --smtp-user utente` (password in `PNS_SMTP_PASSWORD`).

I comandi principali, uno per uno:

### run

Esegue la pipeline senza interfaccia e scrive su stdout i dati dei nodi finali (o del nodo di `--until`), su stderr l'esito di ogni nodo.

- `-i file`: usa questo file come sorgente del primo nodo Input.
- `--set nome=valore`: cambia una variabile (si può ripetere).
- `--sample`: esegue come l'anteprima (campione, senza effetti collaterali, senza scrivere Output).
- `--stream`: le catene lineari di comandi girano come una pipe di sistema, senza conservare gli output intermedi.
- `--jobs N`: core usabili. `--cache`: usa la cache su disco. `-q`: niente esito per nodo.
- `--until id`: solo il nodo indicato e quelli da cui dipende; il run non va nello storico.
- `--resume`: riprende il run completo interrotto (vedi *Run lunghi*); `--no-checkpoint` non salva i risultati per la ripresa.
- `--cluster slurm|htcondor|none`: gestore di code per questo run (vedi *Esecuzione su cluster*).
- `--profile`: alla fine stampa il profilo del run (tempi, CPU, memoria, core e sequenza temporale).

```
pipenode run examples/it/accessi-falliti.pipe.yaml --set soglia=5
pipenode run analisi.pipe.yaml -i nuovi-dati.csv --jobs 8 -q > risultato.txt
```

### check

Controlla, senza eseguire niente, che programmi, interpreti, file di input e cartelle esistano, e segnala i problemi di validazione (porte non collegate, cicli, campi mancanti), i parametri con un valore non valido e i campi del file che PipeNode Studio non conosce. Se trova problemi esce con un codice diverso da zero.

### export

Genera uno script bash (`--format bash`, il default), una cartella di passi per make, Snakemake, HTCondor DAGMan o Nextflow, un workflow CWL (`--format cwl`), oppure un workflow Galaxy. `-o` indica il file o la cartella di destinazione.

### import

Trasforma un comando di shell con pipe in una pipeline: `pipenode import 'zcat access.log.gz | grep -v bot | awk "{print \$1}" | sort | uniq -c' -o ip.pipe.yaml`.

### sweep

Esegue la pipeline per più valori di una variabile e mostra uno accanto all'altro gli output di un nodo (`--node id`). `--values` accetta un elenco (`5,10,20`) o un intervallo `min:max:passo`; `--full` usa l'input intero invece del campione.

### watch e schedule

`watch` osserva una cartella ed esegue la pipeline quando compare o cambia un file che corrisponde a `--pattern`; con `--input-new` il file nuovo diventa l'input. `schedule` genera un servizio e un timer systemd e la riga crontab; con `--install` installa le unità per l'utente.

### diff, module, git

`diff` confronta due pipeline per nodi, archi, variabili e impostazioni, oppure un file con una sua revisione git (default l'ultimo commit); con `--moved` mostra anche i nodi solo spostati. `module` elenca, descrive e pubblica i moduli della libreria. `git log` elenca i commit del file, `git commit` lo registra con i file degli ambienti conda. Vedi *Moduli, versioni e collaborazione*.

### history, cache, lock, manual

`history` elenca i run registrati, `--show id` ne mostra i dettagli con il profilo, `--verify id` ricontrolla gli hash degli output, `--crate id` e `--prov id` esportano il run come RO-Crate o W3C PROV-JSON. `lock` rigenera i lockfile degli ambienti conda e fissa le immagini dei container con il digest. `cache --prune` toglie le voci scadute e `cache --clear` svuota la cache su disco. `manual` stampa questo manuale (`--lang it|en`).

## Formato del file .pipe.yaml

Una pipeline è un file YAML. PipeNode Studio lo legge e lo riscrive mantenendo l'ordine dei campi; i campi vuoti o con il valore predefinito si omettono.

### Struttura

```
pipenode: 1              # versione del formato
name: "Rapporto"         # nome mostrato nella finestra
version: 1.2.0           # facoltativo: versione della pipeline come modulo
description: "…"         # facoltativo: a che cosa serve
settings:                # facoltativo
  sample_lines: 1000
vars:                    # facoltativo
  - name: soglia
    value: "10"
    min: 1
    max: 100
    step: 1
nodes:
  - id: log
    type: input
    label: "access.log"
    pos: [40, 120]
    path: "access.log"
  - id: err
    type: command
    pos: [320, 120]
    program: grep
    args: ["-c", " 5[0-9][0-9] "]
    ok_codes: [0, 1]
edges:
  - [log.out, err.in]
```

### Versioni del formato

`pipenode:` è la versione del formato. PipeNode Studio salva ogni file con la versione più bassa che ne descrive il contenuto: una pipeline che non usa le funzioni del formato 2 (parametri tipizzati, moduli e versioni, ambienti conda, limite di memoria, cluster) resta al formato 1 e si apre anche con PipeNode Studio 2026.12.4 e precedenti; una che le usa dichiara il formato 2, e una versione più vecchia la rifiuta con un messaggio invece di ignorare quei campi. I file di un formato precedente si aggiornano da soli all'apertura.

`pipenode check` (e **Verifica** nell'interfaccia) segnala i campi che PipeNode Studio non conosce, con il numero di riga: di solito sono errori di battitura (`condaa`, `tipe`), che altrimenti verrebbero ignorati e persi al primo salvataggio.

### Impostazioni (settings)

| Campo | Significato |
| --- | --- |
| `sample_lines`, `sample_kb` | dimensione del campione dell'anteprima (default 1000 righe, 1024 KB) |
| `preview_timeout` | secondi massimi di un nodo nell'anteprima (default 10) |
| `sandbox` | `preview` (solo anteprima) o `always` (anche run completo); richiede bubblewrap |
| `max_cpus` | core usabili dalla pipeline (0 = tutti) |
| `stream` | run completo in streaming per le catene lineari |
| `no_history` | non registrare i run completi nello storico |
| `no_checkpoint` | non salvare i risultati dei nodi per la ripresa |
| `cluster` | `slurm` o `htcondor`: i nodi pesanti del run completo diventano job |
| `cluster_args` | opzioni di `sbatch` o righe del file di submit di HTCondor |
| `cluster_dir` | cartella dei job, condivisa con i nodi di calcolo |

### Variabili (vars)

Ogni variabile ha `name` e `value` (sempre una stringa). `min`, `max` e `step` la rendono numerica, con un cursore nel pannello. `secret: true` la rende segreta: il valore non si scrive nel file ma nel portachiavi. `type` ne fissa il tipo (`string`, `int`, `float`, `bool`, `choice`, `file`, `dir`), `choices` elenca i valori di una `choice`, `desc` la descrive e `required: true` la rende obbligatoria:

```
vars:
  - name: min_len
    type: int
    value: "50"
    min: 20
    max: 150
    desc: lunghezza minima delle letture
  - name: genoma
    type: file
    required: true
```

### Campi comuni dei nodi

| Campo | Significato |
| --- | --- |
| `id` | identificatore unico, usato negli archi e da `--until` |
| `type` | `input`, `command`, `script`, `condition`, `merge`, `logic`, `foreach`, `subpipeline`, `output` |
| `label` | etichetta mostrata nel canvas |
| `pos` | posizione `[x, y]` nel canvas |
| `flags` | `effects`, `nondeterministic`, `full_input` |
| `env` | variabili d'ambiente del programma (`NOME: valore`) |
| `timeout` | secondi massimi nell'anteprima, per questo nodo |
| `frozen`, `frozen_file` | output congelato e file che lo contiene |
| `local` | con un cluster configurato, il nodo gira comunque su questa macchina |
| `conda` | file `environment.yml` dell'ambiente del nodo (Comando, Script, Per ogni); il lockfile sta accanto |

### Campi per tipo

| Tipo | Campi |
| --- | --- |
| `input` | `source` (`file`, `text`, `command`, `stream`), `path`, `text`, `program` e `args` (sorgente comando), `limit_lines`, `limit_bytes`, `limit_seconds`, `ok_codes`, `crlf_to_lf` |
| `command` | `program`, `args`, `input` (`stdin`, `file`, `none`), `output` (`stdout`, `file`), `ok_codes`, `inputs`, `cpus`, `parallel`, `reduce`, `mem_limit` (MB), `host`, `ssh_command`, `container`, `runtime`, `container_network` |
| `script` | come `command`, più `lang` (`bash`, `sh`, `python`, `powershell`, `node`, `perl`, `ruby`), `interpreter`, `code` |
| `condition` | `test` (`regex`, `exitcode`, `lines`, `empty`, `command`), `pattern`, `op` (`==`, `!=`, `<`, `<=`, `>`, `>=`), `value`, `program` e `args` (test comando) |
| `merge` | `mode` (`first`, `concat`), `inputs` |
| `logic` | `logic_op` (`union`, `intersect`, `diff`, `xor`, `atleast`), `inputs`, `min_count`, `key` (`line`, `fields`, `regex`), `key_fields`, `key_sep`, `key_regex`, `ignore_case`, `trim`, `keep_dups` |
| `foreach` | `split` (`lines`, `blocks`, `files`), `glob`, `body` (`command`, `script`, `pipeline`), `workers`, più i campi del corpo |
| `subpipeline` | `pipeline` (percorso del file o `module:nome@vincolo`), `output_node`, `set_vars` |
| `output` | `path` |

Negli argomenti lunghi o con virgolette conviene la forma YAML a elenco (`args: ["-F", "\t", "$3 > 10"]`); il codice degli script si scrive come blocco `|`.

### Archi e porte

Un arco è una coppia `[nodo.porta, nodo.porta]`, dall'uscita all'ingresso. Le porte:

| Nodo | Ingressi | Uscite |
| --- | --- | --- |
| Input | nessuno | `out` |
| Comando, Script, Per ogni, Sotto-pipeline | `in`, `in2`… (secondo `inputs`) | `out`, `err` |
| Condizione | `in` | `true`, `false` |
| Unione, Porta logica | `in1`, `in2`… | `out` |
| Output | `in` | nessuna |

Un nodo con `input: none` non riceve dati su stdin, ma può comunque avere ingressi da usare come file con `{in}`, `{in2}`…: è il modo di dare più file a uno script (vedi gli esempi avanzati).

## Esempi

Gli esempi sono incorporati nel programma e installati con ogni pacchetto, in due versioni identiche nella struttura: `it` (nomi e testi in italiano) ed `en` (in inglese). I risultati non cambiano tra le due lingue.

**File → Apri esempio…** (anche nell'editor nel browser) li mostra divisi in *Base*, *Avanzati* e *Bioinformatica*, con la descrizione di ciascuno. All'apertura gli esempi si copiano nella cartella `~/PipeNodeStudio/examples` dell'utente (o in quella indicata da `PNS_EXAMPLES`), con i dati e gli script, e la pipeline si apre da lì: si esegue, si modifica e si salva senza toccare i file installati. I file già copiati non si sovrascrivono, quindi le modifiche restano; **Ripristina gli originali** li riporta alla versione del programma.

| Sistema | Esempi installati |
| --- | --- |
| Linux (.deb, .rpm, Arch) | `/usr/share/doc/pipenode/examples` |
| Windows | `C:\Program Files\PipeNodeStudio\examples`, con il collegamento *Esempi di PipeNode Studio* nel menu Start |
| macOS | `/Library/PipeNodeStudio/examples` (o `~/Library/PipeNodeStudio/examples` se installato solo per l'utente) e dentro l'app; nel `.dmg` la cartella `Examples` |
| pacchetti portabili | la cartella `examples` accanto al programma |

Da riga di comando: `pipenode examples` li elenca, `pipenode examples install [--force]` li copia tutti in `~/PipeNodeStudio/examples`, `pipenode examples path NOME` li copia e stampa il percorso di uno, per esempio `pipenode gui $(pipenode examples path accessi-falliti)`.

### Esempi di base

| File | Cosa mostra |
| --- | --- |
| `it/accessi-falliti.pipe.yaml` | da un log SSH agli IP con più accessi falliti; variabile `soglia` con cursore |
| `it/riepilogo-log.pipe.yaml` | *Per ogni* sui file `*.log` della cartella e riepilogo finale |
| `it/confronto-config.pipe.yaml` | `diff` con due ingressi su file |
| `it/estrai-ip.pipe.yaml` | estrazione di indirizzi con un'espressione regolare |

### Esempi avanzati

Nella cartella `examples/advanced`, con i dati sintetici in `examples/advanced/data`. I risultati vanno in `results/` accanto alla pipeline.

**Rapporto traffico web** (`traffico-web.pipe.yaml`). Da un log di nginx in formato combined:

- distribuzione dei codici di stato (script sh con `awk`, `sort`, `uniq`);
- errori 5xx con `grep -E`, e una **Condizione** sul numero di righe (`lines > {var:max_5xx}`): sul ramo vero l'elenco degli URL più colpiti, sul ramo falso un messaggio; l'**Unione** *primo ramo attivo* sceglie il risultato;
- traffico in byte per IP e richieste per ora (script Python con istogramma);
- un'**Unione** *concatena* a quattro ingressi forma il rapporto, scritto da un nodo Output.

Le variabili `max_5xx` e `top` hanno un cursore: spostandole si vede subito come cambia il rapporto.

**Correlazione di sicurezza** (`correlazione-sicurezza.pipe.yaml`). Tre sorgenti: `auth.log`, la blocklist del firewall e una allowlist. Uno script conta gli accessi falliti per IP (soglia `min_fail`); tre **porte logiche** con chiave *espressione regolare* `[0-9]+(\.[0-9]+){3}` (l'indirizzo IPv4, ovunque sia nella riga) calcolano:

- *da bloccare*: esclusione a tre ingressi, cioè gli IP con fallimenti che non sono né già bloccati né fidati;
- *già bloccati*: intersezione con la blocklist;
- *fidati con fallimenti*: intersezione con la allowlist, da verificare a mano.

Se ci sono IP da bloccare, un nodo `awk` scrive le regole `nft` in `results/ban-rules.nft`; il rapporto riunisce le tre sezioni.

**Verifica dell'inventario** (`verifica-inventario.pipe.yaml`). Confronta l'inventario dei server (CSV) con l'elenco del sistema di monitoraggio. La chiave delle porte logiche è il campo 1 con separatore `,`, **Ignora maiuscole** e **Togli spazi**, perché il monitoraggio scrive alcuni nomi in maiuscolo o con uno spazio iniziale. Uno script Python con quattro ingressi (`input: none`, argomenti `{in}`…`{in4}`) produce un riepilogo JSON: host monitorati, non monitorati, fuori inventario, non attivi.

**Spazio sui dischi** (`spazio-dischi.pipe.yaml`). L'input è l'**output di un comando** (`df -P -k`), marcato *non deterministico*; un `awk` con la variabile `threshold` trova i filesystem pieni e una Condizione *input vuoto* sceglie tra il messaggio di tutto in ordine e l'allarme.

### Eseguire gli esempi

Dall'interfaccia: **File → Apri esempio…**. Dalla riga di comando, nella cartella degli esempi (`cd ~/PipeNodeStudio/examples` dopo `pipenode examples install`):

```
pipenode run advanced/it/traffico-web.pipe.yaml --set max_5xx=100
pipenode run advanced/it/correlazione-sicurezza.pipe.yaml --until toban
pipenode export advanced/it/verifica-inventario.pipe.yaml -o inventario.sh
```

`examples/generate.py` rigenera le pipeline nelle due lingue e i dati sintetici (sempre gli stessi, il generatore è deterministico).

## Bioinformatica con micromamba e bioconda

PipeNode Studio non contiene strumenti bioinformatici: usa quelli installati. Il modo più pratico per averli, nelle versioni giuste e senza permessi di amministratore, è un ambiente **conda** con i canali **conda-forge** e **bioconda**, gestito con **micromamba** (un solo eseguibile, molto veloce). Gli esempi in `examples/bio` lo usano tramite il campo **Ambiente conda** dei nodi (capitolo *Riproducibilità*).

### Preparare l'ambiente

1. Installa micromamba (Linux e macOS): `"${SHELL}" <(curl -L micro.mamba.pm/install.sh)`. Su Arch è anche nell'AUR (`micromamba-bin`); su Windows c'è l'installer PowerShell indicato nella documentazione di mamba. Vanno bene anche mamba o conda.
2. Non serve altro: al primo run PipeNode Studio crea da sé l'ambiente degli esempi da `examples/bio/environment.yml`, con python 3.12, pandas, numpy, seqkit, samtools e bcftools. Il lockfile `environment.linux-64.lock` è già incluso, quindi su Linux x86-64 l'ambiente ha esattamente le versioni con cui gli esempi sono stati provati.

Il file dell'ambiente:

```
name: pipenode-bio
channels:
  - conda-forge
  - bioconda
dependencies:
  - python=3.12
  - pandas
  - numpy
  - seqkit
  - samtools
  - bcftools
```

### Usare un ambiente da un nodo

Non serve attivare l'ambiente prima di lanciare PipeNode Studio. Ogni nodo che usa uno strumento dell'ambiente ha programma `seqkit`, `samtools`, `bcftools` o `python` e **Ambiente conda** `../environment.yml`. Per provare altre versioni degli strumenti basta un secondo file `.yml` e cambiare il campo del nodo; **Aggiorna lockfile** porta l'ambiente alle versioni più recenti.

Alternative equivalenti: un nodo con programma `micromamba` e argomenti `run -n ambiente strumento…` per un ambiente già creato a mano, oppure il percorso diretto dell'eseguibile nell'ambiente. Per isolare del tutto uno strumento c'è l'esecuzione **in un container**, per esempio con un'immagine BioContainers (`quay.io/biocontainers/samtools:<versione>`), da fissare con il digest.

Accorgimenti utili:

- gli strumenti che leggono l'input intero (`seqkit stats`, `bcftools stats`) hanno il flag **Richiede input completo**: sull'anteprima il loro risultato è marcato *parziale*;
- per i programmi che vogliono file con nome (`samtools faidx`), l'ingresso **file {in}** e l'uscita **file {out}**;
- **Core del programma** e `{cpus}` per gli strumenti multithread (`samtools sort -@ {cpus}`, `seqkit -j {cpus}`);
- **Per ogni** sui file (`{dir}/../data/*.vcf`) per applicare lo stesso passo a tutti i campioni, con più elementi in parallelo;
- gli script Python semplici girano con il python di sistema; quelli che usano pandas o numpy hanno l'ambiente conda nel nodo, così l'interprete è quello dell'ambiente.

### Controllo qualità FASTQ

`qc-fastq.pipe.yaml` lavora su `reads.fastq` (3000 letture sintetiche, il 12% di bassa qualità):

1. `seqkit stats -T -a` sulle letture grezze;
2. `seqkit seq -m {var:min_len} -Q {var:min_qual}` filtra per lunghezza minima e qualità media; le letture filtrate vanno in `results/reads.filtered.fastq`;
3. le statistiche delle letture filtrate si concatenano a quelle grezze, e uno script Python calcola la percentuale di letture conservate;
4. una Condizione con test **comando** (`awk -v m={var:min_kept} 'NR == 1 { exit !($2 < m) }'`) confronta la percentuale con la soglia e sceglie tra avviso e conferma;
5. `seqkit fx2tab -n -i -l -g` dà GC e lunghezza di ogni lettura, e un altro script ne fa l'istogramma.

Il rapporto (`results/fastq-qc-report.txt`) riunisce esito, statistiche e distribuzione del GC. Con i cursori di `min_len` e `min_qual` si vede subito quante letture si perdono.

### Confronto delle varianti

`confronto-varianti.pipe.yaml` confronta i VCF di due campioni:

1. `bcftools view -i 'QUAL>={var:min_qual} && INFO/DP>={var:min_dp}'` filtra ogni campione;
2. `bcftools query -f '%CHROM:%POS:%REF:%ALT\t%QUAL\t%INFO/DP\n'` produce una tabella con la variante come primo campo;
3. tre **porte logiche** con chiave *campo 1, separatore tabulazione*: varianti comuni (intersezione), solo in A, solo in B (esclusioni);
4. uno script con tre ingressi conta SNV e indel di ogni insieme; un altro, con la tabella delle varianti comuni su stdin e il GFF3 come `{in2}`, le assegna ai geni;
5. un **Per ogni** sui file `*.vcf` della cartella dei dati esegue `bcftools stats` su ognuno; un `awk` ne estrae le righe di riepilogo (`SN`).

### GC del genoma

`gc-genoma.pipe.yaml`:

1. `samtools faidx {in} --fai-idx {out}`: indice del FASTA, con ingresso e uscita su file; un `awk` ne ricava la lunghezza dei contig;
2. `seqkit sliding -W {var:win} -s {var:step}` divide il genoma in finestre e `seqkit fx2tab -n -i -g` ne calcola il GC;
3. uno script Python calcola lo z-score del GC di ogni finestra e scrive in formato BED quelle oltre `{var:z}`; nei dati sintetici emergono la regione ricca di GC al centro di `chr1` e quella povera all'inizio del plasmide;
4. una Condizione *input vuoto* scrive `results/gc-outliers.bed` solo se ci sono regioni anomale.

### Proteomica

`proteomica.pipe.yaml` parte da una tabella di PSM (peptide-spectrum match) di due campioni, con le decoy, e dal FASTA delle proteine:

1. filtro FDR con `awk`: q-value fino a `{var:fdr}` e senza le decoy (`DECOY_`);
2. proteine identificate in ogni campione con almeno `{var:min_psm}` PSM, confrontate con le porte logiche (in A e B, solo in A, solo in B) e riassunte da uno script;
3. quantificazione con pandas nell'ambiente (`scripts/protein_quant.py`): intensità sommate per proteina e campione e log2 del rapporto B/A; un `awk` tiene le proteine che variano più di due volte;
4. copertura di sequenza: uno script legge il FASTA su stdin e i PSM come `{in2}`, mappa i peptidi sulle sequenze e conta i peptidi triptici teorici.

### Andare oltre

- **Dati reali**: sostituisci i file in `data/` o usa `-i` per il primo Input; per i FASTQ compressi un nodo `seqkit` legge direttamente i `.gz`.
- **Cluster**: con **Gestore di code** (capitolo *Esecuzione su cluster*) i nodi diventano job di Slurm o HTCondor senza uscire da PipeNode Studio. L'ambiente si crea sulla macchina di PipeNode Studio e i job lo usano dallo stesso percorso: `PNS_CONDA_DIR` va puntata a una cartella del filesystem condiviso. In alternativa, l'export **Snakemake**, **HTCondor DAGMan**, **Nextflow** o **CWL** produce un passo per nodo che crea l'ambiente dal lockfile dove gira.
- **Galaxy**: su usegalaxy.it conviene usare direttamente i tool seqkit, samtools e bcftools del server; su un server che si amministra i nodi diventano tool wrapper.
- **Riproducibilità**: lockfile nel controllo di versione, `pipenode lock` quando si aggiornano gli strumenti, e l'export RO-Crate del run da allegare a una pubblicazione o da depositare su WorkflowHub o Zenodo.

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
| Maiusc+F1 | Tutorial interattivo |
| Pagina giù / Pagina su | Seleziona il nodo successivo o precedente (da sinistra a destra) |
| Frecce | Spostano i nodi selezionati (nel browser con Maiusc di 50 px) |
| + / − / 0 | Ingrandisce, riduce, adatta il canvas |
| Esc | Toglie la selezione e l'evidenziazione del confronto |

Su macOS si usa Cmd al posto di Ctrl.

### Accessibilità

- **Dimensione dell'interfaccia** (90–150%) e **Alto contrasto**, nelle impostazioni della pipeline sotto *Accessibilità*: valgono dal prossimo avvio; il canvas ha anche il suo zoom.
- **Collega a**, nell'ispettore di ogni nodo con un'uscita, collega un'uscita a un ingresso libero di un altro nodo scegliendolo da un elenco: si costruisce una pipeline intera senza trascinare.
- Nell'editor nel browser i nodi si raggiungono con Tab e si selezionano con Invio o spazio; per i lettori di schermo hanno un'etichetta con tipo, nome, stato e configurazione, e la barra di stato annuncia gli esiti dei run. Il browser applica le preferenze di sistema per il contrasto elevato e il movimento ridotto.
- Lo stato dei nodi è sempre scritto anche a parole (*ok*, *errore*, *in attesa*…), non solo con il colore.

## Lingua

L'interfaccia segue la lingua del sistema: italiano su un sistema italiano, inglese altrimenti. Per sceglierla: impostazioni della pipeline → **Lingua** (applicata al prossimo avvio), oppure la variabile `PNS_LANG=it` o `PNS_LANG=en`. L'editor nel browser segue la lingua del browser.

## Problemi frequenti

- **"programma non trovato"**: il programma non è nel PATH. Indica il percorso completo, o verifica con **Controlla**.
- **Un nodo è "parziale"**: richiede l'input completo e l'anteprima lavora su un campione. Il run completo dà il risultato reale.
- **grep fallisce quando non trova niente**: aggiungi 1 ai codici accettati (`0, 1`); il pulsante **Accetta il codice 1** nell'anteprima lo fa per te.
- **Dopo l'apertura di un file non gira niente**: la pipeline non è ancora autorizzata; attiva **Live**.
- **Un nodo SSH fallisce con codice 255**: la connessione non è riuscita. Prova `ssh -o BatchMode=yes host true` in un terminale; serve l'autenticazione a chiave.
- **L'output è tagliato**: nell'anteprima degli output grandi si conserva solo la parte iniziale; il run completo conserva tutto.
- **Linux, la finestra non si apre**: mancano le librerie OpenGL, X11 o Wayland; vedi le note Linux nel README.
