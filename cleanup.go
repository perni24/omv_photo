// Pulizia della cartella dei caricamenti in corso: toglie i caricamenti
// abbandonati e i file rimasti da operazioni interrotte.
package main

import (
	"context"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/tus/tusd/v2/pkg/filestore"
	tusd "github.com/tus/tusd/v2/pkg/handler"
)

// abandonAfter è il tempo senza byte ricevuti dopo il quale un caricamento
// incompleto è considerato abbandonato. Vale anche per gli avanzi.
// time.Duration conta in nanosecondi; time.Hour è un'ora, quindi
// 7 * 24 * time.Hour sono 7 giorni.
const abandonAfter = 7 * 24 * time.Hour

// cleanupInterval è ogni quanto si ripete la pulizia mentre il server è attivo.
const cleanupInterval = time.Hour

// lockTimeout è quanto la pulizia aspetta al massimo il lucchetto di un
// caricamento. Se non lo ottiene, salta quel caricamento: ci riproverà
// alla pulizia successiva.
const lockTimeout = 5 * time.Second

// runPeriodicCleanup ripete cleanupUploads ogni cleanupInterval, per sempre.
// Va avviata in una goroutine (go runPeriodicCleanup(...)), altrimenti
// bloccherebbe chi la chiama.
func runPeriodicCleanup(store filestore.FileStore, locker tusd.Locker, dir string) {
	// Un Ticker manda un segnale sul suo canale C a ogni intervallo.
	// Un canale è un "tubo" tra goroutine: "for range ticker.C" aspetta
	// ogni segnale e, quando arriva, esegue il corpo del ciclo.
	// Il primo segnale arriva dopo un'ora: all'avvio la pulizia è già fatta.
	ticker := time.NewTicker(cleanupInterval)
	for range ticker.C {
		// Qui un errore non può fermare il programma, che sta già servendo
		// richieste: lo si scrive nel log e si riprova al giro successivo.
		if err := cleanupUploads(store, locker, dir); err != nil {
			log.Printf("pulizia non riuscita: %v", err)
		}
	}
}

// cleanupUploads guarda i file nella cartella dir e toglie quelli fermi
// da più di abandonAfter:
//   - caricamenti incompleti (file dei dati e .info);
//   - file dei dati senza .info;
//   - .info senza file dei dati;
//   - file di prova di checkLink.
//
// Non tocca mai un caricamento completo, non entra nelle sottocartelle e
// ignora ogni file con un nome che il programma non crea.
//
// Si chiama all'avvio e poi ogni ora, anche mentre il server riceve
// caricamenti: per questo, prima di cancellare un caricamento, prende il suo
// lucchetto dal locker (vedi cleanupUpload). Un problema su un singolo file
// va nel log e non ferma nulla; solo l'impossibilità di leggere la cartella
// è un errore.
func cleanupUploads(store filestore.FileStore, locker tusd.Locker, dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}

	// cutoff è l'istante di 7 giorni fa: un file modificato prima di
	// cutoff è "vecchio". Add con una durata negativa torna indietro.
	cutoff := time.Now().Add(-abandonAfter)

	for _, entry := range entries {
		name := entry.Name()

		// Solo file normali: niente cartelle (la pulizia non entra mai
		// nelle sottocartelle) e niente collegamenti simbolici.
		if !entry.Type().IsRegular() {
			continue
		}

		// switch senza valore: si esegue il primo case la cui condizione
		// è vera. È un modo più leggibile di scrivere if / else if.
		id, isInfo := strings.CutSuffix(name, ".info")
		switch {
		case isInfo && isUploadID(id):
			cleanupUpload(store, locker, dir, id, cutoff)
		case isUploadID(name):
			cleanupDataWithoutInfo(dir, name, cutoff)
		case strings.HasPrefix(name, linkTestPrefix):
			removeIfOld(filepath.Join(dir, name), cutoff)
		}
		// Ogni altro nome non l'ha creato il programma: non si tocca.
	}
	return nil
}

// cleanupUpload tratta il caricamento con il file "<id>.info".
func cleanupUpload(store filestore.FileStore, locker tusd.Locker, dir, id string, cutoff time.Time) {
	dataPath := filepath.Join(dir, id)
	infoPath := dataPath + ".info"

	// Il file dei dati non c'è: il .info è rimasto dopo uno spostamento
	// riuscito (os.Remove del .info fallito). Non serve più. Qui il lucchetto
	// non serve: senza file dei dati tusd risponde 404, quindi nessuna
	// richiesta può lavorare su questo caricamento.
	// Lstat dà le informazioni su un file senza seguire i collegamenti
	// simbolici; qui serve solo a sapere se il file esiste.
	if _, err := os.Lstat(dataPath); errors.Is(err, fs.ErrNotExist) {
		removeIfOld(infoPath, cutoff)
		return
	}

	// Primo controllo, senza lucchetto: quasi sempre il caricamento è
	// recente o completo, e non serve disturbare le richieste in corso.
	// "_" scarta il primo valore restituito, che qui non serve.
	if _, ok := abandonedUpload(store, dataPath, id, cutoff); !ok {
		return
	}

	// Il caricamento sembra abbandonato: prima di cancellarlo si prende il
	// suo lucchetto, lo stesso che tusd prende per ogni richiesta su questo
	// caricamento. Finché lo teniamo, nessuna richiesta può scrivere i dati
	// o spostare il file: una richiesta che arriva aspetta che lo lasciamo.
	lock, err := locker.NewLock(id)
	if err != nil {
		log.Printf("pulizia: caricamento %s saltato: %v", id, err)
		return
	}

	// WithTimeout crea un context che "scade" dopo lockTimeout: Lock smette
	// di aspettare e restituisce un errore. cancel libera le risorse del
	// context; con defer lo si chiama all'uscita dalla funzione.
	ctx, cancel := context.WithTimeout(context.Background(), lockTimeout)
	defer cancel()

	// Il secondo argomento di Lock è la funzione che il locker chiama se
	// un'altra richiesta chiede questo lucchetto mentre lo teniamo noi.
	// Non fa nulla: la pulizia lo tiene pochi millisecondi, e la richiesta
	// intanto aspetta (tusd aspetta fino a 20 secondi).
	if err := lock.Lock(ctx, func() {}); err != nil {
		log.Printf("pulizia: caricamento %s saltato, lucchetto non disponibile: %v", id, err)
		return
	}
	defer lock.Unlock()

	// Secondo controllo, con il lucchetto: tra il primo controllo e adesso
	// il telefono potrebbe aver ripreso il caricamento (nuovi byte, quindi
	// non è più vecchio) o averlo finito (file spostato).
	info, ok := abandonedUpload(store, dataPath, id, cutoff)
	if !ok {
		return
	}

	// Prima si toglie il file dei dati, poi il .info: se il programma si
	// fermasse in mezzo, resterebbe un .info senza dati, che la pulizia
	// successiva toglie.
	if err := os.Remove(dataPath); err != nil {
		log.Printf("pulizia: impossibile togliere %q: %v", dataPath, err)
		return
	}
	if err := os.Remove(infoPath); err != nil {
		log.Printf("pulizia: impossibile togliere %q: %v", infoPath, err)
	}
	log.Printf("pulizia: caricamento abbandonato tolto: id=%s nome=%q utente=%q ricevuti=%d di %d byte",
		id, info.MetaData["filename"], info.MetaData["user"], info.Offset, info.Size)
}

