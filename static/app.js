// Codice della pagina: per ora legge i file scelti e li mostra in un elenco.

// Gli elementi della pagina con cui lavoriamo, trovati tramite il loro id.
const fileInput = document.getElementById("file-input");
const fileList = document.getElementById("file-list");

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
