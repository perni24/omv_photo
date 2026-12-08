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
	"slices"
	"strings"

	"github.com/tus/tusd/v2/pkg/filestore"
	tusd "github.com/tus/tusd/v2/pkg/handler"
	"github.com/tus/tusd/v2/pkg/memorylocker"
	// tusd usa questa versione di slog, non "log/slog" della libreria
	// standard: il logger passato a tusd deve essere di questo tipo.
	"golang.org/x/exp/slog"
)

// mediaDirName è il nome della sottocartella, dentro la cartella di ogni
// utente, in cui finiscono foto e video.
const mediaDirName = "media"

// linkTestPrefix è l'inizio del nome dei file di prova creati da checkLink.
// Lo usa anche la pulizia (cleanup.go) per riconoscere quelli rimasti
// dopo un crash.
const linkTestPrefix = ".prova-link-"

// userMediaDir restituisce la cartella in cui salvare i file di un utente:
// dataDir/<utente>/media. È l'unico punto in cui si costruisce questo
// percorso: chi crea le cartelle all'avvio e chi sposta i file la usano
// entrambi, così non possono mai indicare cartelle diverse.
// user deve essere un nome già controllato (presente nell'elenco).
func userMediaDir(dataDir, user string) string {
	return filepath.Join(dataDir, user, mediaDirName)
}

