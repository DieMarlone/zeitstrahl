package raum

import (
	"strconv"

	"zeitstrahl/internal/modell"
)

// Ansichten pro Empfänger. Hier entscheidet sich der Spoiler-Schutz (F-46/F-47):
// Titel, Interpret und Jahr des laufenden Songs stehen erst nach dem Auflösen drin,
// die Spotify-URI nur in der Host-Ansicht.

type karteV struct {
	T     string `json:"t"`
	A     string `json:"a"`
	Y     int    `json:"y"`
	Cover string `json:"cover,omitempty"` // nur beim gerade aufgelösten Song
}

type spielerV struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Punkte    int    `json:"punkte"`
	Karten    int    `json:"karten"`
	Bonus     int    `json:"bonus"`
	Tok       int    `json:"tok"`
	Farbe     int    `json:"farbe"` // Platz in der Beitrittsreihenfolge, für eindeutige Farben
	Abgegeben bool   `json:"abgegeben"`
	Online    bool   `json:"online"`
	Platz     int    `json:"platz"`
}

type tippV struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	*Tipp
}

type rundeV struct {
	Nr        int     `json:"nr"`
	Rest      *int64  `json:"rest,omitempty"` // ms bis zur Frist
	StartMs   int     `json:"startMs"`
	Abgegeben int     `json:"abgegeben"`
	URI       string  `json:"uri,omitempty"`
	URIFehler string  `json:"uriFehler,omitempty"`
	Song      *karteV `json:"song,omitempty"`
	Ref       *int    `json:"ref,omitempty"`
}

type buzzerV struct {
	Buzz     *buzzV     `json:"buzz"`
	Gesperrt []string   `json:"gesperrt"`
	Versuche []versuchV `json:"versuche"`
}

type buzzV struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Rest int64  `json:"rest"`
}

type versuchV struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Versuch
}

func (m *Manager) buzzerAnsicht(r *Raum) *buzzerV {
	if r.Einst.Modus != ModusBuzzer || r.Runde == nil || (r.Phase != PhaseRunde && r.Phase != PhaseAufloesung) {
		return nil
	}
	name := func(id string) string {
		if p := r.SpielerMitID(id); p != nil {
			return p.Name
		}
		return ""
	}
	v := &buzzerV{Gesperrt: append([]string{}, r.Runde.Gesperrt...), Versuche: []versuchV{}}
	if b := r.Runde.Buzz; b != nil {
		v.Buzz = &buzzV{ID: b.P, Name: name(b.P), Rest: max(0, b.Bis.Sub(m.jetzt()).Milliseconds())}
	}
	for _, x := range r.Runde.Versuche {
		v.Versuche = append(v.Versuche, versuchV{ID: x.P, Name: name(x.P), Versuch: x})
	}
	return v
}

type zeitstrahlV struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Karten []karteV `json:"karten"`
}

func (r *Raum) karte(k int) karteV {
	s := r.Songs[k]
	return karteV{T: s.T, A: s.A, Y: *s.Y}
}

// coverID gehört zu genau einer Runde, damit der Browser nach einer Revanche kein altes Bild zeigt
func (r *Raum) coverID() string { return strconv.FormatInt(r.Runde.Start.UnixMilli(), 36) }

func (r *Raum) aufgeloesteKarte() karteV {
	k := r.karte(r.Runde.Song)
	if r.Spotify {
		k.Cover = "/api/raum/" + r.Code + "/cover/" + r.coverID()
	}
	return k
}

