// Tema della pagina: automatico (segue il sistema), chiaro o scuro.
// Il pulsante in alto a destra passa da uno all'altro, a giro, e la scelta
// si ricorda in localStorage.
//
// Questo file è caricato nel <head> SENZA defer: il browser lo esegue
// prima di disegnare la pagina, così il tema scelto è già applicato al
// primo disegno, senza un "lampo" del tema sbagliato.
// Gli script normali condividono i nomi globali: le costanti qui iniziano
// con "theme" per non confondersi con quelle di app.js.

// Chiave con cui il tema scelto è salvato in localStorage.
const themeKey = "theme";

// I tre temi, nell'ordine in cui il pulsante li propone.
const themeOrder = ["auto", "light", "dark"];

// Cosa mostra il pulsante per ogni tema: icona e testo, più una descrizione
// per i lettori di schermo (che leggerebbero male le icone).
// "︎" dopo l'icona chiede di disegnarla come simbolo di testo: senza,
// alcuni telefoni la mostrano come emoji colorata.
const themeLabels = {
  auto: { text: "◐︎ Auto", description: "automatico, come il sistema" },
  light: { text: "☀︎ Chiaro", description: "chiaro" },
  dark: { text: "☾︎ Scuro", description: "scuro" },
};

// readTheme restituisce il tema salvato, oppure "auto" se non ce n'è uno
// valido o se localStorage non è disponibile.
function readTheme() {
  try {
    const saved = localStorage.getItem(themeKey);
    return themeOrder.includes(saved) ? saved : "auto";
  } catch (error) {
    return "auto";
  }
}

// saveTheme salva il tema; "auto" non si salva (si toglie quello vecchio),
// perché è il comportamento predefinito.
function saveTheme(theme) {
  try {
    if (theme === "auto") {
      localStorage.removeItem(themeKey);
    } else {
      localStorage.setItem(themeKey, theme);
    }
  } catch (error) {
    console.log("Impossibile ricordare il tema:", error);
  }
}

// applyTheme applica il tema alla pagina. In style.css i colori sono
// scritti con light-dark(chiaro, scuro), e il browser sceglie in base a
// color-scheme:
//   - "light" o "dark" impostati qui (sull'elemento <html>) vincono su
//     quello che dice style.css;
//   - "" toglie l'impostazione: torna a valere "light dark" di style.css,
//     cioè decide il sistema.
function applyTheme(theme) {
  document.documentElement.style.colorScheme = theme === "auto" ? "" : theme;
}

// Si applica subito il tema salvato: il <html> esiste già, anche se il
// resto della pagina non è ancora stato letto.
let currentTheme = readTheme();
applyTheme(currentTheme);

// Il pulsante invece non esiste ancora (è più avanti nella pagina):
// DOMContentLoaded scatta quando il browser ha letto tutta la pagina.
document.addEventListener("DOMContentLoaded", () => {
  const themeButton = document.getElementById("theme-button");

  // showTheme aggiorna testo e descrizione del pulsante.
  function showTheme() {
    const label = themeLabels[currentTheme];
    themeButton.textContent = label.text;
    // aria-label: cosa leggono i lettori di schermo; title: il suggerimento
    // che compare sul PC tenendo il mouse sopra il pulsante.
    themeButton.setAttribute("aria-label", `Tema: ${label.description}. Cambia tema`);
    themeButton.title = `Tema: ${label.description}`;
  }

  showTheme();

  themeButton.addEventListener("click", () => {
    // Tema successivo nell'elenco; dopo l'ultimo si torna al primo.
    // % è il resto della divisione: (2 + 1) % 3 = 0.
    const next = (themeOrder.indexOf(currentTheme) + 1) % themeOrder.length;
    currentTheme = themeOrder[next];
    applyTheme(currentTheme);
    saveTheme(currentTheme);
    showTheme();
  });
});
