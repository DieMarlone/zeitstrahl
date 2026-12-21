# Zeitstrahl – Musik-Zeitstrahl-Partyspiel (Hitster-Klon)

## Ziel

Ein Hitster-artiges Partyspiel als Web-App auf meinem Homeserver. Ein Handy geht in der Runde rum. Ein Song läuft, **ohne dass Titel, Interpret, Cover oder Jahr irgendwo sichtbar sind**. Der Spieler, der dran ist, sortiert den Song in seinen eigenen Zeitstrahl ein. Wer zuerst N Karten hat, gewinnt.

Was der Prototyp (`prototype/index.html`) nicht kann und diese Version können soll:

1. Songs **direkt aus der Seite abspielen**, über Spotify, ohne Spoiler und ohne App-Wechsel.
2. **Eigene Spotify-Playlists laden**: Link einfügen → Songs werden das Kartendeck.
3. **Verlässliche Erscheinungsjahre** (siehe Abschnitt „Jahre“, das ist der heikelste Teil).

## Prototyp

`prototype/index.html` ist die fertige Spiellogik als Claude-Artifact (eine Datei, Vanilla JS). Daraus übernehmen:

- Spielablauf und Regeln (siehe unten), State-Modell, Speichern in `localStorage`
- Die 124 fest eingebauten Songs mit Jahr als Fallback-Deck („Klassiker“), wenn keine Playlist geladen ist
- Optik: Senfgelb/Schwarz/Pink, Archivo Black + Rubik, drehende Schallplatte als verdeckte Karte, Dark Mode

Nicht übernehmen: alles mit `claude.use(...)` (`mcp`, `sample`). Das gibt es nur in Claude-Artifacts. Dazu gehört auch der Workaround „Anhören, ohne Spoiler“ über die MP3-Vorschau-Links.

## Rahmen

- **Stand seit v0.2 (30.11.2026):** Es gibt einen Go-Server, eine Binary pro Plattform mit allen Web-Dateien eingebettet. Anforderungen dazu: `ANFORDERUNGEN.md`. Spotify-Token, Decks, Jahresprüfung, Räume und Statistik liegen auf dem Server (SQLite im Datenordner).
- **Hosting:** lokal (portable) oder hinter meinem Nginx mit Certbot, Subdomain `kino.marlonluft.de`. Vorerst nur lokal testen, noch nicht deployen.
- **Frontend:** weiterhin HTML, CSS, Vanilla JS als ES-Module, kein Build-Schritt, kein Framework.
- **Mobile first.** Gespielt wird am Handy, das herumgereicht wird. Tippflächen mindestens 44 px, Inputs 16 px (sonst zoomt iOS rein), alles einspaltig.
- **Sprache der UI:** Deutsch, locker („du“).
- **Secrets:** Die Spotify-Client-ID ist bei PKCE öffentlich, sie kommt per Konfiguration oder Startseite, nicht ins Repo. Ein Client Secret gibt es nicht und kommt **nie** ins Repo.

## Spotify

### App anlegen (mache ich, du leitest mich an)

- developer.spotify.com → Dashboard → Create app
- APIs: **Web API** und **Web Playback SDK**
- Redirect URI: `http://127.0.0.1:8080/callback`, online zusätzlich `https://kino.marlonluft.de/callback`. Spotify erlaubt nur HTTPS oder Loopback, **kein** `localhost`.
- Die App startet im Development Mode: Nur freigeschaltete Accounts dürfen sich anmelden (unter „User Management“). Das reicht, weil nur mein Account spielt.

### Auth

- **Authorization Code Flow mit PKCE**, komplett im Browser. Token und Refresh-Token in `localStorage`, automatisch erneuern.
- Scopes: `streaming user-read-email user-read-private user-read-playback-state user-modify-playback-state playlist-read-private playlist-read-collaborative`
- **Premium ist Pflicht** für die Wiedergabe. Bei einem Free-Account eine klare Meldung anzeigen.

### Wiedergabe: zwei Modi, automatisch gewählt

1. **Web Playback SDK** (`https://sdk.scdn.co/spotify-player.js`): Der Browser wird selbst zum Spotify-Gerät. Läuft laut Spotify **nur in Desktop-Browsern, nicht auf iOS/Android**. Gut, wenn der Laptop an der Box hängt.
2. **Spotify-Connect-Fernsteuerung** (für Handys): Die Seite steuert über die Web API ein vorhandenes Gerät, z. B. die Spotify-App auf demselben Handy oder eine Box.
   - `GET /v1/me/player/devices` → Gerät auswählen lassen, Auswahl merken
   - `PUT /v1/me/player/play?device_id=…` mit `{"uris":["spotify:track:…"],"position_ms":…}`
   - `PUT /v1/me/player/pause`
   - Achtung: Das Gerät taucht nur auf, wenn die Spotify-App kürzlich aktiv war. In der UI den Hinweis zeigen: „Spotify-App einmal öffnen und kurz was abspielen, dann zurück“. Dazu ein Button „Geräte neu laden“.

