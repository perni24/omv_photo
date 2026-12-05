// Gestione dei caricamenti con il protocollo tus.
package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/tus/tusd/v2/pkg/filestore"
	tusd "github.com/tus/tusd/v2/pkg/handler"
	"github.com/tus/tusd/v2/pkg/memorylocker"
)

// newUploadHandler crea l'handler che riceve i caricamenti tus
// e li scrive nella cartella dir man mano che i dati arrivano.
// A caricamento completato il file viene spostato in finalDir.
// basePath è l'indirizzo a cui l'handler è montato (per esempio "/files/"):
// tusd lo usa per costruire l'indirizzo di ogni caricamento.
func newUploadHandler(dir, finalDir, basePath string) (*tusd.Handler, error) {
	// Le cartelle devono esistere già: tusd scrive in dir,
	// onUploadFinished sposta i file in finalDir.
	// MkdirAll le crea se mancano, e non fa nulla se ci sono già.
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(finalDir, 0o755); err != nil {
		return nil, err
	}

	// Prova generale dello spostamento, prima di accettare caricamenti.
	// %w "impacchetta" l'errore originale dentro il messaggio nuovo:
	// nel log si leggono sia la spiegazione sia la causa precisa.
	if err := checkLink(dir, finalDir); err != nil {
		return nil, fmt.Errorf("impossibile spostare i file da %q a %q "+
			"(le due cartelle devono stare sullo stesso disco, il disco deve "+
			"supportare gli hard link e servono i permessi di scrittura): %w",
			dir, finalDir, err)
	}

	// Il filestore scrive su disco: per ogni caricamento un file
	// con i dati ricevuti e un file .info con i metadati.
	store := filestore.New(dir)

	// Recupero dei caricamenti completi ma non ancora spostati.
	// Si fa qui, prima che il server accetti richieste.
	if err := recoverUploads(store, dir, finalDir); err != nil {
		return nil, err
	}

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
		// Rifiuta i caricamenti a pezzi da riunire (concatenazione):
		// per unirli il NAS ricopierebbe tutti i dati, e ogni pezzo completato
		// farebbe scattare onUploadFinished come se fosse un file intero.
		DisableConcatenation: true,
		// tusd chiama questa funzione quando un caricamento è completo,
		// prima di rispondere al browser. tusd le passa solo l'evento,
		// ma onUploadFinished ha bisogno anche di finalDir: per questo
		// si passa una funzione anonima che "ricorda" finalDir (closure)
		// e chiama onUploadFinished con entrambi.
		PreFinishResponseCallback: func(event tusd.HookEvent) (tusd.HTTPResponse, error) {
			return onUploadFinished(event, finalDir)
		},
	})
}

// onUploadFinished viene chiamata da tusd a caricamento completato:
// completa il caricamento con finishUpload e scrive l'esito nel log.
//
// Se restituisce un errore, tusd risponde al browser con un errore
// invece che con "completato". HTTPResponse permette di aggiungere
// qualcosa alla risposta: qui non serve, quindi resta vuota.
func onUploadFinished(event tusd.HookEvent, finalDir string) (tusd.HTTPResponse, error) {
	info := event.Upload

	dst, err := finishUpload(info, finalDir)
	if err != nil {
		// I dettagli (percorsi e causa) vanno solo nel log del server.
		log.Printf("spostamento non riuscito: id=%s nome=%q errore=%v",
			info.ID, info.MetaData["filename"], err)
		// Al browser si risponde con 422 e un messaggio senza percorsi.
		// Deve essere un 4xx: tus-js-client non riprova gli errori 4xx
		// (tranne 409 e 423). Con un 5xx riproverebbe, troverebbe il
		// caricamento completo e direbbe "completato" per un file mai spostato.
		// Il file resta completo nella cartella temporanea.
		return tusd.HTTPResponse{}, tusd.NewError("ERR_SAVE_FAILED",
			"file ricevuto ma non salvato nella cartella finale",
			http.StatusUnprocessableEntity)
	}

	// %q stampa i testi tra virgolette e rende visibili i caratteri speciali
	// (per esempio un "a capo"), così il nome originale non può falsare il log.
	log.Printf("caricamento completato: id=%s nome=%q salvato=%q tipo=%q dimensione=%d",
		info.ID, info.MetaData["filename"], dst, info.MetaData["filetype"], info.Size)
	return tusd.HTTPResponse{}, nil
}

// finishUpload completa un caricamento ricevuto per intero: sposta il file
// nella cartella finale con il nome ripulito e toglie il suo .info.
// Restituisce il percorso finale. La usano sia onUploadFinished
// (caricamento appena finito) sia recoverUploads (recupero all'avvio).
func finishUpload(info tusd.FileInfo, finalDir string) (string, error) {
	// MetaData contiene i metadati inviati dal browser. Non sono fidati:
	// sanitizeFilename (in filename.go) ricava dal nome uno sicuro.
	filename := sanitizeFilename(info.MetaData["filename"])

	// Percorso del file con i dati ricevuti, scelto dal filestore
	// (per esempio "data/0a8743ea...").
	src := info.Storage[filestore.StorageKeyPath]

	dst, err := moveNoOverwrite(src, finalDir, filename)
	if err != nil {
		return "", err
	}

	// Il .info non serve più (dopo lo spostamento tusd risponde comunque 404).
	// Toglierlo subito lascia nella cartella temporanea solo i caricamenti
	// non ancora spostati, cioè quelli che recoverUploads deve guardare.
	// Se non ci si riesce il file è comunque salvo: si segnala nel log.
	infoPath := info.Storage[filestore.StorageKeyInfoPath]
	if err := os.Remove(infoPath); err != nil {
		log.Printf("file salvato in %q, ma non è stato possibile togliere %q: %v", dst, infoPath, err)
	}
	return dst, nil
}