// abandonedUpload dice se il caricamento id è abbandonato: incompleto e
// senza byte ricevuti da prima di cutoff. Restituisce anche le sue
// informazioni (nome, utente, byte ricevuti), che servono per il log.
func abandonedUpload(store filestore.FileStore, dataPath, id string, cutoff time.Time) (tusd.FileInfo, bool) {
	// Come nel recupero: GetUpload legge il .info e ricava i byte ricevuti
	// (Offset) dalla dimensione del file dei dati.
	ctx := context.Background()
	upload, err := store.GetUpload(ctx, id)
	if err != nil {
		log.Printf("pulizia: caricamento %s ignorato: %v", id, err)
		return tusd.FileInfo{}, false
	}
	info, err := upload.GetInfo(ctx)
	if err != nil {
		log.Printf("pulizia: caricamento %s ignorato: %v", id, err)
		return tusd.FileInfo{}, false
	}

	// Completo: non si cancella mai. Se è ancora qui, il recupero non è
	// riuscito a spostarlo (per esempio l'utente non è più nell'elenco):
	// il file aspetta che la causa sia sistemata.
	if !info.SizeIsDeferred && info.Offset == info.Size {
		return tusd.FileInfo{}, false
	}

	// Incompleto: l'età si misura dal file dei dati, che cambia a ogni
	// byte ricevuto.
	fileInfo, err := os.Lstat(dataPath)
	if err != nil {
		log.Printf("pulizia: caricamento %s ignorato: %v", id, err)
		return tusd.FileInfo{}, false
	}
	if fileInfo.ModTime().After(cutoff) {
		return tusd.FileInfo{}, false
	}
	return info, true
}

// cleanupDataWithoutInfo tratta il file dei dati "<id>" se non ha il suo
// .info. Succede per un crash durante la creazione (tusd crea prima il file
// dei dati, vuoto, e poi il .info) oppure per un os.Remove fallito dopo lo
// spostamento: in quel caso la foto è già nella cartella finale, e togliere
// questo nome non la tocca, perché i dati restano finché ne esiste un nome.
// Non è mai un caricamento completo da salvare: il .info si toglie solo dopo
// uno spostamento riuscito.
func cleanupDataWithoutInfo(dir, id string, cutoff time.Time) {
	infoPath := filepath.Join(dir, id+".info")

	// Il .info c'è (o non si riesce a saperlo, per esempio per un errore
	// di permessi): se ne occupa cleanupUpload, oppure non si tocca nulla.
	if _, err := os.Lstat(infoPath); !errors.Is(err, fs.ErrNotExist) {
		return
	}
	removeIfOld(filepath.Join(dir, id), cutoff)
}

// removeIfOld toglie il file path se è stato modificato prima di cutoff.
// Restituisce true se l'ha tolto. Gli errori vanno solo nel log.
func removeIfOld(path string, cutoff time.Time) bool {
	fileInfo, err := os.Lstat(path)
	if err != nil {
		log.Printf("pulizia: %q ignorato: %v", path, err)
		return false
	}

	// ModTime è la data dell'ultima modifica. Se è dopo cutoff il file è
	// recente: si lascia stare.
	if fileInfo.ModTime().After(cutoff) {
		return false
	}

	if err := os.Remove(path); err != nil {
		log.Printf("pulizia: impossibile togliere %q: %v", path, err)
		return false
	}
	// Format usa una data di esempio fissa (2 gennaio 2006, 15:04) per
	// descrivere il formato: "2006-01-02 15:04" dà per esempio "2026-11-28 09:30".
	log.Printf("pulizia: tolto %q (ultima modifica %s)",
		path, fileInfo.ModTime().Format("2006-01-02 15:04"))
	return true
}

// isUploadID dice se name ha la forma degli id creati da tusd:
// 32 caratteri esadecimali minuscoli (0-9, a-f).
func isUploadID(name string) bool {
	if len(name) != 32 {
		return false
	}
	for _, r := range name {
		isHex := (r >= '0' && r <= '9') || (r >= 'a' && r <= 'f')
		if !isHex {
			return false
		}
	}
	return true
}