Im Spiel gibt es einen großen Button „Abspielen“, dazu Pause und „nochmal von vorn“. Optional: Startposition zufällig zwischen 30 und 60 Sekunden, damit das Intro nicht alles verrät (als Einstellung).

### Spoiler-Schutz

- In der Seite nie Titel, Cover oder Interpret anzeigen, bevor aufgelöst wird. Auch nicht im `document.title`, in der Media Session, in Logs auf dem Bildschirm oder in Fehlermeldungen.
- Prüfen, ob das Web Playback SDK Titel über die Media Session API ins System bzw. den Sperrbildschirm schreibt. Falls ja: dokumentieren und, wenn möglich, überschreiben.
- Beim Connect-Modus zeigt die Spotify-App selbst den Titel. Das ist okay, weil das Handy auf unserer Seite bleibt. Aber: Benachrichtigung bzw. Sperrbildschirm zeigen ihn, Hinweis in die Spielregeln.

### Playlist-Import

- Eingabe: Playlist-Link oder ID. Auch eine Auswahl aus „Meine Playlists“ (`GET /v1/me/playlists`).
- `GET /v1/playlists/{id}/tracks`, mit `fields` und `limit=100`, über alle Seiten paginieren.
- Pro Track merken: `uri`, `name`, Künstler (alle, mit Komma), `album.release_date` + `release_date_precision`, `external_ids.isrc`.
- Bekannte Einschränkung: Seit Ende 2024 liefert die Web API neuen Apps für **Spotify-eigene, redaktionelle bzw. algorithmische Playlists** (IDs beginnen oft mit `37i9…`) einen Fehler. Klare Meldung: „Diese Playlist gehört Spotify und lässt sich nicht laden. Kopier sie in eine eigene Playlist.“
- `preview_url` und Recommendations gibt es für neue Apps nicht mehr. Nicht darauf bauen.
- Lokale Dateien und Podcasts in der Playlist überspringen. Hinweis, wie viele übersprungen wurden.
- Mehrere Decks speichern: Name, Songs, Quelle. Mischen mehrerer Decks erlauben.

## Jahre (wichtig)

Das `release_date` von Spotify ist oft das Datum des **Albums bzw. Remasters bzw. Samplers**, nicht das der Erstveröffentlichung („Bohemian Rhapsody – Remastered 2011“ → 2011). Für das Spiel ist das tödlich. Deshalb:

1. **Erste Quelle: MusicBrainz** (`https://musicbrainz.org/ws/2/`, `fmt=json`, CORS erlaubt)
   - Über die ISRC suchen: `/ws/2/isrc/{isrc}?inc=releases` → Recordings → frühestes `first-release-date`.
   - Fallback: Suche über `recording:"Titel" AND artist:"Interpret"` → frühestes `first-release-date` aus den Treffern mit hohem Score.
   - **Rate-Limit: höchstens 1 Anfrage pro Sekunde**, also Warteschlange und Fortschrittsanzeige („Jahre prüfen: 23/80“).
   - Ergebnisse in `localStorage` cachen (Key: ISRC bzw. Track-URI).
2. **Plausibilitätsregel:** Jahr = Minimum aus Spotify-Jahr und MusicBrainz-Jahr. Wenn sie mehr als 1 Jahr auseinanderliegen, den Song als „unsicher“ markieren.
3. **Manuell korrigieren:** Nach dem Import eine Liste aller Songs mit Jahr, die unsicheren oben. Das Jahr soll direkt editierbar sein, der Song löschbar. Diese Liste nur der Spielleiter vor dem Spiel öffnen (Spoiler!), sie muss also hinter einem Button liegen, nicht offen sichtbar.
4. Korrekturen pro Track dauerhaft speichern, damit sie beim nächsten Import der gleichen Playlist wieder greifen.

Wenn MusicBrainz zu langsam oder lückenhaft ist: Vorschlag machen, bevor du ein Backend baust.

## Spielregeln (wie im Prototyp)

