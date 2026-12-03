// Gestione dei caricamenti con il protocollo tus.
package main

import (
	"log"
	"os"

	"github.com/tus/tusd/v2/pkg/filestore"
	tusd "github.com/tus/tusd/v2/pkg/handler"
	"github.com/tus/tusd/v2/pkg/memorylocker"
)

// newUploadHandler crea l'handler che riceve i caricamenti tus
// e li scrive nella cartella dir man mano che i dati arrivano.
// basePath è l'indirizzo a cui l'handler è montato (per esempio "/files/"):
// tusd lo usa per costruire l'indirizzo di ogni caricamento.
func newUploadHandler(dir, basePath string) (*tusd.Handler, error) {
	// tusd richiede che la cartella esista già.
	// MkdirAll la crea se manca, e non fa nulla se c'è già.
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}

	// Il filestore scrive su disco: per ogni caricamento un file
	// con i dati ricevuti e un file .info con i metadati.
	store := filestore.New(dir)

	// Il composer riunisce i componenti che tusd usa per l'archiviazione.
	composer := tusd.NewStoreComposer()
	store.UseIn(composer)

	// Il locker impedisce a due richieste di lavorare insieme sullo stesso
	// caricamento. Se ne arriva una nuova (per esempio il telefono riprova
	// dopo una disconnessione), chiede a quella vecchia di fermarsi.
	// I lucchetti stanno in memoria: basta, perché l'app è un solo processo.
	locker := memorylocker.New()
	locker.UseIn(composer)

	// MaxSize non è impostato (vale 0): nessun limite di dimensione.
	return tusd.NewHandler(tusd.Config{
		BasePath:      basePath,
		StoreComposer: composer,
		// tusd chiama questa funzione quando un caricamento è completo,
		// prima di rispondere al browser.
		PreFinishResponseCallback: onUploadFinished,
	})
}

// onUploadFinished viene chiamata da tusd a caricamento completato.
// Per ora scrive solo una riga nel log; più avanti sposterà il file
// nella cartella finale.
//
// Se restituisse un errore, tusd risponderebbe al browser con un errore
// invece che con "completato". HTTPResponse permette di aggiungere
// qualcosa alla risposta: qui non serve, quindi resta vuota.
func onUploadFinished(event tusd.HookEvent) (tusd.HTTPResponse, error) {
	info := event.Upload
	// MetaData contiene i metadati inviati dal browser. Non sono fidati:
	// sanitizeFilename (in filename.go) ricava dal nome uno sicuro.
	filename := sanitizeFilename(info.MetaData["filename"])
	// %q stampa i testi tra virgolette e rende visibili i caratteri speciali
	// (per esempio un "a capo"), così il nome originale non può falsare il log.
	log.Printf("caricamento completato: id=%s nome=%q pulito=%q tipo=%q dimensione=%d",
		info.ID, info.MetaData["filename"], filename, info.MetaData["filetype"], info.Size)
	return tusd.HTTPResponse{}, nil
}
