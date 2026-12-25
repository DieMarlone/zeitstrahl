# Zeitstrahl – Anforderungen v2 (Server-Version)

Stand: 30.11.2026. Baut auf dem bestehenden Frontend auf (`js/`, `css/`, `CLAUDE.md`).
Neu: eigener Server statt reiner statischer Dateien, ein zweiter Spielmodus mit Statistiken, Betrieb portabel und als Online-Dienst.

## 1. Zielbild

Eine einzige ausführbare Datei pro Plattform. Doppelklick bzw. `./zeitstrahl` startet den Server, die Konsole zeigt die Adresse und einen QR-Code. Alles, was der Browser braucht (HTML, CSS, JS, Schriften, Klassiker-Deck), steckt in der Datei.

Drei Einsatzarten mit derselben Datei:

| Einsatz | Beispiel | Besonderheit |
|---|---|---|
| Portabel | Laptop auf der Party, Handys im selben WLAN | Kein Installieren, keine Admin-Rechte, Daten liegen neben der Datei |
| Heimserver im LAN | Mini-PC / NAS, dauerhaft an | Läuft als Dienst (systemd / Windows-Dienst) |
| Online-Dienst | `kino.marlonluft.de` hinter Nginx | Mehrere Räume gleichzeitig, HTTPS über den Proxy |

## 2. Server und Auslieferung

### 2.1 Binary

- **F-1** Builds für `linux/amd64`, `linux/arm64` (Raspberry Pi, ARM-Server) und `windows/amd64`. Optional `darwin/arm64`.
- **F-2** Keine Laufzeit nötig (kein Node, kein Python, kein Docker). Keine DLLs, keine glibc-Abhängigkeit (statisch gelinkt).
- **F-3** Alle Web-Dateien werden in die Binary eingebettet. Optional `--web-dir` zum Überschreiben, nur für die Entwicklung.
- **F-4** Größe unter 30 MB.
- **F-5** Ein Build-Befehl erzeugt alle Plattformen (`make release` o. ä.), Ergebnis mit SHA256-Prüfsummen.

Technik-Vorschlag: **Go** mit `embed`, `net/http`, WebSocket-Bibliothek und reinem-Go-SQLite (`modernc.org/sqlite`, ohne CGO). Cross-Compile für alle Ziele von einem Linux-Rechner aus. Alternativen (Node SEA, Bun `--compile`) bringen 50–90 MB Laufzeit mit und sind beim Cross-Compile zickiger.

### 2.2 Start und Konfiguration

- **F-6** Ohne Parameter sinnvolle Standardwerte: Port 8080, Bindung an alle Interfaces, Datenordner `./zeitstrahl-daten` neben der Binary.
- **F-7** Konfiguration in dieser Reihenfolge (spätere überschreiben frühere): Standardwerte → `zeitstrahl.toml` neben der Binary → Umgebungsvariablen `ZEITSTRAHL_*` → Kommandozeile.
- **F-8** Wichtige Optionen: `--port`, `--bind`, `--data`, `--public-url` (für Online-Betrieb hinter Proxy), `--spotify-client-id`, `--admin-password`, `--mode portable|server`.
- **F-9** Beim Start in der Konsole: alle LAN-Adressen, QR-Code der passendsten Adresse, Hinweis „Zum Beenden Strg+C“. Unter Windows bleibt das Fenster offen, wenn der Start fehlschlägt (Fehlermeldung lesbar).
- **F-10** Portabler Modus öffnet beim Start den Browser auf `http://127.0.0.1:<port>` (abschaltbar).
- **F-11** Port belegt → nächsten freien nehmen und das klar ausgeben.
- **F-12** Windows-Firewall: beim ersten Start erscheint der Windows-Dialog. In der Konsole einen Hinweis ausgeben, dass „Private Netzwerke“ erlaubt werden muss.

### 2.3 Betrieb als Dienst

- **F-13** `zeitstrahl install-service` / `uninstall-service` für systemd und Windows-Dienst. Alternativ fertige Unit-Datei in `deploy/`.
- **F-14** Hinter Reverse Proxy: `X-Forwarded-*` auswerten, wenn `--trusted-proxy` gesetzt ist. WebSocket-Upgrade in `deploy/nginx.conf` ergänzen.
- **F-15** Healthcheck `GET /healthz`.
- **F-16** Logs nach stdout, im portablen Modus zusätzlich `zeitstrahl.log` im Datenordner. **Keine Songtitel in Logs** (Spoiler-Schutz gilt auch für die Konsole, die neben der Box steht).
- **F-17** Sauberes Beenden: laufende Räume werden gespeichert und überstehen einen Neustart.

