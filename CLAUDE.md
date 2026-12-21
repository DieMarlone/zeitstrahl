# Zeitstrahl

Musik-Partyspiel: Song hören, Jahr schätzen, in den Zeitstrahl einsortieren. Ein Go-Server als eine Binary mit allen Web-Dateien eingebettet. Gespielt wird über den Spotify-Account des Hosts (Premium), Mitspieler brauchen nur ein Handy mit Browser.

Anforderungen mit Nummern (F-xx): `ANFORDERUNGEN.md`. Bedienung, Installation, Updates: `README.md`.

## Arbeitsweise

- Antworte auf Deutsch, kurz, direkt. Wenn eine Idee schlecht ist, sag es.
- Vor größeren Entscheidungen (neue Abhängigkeit, Struktur ändern, Datenformat ändern) erst fragen.
- Code-Kommentare nur, wo nötig, und keine, die nach KI klingen. Bezeichner und Kommentare auf Deutsch, wie im restlichen Code.
- Ich benutze vim, nicht nano.
- Befehle für Server, Dateirechte, Deployment erst zeigen, ich führe sie aus bzw. gebe sie frei.
- Zugangsdaten (Spotify, GitHub-Token) gebe ich selbst ein. Nie ins Repo, nie in Logs.
- Nach jedem größeren Schritt sagen, was ich am Handy testen soll.
- Auf `main` arbeiten, committen nur, wenn ich es sage. Das Repo ist öffentlich: keine privaten Daten, Commits mit der noreply-Adresse.

## Grundregeln fürs Produkt

- **Kein Spoiler:** Titel, Interpret, Cover und Jahr erscheinen nirgends, bevor aufgelöst wird. Auch nicht in `document.title`, Media Session, Fehlermeldungen oder Server-Logs. Die Spieleransicht (`internal/raum/ansicht.go`) filtert serverseitig.
- **Mobile first:** Tippflächen mindestens 44 px, Inputs 16 px, einspaltig.
- **UI auf Deutsch, locker, mit „du“.**
- **Ein Spiel pro Server:** Es gibt nur einen Spotify-Account, deshalb blockiert ein laufendes Spiel neue (`Manager.Laufend`). Eine leere Lobby blockiert nicht.
- **Secrets:** Die Spotify-Client-ID ist bei PKCE öffentlich, kommt aber per Konfiguration oder Startseite, nicht ins Repo. Ein Client Secret gibt es nicht.
- **Keine externen Ressourcen im Browser:** Schriften liegen in `fonts/`, die CSP erlaubt nur `'self'` plus Spotify.

## Struktur

```
main.go                    Start, Banner/QR, embed, installieren/deinstallieren, Neustart nach Update
neustart_unix.go / _windows.go
internal/config            Standard → zeitstrahl.toml neben der Binary → ZEITSTRAHL_* → Flags
internal/store             SQLite (modernc, ohne cgo): Hosts, Sitzungen, Decks, Korrekturen, Caches, Räume, Statistik
internal/spotify           PKCE serverseitig, Token verschlüsselt pro Host, Web-API
internal/musik             Playlist-Import, Jahresprüfung (MusicBrainz, Ausweichquelle iTunes), Klassiker aus js/songs.js
internal/raum              Raum-Modi: Logik, Punkte, Statistik, Ansichten pro Rolle
internal/server            HTTP-API, WebSocket, QR, LAN, Update-Endpunkte
internal/update            Neue Version aus GitHub-Releases holen, SHA256 prüfen, Binary tauschen
internal/installation      Benutzer-Installation, Desktop-Symbol (Linux .desktop, Windows .lnk über PowerShell), ICO
index.html, css/, fonts/
js/app.js                  Routing: / → main.js, /h/CODE → host.js, /r/CODE → spieler.js, /statistik
js/main.js                 Startseite, Einrichtungs-Assistent, Klassik-Modus „Ein Handy geht rum“
js/game.js                 Klassik-Regeln ohne DOM → node --test
js/ui.js                   api(), Designs (Platte, Kassette, Disco), Grafiken
js/design.js               setzt das gemerkte Design vor dem ersten Bild
tests/*.test.js, internal/**/*_test.go
```

- Rendering: State → HTML-String, Event-Delegation über `data-a`. `render()` baut nur neu, wenn sich das HTML geändert hat.
- Designs über `<html data-skin>` und CSS-Variablen (`--bg`, `--ink`, `--acc`, `--disp`, `--body` …). Neue Farben und Schriften immer über die Variablen, nie fest.

## Jahre

Spotifys `release_date` ist oft das Datum von Remaster oder Sampler. Darum prüft der Server jedes Deck nach: erst MusicBrainz (höchstens 1 Anfrage pro Sekunde, oft überlastet), sonst iTunes (rund 20 Anfragen pro Minute, gleicher Titel und Künstler, frühestes Jahr). Gezählt wird das frühere von Spotify- und Prüfjahr. Liegen sie mehr als 1 Jahr auseinander, gilt der Song als unsicher. Korrekturen bleiben pro Song gespeichert.

## Entwickeln

Go liegt unter `~/sdk/go` und ist nicht im PATH: `export PATH=$HOME/sdk/go/bin:$PATH`.

```
make test       # go vet, go test, node --test – muss vor jedem Commit grün sein
make run        # Server mit Web-Dateien von der Platte (--web-dir .)
make release VERSION=2026.12.24
make veroeffentlichen VERSION=2026.12.24 NOTIZEN="- …"   # GitHub-Release, ohne gh über release.sh
```

- Versionen sind Datumsangaben (`2026.12.24`, am selben Tag `2026.12.24.2`). Installierte Versionen holen sich das neueste Release von `DieMarlone/zeitstrahl` über die Startseite. Zum Release gehören immer `SHA256SUMS`, sonst schlägt das Update fehl.
- Meine Installation liegt in `~/.local/share/zeitstrahl` (Daten in `zeitstrahl-daten/` daneben) und belegt Port 8080. Zum Entwickeln vorher beenden oder `make run` mit `--port 8081` starten. Die Spotify-Redirect-URI ist auf 8080 eingetragen.
- Online-Betrieb: `deploy/zeitstrahl.service`, `deploy/nginx.conf`, Modus `server` mit Passwort, Subdomain `kino.marlonluft.de`. Noch nicht deployt.
