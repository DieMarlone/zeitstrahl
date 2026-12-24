// Räume für die Modi „Alle raten“ und „Zeitstrahl parallel“. Der Server ist die einzige Quelle der Wahrheit.
// Diese Datei ist reine Spiellogik ohne Netzwerk und ohne Sperren, damit sie testbar bleibt.
package raum

import (
	"errors"
	"math/rand/v2"
	"sort"
	"strings"
	"time"

	"zeitstrahl/internal/modell"
)

const (
	ModusAlle     = "alle"
	ModusParallel = "parallel"
	ModusKlassik  = "klassik"
	ModusHoeher   = "hoeher" // Höher oder tiefer: früher oder später als das angezeigte Jahr?
	ModusBuzzer   = "buzzer" // wer zuerst Titel oder Interpret nennt

	PhaseLobby      = "lobby"
	PhaseRunde      = "runde"
	PhaseAufloesung = "aufloesung"
	PhaseEnde       = "ende"

	MaxSpieler = 20
	MaxName    = 20
	MaxTipp    = 80
)

type Einstellungen struct {
	Modus        string `json:"modus"`
	Runden       int    `json:"runden"`    // alle: Anzahl Runden
	Punktziel    int    `json:"punktziel"` // alle: 0 = aus
	Ziel         int    `json:"ziel"`      // parallel: Karten zum Sieg
	Zeit         int    `json:"zeit"`      // Sekunden pro Runde, 0 = ohne Limit
	Zeitbonus    bool   `json:"zeitbonus"`
	ZufallsStart bool   `json:"zufallsStart"`
	AutoWeiter   bool   `json:"autoWeiter"` // Host-Bildschirm geht nach der Auflösung von allein weiter
	Design       string `json:"design"`     // platte, kassette oder disco; gilt für alle Geräte im Raum
}

type Spieler struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Token  string `json:"token"`
	Punkte int    `json:"punkte"`
	Karten []int  `json:"karten,omitempty"` // parallel: Song-Indizes im Zeitstrahl
	Tok    int    `json:"tok"`              // klassik: Token
	Weg    bool   `json:"weg,omitempty"`
}

type Tipp struct {
	Jahr      *int   `json:"jahr,omitempty"`
	Slot      *int   `json:"slot,omitempty"`
	Wahl      string `json:"wahl,omitempty"` // hoeher: frueher | spaeter
	Titel     string `json:"titel,omitempty"`
	Interpret string `json:"interpret,omitempty"`
	Ms        int64  `json:"ms"`

	Abw         *int  `json:"abw,omitempty"`
	Richtig     *bool `json:"richtig,omitempty"`
	TitelOK     bool  `json:"titelOk"`
	InterpretOK bool  `json:"interpretOk"`
	Punkte      int   `json:"punkte"`
	Karte       bool  `json:"karte,omitempty"` // parallel: Karte bekommen
}

type Runde struct {
	Nr      int              `json:"nr"`
	Song    int              `json:"song"`
	StartMs int              `json:"startMs"`
	Start   time.Time        `json:"start"`
	Frist   time.Time        `json:"frist"` // Null = kein Limit
	Tipps   map[string]*Tipp `json:"tipps"`
	Zeigen  bool             `json:"zeigen"` // Spielleiter ohne Spotify will den Titel sehen

	// Nur klassik: ein Spieler legt, die anderen dürfen widersprechen
	Aktiv   string        `json:"aktiv,omitempty"`
	Schritt string        `json:"schritt,omitempty"` // legen | widerspruch
	Slot    *int          `json:"slot,omitempty"`
	Ch      []Widerspruch `json:"ch,omitempty"`
	OK      *bool         `json:"ok,omitempty"`
	Got     string        `json:"got,omitempty"`
	Knew    bool          `json:"knew,omitempty"`
	Gekauft *int          `json:"gekauft,omitempty"`

	Ref      *int      `json:"ref,omitempty"`      // hoeher: Vergleichsjahr
	Buzz     *Buzz     `json:"buzz,omitempty"`     // buzzer: wer gerade antworten darf
	Gesperrt []string  `json:"gesperrt,omitempty"` // buzzer: lagen in dieser Runde schon daneben
	Versuche []Versuch `json:"versuche,omitempty"`
}

type Buzz struct {
	P   string    `json:"p"`
	Bis time.Time `json:"bis"`
}

