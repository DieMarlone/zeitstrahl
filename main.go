// Zeitstrahl: Musik-Zeitstrahl-Partyspiel als eine Datei. Startet den Server mit allen Web-Dateien eingebettet.
package main

import (
	"bufio"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"zeitstrahl/internal/config"
	"zeitstrahl/internal/installation"
	"zeitstrahl/internal/modell"
	"zeitstrahl/internal/musik"
	"zeitstrahl/internal/raum"
	"zeitstrahl/internal/server"
	"zeitstrahl/internal/spotify"
	"zeitstrahl/internal/store"
	"zeitstrahl/internal/update"
)

var version = "dev"

//go:embed index.html manifest.webmanifest css js fonts
var eingebettet embed.FS

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "version", "--version", "-v":
			fmt.Println("zeitstrahl", version)
			return
		case "hilfe", "help", "-h", "--help":
			hilfe()
			return
		case "installieren":
			installieren()
			return
		case "deinstallieren":
			deinstallieren()
			return
		}
	} else if installation.IstSetup() {
		installieren()
		return
	}
	err := starten()
	if errors.Is(err, errNeustart) {
		err = neuStarten(exePfad)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "\nFehler:", err)
		warten()
		os.Exit(1)
	}
}

func hilfe() {
	fmt.Println(`Zeitstrahl – Musik-Zeitstrahl-Partyspiel

Aufruf: zeitstrahl [Optionen]

  --modus portable|server   portable: Laptop/LAN, ohne Passwort (Standard)
                            server:   Dauerbetrieb/online, Spielleitung mit Passwort
  --port 8080               Port (belegt → nächster freier, nur im portable-Modus)
  --bind ADRESSE            nur an diese Adresse binden (Standard: alle)
  --daten ORDNER            Datenordner (Standard: zeitstrahl-daten neben der Datei)
  --public-url URL          öffentliche Adresse hinter einem Proxy
  --trusted-proxy           X-Forwarded-* vom Proxy auswerten
  --spotify-client-id ID    Client-ID der eigenen Spotify-App
  --passwort PW             Passwort für die Spielleitung (server-Modus)
  --kein-browser            keinen Browser öffnen
  --statistik-tage N        Statistik nach N Tagen löschen (0 = nie)

  zeitstrahl installieren    für diesen Benutzer installieren, mit Desktop-Symbol
  zeitstrahl deinstallieren  wieder entfernen

Alles geht auch über zeitstrahl.toml neben der Datei oder Umgebungsvariablen ZEITSTRAHL_*.`)
}

// Unter Windows per Doppelklick gestartet: Fenster offen lassen, damit man den Fehler lesen kann
func warten() {
	if runtime.GOOS == "windows" {
		fmt.Fprintln(os.Stderr, "\nEnter drücken zum Schließen.")
		bufio.NewReader(os.Stdin).ReadString('\n')
	}
}

var (
	errNeustart = errors.New("Neustart nach Update")
	exePfad     string
)

