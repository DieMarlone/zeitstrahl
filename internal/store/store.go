// SQLite im Datenordner: Hosts, Sitzungen, Decks, Korrekturen, Caches, Räume, Statistik.
package store

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"zeitstrahl/internal/modell"

	_ "modernc.org/sqlite"
)

type Store struct {
	db   *sql.DB
	aead cipher.AEAD
	mu   sync.Mutex
}

const schema = `
CREATE TABLE IF NOT EXISTS einstellungen (k TEXT PRIMARY KEY, v TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS hosts (id TEXT PRIMARY KEY, name TEXT NOT NULL DEFAULT '', produkt TEXT NOT NULL DEFAULT '', token BLOB, erstellt INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS sitzungen (id TEXT PRIMARY KEY, host TEXT NOT NULL, erstellt INTEGER NOT NULL, zuletzt INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS decks (host TEXT NOT NULL, id TEXT NOT NULL, name TEXT NOT NULL, quelle TEXT NOT NULL, songs TEXT NOT NULL, importiert INTEGER NOT NULL, PRIMARY KEY (host, id));
CREATE TABLE IF NOT EXISTS korrekturen (schluessel TEXT PRIMARY KEY, jahr INTEGER, weg INTEGER NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS korrektur_texte (schluessel TEXT PRIMARY KEY, titel TEXT NOT NULL, interpret TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS mb_cache (schluessel TEXT PRIMARY KEY, jahr INTEGER, zeit INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS uri_cache (schluessel TEXT PRIMARY KEY, uri TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS raeume (code TEXT PRIMARY KEY, zustand TEXT NOT NULL, zuletzt INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS spiele (id INTEGER PRIMARY KEY AUTOINCREMENT, raum TEXT NOT NULL, modus TEXT NOT NULL, start INTEGER NOT NULL, ende INTEGER NOT NULL, runden INTEGER NOT NULL, info TEXT NOT NULL DEFAULT '{}');
CREATE TABLE IF NOT EXISTS teilnahmen (spiel INTEGER NOT NULL, name_key TEXT NOT NULL, name TEXT NOT NULL, punkte INTEGER NOT NULL, platz INTEGER NOT NULL, stats TEXT NOT NULL, PRIMARY KEY (spiel, name_key));
CREATE TABLE IF NOT EXISTS tipps (spiel INTEGER NOT NULL, runde INTEGER NOT NULL, name_key TEXT NOT NULL, song_key TEXT NOT NULL, titel TEXT NOT NULL, interpret TEXT NOT NULL, jahr INTEGER NOT NULL, tipp INTEGER, abw INTEGER, richtig INTEGER, punkte INTEGER NOT NULL, titel_ok INTEGER NOT NULL, interpret_ok INTEGER NOT NULL, ms INTEGER);
CREATE INDEX IF NOT EXISTS tipps_name ON tipps(name_key);
CREATE INDEX IF NOT EXISTS teilnahmen_name ON teilnahmen(name_key);
`

func Oeffnen(ordner string) (*Store, error) {
	if err := os.MkdirAll(ordner, 0o700); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", "file:"+filepath.Join(ordner, "zeitstrahl.db")+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		return nil, fmt.Errorf("Datenbank anlegen: %w", err)
	}
	key, err := schluessel(filepath.Join(ordner, "schluessel"))
	if err != nil {
		return nil, err
	}
	block, _ := aes.NewCipher(key)
	aead, _ := cipher.NewGCM(block)
	return &Store{db: db, aead: aead}, nil
}

func (s *Store) Schliessen() error { return s.db.Close() }

// Schlüssel für die Spotify-Token. Liegt neben der Datenbank, schützt also vor allem Backups
// und kopierte Datenbankdateien, nicht vor jemandem mit Zugriff auf den ganzen Ordner.
func schluessel(pfad string) ([]byte, error) {
	if b, err := os.ReadFile(pfad); err == nil {
		k, err := hex.DecodeString(string(b))
		if err == nil && len(k) == 32 {
			return k, nil
		}
		return nil, errors.New("Schlüsseldatei kaputt: " + pfad)
	}
	k := make([]byte, 32)
	rand.Read(k)
	return k, os.WriteFile(pfad, []byte(hex.EncodeToString(k)), 0o600)
}

