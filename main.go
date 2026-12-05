// Programma principale di omv_photo: avvia il server web.
package main

import (
	"embed"
	"io/fs"
	"log"
	"net/http"
	"strings"
)

// addr è l'indirizzo su cui il server ascolta.
// ":8080" significa: porta 8080, su tutte le interfacce di rete.
const addr = ":8080"

// uploadDir è la cartella dei caricamenti in corso.
// "data" (dentro il progetto) vale per lo sviluppo:
// la posizione sul NAS è ancora da decidere.
const uploadDir = "data"

// finalDir è la cartella in cui finiscono i file completati.
// "data/final" vale per lo sviluppo, finché non ci sono gli utenti.
// Deve stare sullo stesso disco di uploadDir (vedi moveNoOverwrite).
const finalDir = "data/final"

// staticFiles contiene la cartella static/, inclusa nel binario
// al momento della compilazione grazie alla direttiva go:embed.
//
//go:embed static
var staticFiles embed.FS

func main() {
	// I file inclusi hanno percorsi come "static/index.html".
	// fs.Sub crea una vista che parte dentro static/, così la pagina
	// è raggiungibile come "/index.html" e non "/static/index.html".
	pageFiles, err := fs.Sub(staticFiles, "static")
	if err != nil {
		log.Fatal(err)
	}

	// Elenco degli utenti dalla variabile d'ambiente (vedi users.go).
	// Se manca o non è valido, il programma si ferma qui.
	users, err := loadUsers()
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("utenti configurati: %s", strings.Join(users, ", "))

	uploads, err := newUploadHandler(uploadDir, finalDir, users, "/files/")
	if err != nil {
		log.Fatal(err)
	}

	// Il mux (multiplexer) sceglie quale funzione risponde
	// in base al percorso della richiesta.
	mux := http.NewServeMux()

	// FileServerFS risponde con i file della pagina web.
	// Su "/" restituisce index.html; i file inesistenti danno 404.
	mux.Handle("/", http.FileServerFS(pageFiles))

	// Elenco degli utenti per la pagina, in JSON.
	// "GET " davanti al percorso limita la rotta alle richieste GET
	// (e HEAD). Una richiesta con un altro metodo (per esempio POST)
	// finisce alla rotta "/" dei file della pagina, che accetta ogni
	// metodo, e riceve 404 perché non esiste un file "api/users".
	mux.Handle("GET /api/users", newUsersHandler(users))

	// Le richieste tus vanno all'handler dei caricamenti.
	// StripPrefix toglie "/files/" dal percorso: tusd vede solo
	// l'identificativo del caricamento (o niente, per crearne uno nuovo).
	// La seconda riga accetta anche "/files" senza la barra finale.
	mux.Handle("/files/", http.StripPrefix("/files/", uploads))
	mux.Handle("/files", http.StripPrefix("/files", uploads))

	log.Printf("server in ascolto su %s", addr)

	// ListenAndServe blocca il programma finché il server è attivo.
	// Ritorna solo in caso di errore (per esempio, porta già occupata):
	// log.Fatal stampa l'errore e chiude il programma.
	log.Fatal(http.ListenAndServe(addr, mux))
}
