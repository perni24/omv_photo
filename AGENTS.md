# AGENTS.md — omv_photo

Istruzioni per gli agenti (e le persone) che lavorano su questo progetto.

Il file distingue tra **decisioni prese** (da rispettare) e **punti in sospeso** (da non decidere da soli). Vedi la sezione [Punti in sospeso](#punti-in-sospeso).

## Modo di lavorare

Oltre a creare l'app, l'obiettivo è **imparare**: chi sviluppa con l'utente deve aiutarlo a capire il codice, non solo consegnarlo.

1. **Piccoli passi.** Ogni passo è una modifica piccola e autocontenuta: pochi file, un concetto alla volta. Non si accorpano più passi e non si anticipano quelli successivi.
2. **Spiegare.** Per ogni passo si spiega cosa fa il codice, perché è scritto così e quali concetti usa (Go, web, Docker).
3. **Fermarsi.** Dopo ogni passo ci si ferma e l'utente controlla il codice. **Non si passa al passo successivo finché l'utente non dice esplicitamente che il codice gli è chiaro.** Se qualcosa non è chiaro, lo si spiega meglio o lo si semplifica prima di aggiungere altro.
4. **Nessuna scelta non concordata.** Se un passo richiede una decisione tecnica non presente tra le [decisioni prese](#decisioni-prese), la si propone all'utente con le opzioni e si aspetta la sua risposta. I punti già noti sono elencati in [Punti in sospeso](#punti-in-sospeso).

## Obiettivo

Web app minimale, in Docker su un NAS OpenMediaVault, per **caricare foto e video da un dispositivo (telefono o PC) al NAS**.

Priorità, in ordine:

1. **Solidità**: nessun file perso, corrotto o caricato a metà nella cartella finale.
2. **Semplicità**: app molto semplice, senza funzioni in più.
3. **NAS leggero**: l'hardware del NAS è limitato. Il lavoro di calcolo, quando serve, lo fa il dispositivo che apre l'app.

## Decisioni prese

### Funzioni incluse

- **Scelta dell'utente senza login**. L'utente scelto determina la cartella di destinazione.
- Scelta di più file (foto e video) dalla pagina web.
- Caricamento a pezzi con **ripresa** dopo un'interruzione (connessione persa, schermo bloccato), tramite il protocollo **tus**.
- Avanzamento visibile per ogni file.
- Scrittura su disco man mano che i dati arrivano, senza tenere il file intero in memoria sul NAS.
- Un file compare nella cartella finale **solo a caricamento completato**. Prima di allora resta in una cartella temporanea.
- **Nessuna sovrascrittura**: se il nome esiste già, il nuovo file diventa `nome (1).ext`, `nome (2).ext`, ...
- Pulizia automatica dei caricamenti incompleti abbandonati.

### Funzioni escluse (da non aggiungere senza richiesta esplicita)

- Login, password e permessi per utente.
- Database (SQLite o altro).
- Galleria, anteprime, miniature.
- Rilevamento dei doppioni.
- Lettura EXIF e organizzazione per data di scatto.
- Elaborazione di immagini o video sul server (ricodifica, ridimensionamento).
- Backup automatico o sincronizzazione in background.

### Tecnologia

- **Backend**: Go, con `tusd` usato come libreria per il protocollo tus. Un solo binario che serve anche la pagina web.
- **Modulo Go**: nome `omv_photo`, versione di Go fissata in `go.mod` (attualmente `go 1.27.4`). Sul PC di sviluppo Go è installato da apt (Debian, 1.24) con `GOTOOLCHAIN=auto`: la versione indicata in `go.mod` viene scaricata e usata in automatico. Per cambiarla: `go get go@X.Y.Z`.
- **Frontend**: HTML, CSS e JavaScript vanilla, senza framework, con `tus-js-client`.
- **`tus-js-client`**: **copia locale** della versione **4.3.1** (ultima stabile, 16/01/2025) in `static/vendor/tus-4.3.1.min.js`, inclusa nel binario con il resto della pagina. È il file `dist/tus.min.js` del pacchetto npm ufficiale, con l'impronta `sha512` dell'archivio verificata rispetto a quella pubblicata da npm. Licenza MIT. Si aggiorna solo su decisione dell'utente, sostituendo il file e cambiando il nome con la nuova versione.
- **Distribuzione**: container Docker sul NAS OMV, gestito con il plugin **openmediavault-compose** (voce "Compose" dell'interfaccia web di OMV).
- **CPU del NAS**: Intel Celeron N3050 (2 core, 1,6 GHz, a basso consumo). Architettura **`amd64`**, la stessa del PC di sviluppo: un programma compilato sul PC gira sul NAS. Il processore non ha le istruzioni AVX: si compila con il livello predefinito di Go (`GOAMD64=v1`), senza alzarlo.

### Struttura del progetto

Struttura **piatta**: un solo package Go (`main`) nella radice e la pagina web in `static/`, accanto a `main.go`, così `go:embed` la può includere direttamente.

```
omv_photo/
├── AGENTS.md
├── go.mod
├── main.go          ← avvio del server
├── upload.go        ← logica dei caricamenti
├── filename.go      ← pulizia dei nomi dei file ricevuti dal client
├── users.go         ← elenco e controllo degli utenti
├── cleanup.go       ← pulizia dei caricamenti abbandonati
├── build.sh         ← compilazione per il NAS (risultato in dist/, esclusa da git)
├── static/          ← pagina web
│   ├── index.html
│   ├── app.js
│   ├── theme.js     ← tema chiaro/scuro (caricato nel <head>, senza defer)
│   ├── style.css
│   └── vendor/      ← librerie di terzi (copie locali)
│       └── tus-4.3.1.min.js
├── Dockerfile          ← immagine: alpine:3 + il programma compilato
└── docker-compose.yml  ← da incollare nel plugin compose di OMV
```

- Il codice di terzi (librerie JavaScript copiate nel progetto) sta in `static/vendor/`, separato dal codice del progetto.
- I file si creano solo quando un passo dello sviluppo li richiede.
- Si passa a una struttura con sottocartelle (un package per cartella) solo quando ci sarà un motivo concreto, e dopo averlo deciso con l'utente.

### Caricamento

- Rotte tus: **`/files/`** (accettata anche `/files` senza barra finale).
- Archiviazione con `filestore` di tusd; lucchetti con **`memorylocker`** (l'app è un solo processo).
- **Concatenazione disattivata** (caricamenti parziali da riunire) con l'opzione `DisableConcatenation: true` di tusd, che rifiuta con un errore ogni richiesta con `Upload-Concat`. Non basta togliere il concater dal composer: in quel caso tusd ignora l'intestazione e tratta ogni pezzo come un file intero. Motivi: per riunire i pezzi il NAS ricopia tutti i dati (doppia scrittura e doppio spazio), e ogni pezzo completato farebbe scattare la callback di fine caricamento come un file intero. Il guadagno di velocità su LAN e Tailscale è piccolo.
- Dimensione massima di un file: **nessun limite**, non configurabile. I video del telefono possono superare parecchi GB; se il disco si riempie, il caricamento fallisce senza mai finire incompleto nella cartella finale.
- **Cartella principale**: il percorso si legge dalla **variabile d'ambiente `OMV_PHOTO_DATA_DIR`**; se manca vale **`data`** (la cartella `data/` nel progetto, esclusa da git, per lo sviluppo). Contiene una sottocartella per utente (vedi [Utenti](#utenti)) e la cartella dei caricamenti in corso.
- La cartella principale **deve già esistere**: se manca, il programma **non parte**, con un messaggio chiaro. Non la crea mai da solo. Motivo: se nel `docker-compose.yml` il percorso della variabile non coincidesse con quello del volume (per esempio un errore di battitura), il programma creerebbe la cartella dentro il container, e le foto si perderebbero alla sua ricreazione senza nessun avviso (il controllo degli hard link non se ne accorge, perché è lo stesso file system). Sul NAS la cartella esiste perché è il volume montato; in sviluppo si crea una volta con `mkdir data`. Le sottocartelle (`.uploads/`, utenti, `media/`) invece si creano da sole all'avvio.
- **Caricamenti in corso**: cartella **`.uploads/`** dentro la cartella principale. Col punto davanti è nascosta (su Linux e nelle condivisioni Samba di OMV) e non può coincidere con un nome utente, che non ammette il punto. Sta sullo stesso disco e nello stesso volume Docker delle cartelle degli utenti, quindi lo spostamento è atomico.
- La struttura è la stessa in sviluppo e sul NAS: in sviluppo `data/.uploads/` e `data/<utente>/media/`.
- **Spostamento nella cartella finale senza sovrascrivere**: con `os.Link` (crea il nome finale; fallisce se il nome esiste già, in modo atomico) e poi `os.Remove` (toglie il nome temporaneo). Se il nome è occupato si prova `nome (1).ext`, `nome (2).ext`, ... Funziona anche con più caricamenti che finiscono insieme e con file aggiunti da fuori. Non si usa `os.Rename`, che sovrascrive. Richiede che cartella temporanea e cartella finale stiano sullo stesso file system e che questo supporti gli hard link (ext4, btrfs, xfs: sì).
- **Nome occupato dallo stesso file**: se `os.Link` trova il nome occupato, si controlla con `os.SameFile` (dopo `os.Lstat` di entrambi i nomi) se è occupato dal file stesso. Succede quando il programma si ferma tra `os.Link` e `os.Remove`: al riavvio il recupero ritrova il caricamento completo. In quel caso lo spostamento è già fatto: si toglie solo il nome temporaneo, senza creare il doppione `nome (1).ext`.
- **Dopo lo spostamento riuscito** si tolgono dalla cartella temporanea sia il nome temporaneo del file sia il suo `<id>.info`: non servono più (dopo lo spostamento tusd risponde comunque `404`), e così nella cartella temporanea restano solo i caricamenti non ancora spostati.
- **Errori di spostamento**: tre difese, ognuna un passo a sé.
  1. **Controllo all'avvio**: prima di accettare richieste, il programma prova un `os.Link` da cartella temporanea a cartella finale con un file di prova; se fallisce si ferma con un messaggio chiaro (dischi diversi, hard link non supportati, permessi).
  2. **Errore onesto**: se lo spostamento fallisce durante un caricamento, la callback restituisce `tusd.NewError("ERR_SAVE_FAILED", ..., 422)`, un errore `4xx` che `tus-js-client` non riprova. Si usa **`422 Unprocessable Content`** perché è il `4xx` più vicino al caso ("richiesta capita ma non portata a termine") e tusd non lo usa per altro. Il messaggio per il browser non contiene percorsi; i dettagli vanno solo nel log. Con un `5xx` il client riproverebbe, troverebbe il caricamento completo e direbbe "completato" per un file mai spostato.
  3. **Recupero all'avvio**: prima di accettare richieste, il programma sposta i caricamenti completi rimasti nella cartella temporanea (crash tra l'ultimo byte e lo spostamento, oppure errori del punto 2 dopo averne sistemato la causa). Agisce solo se esistono sia il `.info` sia il file dei dati completo.
  - Conseguenza per la pulizia automatica: **non deve mai cancellare un caricamento completo**, solo quelli incompleti.
- **Se `os.Link` riesce ma `os.Remove` fallisce**: il file è già completo nella cartella finale, quindi il caricamento conta come **riuscito**. L'errore si scrive solo nel log; il nome rimasto nella cartella temporanea lo toglie la pulizia automatica. Restituire un errore sarebbe falso, e `tus-js-client`, riprovando, lo trasformerebbe comunque in "completato" (o, finiti i tentativi, lascerebbe l'utente con un errore e il rischio di ricaricare un doppione).
- **Maiuscole e minuscole**: nel controllo dei nomi già esistenti `Foto.jpg` e `foto.jpg` sono **nomi diversi**, come su Linux.
- **Avvio dell'invio**: con un pulsante **"Carica"**, dopo aver scelto i file. La scelta da sola non avvia nulla.
- **Ricordo dei caricamenti nel browser**: `tus-js-client` salva in `localStorage` l'indirizzo di ogni caricamento, per riprenderlo dopo un'interruzione. Con **`removeFingerprintOnSuccess: true`** lo dimentica quando il file è caricato con successo (di serie lo terrebbe per sempre, riempiendo `localStorage` di dati inutili). I caricamenti interrotti o in errore restano riprendibili.
- **Metadati tus** inviati con ogni caricamento: **`filename`** (nome originale del file) e **`filetype`** (tipo MIME). Servono al server per lo spostamento nella cartella finale.
- **Fine del caricamento**: il server se ne accorge con **`PreFinishResponseCallback`** di tusd, chiamata **prima** di rispondere al browser. Così, se l'operazione finale (lo spostamento nella cartella finale) fallisce, il browser riceve un errore invece di un falso "completato".
- **Solo immagini e video**: il selettore della pagina usa `accept="image/*,video/*"`. È solo un filtro del browser, non un controllo: il controllo lato server è un punto in sospeso.

### Pulizia dei caricamenti abbandonati

tusd non ha una pulizia automatica per il `filestore`: la fa il programma.

- **Abbandonato** = nessun byte ricevuto da **7 giorni**. L'età si misura dalla data di modifica del file dei dati (ultimo byte arrivato), non dalla creazione: un caricamento lento che va avanti non è mai toccato. Lo stesso limite vale per gli avanzi, così la pulizia non interferisce con un caricamento appena creato o appena spostato.
- **Quando**: all'**avvio** e poi **ogni ora**. Il container sul NAS può restare acceso per mesi senza riavvii.
- I 7 giorni e l'ora sono **costanti nel codice** (`abandonAfter`, `cleanupInterval` in `cleanup.go`), non parametri configurabili.
- **Cosa si cancella** (dopo 7 giorni):
  - caricamento **incompleto** (`.info` + dati): entrambi i file;
  - file dei **dati senza `.info`** (crash durante la creazione, oppure `os.Remove` fallito dopo lo spostamento: la foto è già nella cartella finale tramite l'altro nome, e cancellare il nome temporaneo non la tocca);
  - **`.info` senza dati** (spostamento riuscito ma `.info` non tolto);
  - file di prova **`.prova-link-*`** rimasti da un crash.
- **Cosa non si cancella mai**: un caricamento **completo** (lo sposta il recupero all'avvio).
- **Regola di sicurezza**: la pulizia guarda solo i file **direttamente** nella cartella temporanea, senza entrare nelle sottocartelle, e solo quelli con i nomi creati dal programma: `<id>` (32 caratteri esadecimali), `<id>.info`, `.prova-link-*`. Ogni altro file si ignora. Protegge da un errore di configurazione che facesse puntare la cartella temporanea a una cartella di foto.
- **Concorrenza**: la pulizia periodica, prima di cancellare un caricamento, prende il suo **lucchetto** (lo stesso `memorylocker` di tusd) e ricontrolla, così non cancella un caricamento che il telefono sta riprendendo proprio in quel momento. Doppio controllo: prima senza lucchetto (quasi sempre basta per escludere il caricamento), poi con il lucchetto, che si aspetta al massimo 5 secondi; se non arriva, il caricamento si salta fino al giro successivo.
- **Limite noto, accettato**: con `memorylocker` chi chiede un lucchetto occupato fa interrompere chi lo tiene (tusd risponde `400 ERR_UPLOAD_INTERRUPTED`, che `tus-js-client` non riprova). Se un caricamento fermo da 7 giorni viene ripreso proprio durante il giro di pulizia, nei millisecondi prima che arrivi il primo byte, la richiesta viene interrotta e il caricamento cancellato: l'utente vede un errore su quel file e, premendo di nuovo "Carica", lo rimanda da capo. Nessun file perso o rovinato. Si è scelto di non scrivere un involucro del locker per saltare i caricamenti occupati: il caso è quasi impossibile.
- **Passi**: 8a pulizia all'avvio (senza lucchetti, le richieste non sono ancora attive); 8b ripetizione ogni ora con il lucchetto.

### Pulizia dei nomi dei file

Il nome ricevuto nel metadato `filename` non è fidato. Prima di usarlo su disco lo ripulisce la funzione `sanitizeFilename` in `filename.go`, con queste regole:

- **Caratteri ammessi** (approccio "solo caratteri semplici"): lettere `a-z` `A-Z` senza accenti, cifre `0-9`, `-`, `_`, `.`. Ogni altro carattere (spazi, accenti, emoji, `< > : " | ? *`, ...) diventa `_`.
- **Percorsi**: si tiene solo l'ultima parte dopo `/` e dopo `\`.
- **Caratteri di controllo** (invisibili, "a capo", byte zero): tolti.
- **Spazi e punti** all'inizio e alla fine: tolti (un punto iniziale renderebbe il file nascosto su Linux).
- **Lunghezza**: al massimo **200 byte**, conservando l'estensione (Linux ammette 255 byte; il margine serve per il ` (n)` dei nomi già esistenti).
- **Nomi riservati di Windows** (`CON`, `PRN`, `AUX`, `NUL`, `COM0`-`COM9`, `LPT0`-`LPT9`, con qualsiasi estensione): si aggiunge `_` davanti. Il controllo si fa **dopo** il taglio della lunghezza, perché il taglio può creare un nome riservato; per questo il nome finale può arrivare a 201 byte.
- **Nome vuoto** dopo la pulizia: si usa `senza_nome`.

### Utenti

- **Elenco degli utenti** (prima versione): nella **variabile d'ambiente `OMV_PHOTO_USERS`**, impostata nel comando di avvio durante lo sviluppo (`OMV_PHOTO_USERS=luca,anna go run .`) e nel `docker-compose.yml` sul NAS. Per cambiarlo basta riavviare il programma, senza ricompilare.
- **Formato**: nomi separati da virgola; gli spazi intorno ai nomi e le voci vuote (per esempio una virgola finale) si ignorano. Elenco vuoto, nomi ripetuti o non validi **fermano l'avvio** con un messaggio chiaro.
- **Nomi ammessi** (diventano nomi di cartelle): solo lettere minuscole `a-z`, cifre `0-9`, `-` e `_`, da 1 a 32 caratteri. Sono compatibili con i nomi utente Linux, quindi con un futuro passaggio agli utenti di OMV.
- **Come il browser comunica l'utente**: metadato tus **`user`**, accanto a `filename` e `filetype`.
- **Controllo dell'utente**: alla **creazione** del caricamento con `PreUploadCreateCallback` di tusd (un utente non valido viene rifiutato prima che arrivi un solo byte, con **`403 Forbidden`** e codice `ERR_INVALID_USER`; è un `4xx`, quindi `tus-js-client` non riprova), e di nuovo **alla fine**, prima dello spostamento (rete di sicurezza se nel frattempo l'utente è stato tolto dall'elenco: risposta `422` del punto "Errore onesto", file lasciato nella cartella temporanea). Lo stesso controllo vale per il recupero all'avvio.
- **Come la pagina ottiene l'elenco**: rotta **`GET /api/users`**, che risponde in JSON con i nomi nell'ordine della configurazione (per esempio `["luca","anna"]`). Il prefisso `/api/` separa le rotte "dati" dai file della pagina.
- **Scelta nella pagina**: menu a tendina (`<select>`). All'apertura **nessun utente è scelto** ("— scegli —"), e "Carica" non parte finché non se ne sceglie uno, per non caricare per sbaglio nella cartella di un altro. L'aspetto è quello del mockup (vedi [Interfaccia](#interfaccia)).
- **Ultimo utente scelto**: il dispositivo lo ricorda in **`localStorage`** del browser. Se `localStorage` non è disponibile (per esempio in navigazione privata) si riparte da "— scegli —", senza errori.
- **Cartella dei file di un utente**: `<cartella principale>/<utente>/media/`. Foto e video finiscono in `media/`, senza altre sottocartelle. Le cartelle `<utente>/` e `<utente>/media/` si creano all'avvio per ogni utente, e la prova dello spostamento all'avvio si fa verso `media/`. Durante lo sviluppo il percorso è `data/<utente>/media/`.

### Cartelle sul NAS

- **Struttura**: una **cartella principale** (cartella condivisa OMV) che contiene una **sottocartella per ogni utente**, con lo stesso nome dell'utente. Dentro ciascuna, i file caricati vanno in `media/`.
- **Cartella principale sul NAS**: `/srv/dev-disk-by-uuid-b878c17a-4619-42b9-b4b8-5c0bda215411/Dati/foto`, sottocartella dedicata della cartella condivisa OMV `Dati`. Tutto ciò che crea l'app sta lì, separato dal resto di `Dati`. Va creata a mano una volta (il programma non la crea, vedi [Caricamento](#caricamento)).
- **Permessi** (scelta "regole di serie di OMV", senza gestire gruppi): `Dati` è `drwxrwsr-x root users`. Il bit setgid fa prendere a ogni file e cartella creati dentro il gruppo `users`, di cui fanno parte di serie tutti gli utenti OMV.
  - Il container gira con l'utente OMV **`luca-second`** (uid **1003**) e il gruppo **`users`** (gid **100**): `user: "1003:100"` nel compose. **Non come root**, e con un utente che non è amministratore (non è nel gruppo `sudo`): un difetto del programma potrebbe fare al massimo ciò che può fare quell'utente (principio del minimo privilegio). Le foto risultano di `luca-second`, ma tutti gli utenti OMV possono gestirle tramite il gruppo `users`.
  - Il programma imposta all'avvio la **umask `002`**: file `rw-rw-r--`, cartelle `rwxrwxr-x`. Così tutti gli utenti OMV possono rinominare, spostare e cancellare le foto dalle condivisioni.
- **Un solo volume Docker**: nel `docker-compose.yml` si monta **solo la cartella principale**, con una sola riga `volumes:`, e la cartella dei caricamenti in corso sta **dentro** di essa. Motivo: `os.Link` non funziona tra punti di montaggio diversi, anche se stanno sullo stesso disco (`man 2 link`, errore `EXDEV`), e in Docker ogni riga `volumes:` è un punto di montaggio a sé. Quindi niente volume separato per la cartella temporanea, né un volume per utente. Se la configurazione è sbagliata, il controllo all'avvio ferma il programma prima che arrivi un solo file.
- Possibile evoluzione, da decidere più avanti: leggere gli utenti da OMV, montando nel container in sola lettura `/etc/passwd` e `/etc/group` del NAS e tenendo i membri di un gruppo dedicato (per esempio `foto`). Da evitare l'API di OMV, che richiederebbe la password di amministratore nel container.

### Container

- **Costruzione dell'immagine** (metodo indicato dal wiki di OMV 8 e dal manutentore del plugin): il programma si **compila sul PC**; sul NAS un `Dockerfile` di poche righe (`FROM alpine`, `COPY`, `ENTRYPOINT`) lo **copia** in un'immagine nostra. Il NAS non compila nulla.
  - Nel plugin, il compose sta nella sua cartella dentro la cartella condivisa del compose; nella stessa cartella vanno `Dockerfile` e il programma compilato.
  - Nel compose: `image: omv_photo:latest`, `build: .` (costruisci da questa cartella) e `pull_policy: never` (non cercarla su Internet, è nostra).
  - Procedimento: creare e salvare il compose nel plugin (Services → Compose → Files) senza avviarlo; copiare `Dockerfile` e programma nella sua cartella; **Build**; **Up**. Per aggiornare: sostituire il programma, **Build**, **Up**.
- **Compilazione per il NAS**: con lo script **`./build.sh`**, che controlla `gofmt` e `go vet` e poi compila in **`dist/omv_photo`** (cartella esclusa da git) con `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GOAMD64=v1 go build -trimpath -ldflags="-s -w"`. Il risultato è statico (gira su alpine), senza i percorsi del PC e più piccolo (circa 7,5 MB invece di 11). `dist/` contiene solo ciò che va copiato sul NAS.
- **Rotazione dei log**: al massimo **3 file da 100 MB** (`max-size: "100m"`, `max-file: "3"`). Di serie Docker non pone limiti.
- **Compose sul NAS** (`docker-compose.yml`): container `omv_photo`, porta **`8080:8080`**, utenti **`OMV_PHOTO_USERS=luca`** per la prima versione (gli altri si aggiungono cambiando la variabile e riavviando), `OMV_PHOTO_DATA_DIR=/data` con il volume della cartella principale del NAS montato su `/data`.
- Il `Dockerfile` copia il programma con **`COPY --chmod=755`**: copiandolo sul NAS dalla condivisione di rete, il permesso di esecuzione potrebbe perdersi.
- **Immagine di base**: **`alpine:3`** (l'ultima 3.x: aggiornamenti di sicurezza con "Pull and build", senza salti a una futura versione 4). Piccola (circa 8 MB) e con una shell: si può entrare nel container (`docker exec -it omv_photo sh`) e vedere le cartelle come le vede il programma. Il programma si compila **statico** (`CGO_ENABLED=0`), così non dipende da librerie del sistema e gira in qualunque immagine.
- **Controllo di salute**: **nessuno**. Docker non riavvia un container "unhealthy", lo segnala soltanto; se il programma ha un errore grave si ferma da solo (`log.Fatal`) e lo fa ripartire la politica di riavvio.
- **Riavvio**: **`restart: unless-stopped`**: riparte dopo un errore e dopo un riavvio del NAS, ma non se è stato fermato a mano.
- **Fuso orario**: `TZ=Europe/Rome` nel compose, e le tabelle dei fusi orari incluse nel programma con `import _ "time/tzdata"` (circa 450 KB in più), perché `alpine` non le contiene. Riguarda solo gli orari scritti nei log.

### Convenzioni

- **Commenti** in italiano.
- **Nomi** di variabili, funzioni e tipi in inglese.
- **Interfaccia** (testi della pagina web) in italiano.
- **Formattazione**: `gofmt`. **Controlli**: `go vet`. Il codice deve passare entrambi.
- **Fine riga**: LF su tutti i sistemi, imposto da `.gitattributes` (`* text=auto eol=lf`). Serve perché Git per Windows, con `core.autocrlf=true`, convertirebbe i file in CRLF, e `gofmt` li segnalerebbe come non formattati.

### Interfaccia

Mockup approvato: una sola colonna, tre momenti.

```
1. Prima                     2. Durante                    3. Alla fine
Carica foto e video          Carica foto e video           Carica foto e video
Utente [ luca         ▾ ]    Utente  luca (bloccato)       Finito: 2 caricati, 1 errore
[ Scegli foto e video ]      Caricamento: 2 di 3            ✓ IMG_0001.jpg  completato
3 file · 48,2 MB              ✓ IMG_0001.jpg  completato    ✓ IMG_0002.jpg  completato
 IMG_0001.jpg    3,1 MB         IMG_0002.jpg       62 %     ✗ VID_0003.mp4  errore
 IMG_0002.jpg    2,9 MB         [██████████░░░░░░░]            Connessione persa. [Riprova]
 VID_0003.mp4   42,2 MB         VID_0003.mp4  in attesa    [ Carica altri file ]
[        Carica        ]
```

- **Avanzamento di ogni file**: barra e percentuale; stati "in attesa", percentuale, "completato", "errore".
- **Contatore totale** durante il caricamento ("Caricamento: 2 di 3") e riepilogo alla fine ("Finito: 2 caricati, 1 errore").
- **Errori in italiano semplice**, mai codici tecnici, scritti sotto il nome del file: `403` → utente non valido; `422` → ricevuto ma non salvato, avvisare chi gestisce il NAS; nessuna risposta → connessione persa; altro → errore del server. Il dettaglio tecnico va solo nella console.
- **Un solo pulsante "Riprova i file non caricati (n)"** sotto l'elenco, visibile se ci sono errori riprovabili: rimanda in fila solo quei file, e tus riprende da dove si era fermato. **Non si riprovano `403` e `422`**: il `403` verrebbe rifiutato di nuovo; con il `422` il caricamento è già completo nella cartella temporanea, e tus, riprendendo, mostrerebbe "completato" per un file mai spostato.
- **Durante il caricamento** menu dell'utente e scelta dei file sono **bloccati**.
- **Uscita dalla pagina durante il caricamento**: il browser chiede conferma (evento `beforeunload`).
- **Alla fine** la lista resta visibile; "Carica" sparisce (ripremerlo creerebbe doppioni) e al suo posto c'è **"Carica altri file"**, che ripulisce la pagina (elenco, riepilogo, selettore) tenendo l'utente scelto. Fino ad allora menu e selettore restano bloccati: l'invio è concluso, e "Riprova" lavora sempre sullo stesso utente e sugli stessi file.
- **Messaggi generali** ("Scegli un utente", "Scegli almeno un file", "Elenco utenti non disponibile") in una riga visibile della pagina, non nella console.
- **Aspetto**: semplice, adatto sia al **telefono** sia al **PC** (una colonna di larghezza massima, centrata, testo e pulsanti grandi abbastanza da toccare). Tutto in `static/style.css`, senza librerie.
- **Modalità notte**: all'inizio **segue l'impostazione del sistema** (chiaro o scuro). Un **pulsante piccolo in alto a destra**, sulla riga del titolo, gira tra **tre stati**: "◐ Auto" → "☀ Chiaro" → "☾ Scuro" → "◐ Auto". La scelta si ricorda in `localStorage` ("Auto" non si salva). Il codice sta in `static/theme.js`, caricato nel `<head>` senza `defer` per applicare il tema prima del primo disegno (niente "lampo" del tema sbagliato).
- Nessun avviso "tieni lo schermo acceso", per ora (vedi i punti in sospeso).

### Rete

- L'app funziona in **HTTP**, raggiungibile dalla LAN e da Tailscale (già installato sul NAS).
- Il server ascolta sulla porta **8080** (dentro il container), **fissa**. Per usare un'altra porta del NAS basta pubblicarla diversamente nel `docker-compose.yml` (per esempio `"8081:8080"`), senza toccare il programma.
- HTTPS non serve ora. In futuro si può aggiungere con `tailscale serve`.
- **Conseguenza**: in HTTP il browser non concede il Wake Lock. Se lo schermo si blocca durante un caricamento, il caricamento si ferma e riparte quando la pagina torna in primo piano.
- **Conseguenza**: l'app non ha login, quindi la sua porta **non deve mai essere raggiungibile da Internet** (niente inoltro di porte sul router).

### Requisiti di solidità

- I dati inviati dal client (nomi dei file, utente scelto) **non sono fidati**: nessun file può finire fuori dalla cartella prevista per l'utente, qualunque cosa invii il client.
- Un utente non presente tra quelli configurati non può caricare.
- Un caricamento interrotto deve poter riprendere anche dopo un riavvio del container.
- **Log**: tutte le righe del programma (`log.Printf`: completato, recuperato, pulizia, rifiutato, errori di spostamento), e di tusd **solo `WARN` ed `ERROR`** (per esempio `BodyReadError` quando una connessione cade a metà). Le righe `INFO` di tusd (circa 8 per file: `RequestIncoming`, `ChunkWriteStart`, ...) non si scrivono. Livello fisso, non configurabile.
- **Rotte di tusd non usate, disattivate**: download di un caricamento in corso (`GET /files/<id>`, `DisableDownload: true`) e annullamento (`DELETE /files/<id>`, `DisableTermination: true`). Il `DELETE` cancellerebbe anche un caricamento completo non ancora spostato, contro la regola che i completi non si cancellano mai. Se un giorno servirà un pulsante "Annulla", lo si riattiva con un controllo che rifiuti i caricamenti completi.
- **CORS spento** (`Cors: &tusd.CorsConfig{Disable: true}`): tusd di serie accetta richieste da pagine di qualsiasi sito, quindi una pagina estranea aperta da un dispositivo della rete potrebbe caricare file sul NAS. La pagina e le rotte tus hanno la stessa origine e CORS non serve: senza le intestazioni CORS il browser blocca le richieste tus partite da altri siti.
- **Nessuna chiusura ordinata**: il programma deve sopportare di essere fermato di colpo in qualsiasi momento (stop o aggiornamento del container, blackout). Lo permettono il progetto stesso: i byte ricevuti sono già su disco e tus riprende dalla dimensione del file; uno spostamento interrotto lo sistemano recupero e pulizia all'avvio. Una chiusura con `http.Server.Shutdown` aggiungerebbe codice senza salvare i caricamenti lunghi, che durano più dei 10 secondi concessi da Docker.

## Punti in sospeso

Questi punti **non sono decisi**. Quando lo sviluppo arriva a uno di essi:

1. ci si ferma e si chiede all'utente, proponendo le opzioni con i loro pro e contro;
2. dopo la decisione, il punto si sposta da qui alla sezione **Decisioni prese**.

Non vanno trattati come regole né risolti con valori scelti da soli, nemmeno se sembrano ovvi.

### Organizzazione dei file


### Configurazione e Docker


### Da correggere (revisione del progetto)

Problemi trovati rileggendo tutto il progetto e verificati nel codice. Vanno decisi e corretti uno alla volta.

- [ ] **La ripresa non funziona fuori dai tentativi automatici.** `tus-js-client` 4 riprende un caricamento solo dentro lo stesso oggetto `tus.Upload` (i tentativi automatici, circa 9 secondi in tutto). Un `tus.Upload` nuovo, cioè "Riprova" oppure la stessa scelta dopo aver ricaricato la pagina, **riparte da zero**: per riprendere bisogna chiamare `findPreviousUploads()` e `resumeFromPreviousUpload()` prima di `start()`, e `app.js` non lo fa. Conseguenze: il requisito "un caricamento interrotto deve poter riprendere anche dopo un riavvio del container" oggi non è rispettato; ogni caricamento interrotto e rifatto lascia la sua parte in `.uploads/` fino alla pulizia dei 7 giorni. Dove questo file dice che "Riprova" o una nuova scelta "riprendono da dove si era fermato", oggi non è vero.
- [ ] **L'impronta di tus non contiene l'utente** (nome, tipo, dimensione, data del file e indirizzo del server). Attivando la ripresa, un file interrotto con l'utente sbagliato e poi rimandato con quello giusto riprenderebbe il caricamento vecchio e finirebbe nella cartella dell'utente sbagliato, mentre la pagina mostra quello giusto. Serve un'impronta che includa l'utente. Da fare insieme al punto sopra, come il "completato" falso dopo un `422` (più sotto), che con la ripresa attiva diventa reale.
- [ ] Volume nel compose: con la forma breve Docker **crea** la cartella del NAS se manca (di root). Il programma poi si ferma per i permessi, quindi nessun danno, ma con la forma lunga (`type: bind`, `create_host_path: false`) è Docker stesso a rifiutarsi di partire, con un messaggio più chiaro.
- [ ] Minori: nessun tempo massimo per ricevere le intestazioni di una richiesta (`ReadHeaderTimeout`); il recupero segnala a ogni avvio i `.info` senza dati finché la pulizia non li toglie; manca un README con i passi per compilare e installare.

### Caricamento

- [ ] Dimensione dei pezzi, numero di file caricati in contemporanea, politica dei tentativi ripetuti. Nota dalla revisione: i tentativi automatici predefiniti durano circa 9 secondi in tutto (0, 1, 3, 5 s); per un telefono che perde il Wi-Fi o blocca lo schermo sono pochi.
- [ ] Risposta finale persa: se la connessione cade proprio mentre arriva la risposta all'ultimo pezzo, il file è già spostato ma il browser non lo sa. Riprova con `HEAD`, riceve `404` (il caricamento non esiste più nella cartella temporanea), crea un caricamento nuovo e rimanda tutto il file, che diventa un doppione `nome (1).ext`. Nessuna perdita, ma uno spreco. Risolverlo richiederebbe che il server ricordi gli `id` già spostati per rispondere "completo" invece di `404`. Decidere se e come gestirlo.
- [ ] "Completato" falso dopo un `422`: il caricamento resta completo nella cartella temporanea e `tus-js-client` ricorda il suo indirizzo (in `localStorage`). Se si sceglie di nuovo lo stesso file, tus riprende, il server risponde "tutto ricevuto" e la pagina mostra "completato" per un file non ancora spostato. Nessuna perdita (lo sposta il recupero all'avvio, una volta sistemata la causa), ma la pagina mente. Caso raro (permessi rotti sul NAS, utente tolto dall'elenco). Decidere se e come gestirlo (per esempio dimenticare l'indirizzo nel browser dopo un `422`, oppure far rispondere il server in modo diverso per i caricamenti completi ma non spostati).
- [ ] Scrittura sicura in caso di blackout: oggi i dati non vengono forzati sul disco (`fsync`) prima dello spostamento. Se il NAS si spegne di colpo subito dopo un caricamento, il file nella cartella finale potrebbe risultare incompleto o pieno di zeri. Decidere se fare `fsync` del file (ed eventualmente della cartella finale) prima di considerarlo completato, tenendo conto che rallenta un po'.
- [ ] Comportamento su iOS: verificare se il selettore dei file, con `accept="image/*,video/*"`, converte HEIC/HEVC in JPEG/H.264 e decidere se conservare gli originali.
- [ ] Controllo lato server del tipo di file (rifiutare ciò che non è immagine o video): se farlo e come (tipo dichiarato dal client, estensione, primi byte del file).

### Interfaccia

- [ ] Avviso "tieni lo schermo acceso" durante il caricamento: per ora no. Da riconsiderare se, usando l'app, il blocco dello schermo si rivela un problema.

### Struttura e funzionamento del server

- [ ] Rotte HTTP oltre a quelle del protocollo tus e a `GET /api/users` (già decisa).

### Convenzioni e test

- [ ] Test automatici da scrivere e prove manuali da fare prima di un rilascio.

### Licenze (da trattare a progetto finito)

- [ ] Avvisi di licenza delle librerie di terzi: ad esempio `tus-js-client` (MIT) è copiato in `static/vendor/` senza il suo avviso di copyright. Decidere come includerli e quale licenza dare al progetto.