func (s *Store) verschluesseln(b []byte) []byte {
	nonce := make([]byte, s.aead.NonceSize())
	io.ReadFull(rand.Reader, nonce)
	return s.aead.Seal(nonce, nonce, b, nil)
}

func (s *Store) entschluesseln(b []byte) ([]byte, error) {
	n := s.aead.NonceSize()
	if len(b) < n {
		return nil, errors.New("zu kurz")
	}
	return s.aead.Open(nil, b[:n], b[n:], nil)
}

func jetzt() int64 { return time.Now().Unix() }

// ---------- Einstellungen ----------

func (s *Store) Einstellung(k string) string {
	var v string
	s.db.QueryRow(`SELECT v FROM einstellungen WHERE k=?`, k).Scan(&v)
	return v
}

func (s *Store) EinstellungSetzen(k, v string) error {
	_, err := s.db.Exec(`INSERT INTO einstellungen(k,v) VALUES(?,?) ON CONFLICT(k) DO UPDATE SET v=excluded.v`, k, v)
	return err
}

// ---------- Hosts und Sitzungen ----------

type Host struct {
	ID      string
	Name    string
	Produkt string
}

func (s *Store) HostSpeichern(h Host) error {
	_, err := s.db.Exec(`INSERT INTO hosts(id,name,produkt,erstellt) VALUES(?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET name=excluded.name, produkt=excluded.produkt`, h.ID, h.Name, h.Produkt, jetzt())
	return err
}

func (s *Store) Host(id string) (Host, bool) {
	var h Host
	err := s.db.QueryRow(`SELECT id,name,produkt FROM hosts WHERE id=?`, id).Scan(&h.ID, &h.Name, &h.Produkt)
	return h, err == nil
}

func (s *Store) TokenSpeichern(host string, token any) error {
	b, _ := json.Marshal(token)
	var blob []byte
	if token != nil {
		blob = s.verschluesseln(b)
	}
	_, err := s.db.Exec(`UPDATE hosts SET token=? WHERE id=?`, blob, host)
	return err
}

func (s *Store) Token(host string, ziel any) bool {
	var blob []byte
	if s.db.QueryRow(`SELECT token FROM hosts WHERE id=?`, host).Scan(&blob) != nil || len(blob) == 0 {
		return false
	}
	b, err := s.entschluesseln(blob)
	return err == nil && json.Unmarshal(b, ziel) == nil
}

// SpotifyHost: das zuletzt benutzte Konto, das noch angemeldet ist
func (s *Store) SpotifyHost() string {
	var id string
	s.db.QueryRow(`SELECT h.id FROM hosts h LEFT JOIN sitzungen z ON z.host=h.id
		WHERE h.id LIKE 'sp:%' AND length(h.token) > 0 GROUP BY h.id ORDER BY MAX(z.zuletzt) DESC, h.erstellt DESC LIMIT 1`).Scan(&id)
	return id
}