type Versuch struct {
	P         string `json:"p"`
	Titel     string `json:"titel"`
	Interpret string `json:"interpret"`
	OK        bool   `json:"ok"`
	Zeit      bool   `json:"zeit,omitempty"` // Zeit abgelaufen, nichts geschickt
}

type Widerspruch struct {
	P    string `json:"p"`
	Slot int    `json:"slot"`
}

type Raum struct {
	Code     string          `json:"code"`
	Host     string          `json:"host"`
	Einst    Einstellungen   `json:"einst"`
	Songs    []modell.Song   `json:"songs"`
	Deck     []int           `json:"deck"`
	Benutzt  map[int]bool    `json:"benutzt"`
	Phase    string          `json:"phase"`
	Spieler  []*Spieler      `json:"spieler"`
	Runde    *Runde          `json:"runde"`
	Verlauf  []*Runde        `json:"verlauf"`
	Sieger   []string        `json:"sieger"`
	Erstellt time.Time       `json:"erstellt"`
	Zuletzt  time.Time       `json:"zuletzt"`
	Spotify  bool            `json:"spotify"`
	JahrMin  int             `json:"jahrMin"`
	JahrMax  int             `json:"jahrMax"`
	SpielID  int64           `json:"spielId"`
	Stat     *SpielStatistik `json:"stat,omitempty"`
}

var (
	ErrPhase      = errors.New("Das geht gerade nicht.")
	ErrName       = errors.New("Bitte einen Namen eingeben.")
	ErrNameBelegt = errors.New("Den Namen gibt's hier schon. Nimm einen anderen.")
	ErrVoll       = errors.New("Der Raum ist voll.")
	ErrText       = errors.New("Titel oder Interpret ist zu lang.")
	ErrSongs      = errors.New("Zu wenige Songs ausgewählt.")
)

func Normalisieren(e Einstellungen) Einstellungen {
	switch e.Modus {
	case ModusParallel, ModusKlassik, ModusHoeher, ModusBuzzer:
	default:
		e.Modus = ModusAlle
	}
	switch e.Design {
	case "platte", "kassette", "disco":
	default:
		e.Design = "platte"
	}
	if e.Modus == ModusBuzzer && e.Zeit == 0 {
		e.Zeit = 45
	}
	if e.Modus == ModusKlassik {
		e.Zeit = 0
	}
	if e.Runden <= 0 || e.Runden > 100 {
		e.Runden = 10
	}
	if e.Punktziel < 0 {
		e.Punktziel = 0
	}
	switch e.Ziel {
	case 5, 8, 10, 12, 15:
	default:
		e.Ziel = 10
	}
	if e.Zeit < 0 || e.Zeit > 300 {
		e.Zeit = 0
	}
	return e
}

func Neu(code, host string, e Einstellungen, songs []modell.Song, spotify bool, jetzt time.Time) (*Raum, error) {
	e = Normalisieren(e)
	if len(songs) < 10 {
		return nil, ErrSongs
	}
	r := &Raum{Code: code, Host: host, Einst: e, Songs: songs, Benutzt: map[int]bool{}, Phase: PhaseLobby,
		Erstellt: jetzt, Zuletzt: jetzt, Spotify: spotify, Spieler: []*Spieler{}}
	r.JahrMin, r.JahrMax = 9999, 0
	for _, s := range songs {
		r.JahrMin = min(r.JahrMin, *s.Y)
		r.JahrMax = max(r.JahrMax, *s.Y)
	}
	// Bereich auf Jahrzehnte runden, sonst verrät der Schieberegler das älteste und neueste Lied
	r.JahrMin = min(r.JahrMin/10*10, 1950)
	r.JahrMax = max(jetzt.Year(), r.JahrMax)
	return r, nil
}

func (r *Raum) Aktive() []*Spieler {
	var out []*Spieler
	for _, p := range r.Spieler {
		if !p.Weg {
			out = append(out, p)
		}
	}
	return out
}

func (r *Raum) SpielerMitID(id string) *Spieler {
	for _, p := range r.Spieler {
		if p.ID == id {
			return p
		}
	}
	return nil
}

func (r *Raum) SpielerMitToken(tok string) *Spieler {
	if tok == "" {
		return nil
	}
	for _, p := range r.Spieler {
		if p.Token == tok && !p.Weg {
			return p
		}
	}
	return nil
}