// newUploadHandler crea l'handler che riceve i caricamenti tus
// e li scrive nella cartella dir man mano che i dati arrivano.
// A caricamento completato il file viene spostato nella cartella
// dell'utente, dataDir/<utente>/media. dataDir è la cartella principale
// (vedi loadDataDir in main.go) e deve già esistere; dir sta dentro di essa
// (dataDir/.uploads). users è l'elenco degli utenti ammessi,
// già controllato da loadUsers.
// basePath è l'indirizzo a cui l'handler è montato (per esempio "/files/"):
// tusd lo usa per costruire l'indirizzo di ogni caricamento.
func newUploadHandler(dir, dataDir string, users []string, basePath string) (*tusd.Handler, error) {
	// Le cartelle devono esistere già: tusd scrive in dir,
	// onUploadFinished sposta i file nelle cartelle degli utenti.
	// MkdirAll le crea se mancano, e non fa nulla se ci sono già.
	// 0o775 (rwxrwxr-x): proprietario e gruppo possono scrivere, gli altri
	// solo leggere. Con il gruppo "users" di OMV, tutti gli utenti OMV
	// possono gestire i file dalle condivisioni (vedi la umask in main.go).
	// Sono gli stessi permessi che tusd usa per i suoi file (0o664).
	if err := os.MkdirAll(dir, 0o775); err != nil {
		return nil, err
	}

	for _, user := range users {
		// MkdirAll crea anche le cartelle intermedie: con dataDir/luca/media
		// crea, se mancano, sia dataDir/luca sia dataDir/luca/media.
		userDir := userMediaDir(dataDir, user)
		if err := os.MkdirAll(userDir, 0o775); err != nil {
			return nil, err
		}

		// Prova generale dello spostamento verso la cartella di ogni utente,
		// prima di accettare caricamenti. Una prova per utente: se un giorno
		// le cartelle degli utenti stessero su dischi diversi, il problema
		// emergerebbe qui.
		// %w "impacchetta" l'errore originale dentro il messaggio nuovo:
		// nel log si leggono sia la spiegazione sia la causa precisa.
		if err := checkLink(dir, userDir); err != nil {
			return nil, fmt.Errorf("impossibile spostare i file da %q a %q "+
				"(le due cartelle devono stare sullo stesso disco, il disco deve "+
				"supportare gli hard link e servono i permessi di scrittura): %w",
				dir, userDir, err)
		}
	}

	// Il filestore scrive su disco: per ogni caricamento un file
	// con i dati ricevuti e un file .info con i metadati.
	store := filestore.New(dir)

	// Recupero dei caricamenti completi ma non ancora spostati.
	// Si fa qui, prima che il server accetti richieste.
	if err := recoverUploads(store, dir, dataDir, users); err != nil {
		return nil, err
	}

	// Il locker impedisce a due richieste di lavorare insieme sullo stesso
	// caricamento. Se ne arriva una nuova (per esempio il telefono riprova
	// dopo una disconnessione), chiede a quella vecchia di fermarsi.
	// I lucchetti stanno in memoria: basta, perché l'app è un solo processo.
	// Lo usa anche la pulizia, per non cancellare un caricamento mentre
	// una richiesta ci sta lavorando.
	locker := memorylocker.New()

	// Pulizia dei caricamenti abbandonati e degli avanzi (vedi cleanup.go).
	// Viene dopo il recupero: i caricamenti completi sono già stati spostati,
	// e quelli rimasti (per esempio di un utente tolto) la pulizia non li tocca.
	if err := cleanupUploads(store, locker, dir); err != nil {
		return nil, err
	}

	// Da qui in poi la pulizia si ripete ogni ora, in parallelo al server.
	// "go" avvia la funzione in una goroutine: un'attività che va avanti
	// per conto suo, mentre newUploadHandler continua e ritorna subito.
	go runPeriodicCleanup(store, locker, dir)

	// Il composer riunisce i componenti che tusd usa per l'archiviazione.
	composer := tusd.NewStoreComposer()
	store.UseIn(composer)
	locker.UseIn(composer)

	// MaxSize non è impostato (vale 0): nessun limite di dimensione.
	return tusd.NewHandler(tusd.Config{
		BasePath:      basePath,
		StoreComposer: composer,
		// Logger con cui tusd scrive i suoi messaggi. Ogni messaggio ha un
		// livello (INFO, WARN, ERROR). Le righe INFO (circa 8 per ogni file
		// caricato) non servono: Level: LevelWarn tiene solo WARN ed ERROR,
		// per esempio quando una connessione cade a metà. Le nostre righe
		// (log.Printf) non passano da qui e restano tutte.
		// TextHandler scrive le righe come "chiave=valore" su os.Stderr,
		// dove scrive anche log.Printf.
		Logger: slog.New(slog.NewTextHandler(os.Stderr,
			&slog.HandlerOptions{Level: slog.LevelWarn})),
		// tusd di serie attiva tutte le operazioni del protocollo. Queste due
		// non le usiamo e si spengono: ciò che non serve non resta aperto.
		// - Download (GET /files/<id>): restituirebbe i byte ricevuti finora
		//   di un caricamento in corso.
		// - Annullamento (DELETE /files/<id>): cancellerebbe un caricamento,
		//   anche uno completo non ancora spostato (per esempio dopo un 422),
		//   contro la regola che i completi non si cancellano mai.
		// Con le rotte spente tusd risponde 405 Method Not Allowed.
		DisableDownload:    true,
		DisableTermination: true,
		// Rifiuta i caricamenti a pezzi da riunire (concatenazione):
		// per unirli il NAS ricopierebbe tutti i dati, e ogni pezzo completato
		// farebbe scattare onUploadFinished come se fosse un file intero.
		DisableConcatenation: true,
		// CORS (Cross-Origin Resource Sharing) è il meccanismo con cui un
		// server permette a pagine di ALTRI siti di mandargli richieste.
		// tusd di serie lo permette a qualunque sito: una pagina estranea,
		// aperta da un telefono della rete di casa, potrebbe caricare file
		// sul NAS. La nostra pagina sta allo stesso indirizzo delle rotte tus
		// (stessa "origine"), quindi CORS non le serve: si spegne.
		// tusd non manda più le intestazioni CORS, e senza di esse il browser
		// blocca le richieste tus partite da altri siti.
		Cors: &tusd.CorsConfig{Disable: true},
		// tusd chiama questa funzione alla creazione di ogni caricamento
		// (richiesta POST), prima di creare qualsiasi file.
		// Come per la callback sotto, una closure le passa anche users.
		PreUploadCreateCallback: func(event tusd.HookEvent) (tusd.HTTPResponse, tusd.FileInfoChanges, error) {
			return checkUploadUser(event, users)
		},
		// tusd chiama questa funzione quando un caricamento è completo,
		// prima di rispondere al browser. tusd le passa solo l'evento,
		// ma onUploadFinished ha bisogno anche di dataDir e users: per questo
		// si passa una funzione anonima che li "ricorda" (closure)
		// e chiama onUploadFinished con tutti e tre.
		PreFinishResponseCallback: func(event tusd.HookEvent) (tusd.HTTPResponse, error) {
			return onUploadFinished(event, dataDir, users)
		},
	})
}