func zufallsID(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func (s *Store) SitzungNeu(host string) (string, error) {
	id := zufallsID(24)
	_, err := s.db.Exec(`INSERT INTO sitzungen(id,host,erstellt,zuletzt) VALUES(?,?,?,?)`, id, host, jetzt(), jetzt())
	return id, err
}

func (s *Store) SitzungHost(id string) (string, bool) {
	var host string
	var zuletzt int64
	if s.db.QueryRow(`SELECT host,zuletzt FROM sitzungen WHERE id=?`, id).Scan(&host, &zuletzt) != nil {
		return "", false
	}
	if jetzt()-zuletzt > 3600 {
		s.db.Exec(`UPDATE sitzungen SET zuletzt=? WHERE id=?`, jetzt(), id)
	}
	return host, true
}

func (s *Store) SitzungUmhaengen(id, host string) error {
	_, err := s.db.Exec(`UPDATE sitzungen SET host=?, zuletzt=? WHERE id=?`, host, jetzt(), id)
	return err
}

func (s *Store) SitzungLoeschen(id string) {
	s.db.Exec(`DELETE FROM sitzungen WHERE id=?`, id)
}

func (s *Store) Aufraeumen(statistikTage int) {
	s.db.Exec(`DELETE FROM sitzungen WHERE zuletzt < ?`, jetzt()-90*86400)
	if statistikTage > 0 {
		grenze := jetzt() - int64(statistikTage)*86400
		s.db.Exec(`DELETE FROM tipps WHERE spiel IN (SELECT id FROM spiele WHERE ende < ?)`, grenze)
		s.db.Exec(`DELETE FROM teilnahmen WHERE spiel IN (SELECT id FROM spiele WHERE ende < ?)`, grenze)
		s.db.Exec(`DELETE FROM spiele WHERE ende < ?`, grenze)
	}
}

// ---------- Decks und Korrekturen ----------

func (s *Store) DeckSpeichern(d *modell.Deck) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, _ := json.Marshal(d.Songs)
	_, err := s.db.Exec(`INSERT INTO decks(host,id,name,quelle,songs,importiert) VALUES(?,?,?,?,?,?)
		ON CONFLICT(host,id) DO UPDATE SET name=excluded.name, quelle=excluded.quelle, songs=excluded.songs, importiert=excluded.importiert`,
		d.Host, d.ID, d.Name, d.Quelle, string(b), d.Importiert)
	return err
}

func (s *Store) Decks(host string) ([]*modell.Deck, error) {
	rows, err := s.db.Query(`SELECT host,id,name,quelle,songs,importiert FROM decks WHERE host=? ORDER BY importiert DESC`, host)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*modell.Deck
	for rows.Next() {
		d := &modell.Deck{}
		var songs string
		if err := rows.Scan(&d.Host, &d.ID, &d.Name, &d.Quelle, &songs, &d.Importiert); err != nil {
			return nil, err
		}
		json.Unmarshal([]byte(songs), &d.Songs)
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Store) Deck(host, id string) (*modell.Deck, bool) {
	d := &modell.Deck{}
	var songs string
	if s.db.QueryRow(`SELECT host,id,name,quelle,songs,importiert FROM decks WHERE host=? AND id=?`, host, id).
		Scan(&d.Host, &d.ID, &d.Name, &d.Quelle, &songs, &d.Importiert) != nil {
		return nil, false
	}
	json.Unmarshal([]byte(songs), &d.Songs)
	return d, true
}

// DeckSongsAendern liest und schreibt in einem Zug, damit sich Jahresprüfung und Spielleitung
// nichts gegenseitig überschreiben. false: Deck gibt es nicht (mehr).
func (s *Store) DeckSongsAendern(host, id string, f func([]modell.Song) []modell.Song) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.Deck(host, id)
	if !ok {
		return false, nil
	}
	b, _ := json.Marshal(f(d.Songs))
	_, err := s.db.Exec(`UPDATE decks SET songs=? WHERE host=? AND id=?`, string(b), host, id)
	return true, err
}

// Alle Decks, deren Songs noch ungeprüft sind (für die MusicBrainz-Warteschlange nach einem Neustart)
func (s *Store) AlleDecks() ([]*modell.Deck, error) {
	rows, err := s.db.Query(`SELECT DISTINCT host FROM decks`)
	if err != nil {
		return nil, err
	}
	var hosts []string
	for rows.Next() {
		var h string
		rows.Scan(&h)
		hosts = append(hosts, h)
	}
	rows.Close()
	var out []*modell.Deck
	for _, h := range hosts {
		ds, _ := s.Decks(h)
		out = append(out, ds...)
	}
	return out, nil
}

func (s *Store) DeckLoeschen(host, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`DELETE FROM decks WHERE host=? AND id=?`, host, id)
	return err
}

type Korrektur struct {
	Jahr *int
	Weg  bool
}