// MitKarten: Modi, in denen Karten im Zeitstrahl zählen statt Punkte
func (r *Raum) MitKarten() bool {
	return r.Einst.Modus == ModusParallel || r.Einst.Modus == ModusKlassik
}

func NameKey(n string) string { return strings.ToLower(strings.Join(strings.Fields(n), " ")) }

func NameBereinigen(n string) string {
	n = strings.Join(strings.Fields(n), " ")
	if r := []rune(n); len(r) > MaxName {
		n = string(r[:MaxName])
	}
	return n
}

// Beitreten: gleicher Name eines gerade nicht verbundenen Spielers übernimmt dessen Platz
// (Handy gewechselt, localStorage leer). verbunden sagt, ob ein Spieler gerade online ist.
func (r *Raum) Beitreten(name string, id, token string, verbunden func(id string) bool, rng *rand.Rand) (*Spieler, error) {
	name = NameBereinigen(name)
	if name == "" {
		return nil, ErrName
	}
	for _, p := range r.Spieler {
		if NameKey(p.Name) == NameKey(name) {
			if p.Weg || verbunden(p.ID) {
				return nil, ErrNameBelegt
			}
			p.Token = token
			return p, nil
		}
	}
	if len(r.Aktive()) >= MaxSpieler {
		return nil, ErrVoll
	}
	p := &Spieler{ID: id, Name: name, Token: token}
	if r.MitKarten() && r.Phase != PhaseLobby && r.Phase != PhaseEnde {
		r.startkarte(p, rng)
		p.Tok = StartToken
	}
	r.Spieler = append(r.Spieler, p)
	return p, nil
}

func (r *Raum) Entfernen(id string) {
	if p := r.SpielerMitID(id); p != nil {
		p.Weg = true
		p.Token = ""
		if r.Runde != nil && r.Phase == PhaseRunde {
			delete(r.Runde.Tipps, id)
			if r.Runde.Buzz != nil && r.Runde.Buzz.P == id {
				r.Runde.Buzz = nil
			}
		}
	}
}

func (r *Raum) auffuellen(rng *rand.Rand) {
	if len(r.Deck) > 0 {
		return
	}
	belegt := map[int]bool{}
	for _, p := range r.Spieler {
		for _, k := range p.Karten {
			belegt[k] = true
		}
	}
	var frei []int
	for i := range r.Songs {
		if !r.Benutzt[i] && !belegt[i] {
			frei = append(frei, i)
		}
	}
	if len(frei) == 0 {
		// Alles gespielt: von vorn, nur nicht die Karten in den Zeitstrahlen
		r.Benutzt = map[int]bool{}
		for i := range r.Songs {
			if !belegt[i] {
				frei = append(frei, i)
			}
		}
	}
	rng.Shuffle(len(frei), func(i, j int) { frei[i], frei[j] = frei[j], frei[i] })
	r.Deck = frei
}

func (r *Raum) ziehen(rng *rand.Rand) int {
	r.auffuellen(rng)
	k := r.Deck[len(r.Deck)-1]
	r.Deck = r.Deck[:len(r.Deck)-1]
	r.Benutzt[k] = true
	return k
}

func (r *Raum) startkarte(p *Spieler, rng *rand.Rand) {
	p.Karten = []int{r.ziehen(rng)}
}

func (r *Raum) Starten(jetzt time.Time, rng *rand.Rand) error {
	if r.Phase != PhaseLobby || len(r.Aktive()) == 0 {
		return ErrPhase
	}
	r.Deck = nil
	// Revanche: schon gespielte Songs auslassen, solange der Rest für ein ganzes Spiel reicht
	noetig := r.Einst.Runden
	if r.MitKarten() {
		noetig = len(r.Aktive()) * r.Einst.Ziel
	}
	if len(r.Songs)-len(r.Benutzt) < noetig {
		r.Benutzt = map[int]bool{}
	}
	if r.Einst.Modus == ModusKlassik {
		// Reihenfolge wird gemischt, wie am Tisch
		rng.Shuffle(len(r.Spieler), func(i, j int) { r.Spieler[i], r.Spieler[j] = r.Spieler[j], r.Spieler[i] })
	}
	for _, p := range r.Spieler {
		p.Punkte, p.Karten, p.Tok = 0, nil, 0
		if r.MitKarten() && !p.Weg {
			r.startkarte(p, rng)
			p.Tok = StartToken
		}
	}
	r.Verlauf = nil
	r.Sieger = nil
	r.Stat = nil
	r.SpielID = 0
	r.naechsteRunde(jetzt, rng)
	return nil
}

