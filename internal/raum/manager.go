package raum

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	mrand "math/rand/v2"
	"sync"
	"time"

	"zeitstrahl/internal/modell"
)

const Inaktiv = 2 * time.Hour

type Speicher interface {
	RaumSpeichern(code string, zustand []byte) error
	RaumLoeschen(code string)
	Raeume() (map[string][]byte, error)
}

type Hooks struct {
	// URIFuer löst einen Song in eine Spotify-URI auf, im Namen des Hosts
	URIFuer func(ctx context.Context, host string, s modell.Song) (string, error)
	// Korrektur speichert Jahr und, wenn texte gesetzt ist, auch Titel und Interpret dauerhaft
	Korrektur func(host string, s modell.Song, jahr int, texte bool)
	// SpielSpeichern legt das fertige Spiel in der Statistik ab
	SpielSpeichern func(r *Raum) (int64, error)
}

type Client struct {
	Rolle     string // host | spieler
	SpielerID string
	Senden    chan []byte
}

type eintrag struct {
	mu      sync.Mutex
	r       *Raum
	clients map[*Client]bool
	timer   *time.Timer
	rng     *mrand.Rand

	uriSong   int // Runde, für die uri gilt (Song-Index + Nr)
	uriNr     int
	uri       string
	uriFehler string
}

type Manager struct {
	mu     sync.Mutex
	raeume map[string]*eintrag
	sp     Speicher
	hooks  Hooks
	jetzt  func() time.Time
}

func zufallsRng() *mrand.Rand {
	var b [16]byte
	rand.Read(b[:])
	return mrand.New(mrand.NewPCG(binary.LittleEndian.Uint64(b[:8]), binary.LittleEndian.Uint64(b[8:])))
}

func NeuerManager(sp Speicher, h Hooks) *Manager {
	return &Manager{raeume: map[string]*eintrag{}, sp: sp, hooks: h, jetzt: time.Now}
}

// Laden holt die Räume nach einem Neustart zurück
func (m *Manager) Laden() int {
	alle, err := m.sp.Raeume()
	if err != nil {
		log.Printf("Räume laden: %v", err)
		return 0
	}
	n := 0
	for code, z := range alle {
		r := &Raum{}
		if err := json.Unmarshal(z, r); err != nil {
			log.Printf("Raum %s kaputt, verworfen: %v", code, err)
			m.sp.RaumLoeschen(code)
			continue
		}
		if m.jetzt().Sub(r.Zuletzt) > Inaktiv {
			m.sp.RaumLoeschen(code)
			continue
		}
		if r.Benutzt == nil {
			r.Benutzt = map[int]bool{}
		}
		e := &eintrag{r: r, clients: map[*Client]bool{}, rng: zufallsRng(), uriNr: -1}
		m.raeume[code] = e
		e.mu.Lock()
		m.rundeVorbereiten(e)
		e.mu.Unlock()
		n++
	}
	return n
}

const codeZeichen = "ABCDEFGHJKLMNPQRSTUVWXYZ"

func (m *Manager) neuerCode() string {
	for {
		b := make([]byte, 4)
		rand.Read(b)
		for i := range b {
			b[i] = codeZeichen[int(b[i])%len(codeZeichen)]
		}
		if _, belegt := m.raeume[string(b)]; !belegt {
			return string(b)
		}
	}
}

func (m *Manager) Erstellen(host string, e Einstellungen, songs []modell.Song, spotify bool) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	code := m.neuerCode()
	r, err := Neu(code, host, e, songs, spotify, m.jetzt())
	if err != nil {
		return "", err
	}
	en := &eintrag{r: r, clients: map[*Client]bool{}, rng: zufallsRng(), uriNr: -1}
	m.raeume[code] = en
	en.mu.Lock()
	m.speichern(en)
	en.mu.Unlock()
	return code, nil
}

func (m *Manager) hole(code string) *eintrag {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.raeume[code]
}

// Info für die Beitrittsseite, ohne Spoiler
type Info struct {
	Code  string `json:"code"`
	Modus string `json:"modus"`
	Phase string `json:"phase"`
}

