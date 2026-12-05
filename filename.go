// Pulizia dei nomi dei file ricevuti dal client.
package main

import (
	"path/filepath"
	"strings"
	"unicode"
)

// maxFilenameLength è la lunghezza massima, in byte, di un nome ripulito.
// Linux ammette fino a 255 byte: il margine serve per il " (123)"
// che si aggiungerà quando un nome esiste già.
const maxFilenameLength = 200

// fallbackFilename è il nome usato quando dopo la pulizia non resta nulla.
const fallbackFilename = "senza_nome"

// windowsReservedNames sono i nomi che Windows riserva ai dispositivi.
// Un file che si chiama così, con qualsiasi estensione (per esempio
// "CON.jpg"), da Windows non si può aprire.
// La mappa si usa come un insieme: conta solo se la chiave c'è.
var windowsReservedNames = map[string]bool{
	"CON": true, "PRN": true, "AUX": true, "NUL": true,
	"COM0": true, "COM1": true, "COM2": true, "COM3": true, "COM4": true,
	"COM5": true, "COM6": true, "COM7": true, "COM8": true, "COM9": true,
	"LPT0": true, "LPT1": true, "LPT2": true, "LPT3": true, "LPT4": true,
	"LPT5": true, "LPT6": true, "LPT7": true, "LPT8": true, "LPT9": true,
}

// sanitizeFilename trasforma il nome inviato dal client in un nome sicuro
// da usare su disco, seguendo le regole scritte in AGENTS.md.
// Non tocca il disco: riceve un testo e restituisce un testo.
func sanitizeFilename(name string) string {
	// Percorsi: si tiene solo la parte dopo l'ultima "/" o "\".
	// Così "../../etc/passwd" diventa "passwd" e "C:\foto\a.jpg" diventa "a.jpg".
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}

	// Caratteri di controllo: tolti.
	// strings.Map chiama la funzione per ogni carattere (rune) del testo:
	// se la funzione restituisce -1 il carattere viene tolto,
	// altrimenti viene sostituito con quello restituito.
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, name)

	// Spazi e punti all'inizio e alla fine: tolti.
	name = strings.Trim(name, " .")

	// Caratteri ammessi: ogni carattere non ammesso diventa "_".
	name = strings.Map(func(r rune) rune {
		if isAllowedRune(r) {
			return r
		}
		return '_'
	}, name)

	// Nome vuoto: si usa il nome di riserva.
	if name == "" {
		return fallbackFilename
	}

	// Lunghezza: oltre il limite si accorcia la parte prima dell'estensione.
	// Dopo la sostituzione restano solo caratteri semplici, che occupano
	// un byte ciascuno: il taglio non può spezzare un carattere a metà.
	if len(name) > maxFilenameLength {
		ext := filepath.Ext(name) // per esempio ".jpg"
		if len(ext) >= maxFilenameLength {
			// Un'"estensione" così lunga non è un'estensione vera.
			ext = ""
		}
		name = name[:maxFilenameLength-len(ext)] + ext
		// Senza estensione il taglio può finire con un punto: va tolto.
		name = strings.TrimRight(name, ".")
	}

	// Nomi riservati di Windows: conta la parte prima del primo punto,
	// senza distinguere maiuscole e minuscole ("con.jpg" vale come "CON").
	// Il controllo va fatto dopo il taglio, perché il taglio può creare
	// un nome riservato: "CONabc.<estensione lunga>" diventa "CON.<...>".
	// Il "_" aggiunto può portare il nome a maxFilenameLength+1 byte.
	stem, _, _ := strings.Cut(name, ".")
	if windowsReservedNames[strings.ToUpper(stem)] {
		name = "_" + name
	}

	return name
}

// isAllowedRune dice se un carattere è tra quelli ammessi nei nomi:
// lettere senza accenti, cifre, "-", "_" e ".".
func isAllowedRune(r rune) bool {
	return (r >= 'a' && r <= 'z') ||
		(r >= 'A' && r <= 'Z') ||
		(r >= '0' && r <= '9') ||
		r == '-' || r == '_' || r == '.'
}