func (r *Raum) naechsteRunde(jetzt time.Time, rng *rand.Rand) {
	nr, vorher := 1, ""
	if r.Runde != nil && r.Phase != PhaseLobby {
		nr, vorher = r.Runde.Nr+1, r.Runde.Aktiv
	}
	r.Runde = &Runde{Nr: nr, Song: r.ziehen(rng), Start: jetzt, Tipps: map[string]*Tipp{}}
	if r.Einst.ZufallsStart {
		r.Runde.StartMs = (30 + rng.IntN(31)) * 1000
	}
	if r.Einst.Zeit > 0 {
		r.Runde.Frist = jetzt.Add(time.Duration(r.Einst.Zeit) * time.Second)
	}
	if r.Einst.Modus == ModusHoeher {
		// Vergleichsjahr nah am echten, aber nie gleich: sonst wäre die Frage zu leicht
		d := 1 + rng.IntN(12)
		if rng.IntN(2) == 0 {
			d = -d
		}
		ref := r.jahr(r.Runde.Song) + d
		r.Runde.Ref = &ref
	}
	if r.Einst.Modus == ModusKlassik {
		r.Runde.Aktiv = r.naechsterAm(vorher)
		r.Runde.Schritt = "legen"
	}
	r.Phase = PhaseRunde
}

// Ueberspringen: anderer Song, gleiche Runde, Tipps verfallen
func (r *Raum) Ueberspringen(jetzt time.Time, rng *rand.Rand) error {
	if r.Phase != PhaseRunde {
		return ErrPhase
	}
	nr, aktiv := r.Runde.Nr, r.Runde.Aktiv
	r.Runde = nil
	r.naechsteRunde(jetzt, rng)
	r.Runde.Nr = nr
	if aktiv != "" {
		r.Runde.Aktiv = aktiv
	}
	return nil
}

func (r *Raum) Tippen(id string, t Tipp, jetzt time.Time) error {
	p := r.SpielerMitID(id)
	if r.Phase != PhaseRunde || p == nil || p.Weg || r.Einst.Modus == ModusKlassik || r.Einst.Modus == ModusBuzzer {
		return ErrPhase
	}
	if _, schon := r.Runde.Tipps[id]; schon {
		return ErrPhase
	}
	if !r.Runde.Frist.IsZero() && jetzt.After(r.Runde.Frist.Add(time.Second)) {
		return ErrPhase
	}
	neu := &Tipp{Titel: kuerzen(t.Titel), Interpret: kuerzen(t.Interpret), Ms: jetzt.Sub(r.Runde.Start).Milliseconds()}
	if r.Einst.Modus == ModusParallel {
		if t.Slot == nil || *t.Slot < 0 || *t.Slot > len(p.Karten) {
			return ErrPhase
		}
		neu.Slot = modell.IntP(*t.Slot)
	} else if r.Einst.Modus == ModusHoeher {
		if t.Wahl != "frueher" && t.Wahl != "spaeter" {
			return ErrPhase
		}
		neu.Wahl = t.Wahl
	} else {
		if t.Jahr == nil || *t.Jahr < r.JahrMin || *t.Jahr > r.JahrMax {
			return ErrPhase
		}
		neu.Jahr = modell.IntP(*t.Jahr)
	}
	r.Runde.Tipps[id] = neu
	return nil
}

// HoeherRichtig: gleiches Jahr zählt in beide Richtungen
func HoeherRichtig(wahl string, jahr, ref int) bool {
	return (wahl == "frueher" && jahr <= ref) || (wahl == "spaeter" && jahr >= ref)
}

func kuerzen(s string) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > MaxTipp {
		s = string(r[:MaxTipp])
	}
	return s
}

func (r *Raum) AlleAbgegeben() bool {
	if r.Einst.Modus == ModusKlassik || r.Einst.Modus == ModusBuzzer {
		return false
	}
	a := r.Aktive()
	if len(a) == 0 || r.Runde == nil {
		return false
	}
	for _, p := range a {
		if _, ok := r.Runde.Tipps[p.ID]; !ok {
			return false
		}
	}
	return true
}

func (r *Raum) jahr(k int) int { return *r.Songs[k].Y }

