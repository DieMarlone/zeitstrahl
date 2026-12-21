package raum

// Buzzer-Runde: Wer zuerst buzzert, hat ein paar Sekunden für Titel oder Interpret.
// Richtig: Punkt(e) und die Runde ist vorbei. Falsch oder zu langsam: für diese Runde raus, der Buzzer ist wieder frei.

import (
	"slices"
	"time"
)

const BuzzerZeit = 20 * time.Second

func (r *Raum) istBuzzerRunde() bool {
	return r.Einst.Modus == ModusBuzzer && r.Phase == PhaseRunde && r.Runde != nil
}

func (r *Raum) Buzzern(id string, jetzt time.Time) error {
	p := r.SpielerMitID(id)
	if !r.istBuzzerRunde() || p == nil || p.Weg || r.Runde.Buzz != nil || slices.Contains(r.Runde.Gesperrt, id) {
		return ErrPhase
	}
	r.Runde.Buzz = &Buzz{P: id, Bis: jetzt.Add(BuzzerZeit)}
	return nil
}

func (r *Raum) Antworten(id, titel, interpret string, jetzt time.Time) error {
	if !r.istBuzzerRunde() || r.Runde.Buzz == nil || r.Runde.Buzz.P != id {
		return ErrPhase
	}
	s := r.Songs[r.Runde.Song]
	v := Versuch{P: id, Titel: kuerzen(titel), Interpret: kuerzen(interpret)}
	t, i := TitelPasst(v.Titel, s.T), InterpretPasst(v.Interpret, s.A)
	v.OK = t || i
	r.Runde.Versuche = append(r.Runde.Versuche, v)
	r.Runde.Buzz = nil
	if !v.OK {
		r.sperren(id)
		return nil
	}
	r.buzzerGewinnt(id, t, i, jetzt)
	return nil
}

func (r *Raum) buzzerGewinnt(id string, titel, interpret bool, jetzt time.Time) {
	punkte := 0
	if titel {
		punkte++
	}
	if interpret {
		punkte++
	}
	ok := true
	r.Runde.Tipps[id] = &Tipp{TitelOK: titel, InterpretOK: interpret, Punkte: punkte, Richtig: &ok, Ms: jetzt.Sub(r.Runde.Start).Milliseconds()}
	if p := r.SpielerMitID(id); p != nil {
		p.Punkte += punkte
	}
	r.Aufloesen()
}

func (r *Raum) sperren(id string) {
	if !slices.Contains(r.Runde.Gesperrt, id) {
		r.Runde.Gesperrt = append(r.Runde.Gesperrt, id)
	}
	for _, p := range r.Aktive() {
		if !slices.Contains(r.Runde.Gesperrt, p.ID) {
			return
		}
	}
	// Alle lagen daneben
	r.Aufloesen()
}

// Gelten: Spielleitung lässt die letzte falsche Antwort eines Spielers doch zählen (Tippfehler, andere Schreibweise)
func (r *Raum) Gelten(id string, jetzt time.Time) error {
	if r.Einst.Modus != ModusBuzzer || r.Runde == nil || (r.Phase != PhaseRunde && r.Phase != PhaseAufloesung) {
		return ErrPhase
	}
	if _, schon := r.Runde.Tipps[id]; schon {
		return ErrPhase
	}
	for i := len(r.Runde.Versuche) - 1; i >= 0; i-- {
		v := &r.Runde.Versuche[i]
		if v.P != id || v.OK || v.Zeit {
			continue
		}
		v.OK = true
		titel, interpret := v.Titel != "", v.Interpret != ""
		if r.Phase == PhaseAufloesung {
			// Runde ist schon vorbei: Punkt nachtragen, ohne neu aufzulösen
			ok := true
			p := 0
			if titel {
				p++
			}
			if interpret {
				p++
			}
			r.Runde.Tipps[id] = &Tipp{TitelOK: titel, InterpretOK: interpret, Punkte: p, Richtig: &ok}
			if sp := r.SpielerMitID(id); sp != nil {
				sp.Punkte += p
			}
			return nil
		}
		r.Runde.Buzz = nil
		r.buzzerGewinnt(id, titel, interpret, jetzt)
		return nil
	}
	return ErrPhase
}

// NaechsteFrist: wann der Server von sich aus etwas tun muss (Buzzer-Zeit oder Rundenende)
func (r *Raum) NaechsteFrist() time.Time {
	if r.Phase != PhaseRunde || r.Runde == nil {
		return time.Time{}
	}
	f := r.Runde.Frist
	if b := r.Runde.Buzz; b != nil && (f.IsZero() || b.Bis.Before(f)) {
		f = b.Bis
	}
	return f
}

// Tick: abgelaufene Buzzer-Zeit sperren, abgelaufene Runde auflösen
func (r *Raum) Tick(jetzt time.Time) {
	if r.Phase != PhaseRunde || r.Runde == nil {
		return
	}
	if b := r.Runde.Buzz; b != nil && !jetzt.Before(b.Bis) {
		r.Runde.Versuche = append(r.Runde.Versuche, Versuch{P: b.P, Zeit: true})
		r.Runde.Buzz = nil
		r.sperren(b.P)
		if r.Phase != PhaseRunde {
			return
		}
	}
	if !r.Runde.Frist.IsZero() && !jetzt.Before(r.Runde.Frist) && r.Runde.Buzz == nil {
		r.Aufloesen()
	}
}
