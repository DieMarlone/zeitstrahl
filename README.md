# Zeitstrahl

Musik-Partyspiel: Song hören, Jahr schätzen, in den Zeitstrahl einsortieren. Eine Datei, die den Server mit allem Nötigen enthält.

## Installieren

| System | Datei | So geht's |
|---|---|---|
| Windows | `Zeitstrahl-Setup-windows-amd64.exe` | Doppelklick. SmartScreen warnt, weil die Datei nicht signiert ist: „Weitere Informationen“ → „Trotzdem ausführen“. |
| Linux | `Zeitstrahl-Setup-linux-amd64` | `chmod +x Zeitstrahl-Setup-linux-amd64 && ./Zeitstrahl-Setup-linux-amd64` |

Installiert wird nur für den eigenen Benutzer, ohne Admin-Rechte:

- Windows: `%LOCALAPPDATA%\Programs\Zeitstrahl`, Symbol auf dem Desktop und im Startmenü, Eintrag unter „Apps“ zum Deinstallieren
- Linux: `~/.local/share/zeitstrahl`, Symbol auf dem Desktop und im Anwendungsmenü, `zeitstrahl` in `~/.local/bin`

Das Symbol startet den Server in einem Konsolenfenster (Adressen, QR-Code, Strg+C beendet) und öffnet den Browser. Läuft Zeitstrahl schon, öffnet ein zweiter Klick nur den Browser. Die Daten liegen in `zeitstrahl-daten/` im Installationsordner.

Deinstallieren: Windows über „Apps“, Linux mit `zeitstrahl deinstallieren`. Die Daten bleiben, außer du sagst beim Deinstallieren, dass sie weg sollen.

Ohne Installation geht es weiter wie bisher: `zeitstrahl-linux-amd64` bzw. `zeitstrahl-windows-amd64.exe` direkt starten, Daten landen dann neben der Datei.

## Updates

Die Startseite zeigt am Server-Rechner an, wenn es eine neue Version gibt („Jetzt aktualisieren“). Zeitstrahl lädt sie aus den GitHub-Releases, prüft die SHA256-Summe, tauscht sich selbst aus und startet neu. Decks, Einstellungen und Statistiken bleiben. Während ein Spiel läuft, geht kein Update.

Die Quelle steht in `update_quelle` (`zeitstrahl.toml`) bzw. `--update-quelle`. `aus` schaltet die Suche ab. Mitspieler am Handy sehen davon nichts.

Neue Version veröffentlichen (mit `gh`, sonst fragt `release.sh` nach einem GitHub-Token mit „Contents: Read and write“):

```
make veroeffentlichen VERSION=2026.12.24 NOTIZEN="- Neu: Teams-Modus"
```

## Spielmodi

| Modus | Wer spielt wo | Musik |
|---|---|---|
| Ein Handy geht rum | ein Gerät, wird herumgereicht | über dieses Gerät |
| Zeitstrahl klassisch | jeder am eigenen Handy, reihum ist einer dran, die anderen widersprechen | über den Host-Bildschirm |
| Alle raten | jeder am eigenen Handy, tippt das Jahr | über den Host-Bildschirm |
| Zeitstrahl parallel | jeder am eigenen Handy, eigener Zeitstrahl | über den Host-Bildschirm |
| Höher oder tiefer | jeder am eigenen Handy: früher oder später als das angezeigte Jahr? | über den Host-Bildschirm |
| Buzzer-Runde | jeder am eigenen Handy, wer zuerst buzzert, nennt Titel oder Interpret | über den Host-Bildschirm |

Bei den Raum-Modi eröffnet der Host (Laptop an der Box) einen Raum, alle anderen scannen den QR-Code oder geben unter `/j` den Code ein. Am Ende gibt es eine Statistik, über mehrere Spiele unter `/statistik`.

## Spotify

Gespielt wird mit dem Spotify-Account des Hosts (Premium). Mitspieler brauchen kein Spotify.

1. developer.spotify.com/dashboard → Create app, APIs **Web API** und **Web Playback SDK**
2. Redirect URI: `http://127.0.0.1:8080/callback` (online zusätzlich `https://<domain>/callback`)
3. Client-ID auf der Startseite eintragen oder `--spotify-client-id`

Spotify lässt den Login nur über `http://127.0.0.1` oder HTTPS zu. Steht der Server woanders: `ssh -L 8080:127.0.0.1:8080 benutzer@server`, dann `http://127.0.0.1:8080` öffnen.

Im portablen Modus reicht eine Anmeldung am Server-Rechner: Alle Geräte im WLAN können damit Spiele leiten und nutzen dieselben Decks. Wer im WLAN ist, kommt also auch an den Spotify-Zugang. Abmelden am Server-Rechner gilt für alle.

Im Development Mode der Spotify-App dürfen nur Accounts hosten, die dort unter „User Management“ eingetragen sind.

## Betriebsarten

- **portable** (Standard): Laptop oder Rechner im LAN, kein Passwort, öffnet den Browser.
- **server**: Dauerbetrieb oder online. Spielleitung (Räume, Decks, Spotify) braucht ein Passwort, das beim Start angezeigt wird, wenn keins gesetzt ist. Vom Server selbst (127.0.0.1) geht es ohne.

Online hinter Nginx: `deploy/nginx.conf` und `deploy/zeitstrahl.service`, dazu `public_url` und `trusted_proxy` in `zeitstrahl.toml` (Vorlage: `zeitstrahl.toml.beispiel`).

`zeitstrahl hilfe` zeigt alle Optionen.

## Entwickeln

```
make test       # go vet, go test, node --test
make run        # Server mit Web-Dateien von der Platte
make release    # Binaries und Setups für Linux (amd64/arm64), Windows, macOS nach dist/
make veroeffentlichen VERSION=… NOTIZEN=…   # GitHub-Release, daraus kommen die Updates
```

Go ≥ 1.22, Node ≥ 18 nur für die JS-Tests.