func (r *Raum) Sortiert(p *Spieler) []int {
	out := append([]int(nil), p.Karten...)
	sort.SliceStable(out, func(i, j int) bool { return r.jahr(out[i]) < r.jahr(out[j]) })
	return out
}

// Passt: Lücke i im Zeitstrahl, gleiches Jahr links oder rechts zählt als richtig (wie im Klassik-Modus)
func (r *Raum) Passt(p *Spieler, i, song int, ohne int) bool {
	var tl []int
	for _, k := range r.Sortiert(p) {
		if k != ohne {
			tl = append(tl, r.jahr(k))
		}
	}
	y := r.jahr(song)
	return (i == 0 || tl[i-1] <= y) && (i == len(tl) || tl[i] >= y)
}

func (r *Raum) Aufloesen() error {
	if r.Phase != PhaseRunde {
		return ErrPhase
	}
	if r.Einst.Modus == ModusKlassik {
		return r.klassikAufloesen()
	}
	if r.Einst.Modus == ModusBuzzer {
		// Punkte gibt's schon beim richtigen Antworten
		r.Runde.Buzz = nil
	} else {
		r.werten(r.Runde, -1)
	}
	r.Phase = PhaseAufloesung
	r.Verlauf = append(r.Verlauf, r.Runde)
	return nil
}

// werten berechnet Punkte bzw. Karten einer Runde. ohne = Karte, die beim Neuwerten im Zeitstrahl ignoriert wird.
func (r *Raum) werten(rd *Runde, ohne int) {
	s := r.Songs[rd.Song]
	limit := int64(r.Einst.Zeit) * 1000
	for id, t := range rd.Tipps {
		p := r.SpielerMitID(id)
		if p == nil {
			continue
		}
		t.TitelOK = TitelPasst(t.Titel, s.T)
		t.InterpretOK = InterpretPasst(t.Interpret, s.A)
		bonus := 0
		if t.TitelOK {
			bonus += TitelPunkte
		}
		if t.InterpretOK {
			bonus += InterpretPunkte
		}
		if r.Einst.Modus == ModusParallel {
			ok := t.Slot != nil && *t.Slot <= len(p.Karten) && r.Passt(p, *t.Slot, rd.Song, ohne)
			t.Richtig = &ok
			t.Karte = ok
			if ok {
				p.Karten = append(p.Karten, rd.Song)
			}
		} else if r.Einst.Modus == ModusHoeher {
			ok := HoeherRichtig(t.Wahl, *s.Y, *rd.Ref)
			t.Richtig = &ok
			t.Punkte = 0
			if ok {
				t.Punkte = 1
				if r.Einst.Zeitbonus && Zeitbonus(t.Ms, limit) >= 2 {
					t.Punkte++
				}
			}
			p.Punkte += t.Punkte
		} else {
			abw := *t.Jahr - *s.Y
			t.Abw = &abw
			t.Punkte = JahrPunkte(abw)
			if r.Einst.Zeitbonus && t.Punkte > 0 {
				t.Punkte += Zeitbonus(t.Ms, limit)
			}
			t.Punkte += bonus
			p.Punkte += t.Punkte
		}
	}
}

const maxText = 200

// Korrigieren in der Auflösung: Titel, Interpret und Jahr richtigstellen und die Runde neu werten.
// Leerer Titel oder Interpret bleibt, wie er ist.
func (r *Raum) Korrigieren(jahr int, titel, interpret string) (textNeu bool, err error) {
	if r.Phase != PhaseAufloesung || jahr < 1800 || jahr > 2100 {
		return false, ErrPhase
	}
	s := &r.Songs[r.Runde.Song]
	titel, interpret = strings.TrimSpace(titel), strings.TrimSpace(interpret)
	if len([]rune(titel)) > maxText || len([]rune(interpret)) > maxText {
		return false, ErrText
	}
	k := s.Schluessel()
	if titel != "" && titel != s.T {
		s.T, textNeu = titel, true
	}
	if interpret != "" && interpret != s.A {
		s.A, textNeu = interpret, true
	}
	if s.URI == "" {
		s.K = k
	}
	if err := r.JahrKorrigieren(jahr); err != nil {
		return false, err
	}
	if t := r.Runde.Tipps[r.Runde.Aktiv]; textNeu && r.Einst.Modus == ModusKlassik && t != nil && t.TitelOK && t.InterpretOK {
		r.Runde.Knew = true
	}
	return textNeu, nil
}

