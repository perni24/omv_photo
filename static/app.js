// Codice della pagina: mostra i file scelti e, con il pulsante "Carica",
// li invia al server con il protocollo tus. Per ora l'esito si vede
// solo nella console del browser (F12 → Console).

// Gli elementi della pagina con cui lavoriamo, trovati tramite il loro id.
const fileInput = document.getElementById("file-input");
const fileList = document.getElementById("file-list");
const uploadButton = document.getElementById("upload-button");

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
  uploadNext(files, 0);
});

// uploadNext invia il file in posizione "index" e, quando ha finito
// (bene o male), passa al successivo. Così parte un solo file alla volta.
function uploadNext(files, index) {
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
    },
    // Chiamata più volte durante l'invio, con i byte inviati finora.
    onProgress: (bytesSent, bytesTotal) => {
      const percent = Math.floor((bytesSent / bytesTotal) * 100);
      console.log(`${file.name}: ${percent}%`);
    },
    // Chiamata una volta, quando il server ha ricevuto tutto il file.
    onSuccess: () => {
      console.log(`Completato: ${file.name}`);
      uploadNext(files, index + 1);
    },
    // Chiamata quando il caricamento fallisce anche dopo i tentativi
    // ripetuti. Si passa comunque al file successivo.
    onError: (error) => {
      console.error(`Errore: ${file.name}`, error);
      uploadNext(files, index + 1);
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