func starten() error {
	cfg, err := config.Laden(os.Args[1:])
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if err := os.MkdirAll(cfg.Daten, 0o700); err != nil {
		return fmt.Errorf("Datenordner %s: %w", cfg.Daten, err)
	}
	log.SetFlags(log.Ldate | log.Ltime)
	if cfg.Portable() {
		if f, err := os.OpenFile(filepath.Join(cfg.Daten, "zeitstrahl.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600); err == nil {
			log.SetOutput(io.MultiWriter(os.Stderr, f))
			defer f.Close()
		}
	}

	st, err := store.Oeffnen(cfg.Daten)
	if err != nil {
		return err
	}
	defer st.Schliessen()

	var web fs.FS = eingebettet
	if cfg.WebDir != "" {
		web = os.DirFS(cfg.WebDir)
	}
	songsJS, err := fs.ReadFile(web, "js/songs.js")
	if err != nil {
		return fmt.Errorf("js/songs.js fehlt: %w", err)
	}
	klassiker, err := musik.KlassikerParsen(songsJS)
	if err != nil {
		return err
	}

	var srv *server.Server
	sp := spotify.Neu(func() string { return srv.ClientID() }, st)
	kontakt := cfg.MBKontakt
	if kontakt == "" {
		kontakt = "selbst gehostet"
	}
	md := musik.NeuerDienst(st, sp, klassiker, fmt.Sprintf("Zeitstrahl/%s ( %s )", version, kontakt))
	rm := raum.NeuerManager(st, raum.Hooks{
		URIFuer: func(ctx context.Context, host string, s modell.Song) (string, error) {
			return md.URIFuer(ctx, srv.Konto(host), s)
		},
		Korrektur: func(host string, s modell.Song, jahr int, texte bool) {
			if texte {
				st.KorrekturTexteSetzen(s.Schluessel(), store.Texte{Titel: s.T, Interpret: s.A})
			}
			md.SongAendern(srv.Konto(host), s.Schluessel(), &jahr, false)
		},
		SpielSpeichern: func(r *raum.Raum) (int64, error) { return st.SpielSpeichern(server.SpielDaten(r)) },
	})
	srv = server.Neu(cfg, st, sp, md, rm, web, version)
	if n := rm.Laden(); n > 0 {
		log.Printf("%d offene Räume wiederhergestellt", n)
	}
	md.OffeneEinreihen()
	st.Aufraeumen(cfg.StatistikTage)

	ud := update.Neu(cfg.UpdateQuelle, version)
	ud.Aufraeumen()
	neustart := make(chan struct{}, 1)
	srv.UpdateSetzen(ud, func() {
		select {
		case neustart <- struct{}{}:
		default:
		}
	})
	exePfad, _ = os.Executable()
	if p, err := filepath.EvalSymlinks(exePfad); err == nil {
		exePfad = p
	}

	nachUpdate := os.Getenv("ZEITSTRAHL_NEUSTART") == "1"
	if cfg.Portable() && !nachUpdate && laeuftSchon(cfg.Port) {
		url := "http://127.0.0.1:" + strconv.Itoa(cfg.Port)
		fmt.Println("\n  Zeitstrahl läuft schon: " + url + "\n  Ich öffne nur den Browser.")
		browserOeffnen(url)
		time.Sleep(3 * time.Second)
		return nil
	}

	ln, port, err := lauschen(cfg)
	if err != nil {
		return err
	}
	hs := &http.Server{Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 120 * time.Second,
		ErrorLog: log.New(io.Discard, "", 0)}

	banner(cfg, port, srv)
	if cfg.Portable() && !cfg.KeinBrowser && !nachUpdate {
		browserOeffnen("http://127.0.0.1:" + strconv.Itoa(port))
	}

	go func() {
		t := time.NewTicker(10 * time.Minute)
		for range t.C {
			rm.Aufraeumen()
			st.Aufraeumen(cfg.StatistikTage)
		}
	}()

	fertig := make(chan error, 1)
	go func() { fertig <- hs.Serve(ln) }()
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	var ergebnis error
	select {
	case err := <-fertig:
		return err
	case <-sig:
		log.Println("Beende …")
	case <-neustart:
		log.Println("Starte die neue Version …")
		ergebnis = errNeustart
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	hs.Shutdown(ctx)
	rm.AllesSpeichern()
	return ergebnis
}

// laeuftSchon: antwortet auf dem Port schon ein Zeitstrahl? Dann nicht noch einen auf dem nächsten Port starten.
func laeuftSchon(port int) bool {
	c := &http.Client{Timeout: 800 * time.Millisecond}
	res, err := c.Get("http://127.0.0.1:" + strconv.Itoa(port) + "/api/version")
	if err != nil {
		return false
	}
	defer res.Body.Close()
	var v struct{ Name string }
	return res.StatusCode == 200 && json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&v) == nil && v.Name == "zeitstrahl"
}

func jaNein(frage string, standard bool) bool {
	// ohne Terminal (z. B. Skript) nichts tun, was nicht ausdrücklich verlangt ist
	if fi, err := os.Stdin.Stat(); err != nil || fi.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	if standard {
		fmt.Print(frage + " [J/n] ")
	} else {
		fmt.Print(frage + " [j/N] ")
	}
	z, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && z == "" {
		fmt.Println()
		return false
	}
	z = strings.ToLower(strings.TrimSpace(z))
	if z == "" {
		return standard
	}
	return z == "j" || z == "ja" || z == "y" || z == "yes"
}

func installieren() {
	fmt.Printf("\n  ZEITSTRAHL %s wird installiert …\n\n", version)
	icon, err := eingebettet.ReadFile("css/icon-512.png")
	if err != nil {
		fmt.Fprintln(os.Stderr, "  Fehler:", err)
		warten()
		os.Exit(1)
	}
	e, err := installation.Installieren(icon, version)
	if err != nil {
		fmt.Fprintln(os.Stderr, "  Fehler:", err)
		warten()
		os.Exit(1)
	}
	haken := func(ok bool) string {
		if ok {
			return "angelegt"
		}
		return "nicht angelegt"
	}
	fmt.Printf("  Programm:        %s\n", e.Exe)
	fmt.Printf("  Desktop-Symbol:  %s\n", haken(e.Desktop))
	if runtime.GOOS == "windows" {
		fmt.Printf("  Startmenü:       %s\n", haken(e.Menue))
	} else {
		fmt.Printf("  Anwendungsmenü:  %s\n", haken(e.Menue))
	}
	for _, h := range e.Hinweise {
		fmt.Println("  " + h)
	}
	fmt.Println("\n  Fertig. Ab jetzt startest du Zeitstrahl über das Symbol „Zeitstrahl“.")
	fmt.Print("  Updates gibt es auf der Startseite, deine Daten bleiben dabei erhalten.\n\n")
	if !jaNein("  Jetzt starten?", true) {
		return
	}
	if err := installiertStarten(e.Exe); err != nil {
		fmt.Fprintln(os.Stderr, "  Starten ging nicht:", err)
		warten()
	}
}

func deinstallieren() {
	ordner, err := installation.Ordner()
	if err != nil {
		fmt.Fprintln(os.Stderr, "Fehler:", err)
		warten()
		os.Exit(1)
	}
	fmt.Printf("\n  Zeitstrahl aus %s entfernen.\n\n", ordner)
	if !jaNein("  Wirklich deinstallieren?", false) {
		return
	}
	daten := jaNein("  Auch Decks, Einstellungen und Statistiken löschen?", false)
	if err := installation.Deinstallieren(daten); err != nil {
		fmt.Fprintln(os.Stderr, "  Fehler:", err)
		warten()
		os.Exit(1)
	}
	if daten {
		fmt.Println("\n  Zeitstrahl ist entfernt.")
	} else {
		fmt.Println("\n  Zeitstrahl ist entfernt. Deine Daten liegen weiter in " + filepath.Join(ordner, "zeitstrahl-daten"))
	}
	warten()
}

// lauschen: im portable-Modus bei belegtem Port den nächsten freien nehmen
func lauschen(cfg *config.Config) (net.Listener, int, error) {
	versuche := 1
	if cfg.Portable() {
		versuche = 20
	}
	var letzter error
	for i := 0; i < versuche; i++ {
		port := cfg.Port + i
		ln, err := net.Listen("tcp", net.JoinHostPort(cfg.Bind, strconv.Itoa(port)))
		if err == nil {
			if i > 0 {
				log.Printf("Port %d ist belegt, nehme %d", cfg.Port, port)
			}
			return ln, port, nil
		}
		letzter = err
	}
	return nil, 0, fmt.Errorf("Port %d: %w", cfg.Port, letzter)
}

func banner(cfg *config.Config, port int, srv *server.Server) {
	p := strconv.Itoa(port)
	var b strings.Builder
	fmt.Fprintf(&b, "\n  ZEITSTRAHL %s  ·  Modus: %s\n\n", version, cfg.Modus)
	lan := server.LANAdressen()
	if cfg.PublicURL != "" {
		fmt.Fprintf(&b, "  Öffentlich:   %s\n", cfg.PublicURL)
	}
	nurLokal := cfg.Bind != "" && net.ParseIP(cfg.Bind) != nil && net.ParseIP(cfg.Bind).IsLoopback()
	fmt.Fprintf(&b, "  Auf diesem Rechner:  http://127.0.0.1:%s\n", p)
	if !nurLokal {
		for _, ip := range lan {
			fmt.Fprintf(&b, "  Im WLAN/LAN:         http://%s:%s\n", ip, p)
		}
	}
	fmt.Fprintf(&b, "\n  Daten: %s\n", cfg.Daten)
	if srv.ClientID() == "" {
		b.WriteString("  Spotify: noch keine Client-ID (geht auch über die Startseite)\n")
	} else {
		fmt.Fprintf(&b, "  Spotify: Redirect-URI in der Spotify-App: http://127.0.0.1:%s/callback", p)
		if cfg.PublicURL != "" {
			fmt.Fprintf(&b, " und %s/callback", cfg.PublicURL)
		}
		b.WriteString("\n")
	}
	if cfg.PasswortErzeugt {
		fmt.Fprintf(&b, "  Passwort für die Spielleitung (neu erzeugt): %s\n", cfg.Passwort)
	}
	if !nurLokal && len(lan) > 0 && cfg.PublicURL == "" {
		b.WriteString("\n  Mit dem Handy scannen:\n\n")
		b.WriteString(server.QRTerminal("http://" + lan[0] + ":" + p))
	}
	if runtime.GOOS == "windows" && !nurLokal {
		b.WriteString("\n  Windows fragt gleich nach der Firewall: „Private Netzwerke“ erlauben, sonst kommen die Handys nicht rein.\n")
	}
	b.WriteString("\n  Zum Beenden Strg+C\n\n")
	fmt.Print(b.String())
}

func browserOeffnen(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
			return
		}
		cmd = exec.Command("xdg-open", url)
	}
	cmd.Start()
}