### 2.4 Daten

- **F-18** Eine SQLite-Datei im Datenordner: Decks, Jahres-Korrekturen, MusicBrainz-Cache, Spielverläufe, Statistiken.
- **F-19** Jahres-Cache und Korrekturen liegen künftig auf dem Server und gelten damit für alle Geräte (bisher pro Browser im `localStorage`).
- **F-20** MusicBrainz-Abfragen laufen über den Server: eine zentrale Warteschlange mit 1 Anfrage/s und ein korrekter `User-Agent` mit Kontaktadresse, wie MusicBrainz es verlangt.
- **F-21** Export/Import des Datenordners als eine Datei (Decks + Korrekturen + Statistiken), z. B. um vom Laptop auf den Heimserver umzuziehen.

## 3. Spotify unter den neuen Bedingungen

Das ist der Punkt mit den meisten Einschränkungen. Sie kommen von Spotify und lassen sich nicht wegprogrammieren.

- **Redirect-URI:** Spotify erlaubt nur HTTPS oder `http://127.0.0.1:<port>`. Ein Handy, das `http://192.168.1.20:8080` öffnet, kann sich **nicht** direkt bei Spotify anmelden.
- **Web Playback SDK** läuft nur in Desktop-Browsern und nur in einem sicheren Kontext (HTTPS oder 127.0.0.1).
- **Development Mode:** Eine Spotify-App im Development Mode erlaubt nur wenige freigeschaltete Accounts. Für eine öffentlich nutzbare App verlangt Spotify inzwischen eine Firma mit großer Nutzerzahl. Ein offener Online-Dienst „jeder meldet sich mit seinem Spotify an“ ist damit realistisch nicht machbar.

Daraus folgen diese Anforderungen:

- **F-22** **Gespielt wird mit dem Spotify-Account des Hosts.** Wer einen Raum eröffnet, meldet sich mit seinem eigenen Spotify an: im portablen Modus im Browser auf dem Laptop über `127.0.0.1`, online über die HTTPS-Domain. Alle Songs des Raums laufen über diesen Account, und die Playlists des Hosts stehen als Decks zur Wahl. Mitspieler brauchen weder Spotify noch ein Konto.
- **F-23** Der Server tauscht den Code gegen die Token (PKCE, weiterhin ohne Client Secret) und speichert Access- und Refresh-Token verschlüsselt im Datenordner, zugeordnet zum Host. Der Server erneuert die Token selbst. Beim nächsten Raum ist der Host noch angemeldet, bis er sich abmeldet.
- **F-23c** Im portablen Modus gilt die Anmeldung vom Server-Rechner für alle Geräte im WLAN. Ein Raum gehört trotzdem nur dem Gerät, das ihn eröffnet hat (Spoiler-Schutz). Abmelden am Server-Rechner gilt für alle.
- **F-23d** Songs und Playlists werden direkt auf der Startseite ausgewählt, hinzugefügt, neu geladen, geprüft, bearbeitet und gelöscht. Dieselbe Karte steht in der Spiel-Einrichtung.
- **F-23e** Ein laufendes Spiel lässt sich auf der Startseite beenden: vom eröffnenden Gerät und vom Server-Rechner immer, von anderen Geräten, die ein Spiel leiten dürfen, nur wenn das Spielbrett nicht mehr offen ist. Gespielte Runden zählen für die Statistik.
- **F-23a** Ein Spotify-Account kann immer nur auf einem Gerät gleichzeitig spielen. Startet derselbe Account einen zweiten Raum, kommt eine klare Meldung: „Dein Spotify spielt gerade in Raum XY.“ Mehrere Räume gleichzeitig gehen nur mit verschiedenen Host-Accounts.
- **F-23b** Hat der Host kein Premium, zeigt die Seite das sofort nach dem Login. Ein Raum mit diesem Account startet dann nur ohne Wiedergabe (F-27).
- **F-24** Wiedergabe-Modi bleiben: (a) SDK im Browser des Hosts, (b) Spotify Connect auf einem Gerät des Hosts bzw. einer Box. Gesteuert wird über den Server. Handys schicken nur „abspielen/pause“, wenn der Host das freigibt.
- **F-25** Jeder Betreiber trägt **seine eigene** Spotify-Client-ID ein (`--spotify-client-id` oder Einrichtungsseite beim ersten Start). Die Binary enthält keine.
- **F-26** Online gilt: Host kann nur sein, wer in der Spotify-App des Betreibers unter „User Management“ freigeschaltet ist. Im Development Mode sind das nur wenige Accounts. Andere Hosts spielen ohne Spotify (F-27). Mitspieler betrifft das nicht.
- **F-27** Ohne Spotify bleibt alles spielbar: Klassiker-Deck bzw. importierte Decks, Musik läuft extern, die Seite macht nur Spiel und Wertung.
- **F-28** Optional später: lokale Musikdateien (Ordner mit MP3/FLAC, Jahr aus Tags) als weitere Quelle. Funktioniert ohne Spotify und ohne Internet. Erst nach Absprache.

