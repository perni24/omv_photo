// Codice della pagina: riempie il menu degli utenti, mostra i file scelti e,
// con il pulsante "Carica", li invia al server con il protocollo tus.
// Durante l'invio ogni file ha la sua riga con stato e barra di avanzamento.

// Gli elementi della pagina con cui lavoriamo, trovati tramite il loro id.
const userSelect = document.getElementById("user-select");
const fileInput = document.getElementById("file-input");
const fileSummary = document.getElementById("file-summary");
const fileList = document.getElementById("file-list");
const message = document.getElementById("message");
const uploadButton = document.getElementById("upload-button");
const retryButton = document.getElementById("retry-button");
const newBatchButton = document.getElementById("new-batch-button");

// L'ultimo invio avviato con "Carica": l'utente scelto e le righe di tutti
// i file (vedi createUploadRow). Serve a "Riprova" e al riepilogo finale.
// "let" perché cambia a ogni invio; null = nessun invio ancora.
let batch = null;

// showMessage scrive un messaggio nella riga dei messaggi della pagina;
// con "" la svuota.
function showMessage(text) {
  message.textContent = text;
}

// loadUsers chiede al server l'elenco degli utenti (GET /api/users)
// e aggiunge un'opzione al menu per ognuno.
//
// "async" permette di usare "await" dentro la funzione: await aspetta
// la risposta del server senza bloccare la pagina, che intanto resta
// utilizzabile. Il codice si legge dall'alto in basso come se fosse
// sequenziale.
async function loadUsers() {
  try {
    // fetch fa una richiesta HTTP. La risposta arriva in due tempi:
    // prima lo stato e le intestazioni (response), poi il corpo.
    const response = await fetch("/api/users");
    // ok è vero per gli stati 200-299.
    if (!response.ok) {
      throw new Error(`risposta HTTP ${response.status}`);
    }
    // json() legge il corpo e lo trasforma da JSON in un array JavaScript.
    const users = await response.json();
    for (const user of users) {
      const option = document.createElement("option");
      option.value = user;       // valore inviato al server
      option.textContent = user; // testo mostrato nel menu
      userSelect.append(option);
    }

    // Se su questo dispositivo era già stato scelto un utente, e quell'utente
    // è ancora nell'elenco, lo si sceglie di nuovo. Il controllo con includes
    // serve perché l'utente potrebbe essere stato tolto dalla configurazione:
    // in quel caso il menu resta su "— scegli —".
    const lastUser = readLastUser();
    if (users.includes(lastUser)) {
      userSelect.value = lastUser;
    }
  } catch (error) {
    // Rete assente o risposta non valida: il menu resta con "— scegli —"
    // e non si può caricare. Il dettaglio tecnico resta nella console,
    // il messaggio semplice va nella pagina.
    console.error("Elenco utenti non disponibile:", error);
    showMessage("Elenco utenti non disponibile: ricarica la pagina.");
  }
}

// Chiave con cui l'ultimo utente scelto è salvato in localStorage.
// localStorage è una piccola memoria del browser, separata per ogni sito
// e per ogni dispositivo: il telefono di Anna ricorda "anna", quello di
// Luca ricorda "luca". Il server non ne sa nulla.
const lastUserKey = "lastUser";

// readLastUser restituisce l'ultimo utente salvato, oppure null se non
// ce n'è uno. localStorage può non essere disponibile (per esempio in
// navigazione privata o se il browser lo blocca) e in quel caso lancia
// un errore: lo si tratta come "nessun utente salvato".
function readLastUser() {
  try {
    return localStorage.getItem(lastUserKey);
  } catch (error) {
    return null;
  }
}

// saveLastUser salva l'utente scelto; con "" ("— scegli —") lo cancella.
// Se localStorage non è disponibile si continua senza ricordare nulla.
function saveLastUser(user) {
  try {
    if (user === "") {
      localStorage.removeItem(lastUserKey);
    } else {
      localStorage.setItem(lastUserKey, user);
    }
  } catch (error) {
    console.log("Impossibile ricordare l'utente scelto:", error);
  }
}

// L'evento "change" del menu scatta quando si sceglie un'altra voce.
userSelect.addEventListener("change", () => {
  saveLastUser(userSelect.value);
  showMessage(""); // un eventuale "Scegli un utente" non serve più
});

