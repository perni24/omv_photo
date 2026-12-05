// Elenco degli utenti che possono caricare file.
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"slices"
	"strings"
)

// usersEnvVar è il nome della variabile d'ambiente con l'elenco degli utenti,
// separati da virgola (per esempio "luca,anna").
const usersEnvVar = "OMV_PHOTO_USERS"

// maxUserLength è la lunghezza massima di un nome utente.
const maxUserLength = 32

// loadUsers legge l'elenco degli utenti dalla variabile d'ambiente e lo
// controlla. Restituisce un errore se l'elenco è vuoto o se un nome non è
// valido o è ripetuto: in quel caso il programma non deve partire.
func loadUsers() ([]string, error) {
	// Getenv restituisce "" se la variabile non è impostata.
	value := os.Getenv(usersEnvVar)

	// users parte vuoto; append aggiunge un elemento in fondo.
	var users []string

	// Split divide il testo a ogni virgola: "luca, anna" → ["luca", " anna"].
	for _, part := range strings.Split(value, ",") {
		// TrimSpace toglie gli spazi all'inizio e alla fine: " anna" → "anna".
		name := strings.TrimSpace(part)
		if name == "" {
			continue // voce vuota (per esempio una virgola finale): si ignora
		}
		if !isValidUser(name) {
			return nil, fmt.Errorf("%s: nome utente non valido %q "+
				"(ammessi a-z, 0-9, - e _, da 1 a %d caratteri)",
				usersEnvVar, name, maxUserLength)
		}
		// Contains dice se l'elenco contiene già quel nome.
		if slices.Contains(users, name) {
			return nil, fmt.Errorf("%s: nome utente ripetuto %q", usersEnvVar, name)
		}
		users = append(users, name)
	}

	if len(users) == 0 {
		return nil, fmt.Errorf("nessun utente configurato: impostare %s, "+
			"per esempio %s=luca,anna", usersEnvVar, usersEnvVar)
	}
	return users, nil
}

// newUsersHandler crea l'handler della rotta GET /api/users: risponde con
// l'elenco degli utenti in formato JSON, per esempio ["luca","anna"].
// La pagina lo usa per riempire il menu di scelta dell'utente.
func newUsersHandler(users []string) http.HandlerFunc {
	// La funzione restituita è una closure: "ricorda" users.
	return func(w http.ResponseWriter, r *http.Request) {
		// Content-Type dice al browser che la risposta è JSON.
		w.Header().Set("Content-Type", "application/json")
		// no-store: il browser non deve conservare una copia della risposta,
		// così dopo un cambio dell'elenco (e un riavvio) vede quello nuovo.
		w.Header().Set("Cache-Control", "no-store")

		// json.NewEncoder(w) scrive in w; Encode trasforma users in JSON.
		// Un errore qui significa di solito che il browser ha chiuso
		// la connessione: non c'è niente da rispondere, lo si scrive nel log.
		if err := json.NewEncoder(w).Encode(users); err != nil {
			log.Printf("risposta /api/users non inviata: %v", err)
		}
	}
}

// isValidUser dice se name è un nome utente ammesso: da 1 a maxUserLength
// caratteri, solo lettere minuscole senza accenti, cifre, "-" e "_".
// Il nome diventerà il nome di una cartella: con queste regole non può
// contenere "/" né essere "." o "..", quindi non può uscire dalla cartella
// prevista.
func isValidUser(name string) bool {
	if len(name) < 1 || len(name) > maxUserLength {
		return false
	}
	for _, r := range name {
		isAllowed := (r >= 'a' && r <= 'z') ||
			(r >= '0' && r <= '9') ||
			r == '-' || r == '_'
		if !isAllowed {
			return false
		}
	}
	return true
}