// CoverSong gibt den Song nur nach dem Auflösen heraus, vorher wäre das Cover ein Spoiler
func (m *Manager) CoverSong(code, id string) (modell.Song, string, bool) {
	e := m.hole(code)
	if e == nil {
		return modell.Song{}, "", false
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	r := e.r
	if !r.Spotify || r.Phase != PhaseAufloesung || r.Runde == nil || r.coverID() != id {
		return modell.Song{}, "", false
	}
	return r.Songs[r.Runde.Song], r.Host, true
}

func (r *Raum) zeitstrahl(p *Spieler) []karteV {
	out := []karteV{}
	for _, k := range r.Sortiert(p) {
		out = append(out, r.karte(k))
	}
	return out
}

func (m *Manager) spielerListe(e *eintrag) []spielerV {
	r := e.r
	pl := r.Plaetze()
	out := []spielerV{}
	farbe := map[string]int{}
	for i, p := range r.Spieler {
		farbe[p.ID] = i
	}
	for _, p := range r.Rangliste() {
		v := spielerV{Farbe: farbe[p.ID], ID: p.ID, Name: p.Name, Punkte: p.Punkte, Karten: len(p.Karten), Bonus: p.Bonus, Tok: p.Tok, Online: m.online(e, p.ID), Platz: pl[p.ID]}
		if r.Runde != nil && r.Phase == PhaseRunde {
			_, v.Abgegeben = r.Runde.Tipps[p.ID]
		}
		out = append(out, v)
	}
	return out
}

func (m *Manager) rundeBasis(e *eintrag) *rundeV {
	r := e.r
	if r.Runde == nil || r.Phase == PhaseLobby || r.Phase == PhaseEnde {
		return nil
	}
	v := &rundeV{Nr: r.Runde.Nr, StartMs: r.Runde.StartMs, Abgegeben: len(r.Runde.Tipps), Ref: r.Runde.Ref}
	if r.Phase == PhaseRunde && !r.Runde.Frist.IsZero() {
		rest := max(0, r.Runde.Frist.Sub(m.jetzt()).Milliseconds())
		v.Rest = &rest
	}
	return v
}

type aufloesungV struct {
	Song  karteV  `json:"song"`
	Tipps []tippV `json:"tipps"`
}

func (r *Raum) aufloesung() *aufloesungV {
	if r.Phase != PhaseAufloesung || r.Runde == nil {
		return nil
	}
	a := &aufloesungV{Song: r.aufgeloesteKarte(), Tipps: []tippV{}}
	for _, p := range r.Rangliste() {
		if t := r.Runde.Tipps[p.ID]; t != nil {
			a.Tipps = append(a.Tipps, tippV{ID: p.ID, Name: p.Name, Tipp: t})
		}
	}
	return a
}

func (r *Raum) siegerNamen() []string {
	var out []string
	for _, id := range r.Sieger {
		if p := r.SpielerMitID(id); p != nil {
			out = append(out, p.Name)
		}
	}
	return out
}

type klassikV struct {
	Aktiv      string   `json:"aktiv"`
	Name       string   `json:"name"`
	Schritt    string   `json:"schritt"`
	Zeitstrahl []karteV `json:"zeitstrahl"`
	Slot       *int     `json:"slot"`
	Ch         []chV    `json:"ch"`
	Gekauft    *karteV  `json:"gekauft,omitempty"`
	OK         *bool    `json:"ok,omitempty"`
	Got        string   `json:"got,omitempty"`
	GotName    string   `json:"gotName,omitempty"`
	Knew       bool     `json:"knew"`
	TitelOK    bool     `json:"titelOk"`
	InterpOK   bool     `json:"interpretOk"`
	Frei       bool     `json:"frei"` // es kann noch jemand widersprechen
}

type chV struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Slot    int    `json:"slot"`
	Richtig *bool  `json:"richtig,omitempty"`
}

// klassik: Zeitstrahl des aktiven Spielers ohne den laufenden Song. Nach dem Auflösen
// ist der Song bei dem, der ihn bekommen hat – im Zeitstrahl des Aktiven taucht er dann auf, wenn er richtig lag.
func (r *Raum) klassikAnsicht() *klassikV {
	if r.Einst.Modus != ModusKlassik || r.Runde == nil || (r.Phase != PhaseRunde && r.Phase != PhaseAufloesung) {
		return nil
	}
	rd := r.Runde
	a := r.SpielerMitID(rd.Aktiv)
	if a == nil {
		return nil
	}
	v := &klassikV{Aktiv: a.ID, Name: a.Name, Schritt: rd.Schritt, Slot: rd.Slot, Ch: []chV{}, Knew: rd.Knew, Frei: !r.KeinerMehr()}
	if r.Phase == PhaseAufloesung {
		v.Schritt = "aufgeloest"
	}
	// Lücken beziehen sich auf den Zeitstrahl vor dem Auflösen
	for _, k := range r.Sortiert(a) {
		if k != rd.Song {
			v.Zeitstrahl = append(v.Zeitstrahl, r.karte(k))
		}
	}
	if v.Zeitstrahl == nil {
		v.Zeitstrahl = []karteV{}
	}
	for _, c := range rd.Ch {
		cv := chV{ID: c.P, Slot: c.Slot}
		if q := r.SpielerMitID(c.P); q != nil {
			cv.Name = q.Name
		}
		if r.Phase == PhaseAufloesung {
			ok := r.Passt(a, c.Slot, rd.Song, rd.Song)
			cv.Richtig = &ok
		}
		v.Ch = append(v.Ch, cv)
	}
	if rd.Gekauft != nil {
		k := r.karte(*rd.Gekauft)
		v.Gekauft = &k
	}
	if r.Phase == PhaseAufloesung {
		v.OK, v.Got = rd.OK, rd.Got
		if q := r.SpielerMitID(rd.Got); q != nil {
			v.GotName = q.Name
		}
		if t := rd.Tipps[a.ID]; t != nil {
			v.TitelOK, v.InterpOK = t.TitelOK, t.InterpretOK
		}
	}
	return v
}

