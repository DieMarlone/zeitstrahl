package raum

// Klassik im Raum: Regeln wie js/game.js, nur dass jeder vom eigenen Handy aus legt und widerspricht.
// Einer ist dran und legt, die anderen dürfen für 1 Token eine andere Lücke wählen und so die Karte klauen.

import (
	"math/rand/v2"
	"time"

	"zeitstrahl/internal/modell"
)

const (
	StartToken = 2
	MaxToken   = 5
)

// naechsterAm: der nächste aktive Spieler nach vorher, in Sitzreihenfolge
func (r *Raum) naechsterAm(vorher string) string {
	n := len(r.Spieler)
	start := -1
	for i, p := range r.Spieler {
		if p.ID == vorher {
			start = i
		}
	}
	for k := 1; k <= n; k++ {
		p := r.Spieler[(start+k+n)%n]
		if !p.Weg {
			return p.ID
		}
	}
	return ""
}

func (r *Raum) klassikAktiv() *Spieler {
	if r.Runde == nil {
		return nil
	}
	return r.SpielerMitID(r.Runde.Aktiv)
}

func (r *Raum) istKlassikZug(id, schritt string) bool {
	return r.Einst.Modus == ModusKlassik && r.Phase == PhaseRunde && r.Runde != nil && r.Runde.Schritt == schritt && r.Runde.Aktiv == id
}

// Legen: der Spieler, der dran ist, wählt eine Lücke. Titel/Interpret optional für +1 Token.
func (r *Raum) Legen(id string, slot int, titel, interpret string, jetzt time.Time) error {
	p := r.klassikAktiv()
	if !r.istKlassikZug(id, "legen") || p == nil || slot < 0 || slot > len(p.Karten) {
		return ErrPhase
	}
	r.Runde.Slot = modell.IntP(slot)
	r.Runde.Ch = nil
	r.Runde.Tipps[id] = &Tipp{Slot: modell.IntP(slot), Titel: kuerzen(titel), Interpret: kuerzen(interpret), Ms: jetzt.Sub(r.Runde.Start).Milliseconds()}
	r.Runde.Schritt = "widerspruch"
	return nil
}

// Widersprechen: 1 Token, andere freie Lücke im Zeitstrahl des aktiven Spielers. Jede Lücke höchstens einmal.
func (r *Raum) Widersprechen(id string, slot int) error {
	if r.Einst.Modus != ModusKlassik || r.Phase != PhaseRunde || r.Runde.Schritt != "widerspruch" || id == r.Runde.Aktiv {
		return ErrPhase
	}
	q, a := r.SpielerMitID(id), r.klassikAktiv()
	if q == nil || q.Weg || a == nil || q.Tok < 1 || slot < 0 || slot > len(a.Karten) || slot == *r.Runde.Slot {
		return ErrPhase
	}
	for _, c := range r.Runde.Ch {
		if c.Slot == slot || c.P == id {
			return ErrPhase
		}
	}
	q.Tok--
	r.Runde.Ch = append(r.Runde.Ch, Widerspruch{P: id, Slot: slot})
	return nil
}

// KeinerMehr: alle anderen haben widersprochen, keine Token mehr oder es ist keine Lücke frei
func (r *Raum) KeinerMehr() bool {
	if r.Einst.Modus != ModusKlassik || r.Phase != PhaseRunde || r.Runde.Schritt != "widerspruch" {
		return false
	}
	a := r.klassikAktiv()
	if a == nil {
		return true
	}
	frei := len(a.Karten) + 1 - 1 - len(r.Runde.Ch)
	if frei <= 0 {
		return true
	}
	for _, q := range r.Aktive() {
		if q.ID == a.ID || q.Tok < 1 {
			continue
		}
		schon := false
		for _, c := range r.Runde.Ch {
			if c.P == q.ID {
				schon = true
			}
		}
		if !schon {
			return false
		}
	}
	return true
}