## 4. Spielmodi

### 4.1 Klassisch (besteht)

- **F-29** Wie bisher: ein Handy wird herumgereicht, Regeln laut `CLAUDE.md`. Muss weiterhin ohne Server-Verbindung funktionieren, wenn die Seite einmal geladen ist (Party-WLAN bricht weg).

### 4.2 Neu: „Alle raten“

Alle spielen gleichzeitig, jeder am eigenen Handy. Ein gemeinsamer Bildschirm (Laptop, TV oder Tablet) zeigt die Runde.

**Ablauf**

- **F-30** Spielleiter erstellt einen Raum am Host-Bildschirm. Anzeige: QR-Code + 4-stelliger Raumcode.
- **F-31** Spieler treten per QR-Code bei, geben einen Namen ein. Kein Konto nötig. Wiederkommen nach Neuladen/App-Wechsel über ein Token im `localStorage` (gleicher Spieler, gleicher Punktestand).
- **F-32** Pro Runde: Song läuft → jeder gibt am Handy ein Jahr ein (Schieberegler + Feineinstellung ±1, Bereich 1950 bis aktuelles Jahr, beim Prototyp-Deck sinnvoll begrenzen). Optional Titel und Interpret als Freitext.
- **F-33** Zeitlimit pro Runde einstellbar (Aus/20/30/45/60 s). Rundenende, wenn alle abgegeben haben oder die Zeit um ist.
- **F-34** Host-Bildschirm zeigt während der Runde nur, **wer** schon abgegeben hat, nicht was.
- **F-35** Auflösung: Titel, Interpret, Jahr, alle Tipps auf einem Zeitstrahl, Punkte der Runde, Zwischenstand.
- **F-36** Punkte (Standard, einstellbar):
  - exakt: 10, ±1: 7, ±2: 5, ±3–5: 3, ±6–10: 1, sonst 0
  - Titel richtig: +3, Interpret richtig: +3 (Abgleich tolerant: Groß/Klein, Sonderzeichen, „The“, Klammerzusätze wie „Remastered“, kleine Tippfehler)
  - Optional: Zeitbonus für schnelle Abgabe (aus als Standard)
- **F-37** Spielende nach N Runden (10/15/20/30) oder Punktziel. Spielleiter kann jederzeit beenden.
- **F-38** Spielleiter-Funktionen: Runde überspringen, Song wiederholen, Spieler entfernen, Jahr, Titel und Interpret nach dem Auflösen korrigieren (dann Punkte neu berechnen und Korrektur dauerhaft speichern). Dasselbe geht vor dem Spiel in der Songliste, auch für die Klassiker.
- **F-39** Variante „Zeitstrahl parallel“ (zweite Stufe): Jeder hat einen eigenen Zeitstrahl wie im Klassik-Modus und sortiert gleichzeitig ein. Richtig → Karte. Gleiche Siegbedingung wie Klassik.

**Statistiken**

- **F-40** Am Spielende pro Spieler: Gesamtpunkte, Treffer exakt, Treffer ±2, durchschnittliche Abweichung in Jahren, Tendenz (schätzt eher zu früh/zu spät), bestes Jahrzehnt, schwächstes Jahrzehnt, längste Serie ±2, schnellste Abgabe, Titel/Interpret erkannt.
- **F-41** Pro Spiel: schwerster Song (größte mittlere Abweichung), leichtester Song, Song mit den weitesten Ausreißern.
- **F-42** Verlauf über mehrere Spiele: Spieler sind pro Server über den Namen wiedererkennbar (im Raum bestätigt, kein Login). Bestenliste, Entwicklung der Durchschnittsabweichung, Spiele gespielt/gewonnen.
- **F-43** Statistik-Seite ohne Spoiler für noch nicht gespielte Songs eines Decks. Songs erscheinen dort erst, wenn sie in einem Spiel aufgelöst wurden.
- **F-44** Statistik-Export als CSV.
- **F-45** Spieler kann seine Daten löschen lassen (Spielleiter-Funktion). Online-Betrieb: Statistiken älter als X Tage automatisch löschen, einstellbar.