- 1 bis 10 Spieler, Reihenfolge wird gemischt. Jeder startet mit 1 offenen Karte und 2 Token (max. 5).
- Zug: Song läuft → aktiver Spieler wählt eine Lücke in seinem Zeitstrahl. Gleiches Jahr links oder rechts zählt als richtig.
- **Widerspruch:** Vor dem Auflösen darf jeder andere Spieler 1 Token zahlen und eine andere, noch freie Lücke im Zeitstrahl des aktiven Spielers wählen. Jede Lücke höchstens einmal.
- Auflösen: Liegt der aktive Spieler richtig, bekommt er die Karte. Sonst bekommt sie der erste Widersprecher mit richtiger Lücke, in seinen eigenen Zeitstrahl. Liegt keiner richtig, ist die Karte weg.
- Titel und Interpret richtig genannt (Häkchen nach dem Auflösen): +1 Token.
- 1 Token: Song tauschen. 3 Token: eine Karte kaufen (wird automatisch richtig einsortiert).
- Sieg: Wer zuerst die eingestellte Kartenzahl hat (5/8/10/12/15). Das zählt auch bei geklauten oder gekauften Karten.
- Deck leer → mit allen nicht vergebenen Songs neu mischen.

## Struktur

```
main.go                 // Start, Banner/QR, embed der Web-Dateien
internal/config         // toml → ZEITSTRAHL_* → Flags
internal/store          // SQLite: Hosts, Sitzungen, Decks, Korrekturen, Caches, Räume, Statistik
internal/spotify        // PKCE serverseitig, Token pro Host, Web-API
internal/musik          // Playlist-Import, MusicBrainz-Warteschlange, Klassiker aus js/songs.js
internal/raum           // Räume „Alle raten“/„Zeitstrahl parallel“: Logik, Punkte, Statistik, Ansichten (Spoiler-Schutz!)
internal/server         // HTTP-API, WebSocket, QR, LAN-Adressen
index.html, css/, fonts/
js/app.js               // Routing: / → main.js, /h/CODE → host.js, /r/CODE → spieler.js, /statistik
js/main.js              // Startseite + Klassik-Modus
js/game.js              // Klassik-Regeln ohne DOM → node --test
js/spotify.js, player.js, decks.js, ui.js, host.js, spieler.js, statistik.js
tests/game.test.js, internal/**/*_test.go
deploy/nginx.conf, deploy/zeitstrahl.service
```

- `game.js` ohne Abhängigkeiten zum DOM, damit die Regeln mit `node --test` testbar sind (Einsortieren, Widerspruch, Klauen, Kaufen, Sieg, Deck neu mischen).
- Rendering wie im Prototyp: State → HTML-String, Event-Delegation per `data-a`.

## Deployment

- `make release` baut nach `dist/`. Online: Binary nach `/opt/zeitstrahl`, `deploy/zeitstrahl.service`, `deploy/nginx.conf` (Proxy + WebSocket), `certbot --nginx -d kino.marlonluft.de`.
- CSP und Sicherheits-Header setzt der Server selbst. Schriften liegen lokal in `fonts/`.
- Lokale Entwicklung: `make run` (Port 8080), Redirect-URI `http://127.0.0.1:8080/callback`.
- Werkzeuge auf dem Entwicklungsrechner: Go in `/usr/local/go`, Node 22 in `/opt/hitster/tools/node` (System-Node ist 12).

## Arbeitsweise mit mir

- Antworte auf Deutsch, kurz, direkt. Wenn eine Idee schlecht ist, sag es.
- Vor größeren Entscheidungen (Backend ja/nein, neue Abhängigkeit, Struktur ändern) erst fragen.
- Code-Kommentare nur da, wo nötig, und keine, die nach KI klingen.
- Ich benutze vim, nicht nano.
- Befehle für den Server (nginx, certbot, Dateirechte) erst zeigen, ich führe sie aus bzw. gebe sie frei.
- Nach jedem größeren Schritt sagen, was ich am Handy testen soll.

## Beim Start zuerst klären

1. Subdomain und Zielpfad auf dem Server
2. Ist die Spotify-App schon angelegt? Wenn ja: Client-ID
3. Spielt ihr meist nur am Handy oder auch mit Laptop an der Box? Davon hängt ab, welcher Wiedergabe-Modus zuerst gebaut wird.

## Fertig, wenn

- [ ] Login mit Spotify klappt am Handy und am Laptop, Token erneuert sich von allein
- [ ] Song startet per Button, ohne dass irgendwo Titel, Cover oder Jahr in der Seite auftauchen
- [ ] Eigene Playlist lässt sich laden, Spotify-eigene Playlists geben eine klare Meldung
- [ ] Jahre werden über MusicBrainz geprüft, unsichere markiert, Korrekturen bleiben gespeichert
- [ ] Ganze Partie mit 3 Spielern inkl. Widerspruch, Klauen, Kaufen, Sieg durchgespielt
- [ ] Spiel überlebt Neuladen bzw. App-Wechsel (State in `localStorage`)
- [ ] `node --test` grün
- [ ] Läuft unter HTTPS auf der Subdomain
