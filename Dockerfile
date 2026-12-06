# Immagine di omv_photo. Non compila nulla: copia il programma già compilato
# sul PC da build.sh (dist/omv_photo), così il NAS fa solo una copia.
# Sul NAS questo file e il programma stanno nella cartella del compose,
# e il plugin compose di OMV costruisce l'immagine con il pulsante "Build".

# Immagine di partenza: alpine, l'ultima versione 3.x. Al programma, che è
# statico, serve pochissimo; alpine dà una shell per guardare dentro il
# container (docker exec -it omv_photo sh).
FROM alpine:3

# Copia il programma nell'immagine, in /app.
# --chmod=755 (rwxr-xr-x) lo rende eseguibile da chiunque, anche
# dall'utente 1003 del compose: copiando il file sul NAS dalla condivisione
# di rete, il permesso di esecuzione potrebbe essersi perso.
COPY --chmod=755 omv_photo /app/omv_photo

# Documenta la porta su cui il programma ascolta (non la apre da sola:
# la collega al NAS la riga "ports" del compose).
EXPOSE 8080

# Il comando eseguito all'avvio del container.
ENTRYPOINT ["/app/omv_photo"]