func (m *Manager) Info(code string) (*Info, bool) {
	e := m.hole(code)
	if e == nil {
		return nil, false
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return &Info{Code: code, Modus: e.r.Einst.Modus, Phase: e.r.Phase}, true
}

// RaeumeVonHost: offene Räume eines Hosts, damit er nach einem Neuladen zurückfindet
func (m *Manager) RaeumeVonHost(host string) []Info {
	m.mu.Lock()
	liste := make([]*eintrag, 0, len(m.raeume))
	for _, e := range m.raeume {
		liste = append(liste, e)
	}
	m.mu.Unlock()
	var out []Info
	for _, e := range liste {
		e.mu.Lock()
		if e.r.Host == host && e.r.Phase != PhaseEnde {
			out = append(out, Info{Code: e.r.Code, Modus: e.r.Einst.Modus, Phase: e.r.Phase})
		}
		e.mu.Unlock()
	}
	return out
}

// Es gibt nur ein Spotify-Konto pro Server, also läuft höchstens ein Spiel gleichzeitig.
// Ein Raum zählt, solange jemand verbunden ist. Ein laufendes Spiel zählt auch kurz ohne Verbindung,
// damit ein neu geladener Host-Bildschirm seinen Platz nicht verliert. Eine leere Lobby blockiert nichts.
const Ruhezeit = 30 * time.Minute

func (m *Manager) Laufend() (Info, string, bool) {
	m.mu.Lock()
	liste := make([]*eintrag, 0, len(m.raeume))
	for _, e := range m.raeume {
		liste = append(liste, e)
	}
	m.mu.Unlock()
	var best *Raum
	for _, e := range liste {
		e.mu.Lock()
		kuerzlich := e.r.Phase != PhaseLobby && m.jetzt().Sub(e.r.Zuletzt) < Ruhezeit
		aktiv := e.r.Phase != PhaseEnde && (len(e.clients) > 0 || kuerzlich)
		if aktiv && (best == nil || e.r.Zuletzt.After(best.Zuletzt)) {
			best = e.r
		}
		e.mu.Unlock()
	}
	if best == nil {
		return Info{}, "", false
	}
	return Info{Code: best.Code, Modus: best.Einst.Modus, Phase: best.Phase}, best.Host, true
}

func (m *Manager) IstHost(code, host string) bool {
	e := m.hole(code)
	if e == nil || host == "" {
		return false
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.r.Host == host
}

func zufallsHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

var ErrKeinRaum = errors.New("Diesen Raum gibt es nicht (mehr).")

// Beitreten gibt Spieler-ID und Token zurück. Mit gültigem Token kommt man als derselbe Spieler zurück.
func (m *Manager) Beitreten(code, name, token string) (string, string, error) {
	e := m.hole(code)
	if e == nil {
		return "", "", ErrKeinRaum
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if p := e.r.SpielerMitToken(token); p != nil {
		return p.ID, p.Token, nil
	}
	online := func(id string) bool {
		for c := range e.clients {
			if c.SpielerID == id {
				return true
			}
		}
		return false
	}
	p, err := e.r.Beitreten(name, zufallsHex(6), zufallsHex(16), online, e.rng)
	if err != nil {
		return "", "", err
	}
	m.geaendert(e)
	return p.ID, p.Token, nil
}

// SpielerZuToken prüft das Token beim WebSocket-Aufbau
func (m *Manager) SpielerZuToken(code, token string) (string, bool) {
	e := m.hole(code)
	if e == nil {
		return "", false
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if p := e.r.SpielerMitToken(token); p != nil {
		return p.ID, true
	}
	return "", false
}

func (m *Manager) Verbinden(code string, c *Client) (func(), error) {
	e := m.hole(code)
	if e == nil {
		return nil, ErrKeinRaum
	}
	e.mu.Lock()
	e.clients[c] = true
	m.sendenAlle(e)
	e.mu.Unlock()
	return func() {
		e.mu.Lock()
		delete(e.clients, c)
		m.sendenAlle(e)
		e.mu.Unlock()
	}, nil
}

type Nachricht struct {
	A         string         `json:"a"`
	Einst     *Einstellungen `json:"einst,omitempty"`
	ID        string         `json:"id,omitempty"`
	Jahr      *int           `json:"jahr,omitempty"`
	Slot      *int           `json:"slot,omitempty"`
	Wahl      string         `json:"wahl,omitempty"`
	Titel     string         `json:"titel,omitempty"`
	Interpret string         `json:"interpret,omitempty"`
}

func (m *Manager) Bearbeiten(code string, c *Client, n Nachricht) error {
	e := m.hole(code)
	if e == nil {
		return ErrKeinRaum
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	r := e.r
	jetzt := m.jetzt()
	var err error
	if c.Rolle == "spieler" {
		switch n.A {
		case "tipp":
			err = r.Tippen(c.SpielerID, Tipp{Jahr: n.Jahr, Slot: n.Slot, Wahl: n.Wahl, Titel: n.Titel, Interpret: n.Interpret}, jetzt)
			if err == nil && r.AlleAbgegeben() {
				err = r.Aufloesen()
			}
		case "legen":
			if n.Slot == nil {
				err = ErrPhase
			} else if err = r.Legen(c.SpielerID, *n.Slot, n.Titel, n.Interpret, jetzt); err == nil && r.KeinerMehr() {
				err = r.Aufloesen()
			}
		case "widerspruch":
			if n.Slot == nil {
				err = ErrPhase
			} else if err = r.Widersprechen(c.SpielerID, *n.Slot); err == nil && r.KeinerMehr() {
				err = r.Aufloesen()
			}
		case "buzz":
			err = r.Buzzern(c.SpielerID, jetzt)
		case "antwort":
			err = r.Antworten(c.SpielerID, n.Titel, n.Interpret, jetzt)
		case "tauschen":
			err = r.Tauschen(c.SpielerID, jetzt, e.rng)
		case "kaufen":
			err = r.Kaufen(c.SpielerID, e.rng)
		case "ping":
			return nil
		default:
			err = ErrPhase
		}
	} else {
		switch n.A {
		case "einst":
			if r.Phase != PhaseLobby || n.Einst == nil {
				err = ErrPhase
			} else {
				r.Einst = Normalisieren(*n.Einst)
			}
		case "start":
			err = r.Starten(jetzt, e.rng)
		case "aufloesen":
			err = r.Aufloesen()
		case "weiter":
			err = r.Weiter(jetzt, e.rng)
		case "ueberspringen":
			err = r.Ueberspringen(jetzt, e.rng)
		case "zeigen":
			if r.Runde != nil {
				r.Runde.Zeigen = true
			}
		case "entfernen":
			r.Entfernen(n.ID)
			if r.Einst.Modus == ModusKlassik {
				r.AktivWeg(jetzt, e.rng)
				if r.KeinerMehr() {
					r.Aufloesen()
				}
			} else if r.Phase == PhaseRunde && r.AlleAbgegeben() {
				r.Aufloesen()
			}
		case "gewusst":
			err = r.Gewusst()
		case "gelten":
			err = r.Gelten(n.ID, jetzt)
		case "auto":
			r.Einst.AutoWeiter = !r.Einst.AutoWeiter
		case "korrektur":
			if n.Jahr == nil {
				err = ErrPhase
			} else {
				var texte bool
				if texte, err = r.Korrigieren(*n.Jahr, n.Titel, n.Interpret); err == nil && m.hooks.Korrektur != nil {
					m.hooks.Korrektur(r.Host, r.Songs[r.Runde.Song], *n.Jahr, texte)
				}
			}
		case "beenden":
			if r.Phase == PhaseLobby || r.Phase == PhaseEnde {
				err = ErrPhase
			} else {
				r.Beenden()
			}
		case "nochmal":
			if r.Phase != PhaseEnde {
				err = ErrPhase
			} else {
				r.Zuruecksetzen()
			}
		case "schliessen":
			m.schliessen(e)
			return nil
		case "ping":
			return nil
		default:
			err = ErrPhase
		}
	}
	if err != nil {
		return err
	}
	m.geaendert(e)
	return nil
}

// HostVerbunden: ist das Spielbrett gerade offen?
func (m *Manager) HostVerbunden(code string) bool {
	e := m.hole(code)
	if e == nil {
		return false
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	for c := range e.clients {
		if c.Rolle == "host" {
			return true
		}
	}
	return false
}

// Abbrechen beendet ein Spiel von außen, wenn niemand mehr ans Spielbrett kommt. Gespielte Runden zählen
// wie beim normalen Beenden, eine Lobby wird geschlossen. Wer das darf, entscheidet der Server.
func (m *Manager) Abbrechen(code string) error {
	e := m.hole(code)
	if e == nil {
		return ErrKeinRaum
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	switch e.r.Phase {
	case PhaseEnde:
	case PhaseLobby:
		m.schliessen(e)
	default:
		e.r.Beenden()
		m.geaendert(e)
	}
	return nil
}

func (m *Manager) schliessen(e *eintrag) {
	if e.timer != nil {
		e.timer.Stop()
	}
	b, _ := json.Marshal(map[string]any{"typ": "geschlossen"})
	for c := range e.clients {
		select {
		case c.Senden <- b:
		default:
		}
	}
	m.mu.Lock()
	delete(m.raeume, e.r.Code)
	m.mu.Unlock()
	m.sp.RaumLoeschen(e.r.Code)
}

// geaendert: nach jeder Änderung speichern, Timer und URI vorbereiten, alle benachrichtigen. e.mu ist gesperrt.
func (m *Manager) geaendert(e *eintrag) {
	e.r.Zuletzt = m.jetzt()
	if e.r.Phase == PhaseEnde && e.r.SpielID == 0 && len(e.r.Verlauf) > 0 && m.hooks.SpielSpeichern != nil {
		if id, err := m.hooks.SpielSpeichern(e.r); err == nil {
			e.r.SpielID = id
		} else {
			log.Printf("Statistik speichern: %v", err)
			e.r.SpielID = -1
		}
	}
	m.rundeVorbereiten(e)
	m.speichern(e)
	m.sendenAlle(e)
}

func (m *Manager) speichern(e *eintrag) {
	b, err := json.Marshal(e.r)
	if err == nil {
		err = m.sp.RaumSpeichern(e.r.Code, b)
	}
	if err != nil {
		log.Printf("Raum %s speichern: %v", e.r.Code, err)
	}
}

// rundeVorbereiten: Timer für die Frist stellen, URI für den Host auflösen
func (m *Manager) rundeVorbereiten(e *eintrag) {
	r := e.r
	if e.timer != nil {
		e.timer.Stop()
		e.timer = nil
	}
	if r.Phase != PhaseRunde || r.Runde == nil {
		return
	}
	rd := r.Runde
	if f := r.NaechsteFrist(); !f.IsZero() {
		nr, song := rd.Nr, rd.Song
		e.timer = time.AfterFunc(max(0, f.Sub(m.jetzt())), func() {
			e.mu.Lock()
			defer e.mu.Unlock()
			if r.Phase == PhaseRunde && r.Runde.Nr == nr && r.Runde.Song == song {
				jetzt := m.jetzt()
				if jetzt.Before(f) {
					jetzt = f
				}
				r.Tick(jetzt)
				m.geaendert(e)
			}
		})
	}
	if r.Spotify && m.hooks.URIFuer != nil && (e.uriNr != rd.Nr || e.uriSong != rd.Song) {
		e.uriNr, e.uriSong, e.uri, e.uriFehler = rd.Nr, rd.Song, "", ""
		nr, song, s, host := rd.Nr, rd.Song, r.Songs[rd.Song], r.Host
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			uri, err := m.hooks.URIFuer(ctx, host, s)
			e.mu.Lock()
			defer e.mu.Unlock()
			if e.uriNr != nr || e.uriSong != song {
				return
			}
			if err != nil {
				// Kein Songname ins Log, Spoiler-Schutz gilt auch für die Konsole
				log.Printf("Raum %s: Song für Runde %d nicht abspielbar: %v", r.Code, nr, err)
				e.uriFehler = "nicht_gefunden"
			} else {
				e.uri = uri
			}
			m.sendenAlle(e)
			// Nächsten Song schon suchen, das Ergebnis merkt sich der Dienst
			if n := len(r.Deck); n > 0 {
				naechster := r.Songs[r.Deck[n-1]]
				go func() {
					ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
					defer cancel()
					m.hooks.URIFuer(ctx, host, naechster)
				}()
			}
		}()
	}
}

func (m *Manager) sendenAlle(e *eintrag) {
	for c := range e.clients {
		var v any
		if c.Rolle == "host" {
			v = m.hostAnsicht(e)
		} else {
			v = m.spielerAnsicht(e, c.SpielerID)
		}
		b, err := json.Marshal(v)
		if err != nil {
			continue
		}
		select {
		case c.Senden <- b:
		default:
			// Langsamer Client: verpasst diesen Stand, bekommt aber den nächsten
		}
	}
}

func (m *Manager) online(e *eintrag, id string) bool {
	for c := range e.clients {
		if c.SpielerID == id {
			return true
		}
	}
	return false
}

// Aufraeumen entfernt Räume ohne Aktivität
func (m *Manager) Aufraeumen() {
	m.mu.Lock()
	liste := make([]*eintrag, 0, len(m.raeume))
	for _, e := range m.raeume {
		liste = append(liste, e)
	}
	m.mu.Unlock()
	for _, e := range liste {
		e.mu.Lock()
		if len(e.clients) == 0 && m.jetzt().Sub(e.r.Zuletzt) > Inaktiv {
			m.schliessen(e)
		}
		e.mu.Unlock()
	}
}

// AllesSpeichern beim Beenden des Servers
func (m *Manager) AllesSpeichern() {
	m.mu.Lock()
	liste := make([]*eintrag, 0, len(m.raeume))
	for _, e := range m.raeume {
		liste = append(liste, e)
	}
	m.mu.Unlock()
	for _, e := range liste {
		e.mu.Lock()
		m.speichern(e)
		e.mu.Unlock()
	}
}