### 4.3 Spoiler-Schutz im Mehrspieler-Betrieb

- **F-46** Der Server schickt Titel, Interpret und Jahr eines Songs erst bei der Auflösung an die Clients. Vorher kennen Handys und Host-Seite nur eine Runden-ID.
- **F-47** Die Spotify-URI geht nur an den Client, der tatsächlich abspielt (Host im SDK-Modus), sonst gar nicht. Wer in die Entwicklertools schaut, darf am Handy nichts finden.
- **F-48** Deck-Liste mit Jahren nur für den Spielleiter (Admin-Passwort bzw. Raum-Ersteller).

## 5. Echtzeit und Räume

- **F-49** WebSocket für Raumstatus, Abgaben, Auflösung. Bei Verbindungsabbruch automatisch neu verbinden und Zustand neu laden.
- **F-50** Server ist bei „Alle raten“ die einzige Quelle der Wahrheit (Punkte werden nur dort berechnet).
- **F-51** Mehrere Räume gleichzeitig. Leere Räume nach 2 Stunden ohne Aktivität aufräumen.
- **F-52** Bis 20 Spieler pro Raum, bis 50 Räume pro Server ohne merkliche Verzögerung auf einem Raspberry Pi 4.
- **F-53** Raumcodes nicht erratbar genug für den Online-Betrieb: Code + Rate-Limit auf Beitritte. Optional Raum-Passwort.

## 6. Sicherheit (vor allem online)

- **F-54** Admin-Bereich (Decks, Korrekturen, Spotify-Login, Statistiken löschen) hinter Passwort. Beim ersten Start wird eins erzeugt und in der Konsole angezeigt, wenn keins gesetzt ist.
- **F-55** Im portablen Modus ist Admin von `127.0.0.1` ohne Passwort erlaubt.
- **F-56** CSP und Sicherheits-Header setzt der Server selbst (aus `deploy/nginx.conf` übernommen, um `wss:` für WebSocket erweitert).
- **F-57** Spielernamen und Freitext-Tipps werden überall escaped. Längenbegrenzung (Name 20, Tipp 80 Zeichen).
- **F-58** Rate-Limits auf API und WebSocket-Nachrichten.

## 7. Frontend

- **F-59** Bestehende Regeln aus `CLAUDE.md` gelten weiter: Deutsch, „du“, mobile first, 44 px Tippflächen, 16 px Inputs, kein Framework, kein Build-Schritt.
- **F-60** Schriften (Archivo Black, Rubik) lokal ausliefern statt über Google Fonts. Nötig für Offline-LAN, nebenbei besser für den Datenschutz.
- **F-61** Neue Ansichten: Startseite (Modus wählen / Raum beitreten), Host-Bildschirm „Alle raten“ (für Querformat und große Schrift ausgelegt, aus 3 m lesbar), Spieler-Ansicht am Handy, Statistik-Seite, Admin.
- **F-62** PWA-Manifest, damit man die Seite auf den Homescreen legen kann.

## 8. Tests und Qualität

- **F-63** Bestehende `node --test`-Tests bleiben grün (braucht Node ≥ 18, auf diesem Rechner ist 12 installiert).
- **F-64** Go-Tests für Punktberechnung, Titel-Abgleich, Raum-Lebenszyklus, Wiederverbinden, Spoiler-Regel F-46 (Test prüft, dass vor der Auflösung keine Songdaten im WebSocket-Verkehr stehen).
- **F-65** CI-Build (GitHub Actions o. ä.) erzeugt die Binaries für alle Plattformen.

## 9. Abnahme

- [ ] Linux- und Windows-Binary starten per Doppelklick bzw. `./zeitstrahl` ohne Installation
- [ ] Laptop als Host, 4 Handys im WLAN treten per QR-Code bei, ganze Partie „Alle raten“ mit 10 Runden
- [ ] Statistiken am Ende stimmen (gegen Hand-Rechnung geprüft), Verlauf über 2 Spiele sichtbar
- [ ] Ein Handy verliert WLAN mitten in der Runde und ist nach Rückkehr mit gleichem Stand wieder drin
- [ ] Spotify-Login am Laptop über 127.0.0.1, Wiedergabe per SDK und per Connect
- [ ] Am Handy ist vor der Auflösung kein Titel/Jahr zu finden, auch nicht in den Entwicklertools
- [ ] Klassik-Modus läuft wie bisher, auch nach Abbruch der Server-Verbindung
- [ ] Neustart des Servers mitten im Spiel: Raum und Punkte sind danach noch da
- [ ] Online hinter Nginx unter HTTPS mit WebSocket, zwei Räume parallel
- [ ] Datenordner von Windows-Laptop auf Linux-Server umgezogen, Decks und Statistiken vollständig

