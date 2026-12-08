# Immagine di omv_photo. Non compila nulla: copia il programma già compilato
# da build.sh (dist/omv_photo).
# La costruisce GitHub Actions a ogni tag di versione e la pubblica su
# ghcr.io (vedi .github/workflows/release.yml); il NAS la scarica già pronta.

# Immagine di partenza: alpine, l'ultima versione 3.x. Al programma, che è
# statico, serve pochissimo; alpine dà una shell per guardare dentro il
# container (docker exec -it omv_photo sh).
FROM alpine:3

# Etichetta: un'informazione attaccata all'immagine, che non cambia nulla
# del suo contenuto. Dice dove si trova il codice da cui è nata: GitHub la
# usa per collegare l'immagine al repository.
LABEL org.opencontainers.image.source=https://github.com/perni24/omv_photo

# Copia il programma nell'immagine, in /app.
# --chmod=755 (rwxr-xr-x) lo rende eseguibile da chiunque, anche
# dall'utente 1003 del compose, qualunque permesso avesse il file copiato.
COPY --chmod=755 omv_photo /app/omv_photo

# Documenta la porta su cui il programma ascolta (non la apre da sola:
# la collega al NAS la riga "ports" del compose).
EXPOSE 8080

# Il comando eseguito all'avvio del container.
ENTRYPOINT ["/app/omv_photo"]