// L'evento "change" scatta quando l'utente ha finito di scegliere i file.
// La funzione passata come secondo argomento viene eseguita ogni volta.
fileInput.addEventListener("change", () => {
  showMessage("");
  // Nuova scelta: l'esito dell'invio precedente non serve più.
  retryButton.hidden = true;

  // Svuota l'elenco: ogni nuova scelta sostituisce la precedente.
  fileList.replaceChildren();

  // fileInput.files contiene i file scelti, ognuno come oggetto File.
  let totalSize = 0;
  for (const file of fileInput.files) {
    // Ogni riga ha due parti, nome e dimensione, in due <span> separati:
    // lo stile mette il nome a sinistra e la dimensione a destra.
    const name = document.createElement("span");
    name.className = "file-name";
    // textContent inserisce il testo così com'è: un nome di file che
    // contiene caratteri come < o > non viene interpretato come HTML.
    name.textContent = file.name;

    const size = document.createElement("span");
    size.className = "file-size";
    size.textContent = formatSize(file.size);

    const item = document.createElement("li");
    item.append(name, size);
    fileList.append(item);

    totalSize += file.size;
  }

  // Riepilogo sopra l'elenco, per esempio "3 file · 48,2 MB".
  // Nessun file scelto: riepilogo vuoto.
  const count = fileInput.files.length;
  fileSummary.textContent =
    count === 0 ? "" : `${count} file · ${formatSize(totalSize)}`;
});

// Al clic su "Carica" parte l'invio dei file scelti, uno alla volta.
uploadButton.addEventListener("click", () => {
  // Utente scelto in questo momento: "" se è ancora su "— scegli —".
  // Come per i file, l'invio usa la scelta fatta al clic, anche se poi
  // il menu cambia.
  const user = userSelect.value;
  if (user === "") {
    showMessage("Scegli un utente.");
    return;
  }
  // Array.from copia l'elenco dei file in un array normale: così l'invio
  // usa i file scelti in questo momento, anche se poi la scelta cambia.
  const files = Array.from(fileInput.files);
  if (files.length === 0) {
    showMessage("Scegli almeno un file.");
    return;
  }
  showMessage("");

  // Per ogni file una riga con stato e barra (vedi createUploadRow), che
  // prende il posto della riga semplice mostrata alla scelta dei file.
  // map crea un nuovo array applicando la funzione a ogni elemento.
  const uploads = files.map(createUploadRow);
  fileList.replaceChildren(...uploads.map((upload) => upload.item));

  batch = { user, uploads };
  startQueue(uploads);
});

// Al clic su "Riprova" si rimandano i file in errore che ha senso
// riprovare (retryable, vedi describeError). tus riprende ognuno da dove
// si era fermato, se il server ha ancora i byte ricevuti.
retryButton.addEventListener("click", () => {
  const toRetry = batch.uploads.filter(
    (upload) => upload.state === "error" && upload.retryable,
  );
  for (const upload of toRetry) {
    setRowState(upload, "waiting");
  }
  startQueue(toRetry);
});

// Al clic su "Carica altri file" la pagina torna come all'apertura, con lo
// stesso utente scelto, pronta per una nuova scelta di file.
newBatchButton.addEventListener("click", () => {
  batch = null;
  // Svuota la scelta del selettore: altrimenti ricorderebbe i file di prima.
  fileInput.value = "";
  fileList.replaceChildren();
  fileSummary.textContent = "";
  showMessage("");
  retryButton.hidden = true;
  newBatchButton.hidden = true;
  uploadButton.hidden = false;
  setControlsLocked(false);
});

// startQueue invia, uno alla volta, i file della coda "queue": tutti quelli
// scelti (con "Carica") o solo quelli da riprovare (con "Riprova").
function startQueue(queue) {
  // Durante l'invio menu, selettore e pulsante sono bloccati: un secondo
  // clic caricherebbe gli stessi file due volte, e cambiare utente o file
  // a metà non avrebbe senso.
  setControlsLocked(true);
  retryButton.hidden = true;
  newBatchButton.hidden = true;

  // Finché l'invio è in corso, chiudere o ricaricare la pagina chiede
  // conferma (vedi warnBeforeLeaving). Il controllo si toglie alla fine.
  window.addEventListener("beforeunload", warnBeforeLeaving);

  uploadNext(queue, 0);
}

// warnBeforeLeaving chiede al browser di domandare conferma prima di
// lasciare la pagina. Il testo della domanda lo sceglie il browser (per
// sicurezza le pagine non possono scriverlo). Alcuni browser del telefono
// non mostrano la domanda: è un aiuto, non una garanzia.
function warnBeforeLeaving(event) {
  event.preventDefault();
  // Per i browser meno recenti, che vogliono anche questa riga.
  event.returnValue = "";
}