// JahrKorrigieren in der Auflösung: Punkte bzw. Karten der Runde neu berechnen
func (r *Raum) JahrKorrigieren(jahr int) error {
	if r.Phase != PhaseAufloesung || jahr < 1800 || jahr > 2100 {
		return ErrPhase
	}
	rd := r.Runde
	if r.Einst.Modus == ModusKlassik {
		r.klassikNeuWerten(jahr)
		return nil
	}
	if r.Einst.Modus == ModusBuzzer {
		r.Songs[rd.Song].Y = modell.IntP(jahr)
		r.Songs[rd.Song].Status = "manuell"
		return nil
	}
	for id, t := range rd.Tipps {
		p := r.SpielerMitID(id)
		if p == nil {
			continue
		}
		if r.Einst.Modus == ModusParallel {
			if t.Karte {
				for i, k := range p.Karten {
					if k == rd.Song {
						p.Karten = append(p.Karten[:i], p.Karten[i+1:]...)
						break
					}
				}
			}
		} else {
			p.Punkte -= t.Punkte
		}
	}
	r.Songs[rd.Song].Y = modell.IntP(jahr)
	r.Songs[rd.Song].Status = "manuell"
	r.werten(rd, -1)
	return nil
}

// Weiter: nach der Auflösung entweder nächste Runde oder Spielende
func (r *Raum) Weiter(jetzt time.Time, rng *rand.Rand) error {
	if r.Phase != PhaseAufloesung {
		return ErrPhase
	}
	if r.Einst.Modus == ModusKlassik && r.Runde.Knew {
		if p := r.SpielerMitID(r.Runde.Aktiv); p != nil {
			p.Tok = min(MaxToken, p.Tok+1)
		}
	}
	if r.istVorbei() {
		r.Beenden()
		return nil
	}
	r.naechsteRunde(jetzt, rng)
	return nil
}

func (r *Raum) istVorbei() bool {
	if r.MitKarten() {
		for _, p := range r.Aktive() {
			if len(p.Karten) >= r.Einst.Ziel {
				return true
			}
		}
		return false
	}
	if r.Einst.Punktziel > 0 {
		for _, p := range r.Aktive() {
			if p.Punkte >= r.Einst.Punktziel {
				return true
			}
		}
	}
	return r.Runde != nil && r.Runde.Nr >= r.Einst.Runden
}

// Rangliste: alle aktiven Spieler, bester zuerst
func (r *Raum) Rangliste() []*Spieler {
	a := r.Aktive()
	sort.SliceStable(a, func(i, j int) bool {
		if r.MitKarten() {
			if len(a[i].Karten) != len(a[j].Karten) {
				return len(a[i].Karten) > len(a[j].Karten)
			}
			return a[i].Tok > a[j].Tok
		}
		return a[i].Punkte > a[j].Punkte
	})
	return a
}

func (r *Raum) wert(p *Spieler) [2]int {
	if r.MitKarten() {
		return [2]int{len(p.Karten), p.Tok}
	}
	return [2]int{p.Punkte, 0}
}

// Platz mit Gleichstand: gleiche Wertung → gleicher Platz
func (r *Raum) Plaetze() map[string]int {
	out := map[string]int{}
	rl := r.Rangliste()
	for i, p := range rl {
		if i > 0 && r.wert(p) == r.wert(rl[i-1]) {
			out[p.ID] = out[rl[i-1].ID]
		} else {
			out[p.ID] = i + 1
		}
	}
	return out
}

func (r *Raum) Beenden() {
	if r.Phase == PhaseRunde {
		// Laufende Runde zählt nicht
		r.Runde = nil
	}
	r.Phase = PhaseEnde
	r.Sieger = nil
	for id, pl := range r.Plaetze() {
		if pl == 1 {
			r.Sieger = append(r.Sieger, id)
		}
	}
	sort.Strings(r.Sieger)
	r.Stat = r.Statistik()
}

// Zuruecksetzen: gleiche Leute, neues Spiel
func (r *Raum) Zuruecksetzen() {
	r.Phase = PhaseLobby
	r.Runde = nil
	r.Verlauf = nil
	r.Sieger = nil
	r.Stat = nil
	r.SpielID = 0
	for _, p := range r.Spieler {
		p.Punkte, p.Karten, p.Tok = 0, nil, 0
	}
}
