// Programma principale di omv_photo: avvia il server web.
package main

import (
	"embed"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	// Import "vuoto" (con _ davanti): non si usa nessun nome del pacchetto,
	// serve solo il suo effetto. time/tzdata include nel programma le tabelle
	// dei fusi orari (circa 450 KB), che l'immagine alpine non contiene.
	// Così, con TZ=Europe/Rome nel compose, gli orari dei log sono quelli
	// italiani, ora legale compresa.
	_ "time/tzdata"
)

// addr è l'indirizzo su cui il server ascolta.
// ":8080" significa: porta 8080, su tutte le interfacce di rete.
const addr = ":8080"

// dataDirEnvVar è il nome della variabile d'ambiente con il percorso della
// cartella principale, che contiene la cartella di ogni utente e quella dei
// caricamenti in corso. Sul NAS è il volume montato da Docker.
const dataDirEnvVar = "OMV_PHOTO_DATA_DIR"

// defaultDataDir è la cartella principale usata se la variabile non è
// impostata: "data" dentro il progetto, per lo sviluppo.
const defaultDataDir = "data"

// uploadsDirName è il nome della cartella dei caricamenti in corso, dentro
// la cartella principale. Il punto davanti la rende nascosta, e nessun
// utente può chiamarsi così (i nomi utente non ammettono il punto).
// Stare dentro la cartella principale la tiene sullo stesso disco e nello
// stesso volume Docker delle cartelle degli utenti (vedi moveNoOverwrite).
const uploadsDirName = ".uploads"

// staticFiles contiene la cartella static/, inclusa nel binario
// al momento della compilazione grazie alla direttiva go:embed.
//
//go:embed static
var staticFiles embed.FS

func main() {
	// La umask è una "maschera" che il sistema applica a ogni file o
	// cartella creati dal programma: toglie i permessi indicati. 0o002
	// toglie solo la scrittura a "tutti gli altri". Così i file di tusd
	// (0o664) restano rw-rw-r-- e le nostre cartelle (0o775) rwxrwxr-x:
	// il gruppo "users" di OMV può scrivere. Senza, la umask predefinita
	// del container (di solito 0o022) toglierebbe la scrittura al gruppo.
	// Deve stare all'inizio, prima di creare qualsiasi file.
	syscall.Umask(0o002)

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

	// Cartella principale dalla variabile d'ambiente (vedi loadDataDir).
	// Se non esiste, il programma si ferma qui.
	dataDir, err := loadDataDir()
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("cartella principale: %s", dataDir)

	// filepath.Join unisce i pezzi di un percorso con il separatore giusto:
	// "data" e ".uploads" diventano "data/.uploads".
	uploadDir := filepath.Join(dataDir, uploadsDirName)

	uploads, err := newUploadHandler(uploadDir, dataDir, users, "/files/")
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

// loadDataDir legge il percorso della cartella principale dalla variabile
// d'ambiente (o usa defaultDataDir) e controlla che esista già.
//
// Non la crea mai: se sul NAS il percorso fosse sbagliato (diverso da quello
// del volume Docker), crearla vorrebbe dire salvare le foto dentro il
// container, che le perderebbe quando viene ricreato. Meglio non partire.
func loadDataDir() (string, error) {
	dir := os.Getenv(dataDirEnvVar)
	if dir == "" {
		dir = defaultDataDir
	}

	// Stat dà le informazioni sul percorso; un errore vuol dire, di solito,
	// che non esiste.
	info, err := os.Stat(dir)
	if err != nil {
		return "", fmt.Errorf("cartella principale %q non disponibile: %w "+
			"(deve esistere già: sul NAS è il volume montato da Docker, "+
			"in sviluppo si crea con \"mkdir %s\"; il percorso si cambia con %s)",
			dir, err, dir, dataDirEnvVar)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%s: %q non è una cartella", dataDirEnvVar, dir)
	}
	return dir, nil
}
