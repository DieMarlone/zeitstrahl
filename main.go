// Zeitstrahl: Musik-Zeitstrahl-Partyspiel als eine Datei. Startet den Server mit allen Web-Dateien eingebettet.
package main

import (
	"bufio"
	"context"
	"embed"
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
	"zeitstrahl/internal/modell"
	"zeitstrahl/internal/musik"
	"zeitstrahl/internal/raum"
	"zeitstrahl/internal/server"
	"zeitstrahl/internal/spotify"
	"zeitstrahl/internal/store"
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
		}
	}
	if err := starten(); err != nil {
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

Alles geht auch über zeitstrahl.toml neben der Datei oder Umgebungsvariablen ZEITSTRAHL_*.`)
}

// Unter Windows per Doppelklick gestartet: Fenster offen lassen, damit man den Fehler lesen kann
func warten() {
	if runtime.GOOS == "windows" {
		fmt.Fprintln(os.Stderr, "\nEnter drücken zum Schließen.")
		bufio.NewReader(os.Stdin).ReadString('\n')
	}
}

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
		URIFuer: func(ctx context.Context, host string, s modell.Song) (string, error) { return md.URIFuer(ctx, host, s) },
		Korrektur: func(host string, s modell.Song, jahr int) {
			md.SongAendern(host, s.Schluessel(), &jahr, false)
		},
		SpielSpeichern: func(r *raum.Raum) (int64, error) { return st.SpielSpeichern(server.SpielDaten(r)) },
	})
	srv = server.Neu(cfg, st, sp, md, rm, web, version)
	if n := rm.Laden(); n > 0 {
		log.Printf("%d offene Räume wiederhergestellt", n)
	}
	md.OffeneEinreihen()
	st.Aufraeumen(cfg.StatistikTage)

	ln, port, err := lauschen(cfg)
	if err != nil {
		return err
	}
	hs := &http.Server{Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 120 * time.Second,
		ErrorLog: log.New(io.Discard, "", 0)}

	banner(cfg, port, srv)
	if cfg.Portable() && !cfg.KeinBrowser {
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
	select {
	case err := <-fertig:
		return err
	case <-sig:
	}
	log.Println("Beende …")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	hs.Shutdown(ctx)
	rm.AllesSpeichern()
	return nil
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
