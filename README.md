# Zeitstrahl

Musik-Partyspiel: Song hören, Jahr schätzen, in den Zeitstrahl einsortieren. Eine Datei, die den Server mit allem Nötigen enthält.

## Starten

```
./zeitstrahl-linux-amd64          # Linux
zeitstrahl-windows-amd64.exe      # Windows: Doppelklick
```

Die Konsole zeigt die Adressen und einen QR-Code fürs Handy. Daten landen in `zeitstrahl-daten/` neben der Datei. Umziehen heißt: den Ordner mitkopieren.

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
make release    # Binaries für Linux (amd64/arm64), Windows, macOS nach dist/
```

Go ≥ 1.22, Node ≥ 18 nur für die JS-Tests.
