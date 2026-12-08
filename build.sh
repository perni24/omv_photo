#!/bin/sh
# Compila omv_photo per il NAS e mette il risultato in dist/.
# Uso, dalla cartella del progetto: ./build.sh
# Lo usa anche GitHub Actions per i rilasci (.github/workflows/release.yml):
# sul PC serve a controllare che tutto compili prima di pubblicare un tag.

# -e: se un comando fallisce, lo script si ferma subito (niente programma
#     compilato a metà o con controlli non passati).
# -u: usare una variabile non definita è un errore (evita errori di battitura).
set -eu

# Lavora sempre nella cartella dello script, anche se lo si lancia da un'altra.
# $0 è il percorso dello script; dirname ne tiene solo la cartella.
cd "$(dirname "$0")"

# Gli stessi controlli richiesti per ogni modifica (vedi AGENTS.md):
# gofmt -l elenca i file non formattati; se l'elenco non è vuoto ci si ferma.
unformatted=$(gofmt -l .)
if [ -n "$unformatted" ]; then
	echo "File non formattati con gofmt:" >&2
	echo "$unformatted" >&2
	exit 1
fi
go vet ./...

mkdir -p dist

# Le variabili scritte prima di "go build" valgono solo per quel comando:
#   CGO_ENABLED=0  programma statico: non usa le librerie C del PC, quindi
#                  gira anche su alpine, che quelle librerie non le ha.
#   GOOS=linux     sistema operativo del NAS.
#   GOARCH=amd64   processore del NAS (Intel Celeron N3050, 64 bit).
#   GOAMD64=v1     livello di istruzioni più compatibile: il Celeron N3050
#                  non ha le istruzioni AVX dei livelli più alti.
# Opzioni di go build:
#   -trimpath      toglie dal programma i percorsi del PC (/home/...).
#   -ldflags="-s -w"  toglie le informazioni per il debugger: il programma
#                  è più piccolo; i messaggi di errore restano leggibili.
#   -o             dove scrivere il programma compilato.
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GOAMD64=v1 \
	go build -trimpath -ldflags="-s -w" -o dist/omv_photo .

# Il Dockerfile va accanto al programma: così dist/ contiene esattamente
# ciò che serve per costruire l'immagine (docker build dist/).
cp Dockerfile dist/

echo "Pronto in dist/: omv_photo e Dockerfile."
echo "Per pubblicare una versione: git tag vX.Y.Z e git push origin vX.Y.Z"
