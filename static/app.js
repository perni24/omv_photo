// Codice della pagina: riempie il menu degli utenti, mostra i file scelti e,
// con il pulsante "Carica", li invia al server con il protocollo tus.
// Per ora l'esito si vede solo nella console del browser (F12 → Console).

// Gli elementi della pagina con cui lavoriamo, trovati tramite il loro id.
const userSelect = document.getElementById("user-select");
const fileInput = document.getElementById("file-input");
const fileList = document.getElementById("file-list");
const uploadButton = document.getElementById("upload-button");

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
    // e non si può caricare.
    console.error("Elenco utenti non disponibile:", error);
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
});

// L'evento "change" scatta quando l'utente ha finito di scegliere i file.
// La funzione passata come secondo argomento viene eseguita ogni volta.
fileInput.addEventListener("change", () => {
  // Svuota l'elenco: ogni nuova scelta sostituisce la precedente.
  fileList.replaceChildren();

  // fileInput.files contiene i file scelti, ognuno come oggetto File.
  for (const file of fileInput.files) {
    const item = document.createElement("li");
    // textContent inserisce il testo così com'è: un nome di file che
    // contiene caratteri come < o > non viene interpretato come HTML.
    item.textContent = `${file.name} (${formatSize(file.size)})`;
    fileList.append(item);
  }
});

// Al clic su "Carica" parte l'invio dei file scelti, uno alla volta.
uploadButton.addEventListener("click", () => {
  // Utente scelto in questo momento: "" se è ancora su "— scegli —".
  // Come per i file, l'invio usa la scelta fatta al clic, anche se poi
  // il menu cambia.
  const user = userSelect.value;
  if (user === "") {
    console.log("Nessun utente scelto");
    return;
  }
  // Array.from copia l'elenco dei file in un array normale: così l'invio
  // usa i file scelti in questo momento, anche se poi la scelta cambia.
  const files = Array.from(fileInput.files);
  if (files.length === 0) {
    console.log("Nessun file scelto");
    return;
  }
  // Pulsante disattivato durante l'invio: un secondo clic
  // caricherebbe gli stessi file due volte.
  uploadButton.disabled = true;
  uploadNext(user, files, 0);
});

// uploadNext invia il file in posizione "index" per l'utente "user" e,
// quando ha finito (bene o male), passa al successivo. Così parte un solo
// file alla volta.
function uploadNext(user, files, index) {
  // Nessun file rimasto: l'invio è finito, il pulsante torna attivo.
  if (index >= files.length) {
    console.log("Invio terminato");
    uploadButton.disabled = false;
    return;
  }

  const file = files[index];
  console.log(`Inizio: ${file.name}`);

  // tus.Upload prepara il caricamento di un file. Le opzioni non indicate
  // qui (pezzi, tentativi ripetuti, ...) restano ai valori predefiniti.
  const upload = new tus.Upload(file, {
    // Indirizzo delle rotte tus sul nostro server (vedi main.go).
    endpoint: "/files/",
    // Metadati inviati al server insieme al file.
    metadata: {
      filename: file.name,
      filetype: file.type,
      // Utente scelto: il server lo controlla e decide la cartella.
      user: user,
    },
    // Chiamata più volte durante l'invio, con i byte inviati finora.
    onProgress: (bytesSent, bytesTotal) => {
      const percent = Math.floor((bytesSent / bytesTotal) * 100);
      console.log(`${file.name}: ${percent}%`);
    },
    // Chiamata una volta, quando il server ha ricevuto tutto il file.
    onSuccess: () => {
      console.log(`Completato: ${file.name}`);
      uploadNext(user, files, index + 1);
    },
    // Chiamata quando il caricamento fallisce anche dopo i tentativi
    // ripetuti. Si passa comunque al file successivo.
    onError: (error) => {
      console.error(`Errore: ${file.name}`, error);
      uploadNext(user, files, index + 1);
    },
  });

  // Fino a qui il caricamento è solo preparato: start() lo avvia.
  upload.start();
}

// formatSize trasforma una dimensione in byte in un testo leggibile,
// per esempio 2516582 diventa "2.4 MB".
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
  const text = unit === 0 ? String(size) : size.toFixed(1);
  return `${text} ${units[unit]}`;
}

// Avvio: si chiede al server l'elenco degli utenti. Sta in fondo al file
// perché loadUsers usa costanti e funzioni definite sopra (per esempio
// lastUserKey): così, quando parte, sono già tutte pronte.
loadUsers();
