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
- **Distribuzione**: container Docker sul NAS OMV.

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
├── static/          ← pagina web
│   ├── index.html
│   ├── app.js
│   ├── style.css
│   └── vendor/      ← librerie di terzi (copie locali)
│       └── tus-4.3.1.min.js
├── Dockerfile
└── docker-compose.yml
```

- Il codice di terzi (librerie JavaScript copiate nel progetto) sta in `static/vendor/`, separato dal codice del progetto.
- I file si creano solo quando un passo dello sviluppo li richiede.
- Si passa a una struttura con sottocartelle (un package per cartella) solo quando ci sarà un motivo concreto, e dopo averlo deciso con l'utente.

### Caricamento

- Rotte tus: **`/files/`** (accettata anche `/files` senza barra finale).
- Archiviazione con `filestore` di tusd; lucchetti con **`memorylocker`** (l'app è un solo processo).
- **Concatenazione disattivata** (caricamenti parziali da riunire) con l'opzione `DisableConcatenation: true` di tusd, che rifiuta con un errore ogni richiesta con `Upload-Concat`. Non basta togliere il concater dal composer: in quel caso tusd ignora l'intestazione e tratta ogni pezzo come un file intero. Motivi: per riunire i pezzi il NAS ricopia tutti i dati (doppia scrittura e doppio spazio), e ogni pezzo completato farebbe scattare la callback di fine caricamento come un file intero. Il guadagno di velocità su LAN e Tailscale è piccolo.
- Dimensione massima di un file: **nessun limite per ora**. Il valore definitivo si decide insieme agli altri parametri configurabili.
- Caricamenti in corso, **durante lo sviluppo**: cartella `data/` nel progetto, esclusa da git. La posizione sul NAS è ancora in sospeso.
- Cartella finale, **durante lo sviluppo** (finché non ci sono gli utenti): `data/final/`, sullo stesso disco di `data/` perché lo spostamento sia atomico.
- **Spostamento nella cartella finale senza sovrascrivere**: con `os.Link` (crea il nome finale; fallisce se il nome esiste già, in modo atomico) e poi `os.Remove` (toglie il nome temporaneo). Se il nome è occupato si prova `nome (1).ext`, `nome (2).ext`, ... Funziona anche con più caricamenti che finiscono insieme e con file aggiunti da fuori. Non si usa `os.Rename`, che sovrascrive. Richiede che cartella temporanea e cartella finale stiano sullo stesso file system e che questo supporti gli hard link (ext4, btrfs, xfs: sì).
- **Dopo lo spostamento riuscito** si tolgono dalla cartella temporanea sia il nome temporaneo del file sia il suo `<id>.info`: non servono più (dopo lo spostamento tusd risponde comunque `404`), e così nella cartella temporanea restano solo i caricamenti non ancora spostati.
- **Errori di spostamento**: tre difese, ognuna un passo a sé.
  1. **Controllo all'avvio**: prima di accettare richieste, il programma prova un `os.Link` da cartella temporanea a cartella finale con un file di prova; se fallisce si ferma con un messaggio chiaro (dischi diversi, hard link non supportati, permessi).
  2. **Errore onesto**: se lo spostamento fallisce durante un caricamento, la callback restituisce `tusd.NewError("ERR_SAVE_FAILED", ..., 422)`, un errore `4xx` che `tus-js-client` non riprova. Si usa **`422 Unprocessable Content`** perché è il `4xx` più vicino al caso ("richiesta capita ma non portata a termine") e tusd non lo usa per altro. Il messaggio per il browser non contiene percorsi; i dettagli vanno solo nel log. Con un `5xx` il client riproverebbe, troverebbe il caricamento completo e direbbe "completato" per un file mai spostato.
  3. **Recupero all'avvio**: prima di accettare richieste, il programma sposta i caricamenti completi rimasti nella cartella temporanea (crash tra l'ultimo byte e lo spostamento, oppure errori del punto 2 dopo averne sistemato la causa). Agisce solo se esistono sia il `.info` sia il file dei dati completo.
  - Conseguenza per la pulizia automatica: **non deve mai cancellare un caricamento completo**, solo quelli incompleti.
- **Se `os.Link` riesce ma `os.Remove` fallisce**: il file è già completo nella cartella finale, quindi il caricamento conta come **riuscito**. L'errore si scrive solo nel log; il nome rimasto nella cartella temporanea lo toglie la pulizia automatica. Restituire un errore sarebbe falso, e `tus-js-client`, riprovando, lo trasformerebbe comunque in "completato" (o, finiti i tentativi, lascerebbe l'utente con un errore e il rischio di ricaricare un doppione).
- **Maiuscole e minuscole**: nel controllo dei nomi già esistenti `Foto.jpg` e `foto.jpg` sono **nomi diversi**, come su Linux.
- **Avvio dell'invio**: con un pulsante **"Carica"**, dopo aver scelto i file. La scelta da sola non avvia nulla.
- **Metadati tus** inviati con ogni caricamento: **`filename`** (nome originale del file) e **`filetype`** (tipo MIME). Servono al server per lo spostamento nella cartella finale.
- **Fine del caricamento**: il server se ne accorge con **`PreFinishResponseCallback`** di tusd, chiamata **prima** di rispondere al browser. Così, se l'operazione finale (lo spostamento nella cartella finale) fallisce, il browser riceve un errore invece di un falso "completato".
- **Solo immagini e video**: il selettore della pagina usa `accept="image/*,video/*"`. È solo un filtro del browser, non un controllo: il controllo lato server è un punto in sospeso.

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
- **Scelta nella pagina**: menu a tendina (`<select>`). All'apertura **nessun utente è scelto** ("— scegli —"), e "Carica" non parte finché non se ne sceglie uno, per non caricare per sbaglio nella cartella di un altro. L'aspetto definitivo si decide con il mockup.
- **Ultimo utente scelto**: il dispositivo lo ricorda in **`localStorage`** del browser. Se `localStorage` non è disponibile (per esempio in navigazione privata) si riparte da "— scegli —", senza errori.
- **Cartella dell'utente, durante lo sviluppo**: `data/final/<utente>/`, creata all'avvio per ogni utente, senza sottocartelle. Il collegamento definitivo sul NAS resta in sospeso.
- Possibile evoluzione, da decidere più avanti: leggere gli utenti da OMV, montando nel container in sola lettura `/etc/passwd` e `/etc/group` del NAS e tenendo i membri di un gruppo dedicato (per esempio `foto`). Da evitare l'API di OMV, che richiederebbe la password di amministratore nel container.

### Convenzioni

- **Commenti** in italiano.
- **Nomi** di variabili, funzioni e tipi in inglese.
- **Interfaccia** (testi della pagina web) in italiano.
- **Formattazione**: `gofmt`. **Controlli**: `go vet`. Il codice deve passare entrambi.
- **Fine riga**: LF su tutti i sistemi, imposto da `.gitattributes` (`* text=auto eol=lf`). Serve perché Git per Windows, con `core.autocrlf=true`, convertirebbe i file in CRLF, e `gofmt` li segnalerebbe come non formattati.

### Rete

- L'app funziona in **HTTP**, raggiungibile dalla LAN e da Tailscale (già installato sul NAS).
- Il server ascolta sulla porta **8080** (dentro il container). Se renderla configurabile resta da decidere con gli altri parametri.
- HTTPS non serve ora. In futuro si può aggiungere con `tailscale serve`.
- **Conseguenza**: in HTTP il browser non concede il Wake Lock. Se lo schermo si blocca durante un caricamento, il caricamento si ferma e riparte quando la pagina torna in primo piano.
- **Conseguenza**: l'app non ha login, quindi la sua porta **non deve mai essere raggiungibile da Internet** (niente inoltro di porte sul router).

### Requisiti di solidità

- I dati inviati dal client (nomi dei file, utente scelto) **non sono fidati**: nessun file può finire fuori dalla cartella prevista per l'utente, qualunque cosa invii il client.
- Un utente non presente tra quelli configurati non può caricare.
- Un caricamento interrotto deve poter riprendere anche dopo un riavvio del container.

## Punti in sospeso

Questi punti **non sono decisi**. Quando lo sviluppo arriva a uno di essi:

1. ci si ferma e si chiede all'utente, proponendo le opzioni con i loro pro e contro;
2. dopo la decisione, il punto si sposta da qui alla sezione **Decisioni prese**.

Non vanno trattati come regole né risolti con valori scelti da soli, nemmeno se sembrano ovvi.

### Organizzazione dei file

- [ ] Struttura dentro la cartella dell'utente: cartella unica, sottocartelle per giorno di caricamento, altro.
- [ ] Come si collega un utente alla sua cartella: sottocartelle di un'unica cartella condivisa OMV oppure una cartella condivisa separata per utente.
- [ ] Dove stanno i caricamenti in corso sul NAS (la posizione deve permettere uno spostamento finale sicuro).

### Configurazione e Docker

- [ ] Parametri configurabili, con nomi e valori predefiniti (porta, dimensione massima dei file, ...).
- [ ] Dopo quanto tempo un caricamento incompleto è considerato abbandonato, e ogni quanto si fa la pulizia.
- [ ] CPU del NAS e architetture per cui compilare l'immagine.
- [ ] Immagine di base del container.
- [ ] Utente, gruppo e permessi dei file creati, perché restino accessibili dalle condivisioni OMV.

### Caricamento

- [ ] Dimensione dei pezzi, numero di file caricati in contemporanea, politica dei tentativi ripetuti.
- [ ] Risposta finale persa: se la connessione cade proprio mentre arriva la risposta all'ultimo pezzo, il file è già spostato ma il browser non lo sa. Riprova con `HEAD`, riceve `404` (il caricamento non esiste più nella cartella temporanea), crea un caricamento nuovo e rimanda tutto il file, che diventa un doppione `nome (1).ext`. Nessuna perdita, ma uno spreco. Risolverlo richiederebbe che il server ricordi gli `id` già spostati per rispondere "completo" invece di `404`. Decidere se e come gestirlo.
- [ ] Scrittura sicura in caso di blackout: oggi i dati non vengono forzati sul disco (`fsync`) prima dello spostamento. Se il NAS si spegne di colpo subito dopo un caricamento, il file nella cartella finale potrebbe risultare incompleto o pieno di zeri. Decidere se fare `fsync` del file (ed eventualmente della cartella finale) prima di considerarlo completato, tenendo conto che rallenta un po'.
- [ ] Comportamento su iOS: verificare se il selettore dei file, con `accept="image/*,video/*"`, converte HEIC/HEVC in JPEG/H.264 e decidere se conservare gli originali.
- [ ] Controllo lato server del tipo di file (rifiutare ciò che non è immagine o video): se farlo e come (tipo dichiarato dal client, estensione, primi byte del file).

### Interfaccia

- [ ] Mockup della pagina. La visualizzazione dell'avanzamento per file (percentuale, barra, stato finale) si progetta **dopo il mockup**.

### Struttura e funzionamento del server

- [ ] Rotte HTTP oltre a quelle del protocollo tus e a `GET /api/users` (già decisa).
- [ ] Chiusura ordinata, controllo di salute del container, log.

### Convenzioni e test

- [ ] Test automatici da scrivere e prove manuali da fare prima di un rilascio.

### Licenze (da trattare a progetto finito)

- [ ] Avvisi di licenza delle librerie di terzi: ad esempio `tus-js-client` (MIT) è copiato in `static/vendor/` senza il suo avviso di copyright. Decidere come includerli e quale licenza dare al progetto.
