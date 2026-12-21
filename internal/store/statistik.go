package store

import (
	"database/sql"
	"encoding/json"
)

type SpielDaten struct {
	Raum, Modus string
	Start, Ende int64
	Runden      int
	Info        any
	Teilnahmen  []TeilnahmeDaten
	Tipps       []TippDaten
}

type TeilnahmeDaten struct {
	NameKey, Name string
	Punkte, Platz int
	Stats         any
}

type TippDaten struct {
	Runde                int
	NameKey, SongKey     string
	Titel, Interpret     string
	Jahr                 int
	Tipp, Abw            *int
	Richtig              *bool
	Punkte               int
	TitelOK, InterpretOK bool
	Ms                   int64
}

func (s *Store) SpielSpeichern(d SpielDaten) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	info, _ := json.Marshal(d.Info)
	res, err := tx.Exec(`INSERT INTO spiele(raum,modus,start,ende,runden,info) VALUES(?,?,?,?,?,?)`, d.Raum, d.Modus, d.Start, d.Ende, d.Runden, string(info))
	if err != nil {
		return 0, err
	}
	id, _ := res.LastInsertId()
	for _, t := range d.Teilnahmen {
		st, _ := json.Marshal(t.Stats)
		if _, err := tx.Exec(`INSERT INTO teilnahmen(spiel,name_key,name,punkte,platz,stats) VALUES(?,?,?,?,?,?)`, id, t.NameKey, t.Name, t.Punkte, t.Platz, string(st)); err != nil {
			return 0, err
		}
	}
	for _, t := range d.Tipps {
		if _, err := tx.Exec(`INSERT INTO tipps(spiel,runde,name_key,song_key,titel,interpret,jahr,tipp,abw,richtig,punkte,titel_ok,interpret_ok,ms) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			id, t.Runde, t.NameKey, t.SongKey, t.Titel, t.Interpret, t.Jahr, t.Tipp, t.Abw, t.Richtig, t.Punkte, t.TitelOK, t.InterpretOK, t.Ms); err != nil {
			return 0, err
		}
	}
	return id, tx.Commit()
}

type Bestenzeile struct {
	NameKey string   `json:"key"`
	Name    string   `json:"name"`
	Spiele  int      `json:"spiele"`
	Siege   int      `json:"siege"`
	Tipps   int      `json:"tipps"`
	Exakt   int      `json:"exakt"`
	AvgAbw  *float64 `json:"avgAbw"`
	Richtig int      `json:"richtig"`
	Gelegt  int      `json:"gelegt"`
	Titel   int      `json:"titel"`
	Zuletzt int64    `json:"zuletzt"`
}

// Bestenliste über alle Spiele (F-42). Spieler werden über den Namen wiedererkannt.
func (s *Store) Bestenliste() ([]Bestenzeile, error) {
	rows, err := s.db.Query(`
		SELECT t.name_key,
			(SELECT name FROM teilnahmen x JOIN spiele y ON y.id=x.spiel WHERE x.name_key=t.name_key ORDER BY y.ende DESC LIMIT 1),
			COUNT(*), SUM(CASE WHEN t.platz=1 THEN 1 ELSE 0 END), MAX(sp.ende)
		FROM teilnahmen t JOIN spiele sp ON sp.id=t.spiel GROUP BY t.name_key`)
	if err != nil {
		return nil, err
	}
	var out []Bestenzeile
	idx := map[string]int{}
	for rows.Next() {
		var b Bestenzeile
		if err := rows.Scan(&b.NameKey, &b.Name, &b.Spiele, &b.Siege, &b.Zuletzt); err != nil {
			rows.Close()
			return nil, err
		}
		idx[b.NameKey] = len(out)
		out = append(out, b)
	}
	rows.Close()
	rows, err = s.db.Query(`SELECT name_key, COUNT(abw), SUM(CASE WHEN abw=0 THEN 1 ELSE 0 END), AVG(ABS(abw)),
		SUM(CASE WHEN richtig=1 THEN 1 ELSE 0 END), COUNT(richtig), SUM(titel_ok) FROM tipps GROUP BY name_key`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var k string
		var tipps, gelegt int
		var exakt, richtig, titel sql.NullInt64
		var avg sql.NullFloat64
		if err := rows.Scan(&k, &tipps, &exakt, &avg, &richtig, &gelegt, &titel); err != nil {
			return nil, err
		}
		i, ok := idx[k]
		if !ok {
			continue
		}
		b := &out[i]
		b.Tipps, b.Exakt, b.Richtig, b.Gelegt, b.Titel = tipps, int(exakt.Int64), int(richtig.Int64), gelegt, int(titel.Int64)
		if avg.Valid {
			v := float64(int(avg.Float64*10+0.5)) / 10
			b.AvgAbw = &v
		}
	}
	return out, rows.Err()
}

type VerlaufPunkt struct {
	Spiel  int64    `json:"spiel"`
	Ende   int64    `json:"ende"`
	Modus  string   `json:"modus"`
	Platz  int      `json:"platz"`
	Punkte int      `json:"punkte"`
	AvgAbw *float64 `json:"avgAbw"`
}

// Verlauf eines Spielers: pro Spiel Platz und mittlere Abweichung
func (s *Store) SpielerVerlauf(nameKey string) ([]VerlaufPunkt, error) {
	rows, err := s.db.Query(`SELECT sp.id, sp.ende, sp.modus, t.platz, t.punkte,
		(SELECT AVG(ABS(abw)) FROM tipps x WHERE x.spiel=sp.id AND x.name_key=t.name_key)
		FROM teilnahmen t JOIN spiele sp ON sp.id=t.spiel WHERE t.name_key=? ORDER BY sp.ende`, nameKey)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []VerlaufPunkt
	for rows.Next() {
		var v VerlaufPunkt
		var avg sql.NullFloat64
		if err := rows.Scan(&v.Spiel, &v.Ende, &v.Modus, &v.Platz, &v.Punkte, &avg); err != nil {
			return nil, err
		}
		if avg.Valid {
			a := float64(int(avg.Float64*10+0.5)) / 10
			v.AvgAbw = &a
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

type SpielZeile struct {
	ID      int64           `json:"id"`
	Raum    string          `json:"raum"`
	Modus   string          `json:"modus"`
	Ende    int64           `json:"ende"`
	Runden  int             `json:"runden"`
	Info    json.RawMessage `json:"info"`
	Plaetze []struct {
		Name   string `json:"name"`
		Platz  int    `json:"platz"`
		Punkte int    `json:"punkte"`
	} `json:"plaetze"`
}

func (s *Store) LetzteSpiele(n int) ([]SpielZeile, error) {
	rows, err := s.db.Query(`SELECT id,raum,modus,ende,runden,info FROM spiele ORDER BY ende DESC LIMIT ?`, n)
	if err != nil {
		return nil, err
	}
	var out []SpielZeile
	for rows.Next() {
		var z SpielZeile
		var info string
		rows.Scan(&z.ID, &z.Raum, &z.Modus, &z.Ende, &z.Runden, &info)
		z.Info = json.RawMessage(info)
		out = append(out, z)
	}
	rows.Close()
	for i := range out {
		r, err := s.db.Query(`SELECT name,platz,punkte FROM teilnahmen WHERE spiel=? ORDER BY platz`, out[i].ID)
		if err != nil {
			return nil, err
		}
		for r.Next() {
			var p struct {
				Name   string `json:"name"`
				Platz  int    `json:"platz"`
				Punkte int    `json:"punkte"`
			}
			r.Scan(&p.Name, &p.Platz, &p.Punkte)
			out[i].Plaetze = append(out[i].Plaetze, p)
		}
		r.Close()
	}
	return out, nil
}

// CSV-Export: alle Tipps
func (s *Store) TippsExport(f func(zeile []string)) error {
	rows, err := s.db.Query(`SELECT sp.id, datetime(sp.ende,'unixepoch'), sp.modus, t.runde, COALESCE((SELECT name FROM teilnahmen x WHERE x.spiel=t.spiel AND x.name_key=t.name_key),t.name_key),
		t.titel, t.interpret, t.jahr, COALESCE(t.tipp,''), COALESCE(t.abw,''), COALESCE(t.richtig,''), t.punkte, t.titel_ok, t.interpret_ok, COALESCE(t.ms,'')
		FROM tipps t JOIN spiele sp ON sp.id=t.spiel ORDER BY sp.id, t.runde`)
	if err != nil {
		return err
	}
	defer rows.Close()
	f([]string{"spiel", "datum", "modus", "runde", "name", "titel", "interpret", "jahr", "tipp", "abweichung", "richtig", "punkte", "titel_ok", "interpret_ok", "ms"})
	for rows.Next() {
		z := make([]string, 15)
		p := make([]any, 15)
		for i := range z {
			p[i] = &z[i]
		}
		if err := rows.Scan(p...); err != nil {
			return err
		}
		f(z)
	}
	return rows.Err()
}

// SpielerLoeschen (F-45): alle Daten zu einem Namen
func (s *Store) SpielerLoeschen(nameKey string) error {
	if _, err := s.db.Exec(`DELETE FROM tipps WHERE name_key=?`, nameKey); err != nil {
		return err
	}
	_, err := s.db.Exec(`DELETE FROM teilnahmen WHERE name_key=?`, nameKey)
	s.db.Exec(`DELETE FROM spiele WHERE id NOT IN (SELECT DISTINCT spiel FROM teilnahmen)`)
	return err
}
