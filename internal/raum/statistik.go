package raum

import (
	"math"
	"sort"
)

type SpielerStat struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Platz         int      `json:"platz"`
	Punkte        int      `json:"punkte"`
	Karten        int      `json:"karten"`
	Runden        int      `json:"runden"`
	Exakt         int      `json:"exakt"`
	Nah           int      `json:"nah"` // ±2
	Richtig       int      `json:"richtig"`
	AvgAbw        *float64 `json:"avgAbw,omitempty"`
	Tendenz       *float64 `json:"tendenz,omitempty"` // negativ = schätzt zu früh
	BestesJz      *int     `json:"bestesJz,omitempty"`
	SchwachJz     *int     `json:"schwachJz,omitempty"`
	Serie         int      `json:"serie"`
	Schnellste    *int64   `json:"schnellste,omitempty"`
	Titel         int      `json:"titel"`
	Interpret     int      `json:"interpret"`
	Tok           int      `json:"tok"`
	Geklaut       int      `json:"geklaut"`
	Widersprochen int      `json:"widersprochen"`
}

type SongStat struct {
	T    string  `json:"t"`
	A    string  `json:"a"`
	Y    int     `json:"y"`
	Wert float64 `json:"wert"`
	Wer  string  `json:"wer,omitempty"`
}

type SpielStatistik struct {
	Modus       string        `json:"modus"`
	Runden      int           `json:"runden"`
	Spieler     []SpielerStat `json:"spieler"`
	Schwerster  *SongStat     `json:"schwerster,omitempty"`
	Leichtester *SongStat     `json:"leichtester,omitempty"`
	Ausreisser  *SongStat     `json:"ausreisser,omitempty"`
}

func runden1(f float64) *float64 {
	v := math.Round(f*10) / 10
	return &v
}

func absI(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// Statistik aus dem Verlauf des Spiels (F-40, F-41)
func (r *Raum) Statistik() *SpielStatistik {
	st := &SpielStatistik{Modus: r.Einst.Modus, Runden: len(r.Verlauf)}
	plaetze := r.Plaetze()
	parallel := r.Einst.Modus != ModusAlle // richtig/falsch statt Jahresabstand
	klassik := r.Einst.Modus == ModusKlassik

	for _, p := range r.Rangliste() {
		s := SpielerStat{ID: p.ID, Name: p.Name, Platz: plaetze[p.ID], Punkte: p.Punkte, Karten: len(p.Karten)}
		if r.MitKarten() {
			s.Punkte = p.Bonus
		}
		if klassik {
			s.Tok = p.Tok
			for _, rd := range r.Verlauf {
				for _, c := range rd.Ch {
					if c.P == p.ID {
						s.Widersprochen++
					}
				}
				if rd.Got == p.ID && rd.Aktiv != p.ID {
					s.Geklaut++
				}
			}
		}
		var summeAbw, summeTendenz float64
		jz := map[int][2]float64{} // Jahrzehnt → (Summe Fehler, Anzahl)
		serie := 0
		for _, rd := range r.Verlauf {
			t := rd.Tipps[p.ID]
			if t == nil {
				serie = 0
				continue
			}
			s.Runden++
			if t.TitelOK {
				s.Titel++
			}
			if t.InterpretOK {
				s.Interpret++
			}
			if s.Schnellste == nil || t.Ms < *s.Schnellste {
				ms := t.Ms
				s.Schnellste = &ms
			}
			y := *r.Songs[rd.Song].Y
			d := y / 10 * 10
			gut := false
			fehler := 0.0
			if parallel {
				gut = t.Richtig != nil && *t.Richtig
				if gut {
					s.Richtig++
				} else {
					fehler = 1
				}
			} else if t.Abw != nil {
				a := absI(*t.Abw)
				summeAbw += float64(a)
				summeTendenz += float64(*t.Abw)
				if a == 0 {
					s.Exakt++
				}
				if a <= 2 {
					s.Nah++
					gut = true
				}
				fehler = float64(a)
			}
			v := jz[d]
			jz[d] = [2]float64{v[0] + fehler, v[1] + 1}
			if gut {
				serie++
				s.Serie = max(s.Serie, serie)
			} else {
				serie = 0
			}
		}
		if !parallel && s.Runden > 0 {
			s.AvgAbw = runden1(summeAbw / float64(s.Runden))
			s.Tendenz = runden1(summeTendenz / float64(s.Runden))
		}
		if len(jz) >= 2 {
			var dekaden []int
			for d := range jz {
				dekaden = append(dekaden, d)
			}
			sort.Ints(dekaden)
			best, schwach := dekaden[0], dekaden[0]
			for _, d := range dekaden {
				m := jz[d][0] / jz[d][1]
				if m < jz[best][0]/jz[best][1] {
					best = d
				}
				if m > jz[schwach][0]/jz[schwach][1] {
					schwach = d
				}
			}
			if best != schwach {
				s.BestesJz, s.SchwachJz = &best, &schwach
			}
		}
		st.Spieler = append(st.Spieler, s)
	}

	// Songs: schwerster/leichtester nach mittlerem Fehler, Ausreißer nach größtem Einzelfehler
	for _, rd := range r.Verlauf {
		if klassik || r.Einst.Modus == ModusBuzzer {
			break
		}
		if len(rd.Tipps) == 0 {
			continue
		}
		song := r.Songs[rd.Song]
		var summe float64
		var weit *SongStat
		for id, t := range rd.Tipps {
			f := 0.0
			if parallel {
				if t.Richtig == nil || !*t.Richtig {
					f = 1
				}
			} else if t.Abw != nil {
				f = float64(absI(*t.Abw))
				if weit == nil || f > weit.Wert {
					name := ""
					if p := r.SpielerMitID(id); p != nil {
						name = p.Name
					}
					weit = &SongStat{T: song.T, A: song.A, Y: *song.Y, Wert: f, Wer: name}
				}
			}
			summe += f
		}
		m := summe / float64(len(rd.Tipps))
		if parallel {
			m = math.Round(m*100) / 100
		} else {
			m = *runden1(m)
		}
		ss := &SongStat{T: song.T, A: song.A, Y: *song.Y, Wert: m}
		if st.Schwerster == nil || m > st.Schwerster.Wert {
			st.Schwerster = ss
		}
		if st.Leichtester == nil || m < st.Leichtester.Wert {
			st.Leichtester = ss
		}
		if weit != nil && weit.Wert > 0 && (st.Ausreisser == nil || weit.Wert > st.Ausreisser.Wert) {
			st.Ausreisser = weit
		}
	}
	if st.Schwerster != nil && st.Leichtester != nil && st.Schwerster.Wert == st.Leichtester.Wert {
		st.Leichtester = nil
	}
	return st
}