## 10. Offene Entscheidungen

1. **Go als Server-Sprache?** Empfehlung ja (eine Datei, Cross-Compile, kleine Binary). Heißt: Spiellogik für „Alle raten“ in Go, Klassik-Logik bleibt in `js/game.js`.
2. ~~Online für wen?~~ Geklärt: Gespielt wird mit dem Spotify-Account des Hosts (F-22). Mitspieler brauchen kein Spotify.
3. **Lokale Musikdateien** (F-28) als dritte Quelle: jetzt mit einplanen oder später?
4. **„Zeitstrahl parallel“** (F-39) gleich mitbauen oder erst nach „Alle raten“?
5. **Spieler-Wiedererkennung** über Namen reicht, oder doch kleine Profile mit PIN?
6. Reihenfolge: zuerst Server + Binary mit bestehendem Klassik-Modus, dann „Alle raten“, dann Statistik-Verlauf. Einverstanden?

## 11. Umsetzungsstand (30.11.2026, v0.2.0)

Umgesetzt und getestet (Go-Tests, `node --test`, Komplettdurchlauf im Headless-Browser mit Host + 2 Handys):

- Server, eine Binary pro Plattform (F-1 bis F-12, F-14 bis F-20), Konfiguration über toml/Umgebung/Flags
- Spotify über den Host-Account, Token serverseitig verschlüsselt (F-22 bis F-27)
- Klassik-Modus wie bisher (F-29), Decks/Korrekturen jetzt auf dem Server
- „Alle raten“ und „Zeitstrahl parallel“ mit Räumen, QR-Beitritt, Neuverbinden, Zeitlimit, Jahr-Korrektur (F-30 bis F-39)
- Statistik pro Spiel und über alle Spiele, CSV-Export, Löschen (F-40 bis F-45)
- Spoiler-Schutz im Mehrspieler-Betrieb mit Test (F-46 bis F-48, F-64)
- WebSocket, Räume überleben Neustart (F-17, F-49 bis F-52), Passwort/Rate-Limits/CSP (F-54 bis F-58)
- Schriften lokal, PWA-Manifest (F-60, F-62)

Offen:

- F-13: `install-service` als Unterbefehl. Für Linux liegt `deploy/zeitstrahl.service` bei, Windows-Dienst fehlt noch.
- F-21: Export als eine Datei. Bis dahin: Datenordner kopieren (SQLite läuft auf allen Plattformen).
- F-28: lokale Musikdateien
- F-53: optionales Raum-Passwort
- F-65: CI-Build
- Echter Test mit Spotify (Login, SDK-Wiedergabe, Playlist-Import): wartet auf die Client-ID

### Nachtrag v0.3.0 (30.11.2026), angeregt durch hitify.app

- Startseite als Assistent: Spiel leiten / Mitspielen → Wie spielt ihr? → Spiel wählen → Songs und Einstellungen
- `/j`: Beitreten mit Code und Name auf einer Seite
- Neuer Raum-Modus „Zeitstrahl klassisch“: Regeln wie beim herumgereichten Handy (Widerspruch, Klauen, Token, Tauschen, Kaufen), jeder spielt am eigenen Handy
- Host-Lobby in drei Spalten: QR-Code und Code-Kacheln, Spielerliste mit Entfernen, Einstellungen direkt in der Lobby
- Spielbrett: Karte links, Rangliste mit Spielerfarbe, Fortschritt und Mini-Zeitstrahl rechts, „x von y festgelegt“, Zusammenfassung pro Runde
- „Automatisch weiter“ nach 8 Sekunden, jederzeit umschaltbar
- Hinweis zum Installieren auf dem Homescreen, PNG-Icons für iOS und Android

Ideen für später: „Höher oder tiefer“, Buzzer-Runde (Titel/Interpret zuerst nennen)

### Nachtrag v0.4.0 (30.11.2026)

- Neuer Modus „Höher oder tiefer“: Vergleichsjahr auf dem Bildschirm (1–12 Jahre neben dem echten), alle tippen früher/später, gleiches Jahr zählt beides, optional +1 für schnelle richtige Tipps
- Neuer Modus „Buzzer-Runde“: wer zuerst buzzert, hat 20 s für Titel oder Interpret (je 1 Punkt), falsch heißt raus für die Runde, Musik pausiert während der Antwort, Spielleitung kann Antworten „gelten lassen“
- Songauswahl pro Deck: Songs an- und abwählen, „Alle an/aus“, bleibt beim erneuten Import erhalten
