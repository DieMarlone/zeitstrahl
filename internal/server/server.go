// HTTP-Schicht: statische Dateien, API, Spotify-Login, WebSocket.
package server

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"path"
	"strings"
	"time"

	"zeitstrahl/internal/config"
	"zeitstrahl/internal/modell"
	"zeitstrahl/internal/musik"
	"zeitstrahl/internal/raum"
	"zeitstrahl/internal/spotify"
	"zeitstrahl/internal/store"
	"zeitstrahl/internal/update"
)

const sitzungsCookie = "zs"

func init() { mime.AddExtensionType(".woff2", "font/woff2") }

type Server struct {
	cfg     *config.Config
	st      *store.Store
	sp      *spotify.Client
	musik   *musik.Dienst
	raeume  *raum.Manager
	web     fs.FS
	version string

	beitritt *begrenzer
	login    *begrenzer
	update   *update.Dienst
	neustart func()
}

func Neu(cfg *config.Config, st *store.Store, sp *spotify.Client, m *musik.Dienst, rm *raum.Manager, web fs.FS, version string) *Server {
	return &Server{cfg: cfg, st: st, sp: sp, musik: m, raeume: rm, web: web, version: version,
		beitritt: neuerBegrenzer(30, time.Minute), login: neuerBegrenzer(10, time.Minute)}
}

// ClientID: Kommandozeile/Datei hat Vorrang, sonst die über die Einrichtungsseite gespeicherte
func (s *Server) ClientID() string {
	if s.cfg.SpotifyClientID != "" {
		return s.cfg.SpotifyClientID
	}
	return s.st.Einstellung("spotify_client_id")
}

const csp = "default-src 'self'; script-src 'self' https://sdk.scdn.co; frame-src https://sdk.scdn.co; " +
	"connect-src 'self' https://api.spotify.com; style-src 'self'; style-src-attr 'unsafe-inline'; font-src 'self'; " +
	"img-src 'self' data:; media-src 'self' blob:; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "ok\n") })

	mux.HandleFunc("GET /api/ich", s.ich)
	mux.HandleFunc("GET /api/version", s.versionAntwort)
	mux.HandleFunc("GET /api/update", s.updateInfo)
	mux.HandleFunc("POST /api/update", s.updateInstallieren)
	mux.HandleFunc("POST /api/login", s.passwortLogin)
	mux.HandleFunc("POST /api/abmelden", s.abmelden)
	mux.HandleFunc("POST /api/einrichtung", s.einrichtung)
	mux.HandleFunc("GET /auth/spotify", s.spotifyLogin)
	mux.HandleFunc("GET /callback", s.spotifyCallback)
	mux.HandleFunc("GET /api/spotify/token", s.spotifyToken)

	mux.HandleFunc("GET /api/decks", s.decks)
	mux.HandleFunc("GET /api/decks/{id}", s.deck)
	mux.HandleFunc("GET /api/klassiker", s.klassiker)
	mux.HandleFunc("DELETE /api/decks/{id}", s.deckLoeschen)
	mux.HandleFunc("POST /api/decks/{id}/pruefen", s.deckPruefen)
	mux.HandleFunc("POST /api/decks/{id}/auswahl", s.deckAuswahl)
	mux.HandleFunc("POST /api/import", s.importieren)
	mux.HandleFunc("GET /api/playlists", s.playlists)
	mux.HandleFunc("POST /api/korrektur", s.korrektur)
	mux.HandleFunc("POST /api/songs", s.songs)
	mux.HandleFunc("POST /api/uri", s.uri)

	mux.HandleFunc("POST /api/raum", s.raumErstellen)
	mux.HandleFunc("GET /api/raeume", s.raeumeVonHost)
	mux.HandleFunc("GET /api/raum/{code}", s.raumInfo)
	mux.HandleFunc("POST /api/raum/{code}/beitreten", s.raumBeitreten)
	mux.HandleFunc("POST /api/raum/{code}/beenden", s.raumBeenden)
	mux.HandleFunc("GET /api/raum/{code}/cover/{id}", s.raumCover)
	mux.HandleFunc("GET /api/cover/{track}", s.trackCover)
	mux.HandleFunc("GET /ws/{code}", s.ws)
	mux.HandleFunc("GET /api/qr.svg", s.qr)

	mux.HandleFunc("GET /api/statistik", s.statistik)
	mux.HandleFunc("GET /api/statistik/spieler/{key}", s.statistikSpieler)
	mux.HandleFunc("DELETE /api/statistik/spieler/{key}", s.statistikLoeschen)
	mux.HandleFunc("GET /api/statistik.csv", s.statistikCSV)

	mux.HandleFunc("/", s.statisch)
	return s.kopfzeilen(mux)
}