// recoverUploads cerca nella cartella dir i caricamenti ricevuti per intero
// ma non ancora spostati, e li completa con finishUpload. Succede se il
// programma si è fermato tra l'ultimo byte e lo spostamento, oppure se lo
// spostamento era fallito (errore ERR_SAVE_FAILED) e la causa è stata sistemata.
//
// Va chiamata prima che il server accetti richieste: così nessun caricamento
// è in corso, e il recupero non può spostare un file che la callback sta già
// spostando. Un problema su un singolo caricamento va nel log e non ferma
// l'avvio; solo l'impossibilità di leggere la cartella è un errore.
func recoverUploads(store filestore.FileStore, dir, finalDir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}

	// Le funzioni di tusd chiedono un "context", che serve a interrompere
	// un'operazione (per esempio se il browser chiude la connessione).
	// All'avvio non c'è nessuna richiesta: Background è un context vuoto,
	// senza limiti.
	ctx := context.Background()

	for _, entry := range entries {
		// Ogni caricamento ha un file "<id>.info": si parte da quelli.
		// CutSuffix toglie ".info" dalla fine del nome e dice se c'era.
		id, isInfo := strings.CutSuffix(entry.Name(), ".info")
		if !isInfo || entry.IsDir() {
			continue
		}

		// GetUpload legge il .info e controlla che esista il file dei dati;
		// i byte ricevuti (Offset) li ricava dalla dimensione di quel file.
		upload, err := store.GetUpload(ctx, id)
		if err != nil {
			log.Printf("recupero: caricamento %s ignorato: %v", id, err)
			continue
		}
		info, err := upload.GetInfo(ctx)
		if err != nil {
			log.Printf("recupero: caricamento %s ignorato: %v", id, err)
			continue
		}

		// Incompleto (o con dimensione non ancora nota): non è compito
		// del recupero. Il browser può ancora riprenderlo.
		if info.SizeIsDeferred || info.Offset != info.Size {
			continue
		}

		dst, err := finishUpload(info, finalDir)
		if err != nil {
			log.Printf("recupero non riuscito: id=%s nome=%q errore=%v",
				id, info.MetaData["filename"], err)
			continue
		}
		log.Printf("recuperato: id=%s nome=%q salvato=%q", id, info.MetaData["filename"], dst)
	}
	return nil
}

// checkLink verifica che si possano spostare file da dir a finalDir con
// os.Link, come fa moveNoOverwrite. Usa un file di prova vuoto e poi lo
// cancella. Serve a scoprire all'avvio i problemi di configurazione
// (dischi diversi, hard link non supportati, permessi) invece che
// al primo caricamento.
func checkLink(dir, finalDir string) error {
	// CreateTemp crea un file vuoto con un nome nuovo e casuale
	// (per esempio ".prova-link-123456"): non può toccare file esistenti.
	f, err := os.CreateTemp(dir, ".prova-link-*")
	if err != nil {
		return err
	}
	src := f.Name()
	f.Close() // il file serve solo vuoto: lo si chiude subito

	// defer esegue os.Remove(src) all'uscita dalla funzione,
	// qualunque return venga eseguito: il file di prova sparisce sempre.
	defer os.Remove(src)

	dst := filepath.Join(finalDir, filepath.Base(src))
	if err := os.Link(src, dst); err != nil {
		return err
	}
	return os.Remove(dst)
}

// moveNoOverwrite sposta il file src nella cartella dir con il nome name,
// senza mai sovrascrivere un file esistente: se name è occupato prova
// "nome (1).ext", "nome (2).ext", ... Restituisce il percorso finale.
//
// src e dir devono stare sullo stesso file system: os.Link non funziona
// tra dischi diversi.
func moveNoOverwrite(src, dir, name string) (string, error) {
	ext := filepath.Ext(name)             // per esempio ".jpg"
	stem := strings.TrimSuffix(name, ext) // per esempio "foto"

	// Ciclo senza condizione di fine: si esce con un return.
	for n := 0; ; n++ {
		candidate := name
		if n > 0 {
			candidate = fmt.Sprintf("%s (%d)%s", stem, n, ext)
		}
		dst := filepath.Join(dir, candidate)

		// os.Link crea un secondo nome (dst) per lo stesso file (src),
		// senza copiare i dati. Se dst esiste già, fallisce con fs.ErrExist
		// e non tocca nulla. Controllo e creazione sono un'unica operazione
		// (atomica): due caricamenti che finiscono insieme non possono
		// prendere lo stesso nome.
		err := os.Link(src, dst)
		if errors.Is(err, fs.ErrExist) {
			continue // nome occupato: si prova il successivo
		}
		if err != nil {
			return "", err
		}

		// Ora il file ha due nomi: si toglie quello temporaneo.
		// Se non ci si riesce, il file è comunque salvato per intero in dst:
		// si segnala nel log e il caricamento conta come riuscito.
		// Il nome rimasto in src lo toglierà la pulizia automatica.
		if err := os.Remove(src); err != nil {
			log.Printf("file salvato in %q, ma non è stato possibile togliere %q: %v", dst, src, err)
		}
		return dst, nil
	}
}