// checkUploadUser viene chiamata da tusd alla creazione di un caricamento.
// Se il metadato "user" non è uno degli utenti configurati, restituisce un
// errore: tusd non crea il caricamento e il browser non invia nessun byte
// del file.
//
// FileInfoChanges permetterebbe di modificare il caricamento prima di
// crearlo: qui non serve, quindi resta vuota, come HTTPResponse.
func checkUploadUser(event tusd.HookEvent, users []string) (tusd.HTTPResponse, tusd.FileInfoChanges, error) {
	user := event.Upload.MetaData["user"]
	if !slices.Contains(users, user) {
		log.Printf("caricamento rifiutato: utente non valido %q (nome=%q)",
			user, event.Upload.MetaData["filename"])
		// 403 Forbidden: "non autorizzato a farlo". È un 4xx, quindi
		// tus-js-client non riprova: un utente sbagliato resta sbagliato.
		return tusd.HTTPResponse{}, tusd.FileInfoChanges{}, tusd.NewError("ERR_INVALID_USER",
			"utente non valido", http.StatusForbidden)
	}
	return tusd.HTTPResponse{}, tusd.FileInfoChanges{}, nil
}

// onUploadFinished viene chiamata da tusd a caricamento completato:
// completa il caricamento con finishUpload e scrive l'esito nel log.
//
// Se restituisce un errore, tusd risponde al browser con un errore
// invece che con "completato". HTTPResponse permette di aggiungere
// qualcosa alla risposta: qui non serve, quindi resta vuota.
func onUploadFinished(event tusd.HookEvent, dataDir string, users []string) (tusd.HTTPResponse, error) {
	info := event.Upload

	dst, err := finishUpload(info, dataDir, users)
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
// nella cartella dell'utente con il nome ripulito e toglie il suo .info.
// Restituisce il percorso finale. La usano sia onUploadFinished
// (caricamento appena finito) sia recoverUploads (recupero all'avvio).
func finishUpload(info tusd.FileInfo, dataDir string, users []string) (string, error) {
	// MetaData contiene i metadati inviati dal browser. Non sono fidati.
	// L'utente è già stato controllato alla creazione, ma si ricontrolla:
	// nel frattempo potrebbe essere stato tolto dall'elenco. Solo un nome
	// dell'elenco, controllato da loadUsers, può diventare un percorso.
	user := info.MetaData["user"]
	if !slices.Contains(users, user) {
		return "", fmt.Errorf("utente non valido %q", user)
	}
	userDir := userMediaDir(dataDir, user)

	// sanitizeFilename (in filename.go) ricava dal nome uno sicuro.
	filename := sanitizeFilename(info.MetaData["filename"])

	// Percorso del file con i dati ricevuti, scelto dal filestore
	// (per esempio "data/0a8743ea...").
	src := info.Storage[filestore.StorageKeyPath]

	dst, err := moveNoOverwrite(src, userDir, filename)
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
func recoverUploads(store filestore.FileStore, dir, dataDir string, users []string) error {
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

		dst, err := finishUpload(info, dataDir, users)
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
	// Al posto dell'asterisco CreateTemp mette la parte casuale.
	f, err := os.CreateTemp(dir, linkTestPrefix+"*")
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
			// Nome occupato. Di solito da un altro file, ma può essere
			// occupato da src stesso: succede se il programma si è fermato
			// dopo os.Link e prima di os.Remove, in un giro precedente
			// (vedi recoverUploads). In quel caso il file è già spostato:
			// creare "nome (1).ext" darebbe un doppione.
			same, sameErr := sameFile(src, dst)
			if sameErr != nil {
				return "", sameErr
			}
			if !same {
				continue // occupato da un altro file: si prova il successivo
			}
			// Già spostato: si prosegue togliendo il nome temporaneo.
		} else if err != nil {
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

// sameFile dice se a e b sono due nomi dello stesso file su disco
// (due hard link), cioè se puntano agli stessi dati.
//
// os.Lstat legge le informazioni del nome senza seguire i collegamenti
// simbolici: un collegamento simbolico verso src, creato da fuori, non
// conta come "stesso file". os.SameFile confronta disco e numero del file
// (inode): due nomi con lo stesso inode sono lo stesso file.
func sameFile(a, b string) (bool, error) {
	infoA, err := os.Lstat(a)
	if err != nil {
		return false, err
	}
	infoB, err := os.Lstat(b)
	if err != nil {
		return false, err
	}
	return os.SameFile(infoA, infoB), nil
}