func (s *Server) kopfzeilen(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hd := w.Header()
		hd.Set("Content-Security-Policy", csp)
		hd.Set("Referrer-Policy", "no-referrer")
		hd.Set("X-Content-Type-Options", "nosniff")
		hd.Set("X-Frame-Options", "DENY")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			hd.Set("Cache-Control", "no-store")
		}
		h.ServeHTTP(w, r)
	})
}

// ---------- Hilfen ----------

func jsonAntwort(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func fehler(w http.ResponseWriter, status int, text string) {
	jsonAntwort(w, status, map[string]string{"fehler": text})
}

func lesenJSON(r *http.Request, ziel any) error {
	return json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(ziel)
}

// Spotify-Fehler in Texte ohne Songdaten übersetzen
func spotifyFehlerText(err error) (int, string) {
	var imp *musik.ImportFehler
	if errors.As(err, &imp) {
		return 400, imp.Text
	}
	var f *spotify.Fehler
	if errors.As(err, &f) {
		switch {
		case f.Status == 401:
			return 401, "Spotify-Anmeldung abgelaufen. Bitte neu anmelden."
		case f.Status == 429:
			if f.Warte > 90 {
				return 429, fmt.Sprintf("Spotify bremst gerade. In etwa %d Minuten nochmal versuchen.", (f.Warte+59)/60)
			}
			return 429, "Spotify bremst gerade. Kurz warten und nochmal."
		case f.Reason == "NOT_FOUND":
			return 404, "Diesen Song findet Spotify nicht."
		}
		return 502, "Spotify hat abgelehnt. Nochmal versuchen."
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return 504, "Spotify antwortet nicht."
	}
	return 500, "Das hat nicht geklappt. Nochmal versuchen."
}

func (s *Server) cookieSetzen(w http.ResponseWriter, r *http.Request, id string) {
	http.SetCookie(w, &http.Cookie{Name: sitzungsCookie, Value: id, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode,
		Secure: s.https(r), MaxAge: 90 * 86400})
}

// darfHosten: im portablen Modus jeder im Netz, sonst nur vom Server selbst oder mit Passwort
func (s *Server) darfOhnePasswort(r *http.Request) bool {
	return s.cfg.Portable() || s.lokal(r)
}

// host liefert die Host-ID der Sitzung. erstellen: anonyme Sitzung anlegen, wenn ohne Passwort erlaubt.
func (s *Server) host(w http.ResponseWriter, r *http.Request, erstellen bool) string {
	if c, err := r.Cookie(sitzungsCookie); err == nil {
		if h, ok := s.st.SitzungHost(c.Value); ok {
			return h
		}
	}
	if !erstellen || !s.darfOhnePasswort(r) {
		return ""
	}
	return s.sitzungAnlegen(w, r)
}

func (s *Server) sitzungAnlegen(w http.ResponseWriter, r *http.Request) string {
	h := "anon:" + strings.ReplaceAll(time.Now().Format("060102150405.000000"), ".", "")
	s.st.HostSpeichern(store.Host{ID: h})
	id, err := s.st.SitzungNeu(h)
	if err != nil {
		return ""
	}
	s.cookieSetzen(w, r, id)
	return h
}

func (s *Server) mussHost(w http.ResponseWriter, r *http.Request) (string, bool) {
	h := s.host(w, r, true)
	if h == "" {
		fehler(w, 401, "Bitte erst als Spielleitung anmelden.")
		return "", false
	}
	return h, true
}

// Konto: Host-ID, deren Spotify-Zugang und Decks gelten. Im portablen Modus nutzen alle Geräte im Netz
// die Anmeldung vom Server-Rechner mit. Räume gehören weiter der Sitzung, die sie eröffnet hat,
// sonst käme jeder Mitspieler in die Host-Ansicht mit den Lösungen.
func (s *Server) Konto(h string) string {
	if s.cfg.Portable() && strings.HasPrefix(h, "anon:") {
		if k := s.st.SpotifyHost(); k != "" {
			return k
		}
	}
	return h
}

func (s *Server) mussKonto(w http.ResponseWriter, r *http.Request) (string, bool) {
	h, ok := s.mussHost(w, r)
	return s.Konto(h), ok
}

// ---------- Anmeldung ----------

func (s *Server) ich(w http.ResponseWriter, r *http.Request) {
	h := s.host(w, r, true)
	o := s.origin(r)
	v := map[string]any{
		"version": s.version, "modus": s.cfg.Modus, "host": h != "",
		"clientId": s.ClientID() != "", "clientIdAusConfig": s.cfg.SpotifyClientID != "",
		"loginMoeglich": loginMoeglich(o), "redirect": o + "/callback",
		"lokaleAdresse": "", "passwortNoetig": h == "" && !s.darfOhnePasswort(r),
	}
	if !loginMoeglich(o) && s.cfg.PublicURL == "" {
		_, port, _ := strings.Cut(r.Host, ":")
		if port == "" {
			port = "80"
		}
		v["lokaleAdresse"] = "http://127.0.0.1:" + port
	}
	if l, lh, ok := s.raeume.Laufend(); ok {
		v["laufend"] = map[string]any{"code": l.Code, "modus": l.Modus, "phase": l.Phase, "eigener": h != "" && lh == h,
			"beendbar": s.darfBeenden(r, h, l.Code)}
	}
	if k := s.Konto(h); strings.HasPrefix(k, "sp:") {
		if hd, ok := s.st.Host(k); ok {
			var t spotify.Token
			v["spotify"] = map[string]any{"name": hd.Name, "produkt": hd.Produkt, "verbunden": s.st.Token(k, &t),
				"abmelden": k == h || s.lokal(r)}
		}
	}
	jsonAntwort(w, 200, v)
}

func (s *Server) passwortLogin(w http.ResponseWriter, r *http.Request) {
	if !s.login.erlaubt(s.clientIP(r)) {
		fehler(w, 429, "Zu viele Versuche. Kurz warten.")
		return
	}
	var d struct {
		Passwort string `json:"passwort"`
	}
	lesenJSON(r, &d)
	if s.cfg.Passwort == "" || d.Passwort != s.cfg.Passwort {
		fehler(w, 403, "Passwort stimmt nicht.")
		return
	}
	s.sitzungAnlegen(w, r)
	jsonAntwort(w, 200, map[string]bool{"ok": true})
}

func (s *Server) abmelden(w http.ResponseWriter, r *http.Request) {
	// Am Server-Rechner gilt das Abmelden für alle, sonst wäre man über das gemeinsame Konto gleich wieder drin
	if s.cfg.Portable() && s.lokal(r) {
		if k := s.Konto(s.host(w, r, false)); strings.HasPrefix(k, "sp:") {
			s.st.TokenSpeichern(k, nil)
		}
	}
	if c, err := r.Cookie(sitzungsCookie); err == nil {
		s.st.SitzungLoeschen(c.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: sitzungsCookie, Value: "", Path: "/", MaxAge: -1})
	jsonAntwort(w, 200, map[string]bool{"ok": true})
}

func (s *Server) einrichtung(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.mussHost(w, r); !ok {
		return
	}
	if s.cfg.SpotifyClientID != "" {
		fehler(w, 409, "Die Client-ID kommt aus der Konfiguration und lässt sich hier nicht ändern.")
		return
	}
	var d struct {
		ClientID string `json:"clientId"`
	}
	lesenJSON(r, &d)
	id := strings.TrimSpace(d.ClientID)
	if id != "" && (len(id) != 32 || strings.Trim(id, "0123456789abcdef") != "") {
		fehler(w, 400, "Eine Client-ID hat 32 Zeichen aus 0–9 und a–f.")
		return
	}
	s.st.EinstellungSetzen("spotify_client_id", id)
	jsonAntwort(w, 200, map[string]bool{"ok": true})
}

func (s *Server) spotifyLogin(w http.ResponseWriter, r *http.Request) {
	o := s.origin(r)
	if s.ClientID() == "" || !loginMoeglich(o) {
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}
	h := s.host(w, r, true)
	if h == "" {
		http.Redirect(w, r, "/?fehler=passwort", http.StatusFound)
		return
	}
	c, _ := r.Cookie(sitzungsCookie)
	sitzung := ""
	if c != nil {
		sitzung = c.Value
	}
	// Cookie wurde evtl. gerade erst gesetzt
	if sitzung == "" {
		for _, sc := range w.Header().Values("Set-Cookie") {
			if v, ok := strings.CutPrefix(sc, sitzungsCookie+"="); ok {
				sitzung, _, _ = strings.Cut(v, ";")
			}
		}
	}
	http.Redirect(w, r, s.sp.LoginURL(o+"/callback", sitzung), http.StatusFound)
}

func (s *Server) spotifyCallback(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if q.Get("error") != "" {
		http.Redirect(w, r, "/?fehler=abgebrochen", http.StatusFound)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	t, sitzung, err := s.sp.Callback(ctx, q.Get("state"), q.Get("code"))
	if err != nil {
		log.Printf("Spotify-Login: %v", err)
		http.Redirect(w, r, "/?fehler=login", http.StatusFound)
		return
	}
	ich, err := s.sp.IchMitToken(ctx, t.Access)
	if err != nil {
		log.Printf("Spotify /me: %v", err)
		grund := "login"
		if spotify.IstStatus(err, 403) {
			grund = "freischalten"
		}
		http.Redirect(w, r, "/?fehler="+grund, http.StatusFound)
		return
	}
	h := "sp:" + ich.ID
	name := ich.DisplayName
	if name == "" {
		name = ich.ID
	}
	s.st.HostSpeichern(store.Host{ID: h, Name: name, Produkt: ich.Product})
	s.st.TokenSpeichern(h, t)
	if _, ok := s.st.SitzungHost(sitzung); ok {
		s.st.SitzungUmhaengen(sitzung, h)
	} else if id, err := s.st.SitzungNeu(h); err == nil {
		s.cookieSetzen(w, r, id)
	}
	log.Printf("Spotify verbunden: %s", name)
	http.Redirect(w, r, "/?spotify=ok", http.StatusFound)
}

func (s *Server) spotifyToken(w http.ResponseWriter, r *http.Request) {
	h, ok := s.mussKonto(w, r)
	if !ok {
		return
	}
	t, err := s.sp.AccessToken(r.Context(), h, r.URL.Query().Get("neu") == "1")
	if err != nil {
		st, txt := spotifyFehlerText(err)
		fehler(w, st, txt)
		return
	}
	jsonAntwort(w, 200, map[string]any{"access": t.Access, "ablauf": t.Ablauf.UnixMilli()})
}

// ---------- Decks ----------

type deckInfo struct {
	ID          string             `json:"id"`
	Name        string             `json:"name"`
	Anzahl      int                `json:"anzahl"`
	Gesamt      int                `json:"gesamt"`
	Offen       int                `json:"offen"`
	Unsicher    int                `json:"unsicher"`
	Fortschritt *musik.Fortschritt `json:"fortschritt,omitempty"`
}

func (s *Server) decks(w http.ResponseWriter, r *http.Request) {
	h, ok := s.mussKonto(w, r)
	if !ok {
		return
	}
	ds, err := s.st.Decks(h)
	if err != nil {
		fehler(w, 500, "Decks lassen sich nicht laden.")
		return
	}
	out := []deckInfo{}
	for _, d := range ds {
		songs := s.musik.KorrekturenAnwenden(d.Songs)
		i := deckInfo{ID: d.ID, Name: d.Name, Gesamt: len(songs), Fortschritt: s.musik.Fortschritt(h, d.ID)}
		for _, x := range songs {
			if !x.Aus {
				i.Anzahl++
			}
			switch x.Status {
			case "":
				i.Offen++
			case "unsicher":
				i.Unsicher++
			}
		}
		out = append(out, i)
	}
	jsonAntwort(w, 200, out)
}

// Songliste mit Jahren: nur für die Spielleitung, Spoiler
func (s *Server) deck(w http.ResponseWriter, r *http.Request) {
	h, ok := s.mussKonto(w, r)
	if !ok {
		return
	}
	d, ok := s.st.Deck(h, r.PathValue("id"))
	if !ok {
		fehler(w, 404, "Deck nicht gefunden.")
		return
	}
	d.Songs = s.musik.KorrekturenAnwenden(d.Songs)
	jsonAntwort(w, 200, d)
}

// Eingebaute Klassiker als Liste zum Korrigieren, ebenfalls Spoiler
func (s *Server) klassiker(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.mussKonto(w, r); !ok {
		return
	}
	jsonAntwort(w, 200, modell.Deck{ID: "klassiker", Name: "Klassiker", Songs: s.musik.KorrekturenAnwenden(s.musik.Klassiker)})
}

func (s *Server) deckLoeschen(w http.ResponseWriter, r *http.Request) {
	h, ok := s.mussKonto(w, r)
	if !ok {
		return
	}
	if err := s.musik.DeckLoeschen(h, r.PathValue("id")); err != nil {
		fehler(w, 500, "Löschen hat nicht geklappt.")
		return
	}
	jsonAntwort(w, 200, map[string]bool{"ok": true})
}

func (s *Server) deckPruefen(w http.ResponseWriter, r *http.Request) {
	h, ok := s.mussKonto(w, r)
	if !ok {
		return
	}
	s.musik.Pruefen(h, r.PathValue("id"))
	jsonAntwort(w, 200, map[string]bool{"ok": true})
}

func (s *Server) deckAuswahl(w http.ResponseWriter, r *http.Request) {
	h, ok := s.mussKonto(w, r)
	if !ok {
		return
	}
	var d struct {
		Schluessel string `json:"schluessel"`
		An         bool   `json:"an"`
	}
	lesenJSON(r, &d)
	if err := s.musik.Auswahl(h, r.PathValue("id"), d.Schluessel, d.An); errors.Is(err, musik.ErrDeckFehlt) {
		fehler(w, 404, "Deck nicht gefunden.")
		return
	} else if err != nil {
		fehler(w, 500, "Speichern hat nicht geklappt.")
		return
	}
	jsonAntwort(w, 200, map[string]bool{"ok": true})
}

func (s *Server) importieren(w http.ResponseWriter, r *http.Request) {
	h, ok := s.mussKonto(w, r)
	if !ok {
		return
	}
	var d struct {
		Eingabe string `json:"eingabe"`
	}
	lesenJSON(r, &d)
	// Läuft zu Ende, auch wenn das Handy zwischendurch die Verbindung verliert
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 2*time.Minute)
	defer cancel()
	deck, ueb, err := s.musik.PlaylistImportieren(ctx, h, d.Eingabe)
	if err != nil {
		st, txt := spotifyFehlerText(err)
		fehler(w, st, txt)
		return
	}
	jsonAntwort(w, 200, map[string]any{"id": deck.ID, "name": deck.Name, "anzahl": len(deck.Songs), "uebersprungen": ueb})
}

func (s *Server) playlists(w http.ResponseWriter, r *http.Request) {
	h, ok := s.mussKonto(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
	defer cancel()
	l, err := s.musik.MeinePlaylists(ctx, h)
	if err != nil {
		st, txt := spotifyFehlerText(err)
		fehler(w, st, txt)
		return
	}
	if l == nil {
		l = []musik.Playlist{}
	}
	jsonAntwort(w, 200, l)
}

func (s *Server) korrektur(w http.ResponseWriter, r *http.Request) {
	h, ok := s.mussKonto(w, r)
	if !ok {
		return
	}
	var d struct {
		Schluessel string `json:"schluessel"`
		Jahr       *int   `json:"jahr"`
		Weg        bool   `json:"weg"`
		// Beide gesetzt: Titel und Interpret ändern, leer = Original
		Titel     *string `json:"titel"`
		Interpret *string `json:"interpret"`
	}
	if lesenJSON(r, &d) != nil || d.Schluessel == "" || (d.Jahr != nil && (*d.Jahr < 1900 || *d.Jahr > 2099)) {
		fehler(w, 400, "Ungültige Korrektur.")
		return
	}
	if d.Titel != nil && d.Interpret != nil {
		t := store.Texte{Titel: strings.TrimSpace(*d.Titel), Interpret: strings.TrimSpace(*d.Interpret)}
		if len([]rune(t.Titel)) > 200 || len([]rune(t.Interpret)) > 200 {
			fehler(w, 400, "Titel oder Interpret ist zu lang.")
			return
		}
		if err := s.st.KorrekturTexteSetzen(d.Schluessel, t); err != nil {
			fehler(w, 500, "Speichern hat nicht geklappt.")
			return
		}
		if d.Jahr == nil && !d.Weg {
			jsonAntwort(w, 200, map[string]bool{"ok": true})
			return
		}
	}
	if err := s.musik.SongAendern(h, d.Schluessel, d.Jahr, d.Weg); err != nil {
		fehler(w, 500, "Speichern hat nicht geklappt.")
		return
	}
	jsonAntwort(w, 200, map[string]bool{"ok": true})
}

type songAuswahl struct {
	Sprachen map[string]bool `json:"sprachen"`
	Decks    []string        `json:"decks"`
}

// Songs für den Klassik-Modus. Ohne Spielleitung gibt es nur das Klassiker-Deck.
func (s *Server) songs(w http.ResponseWriter, r *http.Request) {
	var d songAuswahl
	lesenJSON(r, &d)
	h := s.Konto(s.host(w, r, true))
	jsonAntwort(w, 200, s.musik.SpielSongs(h, d.Sprachen, d.Decks))
}

func (s *Server) uri(w http.ResponseWriter, r *http.Request) {
	h, ok := s.mussKonto(w, r)
	if !ok {
		return
	}
	var d modell.Song
	lesenJSON(r, &d)
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	u, err := s.musik.URIFuer(ctx, h, modell.Song{T: d.T, A: d.A, URI: d.URI})
	if err != nil {
		st, txt := spotifyFehlerText(err)
		fehler(w, st, txt)
		return
	}
	jsonAntwort(w, 200, map[string]string{"uri": u})
}

// ---------- Räume ----------

func (s *Server) raumErstellen(w http.ResponseWriter, r *http.Request) {
	h, ok := s.mussHost(w, r)
	if !ok {
		return
	}
	var d struct {
		songAuswahl
		Einst raum.Einstellungen `json:"einst"`
	}
	if lesenJSON(r, &d) != nil {
		fehler(w, 400, "Ungültige Anfrage.")
		return
	}
	if l, _, ok := s.raeume.Laufend(); ok {
		fehler(w, 409, "Es läuft schon ein Spiel (Raum "+l.Code+"). Spiel mit oder beende es auf der Startseite.")
		return
	}
	k := s.Konto(h)
	songs := s.musik.SpielSongs(k, d.Sprachen, d.Decks)
	var t spotify.Token
	mitSpotify := strings.HasPrefix(k, "sp:") && s.st.Token(k, &t)
	code, err := s.raeume.Erstellen(h, d.Einst, songs, mitSpotify)
	if err != nil {
		fehler(w, 400, err.Error())
		return
	}
	log.Printf("Raum %s eröffnet (%s, %d Songs)", code, raum.Normalisieren(d.Einst).Modus, len(songs))
	jsonAntwort(w, 200, map[string]string{"code": code})
}

func (s *Server) raeumeVonHost(w http.ResponseWriter, r *http.Request) {
	h := s.host(w, r, false)
	out := []raum.Info{}
	if h != "" {
		if l := s.raeume.RaeumeVonHost(h); l != nil {
			out = l
		}
	}
	jsonAntwort(w, 200, out)
}

func (s *Server) raumInfo(w http.ResponseWriter, r *http.Request) {
	code := strings.ToUpper(r.PathValue("code"))
	i, ok := s.raeume.Info(code)
	if !ok {
		fehler(w, 404, raum.ErrKeinRaum.Error())
		return
	}
	jsonAntwort(w, 200, map[string]any{"code": i.Code, "modus": i.Modus, "phase": i.Phase,
		"host": s.raeume.IstHost(code, s.host(w, r, false)), "beitritt": s.beitrittsBasis(r) + "/r/" + code})
}

// darfBeenden: eigener Raum und Server-Rechner immer. Alle anderen, die ein Spiel leiten dürfen, erst wenn
// das Spielbrett nicht mehr offen ist, sonst könnte jeder Gast ein laufendes Spiel abbrechen.
func (s *Server) darfBeenden(r *http.Request, h, code string) bool {
	return s.raeume.IstHost(code, h) || s.lokal(r) || (h != "" && !s.raeume.HostVerbunden(code))
}

func (s *Server) raumBeenden(w http.ResponseWriter, r *http.Request) {
	// Eigener Header: fremde Webseiten können ihn nicht setzen
	if r.Header.Get("X-Zeitstrahl") != "beenden" {
		fehler(w, 403, "Ungültige Anfrage.")
		return
	}
	code := strings.ToUpper(r.PathValue("code"))
	if !s.darfBeenden(r, s.host(w, r, true), code) {
		fehler(w, 403, "Das Spielbrett ist noch offen. Beende das Spiel dort oder am Server-Rechner.")
		return
	}
	if err := s.raeume.Abbrechen(code); err != nil {
		fehler(w, 404, err.Error())
		return
	}
	log.Printf("Raum %s von der Startseite aus beendet", code)
	jsonAntwort(w, 200, map[string]bool{"ok": true})
}

func (s *Server) raumBeitreten(w http.ResponseWriter, r *http.Request) {
	if !s.beitritt.erlaubt(s.clientIP(r)) {
		fehler(w, 429, "Zu viele Versuche. Kurz warten.")
		return
	}
	var d struct {
		Name  string `json:"name"`
		Token string `json:"token"`
	}
	lesenJSON(r, &d)
	id, tok, err := s.raeume.Beitreten(strings.ToUpper(r.PathValue("code")), d.Name, d.Token)
	if err != nil {
		st := 400
		if errors.Is(err, raum.ErrKeinRaum) {
			st = 404
		}
		fehler(w, st, err.Error())
		return
	}
	jsonAntwort(w, 200, map[string]string{"id": id, "token": tok})
}

// Cover zum gerade aufgelösten Song. Ohne Anmeldung, weil Mitspieler keine Sitzung als Spielleitung haben.
func (s *Server) raumCover(w http.ResponseWriter, r *http.Request) {
	song, h, ok := s.raeume.CoverSong(strings.ToUpper(r.PathValue("code")), r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	s.coverSenden(w, r, s.Konto(h), song)
}

// Klassik-Modus auf einem Handy: Das Spiel läuft im Browser, der die URI schon kennt
func (s *Server) trackCover(w http.ResponseWriter, r *http.Request) {
	h, ok := s.mussKonto(w, r)
	if !ok {
		return
	}
	s.coverSenden(w, r, h, modell.Song{URI: "spotify:track:" + r.PathValue("track")})
}

func (s *Server) coverSenden(w http.ResponseWriter, r *http.Request, h string, song modell.Song) {
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	b, err := s.musik.Cover(ctx, h, song)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", b.Typ)
	w.Header().Set("Cache-Control", "private, max-age=86400")
	w.Write(b.Daten)
}

func (s *Server) qr(w http.ResponseWriter, r *http.Request) {
	d := r.URL.Query().Get("d")
	if d == "" || len(d) > 300 {
		http.Error(w, "zu lang", 400)
		return
	}
	svg, err := QRSVG(d)
	if err != nil {
		http.Error(w, "geht nicht", 400)
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	io.WriteString(w, svg)
}

// ---------- Statistik ----------

func (s *Server) statistikErlaubt(w http.ResponseWriter, r *http.Request) bool {
	if s.cfg.Portable() || s.host(w, r, false) != "" || s.lokal(r) {
		return true
	}
	fehler(w, 401, "Die Statistik sieht nur die Spielleitung.")
	return false
}

func (s *Server) statistik(w http.ResponseWriter, r *http.Request) {
	if !s.statistikErlaubt(w, r) {
		return
	}
	b, err := s.st.Bestenliste()
	if err != nil {
		fehler(w, 500, "Statistik lässt sich nicht laden.")
		return
	}
	sp, _ := s.st.LetzteSpiele(30)
	if b == nil {
		b = []store.Bestenzeile{}
	}
	if sp == nil {
		sp = []store.SpielZeile{}
	}
	jsonAntwort(w, 200, map[string]any{"bestenliste": b, "spiele": sp})
}

func (s *Server) statistikSpieler(w http.ResponseWriter, r *http.Request) {
	if !s.statistikErlaubt(w, r) {
		return
	}
	v, err := s.st.SpielerVerlauf(r.PathValue("key"))
	if err != nil {
		fehler(w, 500, "Verlauf lässt sich nicht laden.")
		return
	}
	if v == nil {
		v = []store.VerlaufPunkt{}
	}
	jsonAntwort(w, 200, v)
}

func (s *Server) statistikLoeschen(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.mussHost(w, r); !ok {
		return
	}
	if err := s.st.SpielerLoeschen(r.PathValue("key")); err != nil {
		fehler(w, 500, "Löschen hat nicht geklappt.")
		return
	}
	jsonAntwort(w, 200, map[string]bool{"ok": true})
}

func (s *Server) statistikCSV(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.mussHost(w, r); !ok {
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="zeitstrahl-statistik.csv"`)
	w.Write([]byte("\xef\xbb\xbf")) // BOM, damit Excel Umlaute richtig liest
	cw := csv.NewWriter(w)
	cw.Comma = ';'
	s.st.TippsExport(func(z []string) { cw.Write(z) })
	cw.Flush()
}

// SpielSpeichern wandelt einen beendeten Raum in Statistik-Zeilen
func SpielDaten(r *raum.Raum) store.SpielDaten {
	d := store.SpielDaten{Raum: r.Code, Modus: r.Einst.Modus, Start: r.Erstellt.Unix(), Ende: time.Now().Unix(), Runden: len(r.Verlauf)}
	if len(r.Verlauf) > 0 {
		d.Start = r.Verlauf[0].Start.Unix()
	}
	if r.Stat != nil {
		d.Info = map[string]any{"schwerster": r.Stat.Schwerster, "leichtester": r.Stat.Leichtester, "ausreisser": r.Stat.Ausreisser}
		for _, sp := range r.Stat.Spieler {
			punkte := sp.Punkte
			if r.MitKarten() {
				punkte = sp.Karten
			}
			d.Teilnahmen = append(d.Teilnahmen, store.TeilnahmeDaten{NameKey: raum.NameKey(sp.Name), Name: sp.Name, Punkte: punkte, Platz: sp.Platz, Stats: sp})
		}
	}
	for _, rd := range r.Verlauf {
		song := r.Songs[rd.Song]
		for id, t := range rd.Tipps {
			p := r.SpielerMitID(id)
			if p == nil {
				continue
			}
			d.Tipps = append(d.Tipps, store.TippDaten{Runde: rd.Nr, NameKey: raum.NameKey(p.Name), SongKey: song.Schluessel(),
				Titel: song.T, Interpret: song.A, Jahr: *song.Y, Tipp: t.Jahr, Abw: t.Abw, Richtig: t.Richtig,
				Punkte: t.Punkte, TitelOK: t.TitelOK, InterpretOK: t.InterpretOK, Ms: t.Ms})
		}
	}
	return d
}

// ---------- Statische Dateien ----------

var gesperrt = []string{"prototype/", "tests/", "deploy/", "internal/", "."}

func (s *Server) statisch(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" && r.Method != "HEAD" {
		http.Error(w, "nicht erlaubt", http.StatusMethodNotAllowed)
		return
	}
	p := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	for _, g := range gesperrt {
		if strings.HasPrefix(p, g) {
			http.NotFound(w, r)
			return
		}
	}
	if strings.HasPrefix(p, "api/") {
		fehler(w, 404, "Unbekannt.")
		return
	}
	if p == "" {
		p = "index.html"
	}
	f, err := s.web.Open(p)
	if err == nil {
		st, _ := f.Stat()
		f.Close()
		if st != nil && st.IsDir() {
			err = fs.ErrNotExist
		}
	}
	if err != nil {
		// Unbekannter Pfad (/r/ABCD, /statistik …): die Seite selbst, das Routing macht main.js
		if path.Ext(p) != "" {
			http.NotFound(w, r)
			return
		}
		p = "index.html"
	}
	switch {
	case p == "index.html":
		w.Header().Set("Cache-Control", "no-cache")
	case strings.HasPrefix(p, "fonts/") && strings.HasSuffix(p, ".woff2"):
		// Schriftdateien ändern sich nie, fonts.css schon (neue Designs), die fällt unten rein
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	default:
		// Ohne Hashes in Dateinamen: immer kurz nachfragen (304, wenn unverändert), sonst mischt der Browser nach einem Update alte und neue Dateien
		w.Header().Set("Cache-Control", "no-cache")
	}
	http.ServeFileFS(w, r, s.web, p)
}