// setControlsLocked blocca (true) o sblocca (false) menu dell'utente,
// selettore dei file e pulsante "Carica". Un elemento "disabled" non
// risponde ai tocchi e lo stile lo mostra sbiadito.
function setControlsLocked(locked) {
  userSelect.disabled = locked;
  fileInput.disabled = locked;
  uploadButton.disabled = locked;
}

// Come si presenta una riga in ogni stato: il segno a sinistra del nome
// e il testo a destra. Durante l'invio il testo è la percentuale.
const rowStates = {
  waiting: { mark: "", status: "in attesa" },
  uploading: { mark: "", status: "0 %" },
  done: { mark: "✓", status: "completato" },
  error: { mark: "✗", status: "errore" },
};

// createUploadRow prepara la riga di un file da caricare e restituisce
// un oggetto con il file, la riga e le sue parti da aggiornare.
function createUploadRow(file) {
  const item = document.createElement("li");
  item.className = "upload-row";

  const mark = document.createElement("span");
  mark.className = "file-mark";

  const name = document.createElement("span");
  name.className = "file-name";
  name.textContent = file.name;

  const status = document.createElement("span");
  status.className = "file-status";

  // Messaggio d'errore in italiano, sotto il nome: si vede solo in errore.
  const detail = document.createElement("span");
  detail.className = "file-detail";

  // <progress> è la barra di avanzamento del browser: value va da 0 a max.
  // È accessibile di suo: i lettori di schermo ne leggono il valore.
  const progress = document.createElement("progress");
  progress.max = 100;
  progress.value = 0;

  item.append(mark, name, status, detail, progress);

  // retryable: se, in caso di errore, ha senso riprovare (vedi describeError).
  const upload = {
    file, item, mark, status, detail, progress, state: "", retryable: false,
  };
  setRowState(upload, "waiting");
  return upload;
}

// setRowState porta la riga di un file nello stato indicato (una delle
// chiavi di rowStates). Lo stato si scrive anche nella riga, come
// data-state="done": lo stile lo usa per i colori (vedi style.css).
// errorText è il messaggio da mostrare sotto il nome, solo per "error".
function setRowState(upload, state, errorText = "") {
  upload.state = state;
  upload.item.dataset.state = state;
  upload.mark.textContent = rowStates[state].mark;
  upload.status.textContent = rowStates[state].status;
  upload.detail.textContent = errorText;
  upload.detail.hidden = errorText === "";
  // La barra si vede solo per il file in caricamento.
  upload.progress.hidden = state !== "uploading";
}

// describeError traduce un errore di tus in un messaggio in italiano
// semplice, e dice se ha senso riprovare.
function describeError(error) {
  // Stato HTTP della risposta del server; 0 se una risposta non è mai
  // arrivata (rete assente, server spento). È lo stesso modo in cui lo
  // ricava tus-js-client.
  const status = error.originalResponse ? error.originalResponse.getStatus() : 0;

  if (status === 403) {
    // Utente tolto dall'elenco dopo l'apertura della pagina: riprovando,
    // il server rifiuterebbe di nuovo.
    return {
      text: "Utente non valido: ricarica la pagina e scegli di nuovo l'utente.",
      retryable: false,
    };
  }
  if (status === 422) {
    // Il file è arrivato tutto ma non è stato spostato nella cartella
    // finale. NON si riprova: tus troverebbe il caricamento completo e
    // direbbe "completato" per un file che non è nella cartella finale.
    return {
      text: "Ricevuto ma non salvato: avvisa chi gestisce il NAS.",
      retryable: false,
    };
  }
  if (status === 0) {
    return { text: "Connessione persa.", retryable: true };
  }
  return { text: "Errore del server.", retryable: true };
}