func (r *Raum) Tauschen(id string, jetzt time.Time, rng *rand.Rand) error {
	p := r.klassikAktiv()
	if !r.istKlassikZug(id, "legen") || p == nil || p.Tok < 1 {
		return ErrPhase
	}
	p.Tok--
	return r.Ueberspringen(jetzt, rng)
}

// Kaufen: 3 Token, oberste Karte vom Deck landet automatisch richtig im Zeitstrahl
func (r *Raum) Kaufen(id string, rng *rand.Rand) error {
	p := r.klassikAktiv()
	if !r.istKlassikZug(id, "legen") || p == nil || p.Tok < 3 {
		return ErrPhase
	}
	p.Tok -= 3
	k := r.ziehen(rng)
	p.Karten = append(p.Karten, k)
	r.Runde.Gekauft = modell.IntP(k)
	if len(p.Karten) >= r.Einst.Ziel {
		r.Beenden()
	}
	return nil
}

func (r *Raum) klassikAufloesen() error {
	rd := r.Runde
	a := r.klassikAktiv()
	if rd.Schritt != "widerspruch" || a == nil || rd.Slot == nil {
		return ErrPhase
	}
	r.klassikWerten(rd, a)
	r.Phase = PhaseAufloesung
	r.Verlauf = append(r.Verlauf, rd)
	return nil
}

func (r *Raum) klassikWerten(rd *Runde, a *Spieler) {
	ok := r.Passt(a, *rd.Slot, rd.Song, -1)
	rd.OK, rd.Got = &ok, ""
	if ok {
		a.Karten = append(a.Karten, rd.Song)
		rd.Got = a.ID
	} else {
		for _, c := range rd.Ch {
			if r.Passt(a, c.Slot, rd.Song, -1) {
				if q := r.SpielerMitID(c.P); q != nil && !q.Weg {
					q.Karten = append(q.Karten, rd.Song)
					rd.Got = q.ID
				}
				break
			}
		}
	}
	s := r.Songs[rd.Song]
	if t := rd.Tipps[a.ID]; t != nil {
		t.Richtig = &ok
		t.Karte = ok
		t.TitelOK = TitelPasst(t.Titel, s.T)
		t.InterpretOK = InterpretPasst(t.Interpret, s.A)
		rd.Knew = t.TitelOK && t.InterpretOK
	}
}

func (r *Raum) klassikNeuWerten(jahr int) {
	rd := r.Runde
	if q := r.SpielerMitID(rd.Got); q != nil {
		for i, k := range q.Karten {
			if k == rd.Song {
				q.Karten = append(q.Karten[:i], q.Karten[i+1:]...)
				break
			}
		}
	}
	r.Songs[rd.Song].Y = modell.IntP(jahr)
	r.Songs[rd.Song].Status = "manuell"
	if a := r.klassikAktiv(); a != nil {
		knew := rd.Knew
		r.klassikWerten(rd, a)
		rd.Knew = knew
	}
}

// Gewusst: Spielleitung kann „Titel & Interpret gewusst“ von Hand umschalten (wird bei „Weiter“ verbucht)
func (r *Raum) Gewusst() error {
	if r.Einst.Modus != ModusKlassik || r.Phase != PhaseAufloesung {
		return ErrPhase
	}
	r.Runde.Knew = !r.Runde.Knew
	return nil
}

// AktivWeg: wer dran ist, wurde entfernt → nächster Spieler, neuer Song
func (r *Raum) AktivWeg(jetzt time.Time, rng *rand.Rand) {
	if r.Einst.Modus != ModusKlassik || r.Phase != PhaseRunde || r.Runde == nil {
		return
	}
	if p := r.klassikAktiv(); p != nil && !p.Weg {
		return
	}
	if len(r.Aktive()) == 0 {
		r.Beenden()
		return
	}
	// Token der Widersprecher zurück, die Runde zählt nicht
	for _, c := range r.Runde.Ch {
		if q := r.SpielerMitID(c.P); q != nil {
			q.Tok++
		}
	}
	r.naechsteRunde(jetzt, rng)
}