type Texte struct{ Titel, Interpret string }

func (s *Store) KorrekturTexte() map[string]Texte {
	out := map[string]Texte{}
	rows, err := s.db.Query(`SELECT schluessel,titel,interpret FROM korrektur_texte`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var k string
		var t Texte
		if rows.Scan(&k, &t.Titel, &t.Interpret) == nil {
			out[k] = t
		}
	}
	return out
}

// KorrekturTexteSetzen: ein leeres Feld heißt, dass das Original gilt
func (s *Store) KorrekturTexteSetzen(schluessel string, t Texte) error {
	if t == (Texte{}) {
		_, err := s.db.Exec(`DELETE FROM korrektur_texte WHERE schluessel=?`, schluessel)
		return err
	}
	_, err := s.db.Exec(`INSERT INTO korrektur_texte(schluessel,titel,interpret) VALUES(?,?,?)
		ON CONFLICT(schluessel) DO UPDATE SET titel=excluded.titel, interpret=excluded.interpret`, schluessel, t.Titel, t.Interpret)
	return err
}

func (s *Store) Korrekturen() map[string]Korrektur {
	out := map[string]Korrektur{}
	rows, err := s.db.Query(`SELECT schluessel,jahr,weg FROM korrekturen`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var k string
		var j sql.NullInt64
		var weg bool
		rows.Scan(&k, &j, &weg)
		kr := Korrektur{Weg: weg}
		if j.Valid {
			kr.Jahr = modell.IntP(int(j.Int64))
		}
		out[k] = kr
	}
	return out
}

func (s *Store) KorrekturSetzen(schluessel string, jahr *int, weg bool) error {
	_, err := s.db.Exec(`INSERT INTO korrekturen(schluessel,jahr,weg) VALUES(?,?,?)
		ON CONFLICT(schluessel) DO UPDATE SET jahr=COALESCE(excluded.jahr, korrekturen.jahr), weg=excluded.weg`, schluessel, jahr, weg)
	return err
}

// ---------- Caches ----------

func (s *Store) MBCache(k string) (*int, bool) {
	var j sql.NullInt64
	if s.db.QueryRow(`SELECT jahr FROM mb_cache WHERE schluessel=?`, k).Scan(&j) != nil {
		return nil, false
	}
	if !j.Valid {
		return nil, true
	}
	return modell.IntP(int(j.Int64)), true
}

func (s *Store) MBCacheSetzen(k string, jahr *int) {
	s.db.Exec(`INSERT INTO mb_cache(schluessel,jahr,zeit) VALUES(?,?,?) ON CONFLICT(schluessel) DO UPDATE SET jahr=excluded.jahr, zeit=excluded.zeit`, k, jahr, jetzt())
}

func (s *Store) URICache(k string) string {
	var u string
	s.db.QueryRow(`SELECT uri FROM uri_cache WHERE schluessel=?`, k).Scan(&u)
	return u
}

func (s *Store) URICacheSetzen(k, uri string) {
	s.db.Exec(`INSERT INTO uri_cache(schluessel,uri) VALUES(?,?) ON CONFLICT(schluessel) DO UPDATE SET uri=excluded.uri`, k, uri)
}

// ---------- Räume ----------

func (s *Store) RaumSpeichern(code string, zustand []byte) error {
	_, err := s.db.Exec(`INSERT INTO raeume(code,zustand,zuletzt) VALUES(?,?,?) ON CONFLICT(code) DO UPDATE SET zustand=excluded.zustand, zuletzt=excluded.zuletzt`, code, string(zustand), jetzt())
	return err
}

func (s *Store) RaumLoeschen(code string) { s.db.Exec(`DELETE FROM raeume WHERE code=?`, code) }

func (s *Store) Raeume() (map[string][]byte, error) {
	rows, err := s.db.Query(`SELECT code,zustand FROM raeume`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]byte{}
	for rows.Next() {
		var c, z string
		rows.Scan(&c, &z)
		out[c] = []byte(z)
	}
	return out, rows.Err()
}