// uploadNext invia il file in posizione "index" della coda "queue" e,
// quando ha finito (bene o male), passa al successivo. Così parte un solo
// file alla volta. La coda contiene righe preparate con createUploadRow.
function uploadNext(queue, index) {
  // Nessun file rimasto: l'invio è finito.
  if (index >= queue.length) {
    finishUploads();
    return;
  }

  const current = queue[index];
  const file = current.file;

  // Contatore sopra l'elenco: index parte da 0, le persone contano da 1.
  fileSummary.textContent = `Caricamento: ${index + 1} di ${queue.length}`;
  setRowState(current, "uploading");

  // tus.Upload prepara il caricamento di un file. Le opzioni non indicate
  // qui (pezzi, tentativi ripetuti, ...) restano ai valori predefiniti.
  const upload = new tus.Upload(file, {
    // Indirizzo delle rotte tus sul nostro server (vedi main.go).
    endpoint: "/files/",
    // tus ricorda in localStorage l'indirizzo di ogni caricamento, per
    // poterlo riprendere dopo un'interruzione (anche chiudendo la pagina).
    // Di serie lo ricorda per sempre; con true lo dimentica quando il file
    // è caricato con successo, perché non serve più: localStorage non si
    // riempie di dati inutili. I caricamenti interrotti o in errore restano
    // riprendibili.
    removeFingerprintOnSuccess: true,
    // Metadati inviati al server insieme al file.
    metadata: {
      filename: file.name,
      filetype: file.type,
      // Utente scelto: il server lo controlla e decide la cartella.
      user: batch.user,
    },
    // Chiamata più volte durante l'invio, con i byte inviati finora.
    onProgress: (bytesSent, bytesTotal) => {
      // Un file vuoto (0 byte) è già tutto inviato: si evita 0 / 0.
      const percent =
        bytesTotal === 0 ? 100 : Math.floor((bytesSent / bytesTotal) * 100);
      current.progress.value = percent;
      current.status.textContent = `${percent} %`;
    },
    // Chiamata una volta, quando il server ha ricevuto tutto il file.
    onSuccess: () => {
      setRowState(current, "done");
      uploadNext(queue, index + 1);
    },
    // Chiamata quando il caricamento fallisce anche dopo i tentativi
    // ripetuti. Si passa comunque al file successivo. Il dettaglio tecnico
    // resta nella console; nella pagina va il messaggio in italiano.
    onError: (error) => {
      console.error(`Errore: ${file.name}`, error);
      const problem = describeError(error);
      current.retryable = problem.retryable;
      setRowState(current, "error", problem.text);
      uploadNext(queue, index + 1);
    },
  });

  // Fino a qui il caricamento è solo preparato: start() lo avvia.
  upload.start();
}

// finishUploads mostra il riepilogo finale di tutti i file dell'ultimo
// invio (anche dopo un "Riprova"), propone "Riprova" se serve e mette
// "Carica altri file" al posto di "Carica".
function finishUploads() {
  // Invio finito: si può lasciare la pagina senza conferma.
  window.removeEventListener("beforeunload", warnBeforeLeaving);

  const uploads = batch.uploads;
  // filter tiene solo gli elementi per cui la funzione restituisce true.
  const done = uploads.filter((upload) => upload.state === "done").length;
  const failed = uploads.length - done;

  let summary = `Finito: ${plural(done, "caricato", "caricati")}`;
  if (failed > 0) {
    summary += `, ${plural(failed, "errore", "errori")}`;
  }
  fileSummary.textContent = summary;

  const retryable = uploads.filter(
    (upload) => upload.state === "error" && upload.retryable,
  ).length;
  retryButton.textContent = `Riprova i file non caricati (${retryable})`;
  retryButton.hidden = retryable === 0;

  // "Carica" sparisce: ripremerlo caricherebbe di nuovo gli stessi file,
  // che diventerebbero doppioni "nome (1).jpg". Menu e selettore restano
  // bloccati: l'invio è concluso, e per uno nuovo si passa da
  // "Carica altri file", che ripulisce la pagina.
  uploadButton.hidden = true;
  newBatchButton.hidden = false;
}

// plural scrive un numero con la parola al singolare o al plurale:
// plural(1, "errore", "errori") → "1 errore", plural(3, ...) → "3 errori".
function plural(count, singular, pluralForm) {
  return `${count} ${count === 1 ? singular : pluralForm}`;
}

// formatSize trasforma una dimensione in byte in un testo leggibile,
// all'italiana: per esempio 2516582 diventa "2,4 MB".
function formatSize(bytes) {
  const units = ["B", "KB", "MB", "GB"];
  let size = bytes;
  let unit = 0;
  // Divide per 1024 finché il numero è grande e c'è un'unità successiva.
  while (size >= 1024 && unit < units.length - 1) {
    size /= 1024;
    unit++;
  }
  // I byte sono sempre interi; per le altre unità si tiene un decimale.
  // toLocaleString("it-IT", ...) scrive il numero all'italiana: virgola per
  // i decimali e punto per le migliaia (1.023,5 KB).
  const digits = unit === 0 ? 0 : 1;
  const text = size.toLocaleString("it-IT", {
    minimumFractionDigits: digits,
    maximumFractionDigits: digits,
  });
  return `${text} ${units[unit]}`;
}

// Avvio: si chiede al server l'elenco degli utenti. Sta in fondo al file
// perché loadUsers usa costanti e funzioni definite sopra (per esempio
// lastUserKey): così, quando parte, sono già tutte pronte.
loadUsers();