func (m *Manager) hostAnsicht(e *eintrag) map[string]any {
	r := e.r
	v := map[string]any{
		"typ": "zustand", "rolle": "host", "code": r.Code, "phase": r.Phase, "einst": r.Einst,
		"spotify": r.Spotify, "jahrMin": r.JahrMin, "jahrMax": r.JahrMax, "songs": len(r.Songs),
		"spieler": m.spielerListe(e),
	}
	if rd := m.rundeBasis(e); rd != nil {
		if r.Phase == PhaseRunde {
			rd.URI, rd.URIFehler = e.uri, e.uriFehler
			if e.uriNr != r.Runde.Nr || e.uriSong != r.Runde.Song {
				rd.URI = ""
			}
			if r.Runde.Zeigen {
				k := r.karte(r.Runde.Song)
				rd.Song = &k
			}
		}
		v["runde"] = rd
	}
	if a := r.aufloesung(); a != nil {
		v["aufloesung"] = a
	}
	if k := r.klassikAnsicht(); k != nil {
		v["klassik"] = k
	}
	if b := m.buzzerAnsicht(r); b != nil {
		v["buzzer"] = b
	}
	// Zeitstrahlen enthalten nur aufgelöste Karten, der laufende Song kommt erst nach dem Auflösen dazu
	if r.MitKarten() && r.Phase != PhaseLobby {
		var zs []zeitstrahlV
		for _, p := range r.Rangliste() {
			zs = append(zs, zeitstrahlV{ID: p.ID, Name: p.Name, Karten: r.zeitstrahl(p)})
		}
		v["zeitstrahlen"] = zs
	}
	if r.Phase == PhaseEnde {
		v["stat"] = r.Stat
		v["sieger"] = r.siegerNamen()
	}
	return v
}

func (m *Manager) spielerAnsicht(e *eintrag, id string) map[string]any {
	r := e.r
	p := r.SpielerMitID(id)
	if p == nil || p.Weg {
		return map[string]any{"typ": "entfernt"}
	}
	pl := r.Plaetze()
	ich := map[string]any{"id": p.ID, "name": p.Name, "punkte": p.Punkte, "bonus": p.Bonus, "tok": p.Tok, "platz": pl[p.ID], "karten": r.zeitstrahl(p)}
	v := map[string]any{
		"typ": "zustand", "rolle": "spieler", "code": r.Code, "phase": r.Phase,
		"einst":   Einstellungen{Modus: r.Einst.Modus, Runden: r.Einst.Runden, Punktziel: r.Einst.Punktziel, Ziel: r.Einst.Ziel, Zeit: r.Einst.Zeit, Design: r.Einst.Design},
		"jahrMin": r.JahrMin, "jahrMax": r.JahrMax, "ich": ich, "spieler": m.spielerListe(e),
	}
	if rd := m.rundeBasis(e); rd != nil {
		rv := map[string]any{"nr": rd.Nr, "abgegeben": rd.Abgegeben}
		if rd.Ref != nil {
			rv["ref"] = *rd.Ref
		}
		if rd.Rest != nil {
			rv["rest"] = *rd.Rest
		}
		if t := r.Runde.Tipps[id]; t != nil {
			if r.Phase == PhaseRunde {
				// Während der Runde nur das eigene Getippte, keine Wertung
				rv["tipp"] = Tipp{Jahr: t.Jahr, Slot: t.Slot, Wahl: t.Wahl, Titel: t.Titel, Interpret: t.Interpret}
			} else {
				rv["tipp"] = t
			}
		}
		v["runde"] = rv
	}
	if r.Phase == PhaseAufloesung && r.Runde != nil {
		v["song"] = r.aufgeloesteKarte()
	}
	if k := r.klassikAnsicht(); k != nil {
		v["klassik"] = k
	}
	if b := m.buzzerAnsicht(r); b != nil {
		v["buzzer"] = b
	}
	if r.Phase == PhaseEnde && r.Stat != nil {
		v["stat"] = r.Stat
		v["sieger"] = r.siegerNamen()
	}
	return v
}
