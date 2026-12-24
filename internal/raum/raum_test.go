package raum

import (
	"context"
	"encoding/json"
	"fmt"
	mrand "math/rand/v2"
	"strings"
	"sync"
	"testing"
	"time"

	"zeitstrahl/internal/modell"
)

func testSongs(n int) []modell.Song {
	var out []modell.Song
	for i := 0; i < n; i++ {
		out = append(out, modell.Song{T: fmt.Sprintf("Geheimtitel%02d", i), A: fmt.Sprintf("Geheimband%02d", i), Y: modell.IntP(1960 + i*3), URI: fmt.Sprintf("spotify:track:geheim%02d", i)})
	}
	return out
}

func TestJahrPunkte(t *testing.T) {
	soll := map[int]int{0: 10, 1: 7, -1: 7, 2: 5, 3: 3, 5: 3, -5: 3, 6: 1, 10: 1, 11: 0, -30: 0}
	for abw, p := range soll {
		if JahrPunkte(abw) != p {
			t.Errorf("abw %d → %d, erwartet %d", abw, JahrPunkte(abw), p)
		}
	}
}

func TestTitelAbgleich(t *testing.T) {
	ja := [][2]string{
		{"bohemian rhapsody", "Bohemian Rhapsody - Remastered 2011"},
		{"Bohemian Rapsody", "Bohemian Rhapsody"},
		{"satisfaction", "(I Can't Get No) Satisfaction"},
		{"99 luftballons", "99 Luftballons"},
		{"Major Tom", "Major Tom (völlig losgelöst)"},
		{"dont stop me now", "Don't Stop Me Now"},
		{"griechischer wein", "Griechischer Wein"},
	}
	for _, f := range ja {
		if !TitelPasst(f[0], f[1]) {
			t.Errorf("%q sollte zu %q passen", f[0], f[1])
		}
	}
	nein := [][2]string{{"", "Africa"}, {"a", "Africa"}, {"Imagine", "Hey Jude"}, {"Africa", "America"}}
	for _, f := range nein {
		if TitelPasst(f[0], f[1]) {
			t.Errorf("%q sollte nicht zu %q passen", f[0], f[1])
		}
	}
	if !InterpretPasst("beatles", "The Beatles") || !InterpretPasst("Bruno Mars", "Lady Gaga & Bruno Mars") ||
		!InterpretPasst("Udo Jurgens", "Udo Jürgens") || InterpretPasst("Queen", "ABBA") {
		t.Error("Interpret-Abgleich")
	}
}

func rng() *mrand.Rand { return mrand.New(mrand.NewPCG(1, 2)) }

func nieOnline(string) bool { return false }

func TestAlleRatenAblauf(t *testing.T) {
	jetzt := time.Date(2026, 11, 30, 20, 0, 0, 0, time.UTC)
	r, err := Neu("ABCD", "h", Einstellungen{Modus: ModusAlle, Runden: 2}, testSongs(20), false, jetzt)
	if err != nil {
		t.Fatal(err)
	}
	g := rng()
	a, _ := r.Beitreten("Anna", "a", "ta", nieOnline, g)
	b, _ := r.Beitreten("Ben", "b", "tb", nieOnline, g)
	if _, err := r.Beitreten(" anna ", "x", "tx", func(string) bool { return true }, g); err != ErrNameBelegt {
		t.Fatal("doppelter Name trotz online")
	}
	if p, _ := r.Beitreten("ANNA", "x", "neu", nieOnline, g); p != a || a.Token != "neu" {
		t.Fatal("Übernahme bei gleichem Namen")
	}
	if err := r.Starten(jetzt, g); err != nil {
		t.Fatal(err)
	}
	y := *r.Songs[r.Runde.Song].Y
	s := r.Songs[r.Runde.Song]
	r.Tippen(a.ID, Tipp{Jahr: modell.IntP(y), Titel: s.T, Interpret: s.A}, jetzt.Add(2*time.Second))
	if r.AlleAbgegeben() {
		t.Fatal("Ben fehlt noch")
	}
	if r.Tippen(a.ID, Tipp{Jahr: modell.IntP(y)}, jetzt) == nil {
		t.Fatal("zweimal tippen")
	}
	r.Tippen(b.ID, Tipp{Jahr: modell.IntP(y + 4)}, jetzt.Add(5*time.Second))
	if !r.AlleAbgegeben() {
		t.Fatal("alle abgegeben")
	}
	r.Aufloesen()
	if a.Punkte != 16 || b.Punkte != 3 {
		t.Fatalf("Punkte %d/%d", a.Punkte, b.Punkte)
	}
	// Jahr korrigieren: Ben lag dann exakt
	r.JahrKorrigieren(y + 4)
	if b.Punkte != 10 || a.Punkte != 3+6 {
		t.Fatalf("nach Korrektur %d/%d", a.Punkte, b.Punkte)
	}
	r.Weiter(jetzt, g)
	if r.Phase != PhaseRunde || r.Runde.Nr != 2 {
		t.Fatal("Runde 2")
	}
	r.Tippen(b.ID, Tipp{Jahr: r.Songs[r.Runde.Song].Y}, jetzt)
	r.Aufloesen()
	r.Weiter(jetzt, g)
	if r.Phase != PhaseEnde || len(r.Sieger) != 1 || r.Sieger[0] != b.ID {
		t.Fatalf("Ende: %s %v", r.Phase, r.Sieger)
	}
	st := r.Stat
	if st.Runden != 2 || st.Spieler[0].Name != "Ben" || st.Spieler[0].Exakt != 2 || st.Spieler[1].Titel != 1 {
		t.Fatalf("Statistik %+v", st.Spieler)
	}
	if st.Spieler[0].Serie != 2 || st.Spieler[1].Runden != 1 {
		t.Fatalf("Serie/Runden %+v", st.Spieler)
	}
}

func TestParallelAblauf(t *testing.T) {
	jetzt := time.Now()
	r, _ := Neu("ABCD", "h", Einstellungen{Modus: ModusParallel, Ziel: 5}, testSongs(30), false, jetzt)
	g := rng()
	a, _ := r.Beitreten("Anna", "a", "ta", nieOnline, g)
	b, _ := r.Beitreten("Ben", "b", "tb", nieOnline, g)
	r.Starten(jetzt, g)
	if len(a.Karten) != 1 || len(b.Karten) != 1 {
		t.Fatal("Startkarten")
	}
	for runde := 0; runde < 20 && r.Phase != PhaseEnde; runde++ {
		// Anna legt immer richtig, Ben immer ganz vorn
		var richtig int
		for i := 0; i <= len(a.Karten); i++ {
			if r.Passt(a, i, r.Runde.Song, -1) {
				richtig = i
				break
			}
		}
		if err := r.Tippen(a.ID, Tipp{Slot: modell.IntP(richtig)}, jetzt); err != nil {
			t.Fatal(err)
		}
		r.Tippen(b.ID, Tipp{Slot: modell.IntP(0)}, jetzt)
		r.Aufloesen()
		r.Weiter(jetzt, g)
	}
	if r.Phase != PhaseEnde || r.Sieger[0] != a.ID || len(a.Karten) < 5 {
		t.Fatalf("Ende %s, Anna %d Karten", r.Phase, len(a.Karten))
	}
	if r.Stat.Spieler[0].Richtig != len(a.Karten)-1 {
		t.Fatalf("richtig %d", r.Stat.Spieler[0].Richtig)
	}
	// Ungültige Lücke
	r.Zuruecksetzen()
	r.Starten(jetzt, g)
	if r.Tippen(a.ID, Tipp{Slot: modell.IntP(5)}, jetzt) == nil {
		t.Fatal("Lücke außerhalb")
	}
}

type memSpeicher struct {
	mu sync.Mutex
	m  map[string][]byte
}

func (s *memSpeicher) RaumSpeichern(c string, z []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.m[c] = z
	return nil
}
func (s *memSpeicher) RaumLoeschen(c string) { s.mu.Lock(); delete(s.m, c); s.mu.Unlock() }
func (s *memSpeicher) Raeume() (map[string][]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string][]byte{}
	for k, v := range s.m {
		out[k] = v
	}
	return out, nil
}

func lesen(t *testing.T, c *Client) map[string]any {
	t.Helper()
	var last []byte
	for {
		select {
		case b := <-c.Senden:
			last = b
			continue
		case <-time.After(50 * time.Millisecond):
		}
		break
	}
	if last == nil {
		t.Fatal("nichts empfangen")
	}
	var v map[string]any
	json.Unmarshal(last, &v)
	v["_roh"] = string(last)
	return v
}

// F-46/F-47: Vor dem Auflösen stehen keine Songdaten im Verkehr, die URI nur beim Host
func TestSpoilerSchutz(t *testing.T) {
	sp := &memSpeicher{m: map[string][]byte{}}
	m := NeuerManager(sp, Hooks{URIFuer: func(ctx context.Context, host string, s modell.Song) (string, error) { return s.URI, nil }})
	songs := testSongs(20)
	code, err := m.Erstellen("host1", Einstellungen{Modus: ModusAlle, Runden: 3}, songs, true)
	if err != nil {
		t.Fatal(err)
	}
	id, _, err := m.Beitreten(code, "Anna", "")
	if err != nil {
		t.Fatal(err)
	}
	host := &Client{Rolle: "host", Senden: make(chan []byte, 64)}
	sp1 := &Client{Rolle: "spieler", SpielerID: id, Senden: make(chan []byte, 64)}
	m.Verbinden(code, host)
	m.Verbinden(code, sp1)
	if err := m.Bearbeiten(code, host, Nachricht{A: "start"}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(30 * time.Millisecond)
	hv, sv := lesen(t, host), lesen(t, sp1)
	for _, s := range songs {
		for _, geheim := range []string{s.T, s.A} {
			if strings.Contains(sv["_roh"].(string), geheim) || strings.Contains(hv["_roh"].(string), geheim) {
				t.Fatalf("Spoiler %q vor dem Auflösen", geheim)
			}
		}
		if strings.Contains(sv["_roh"].(string), s.URI) {
			t.Fatal("URI beim Spieler")
		}
	}
	rd := hv["runde"].(map[string]any)
	if !strings.HasPrefix(fmt.Sprint(rd["uri"]), "spotify:track:geheim") {
		t.Fatalf("Host bekommt keine URI: %v", rd)
	}
	m.Bearbeiten(code, sp1, Nachricht{A: "tipp", Jahr: modell.IntP(1990)})
	sv = lesen(t, sp1)
	if sv["phase"] != PhaseAufloesung || sv["song"] == nil {
		t.Fatalf("nach letztem Tipp aufgelöst: %v", sv["phase"])
	}
	// Spieler darf keine Host-Aktionen
	if m.Bearbeiten(code, sp1, Nachricht{A: "weiter"}) == nil {
		t.Fatal("Spieler darf weiter")
	}
	// Persistenz: neuer Manager lädt den Raum
	m2 := NeuerManager(sp, Hooks{})
	if m2.Laden() != 1 {
		t.Fatal("Raum nach Neustart weg")
	}
	if pid, ok := m2.SpielerZuToken(code, func() string { r := m.hole(code).r; return r.Spieler[0].Token }()); !ok || pid != id {
		t.Fatal("Spieler nach Neustart")
	}
}

func TestFristLoestAuf(t *testing.T) {
	sp := &memSpeicher{m: map[string][]byte{}}
	m := NeuerManager(sp, Hooks{})
	code, _ := m.Erstellen("h", Einstellungen{Modus: ModusAlle, Runden: 3}, testSongs(20), false)
	m.Beitreten(code, "Anna", "")
	host := &Client{Rolle: "host", Senden: make(chan []byte, 64)}
	m.Verbinden(code, host)
	e := m.hole(code)
	e.mu.Lock()
	e.r.Einst.Zeit = 1
	e.mu.Unlock()
	m.Bearbeiten(code, host, Nachricht{A: "start"})
	e.mu.Lock()
	e.r.Runde.Frist = time.Now().Add(80 * time.Millisecond)
	m.rundeVorbereiten(e)
	e.mu.Unlock()
	time.Sleep(200 * time.Millisecond)
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.r.Phase != PhaseAufloesung {
		t.Fatalf("Phase %s", e.r.Phase)
	}
}

// Klassik im Raum: gleiche Regeln wie js/game.js
func TestKlassikAblauf(t *testing.T) {
	jetzt := time.Now()
	r, _ := Neu("ABCD", "h", Einstellungen{Modus: ModusKlassik, Ziel: 5, Zeit: 30}, testSongs(30), false, jetzt)
	if r.Einst.Zeit != 0 {
		t.Fatal("klassik ohne Zeitlimit")
	}
	g := rng()
	r.Beitreten("Anna", "a", "ta", nieOnline, g)
	r.Beitreten("Ben", "b", "tb", nieOnline, g)
	r.Beitreten("Cem", "c", "tc", nieOnline, g)
	r.Starten(jetzt, g)
	for _, p := range r.Spieler {
		if len(p.Karten) != 1 || p.Tok != StartToken {
			t.Fatal("Start: 1 Karte, 2 Token")
		}
	}
	aktiv := r.klassikAktiv()
	var andere []*Spieler
	for _, p := range r.Spieler {
		if p != aktiv {
			andere = append(andere, p)
		}
	}
	// Nur der Aktive darf legen, Tippen gibt es nicht
	if r.Legen(andere[0].ID, 0, "", "", jetzt) == nil || r.Tippen(aktiv.ID, Tipp{Jahr: modell.IntP(1990)}, jetzt) == nil {
		t.Fatal("falscher Spieler legt")
	}
	// Aktiver legt absichtlich falsch, der erste Widersprecher richtig → Klau
	richtig := -1
	for i := 0; i <= len(aktiv.Karten); i++ {
		if r.Passt(aktiv, i, r.Runde.Song, -1) {
			richtig = i
			break
		}
	}
	falsch := 1 - richtig
	if falsch < 0 || falsch > 1 {
		falsch = 0
	}
	if r.Passt(aktiv, falsch, r.Runde.Song, -1) {
		t.Skip("Song passt in beide Lücken")
	}
	if err := r.Legen(aktiv.ID, falsch, "x", "y", jetzt); err != nil {
		t.Fatal(err)
	}
	if r.Widersprechen(andere[0].ID, falsch) == nil {
		t.Fatal("gleiche Lücke wie der Aktive")
	}
	if err := r.Widersprechen(andere[0].ID, richtig); err != nil {
		t.Fatal(err)
	}
	if r.Widersprechen(andere[1].ID, richtig) == nil || r.Widersprechen(andere[0].ID, falsch) == nil {
		t.Fatal("Lücke doppelt oder zweimal widersprochen")
	}
	if andere[0].Tok != 1 || r.KeinerMehr() != true {
		t.Fatalf("Token %d, keiner mehr %v", andere[0].Tok, r.KeinerMehr())
	}
	r.Aufloesen()
	if r.Runde.Got != andere[0].ID || len(andere[0].Karten) != 2 || len(aktiv.Karten) != 1 {
		t.Fatal("Klau hat nicht geklappt")
	}
	// Gewusst wird bei Weiter verbucht
	r.Gewusst()
	r.Weiter(jetzt, g)
	if aktiv.Tok != 3 {
		t.Fatalf("Token nach gewusst: %d", aktiv.Tok)
	}
	// Reihenfolge: nächster Spieler ist dran
	if r.Runde.Aktiv == aktiv.ID {
		t.Fatal("gleicher Spieler zweimal dran")
	}
	// Tauschen kostet 1 Token, gleicher Spieler bleibt dran
	b := r.klassikAktiv()
	tok, song := b.Tok, r.Runde.Song
	if err := r.Tauschen(b.ID, jetzt, g); err != nil || b.Tok != tok-1 || r.Runde.Song == song || r.Runde.Aktiv != b.ID {
		t.Fatal("Tauschen")
	}
	// Kaufen mit 3 Token
	b.Tok = 3
	if err := r.Kaufen(b.ID, g); err != nil || b.Tok != 0 || r.Runde.Gekauft == nil || len(b.Karten) < 2 {
		t.Fatal("Kaufen")
	}
	// Sieg durch Kaufen
	b.Tok = 3
	for len(b.Karten) < 4 {
		b.Karten = append(b.Karten, r.ziehen(g))
	}
	r.Kaufen(b.ID, g)
	if r.Phase != PhaseEnde || r.Sieger[0] != b.ID {
		t.Fatalf("Sieg durch Kauf: %s", r.Phase)
	}
	if r.Stat == nil || len(r.Stat.Spieler) != 3 {
		t.Fatal("Statistik")
	}
}

func TestKlassikAktivEntfernt(t *testing.T) {
	jetzt := time.Now()
	r, _ := Neu("ABCD", "h", Einstellungen{Modus: ModusKlassik}, testSongs(30), false, jetzt)
	g := rng()
	r.Beitreten("Anna", "a", "ta", nieOnline, g)
	r.Beitreten("Ben", "b", "tb", nieOnline, g)
	r.Starten(jetzt, g)
	weg := r.Runde.Aktiv
	r.Entfernen(weg)
	r.AktivWeg(jetzt, g)
	if r.Runde.Aktiv == weg || r.Phase != PhaseRunde {
		t.Fatal("Nach Entfernen ist der Nächste dran")
	}
}

func TestHoeherOderTiefer(t *testing.T) {
	jetzt := time.Now()
	r, _ := Neu("ABCD", "h", Einstellungen{Modus: ModusHoeher, Runden: 2}, testSongs(20), false, jetzt)
	g := rng()
	a, _ := r.Beitreten("Anna", "a", "ta", nieOnline, g)
	b, _ := r.Beitreten("Ben", "b", "tb", nieOnline, g)
	r.Starten(jetzt, g)
	ref, y := *r.Runde.Ref, *r.Songs[r.Runde.Song].Y
	if ref == y || ref < y-12 || ref > y+12 {
		t.Fatalf("Vergleichsjahr %d zu Song %d", ref, y)
	}
	richtig, falsch := "frueher", "spaeter"
	if y > ref {
		richtig, falsch = falsch, richtig
	}
	if r.Tippen(a.ID, Tipp{Wahl: "egal"}, jetzt) == nil || r.Tippen(a.ID, Tipp{Jahr: modell.IntP(1990)}, jetzt) == nil {
		t.Fatal("ungültige Wahl angenommen")
	}
	r.Tippen(a.ID, Tipp{Wahl: richtig}, jetzt)
	r.Tippen(b.ID, Tipp{Wahl: falsch}, jetzt)
	r.Aufloesen()
	if a.Punkte != 1 || b.Punkte != 0 || !*r.Runde.Tipps[a.ID].Richtig {
		t.Fatalf("Punkte %d/%d", a.Punkte, b.Punkte)
	}
	if !HoeherRichtig("frueher", 1980, 1980) || !HoeherRichtig("spaeter", 1980, 1980) {
		t.Fatal("gleiches Jahr zählt in beide Richtungen")
	}
	r.Weiter(jetzt, g)
	r.Aufloesen()
	r.Weiter(jetzt, g)
	if r.Phase != PhaseEnde || r.Stat.Spieler[0].Richtig != 1 {
		t.Fatalf("Ende %s", r.Phase)
	}
}

func TestBuzzer(t *testing.T) {
	jetzt := time.Now()
	r, _ := Neu("ABCD", "h", Einstellungen{Modus: ModusBuzzer, Runden: 3}, testSongs(20), false, jetzt)
	if r.Einst.Zeit != 45 {
		t.Fatal("Buzzer braucht ein Zeitlimit")
	}
	g := rng()
	a, _ := r.Beitreten("Anna", "a", "ta", nieOnline, g)
	b, _ := r.Beitreten("Ben", "b", "tb", nieOnline, g)
	c, _ := r.Beitreten("Cem", "c", "tc", nieOnline, g)
	r.Starten(jetzt, g)
	s := r.Songs[r.Runde.Song]
	if r.Tippen(a.ID, Tipp{Jahr: modell.IntP(1990)}, jetzt) == nil {
		t.Fatal("Tippen im Buzzer")
	}
	// Anna buzzert, Ben muss warten, Anna liegt daneben → gesperrt
	if r.Buzzern(a.ID, jetzt) != nil || r.Buzzern(b.ID, jetzt) == nil {
		t.Fatal("nur einer auf einmal")
	}
	if r.Antworten(b.ID, s.T, "", jetzt) == nil {
		t.Fatal("Ben darf nicht antworten")
	}
	r.Antworten(a.ID, "völlig falsch", "", jetzt)
	if r.Buzzern(a.ID, jetzt) == nil {
		t.Fatal("Anna ist gesperrt")
	}
	// Ben lässt die Zeit verstreichen
	r.Buzzern(b.ID, jetzt)
	if f := r.NaechsteFrist(); !f.Equal(jetzt.Add(BuzzerZeit)) {
		t.Fatalf("Frist %v", f)
	}
	r.Tick(jetzt.Add(BuzzerZeit))
	if r.Runde.Buzz != nil || len(r.Runde.Gesperrt) != 2 || r.Phase != PhaseRunde {
		t.Fatal("Zeit abgelaufen")
	}
	// Cem nennt Titel und Interpret: 2 Punkte, Runde vorbei
	r.Buzzern(c.ID, jetzt)
	r.Antworten(c.ID, s.T, s.A, jetzt)
	if r.Phase != PhaseAufloesung || c.Punkte != 2 {
		t.Fatalf("Cem %d Punkte, Phase %s", c.Punkte, r.Phase)
	}
	// Spielleitung lässt Annas Antwort doch gelten
	if err := r.Gelten(a.ID, jetzt); err != nil || a.Punkte != 1 {
		t.Fatalf("gelten: %v, %d", err, a.Punkte)
	}
	if r.Gelten(b.ID, jetzt) == nil {
		t.Fatal("Zeitüberschreitung kann nicht gelten")
	}
	// Runde 2: alle daneben → von allein aufgelöst
	r.Weiter(jetzt, g)
	for _, p := range []*Spieler{a, b, c} {
		r.Buzzern(p.ID, jetzt)
		r.Antworten(p.ID, "nein", "nein", jetzt)
	}
	if r.Phase != PhaseAufloesung || len(r.Runde.Tipps) != 0 {
		t.Fatal("alle daneben")
	}
	// Rundenzeit läuft ab, während keiner buzzert
	r.Weiter(jetzt, g)
	r.Tick(r.Runde.Frist)
	if r.Phase != PhaseAufloesung {
		t.Fatal("Rundenzeit")
	}
	r.Weiter(jetzt, g)
	if r.Phase != PhaseEnde || r.Sieger[0] != c.ID {
		t.Fatalf("Sieger %v", r.Sieger)
	}
}

func TestBuzzerTimerImManager(t *testing.T) {
	sp := &memSpeicher{m: map[string][]byte{}}
	m := NeuerManager(sp, Hooks{})
	code, _ := m.Erstellen("h", Einstellungen{Modus: ModusBuzzer, Runden: 3}, testSongs(20), false)
	id, _, _ := m.Beitreten(code, "Anna", "")
	host := &Client{Rolle: "host", Senden: make(chan []byte, 64)}
	anna := &Client{Rolle: "spieler", SpielerID: id, Senden: make(chan []byte, 64)}
	m.Verbinden(code, host)
	m.Verbinden(code, anna)
	m.Bearbeiten(code, host, Nachricht{A: "start"})
	m.Bearbeiten(code, anna, Nachricht{A: "buzz"})
	e := m.hole(code)
	e.mu.Lock()
	e.r.Runde.Buzz.Bis = time.Now().Add(60 * time.Millisecond)
	m.rundeVorbereiten(e)
	e.mu.Unlock()
	time.Sleep(200 * time.Millisecond)
	e.mu.Lock()
	defer e.mu.Unlock()
	// Einzige Spielerin gesperrt → Runde aufgelöst
	if e.r.Phase != PhaseAufloesung {
		t.Fatalf("Phase %s", e.r.Phase)
	}
	v := lesen(t, anna)
	if v["buzzer"] == nil {
		t.Fatal("Buzzer-Ansicht fehlt")
	}
}

func TestDesignNormalisieren(t *testing.T) {
	for ein, aus := range map[string]string{"": "platte", "kassette": "kassette", "disco": "disco", "<script>": "platte"} {
		if got := Normalisieren(Einstellungen{Design: ein}).Design; got != aus {
			t.Errorf("Design %q: %q, erwartet %q", ein, got, aus)
		}
	}
}

func TestLaufendesSpiel(t *testing.T) {
	m := NeuerManager(&memSpeicher{m: map[string][]byte{}}, Hooks{})
	if _, _, ok := m.Laufend(); ok {
		t.Fatal("ohne Raum läuft nichts")
	}
	code, _ := m.Erstellen("h", Einstellungen{Modus: ModusAlle}, testSongs(20), false)
	if _, _, ok := m.Laufend(); ok {
		t.Fatal("leere Lobby blockiert nicht")
	}
	m.Beitreten(code, "Anna", "")
	m.Beitreten(code, "Ben", "")
	host := &Client{Rolle: "host", Senden: make(chan []byte, 64)}
	weg, _ := m.Verbinden(code, host)
	if err := m.Bearbeiten(code, host, Nachricht{A: "start"}); err != nil {
		t.Fatal(err)
	}
	weg()
	if l, h, ok := m.Laufend(); !ok || l.Code != code || h != "h" {
		t.Fatalf("laufendes Spiel zählt kurz auch ohne Verbindung: %+v %q %v", l, h, ok)
	}
	spaeter := time.Now().Add(Ruhezeit + time.Minute)
	m.jetzt = func() time.Time { return spaeter }
	if _, _, ok := m.Laufend(); ok {
		t.Fatal("verlassener Raum blockiert nicht")
	}
	m.Verbinden(code, &Client{Rolle: "host", Senden: make(chan []byte, 64)})
	if _, _, ok := m.Laufend(); !ok {
		t.Fatal("mit verbundenem Host läuft der Raum")
	}
}

func TestRevancheOhneSchonGespielte(t *testing.T) {
	jetzt := time.Now()
	r, _ := Neu("ABCD", "h", Einstellungen{Runden: 10}, testSongs(25), false, jetzt)
	g := rng()
	r.Beitreten("Anna", "a", "ta", nieOnline, g)
	gespielt := map[int]int{}
	spiel := func() {
		r.Starten(jetzt, g)
		for r.Phase == PhaseRunde {
			gespielt[r.Runde.Song]++
			r.Aufloesen()
			r.Weiter(jetzt, g)
		}
		r.Zuruecksetzen()
	}
	spiel()
	spiel()
	if len(gespielt) != 20 {
		t.Fatalf("%d verschiedene Songs in zwei Spielen statt 20", len(gespielt))
	}
	// Rest reicht nicht mehr: alle wieder dabei, aber innerhalb des Spiels nichts doppelt
	gespielt = map[int]int{}
	spiel()
	if len(gespielt) != 10 {
		t.Fatalf("%d verschiedene Songs statt 10", len(gespielt))
	}
}

func TestCoverErstNachAufloesen(t *testing.T) {
	m := NeuerManager(&memSpeicher{m: map[string][]byte{}}, Hooks{})
	code, err := m.Erstellen("h", Einstellungen{}, testSongs(20), true)
	if err != nil {
		t.Fatal(err)
	}
	_, tok, _ := m.Beitreten(code, "Anna", "")
	pid, _ := m.SpielerZuToken(code, tok)
	host := &Client{Rolle: "host"}
	m.Bearbeiten(code, host, Nachricht{A: "start"})
	e := m.hole(code)
	id := e.r.coverID()
	if _, _, ok := m.CoverSong(code, id); ok {
		t.Fatal("Cover vor dem Auflösen")
	}
	for _, v := range []any{m.hostAnsicht(e), m.spielerAnsicht(e, pid)} {
		if b, _ := json.Marshal(v); strings.Contains(string(b), "cover") {
			t.Fatalf("Cover-Adresse vor dem Auflösen: %s", b)
		}
	}
	m.Bearbeiten(code, host, Nachricht{A: "aufloesen"})
	if s, h, ok := m.CoverSong(code, id); !ok || h != "h" || s.T == "" {
		t.Fatal("Cover fehlt nach dem Auflösen")
	}
	if b, _ := json.Marshal(m.spielerAnsicht(e, pid)); !strings.Contains(string(b), "/cover/"+id) {
		t.Fatal("Cover-Adresse fehlt")
	}
	time.Sleep(2 * time.Millisecond)
	m.Bearbeiten(code, host, Nachricht{A: "weiter"})
	if _, _, ok := m.CoverSong(code, id); ok {
		t.Fatal("altes Cover in neuer Runde")
	}
}

func TestNaechsterSongWirdVorgeladen(t *testing.T) {
	gesucht := make(chan string, 10)
	m := NeuerManager(&memSpeicher{m: map[string][]byte{}}, Hooks{URIFuer: func(_ context.Context, _ string, s modell.Song) (string, error) {
		gesucht <- s.T
		return s.URI, nil
	}})
	code, _ := m.Erstellen("h", Einstellungen{}, testSongs(20), true)
	m.Beitreten(code, "Anna", "")
	host := &Client{Rolle: "host"}
	m.Bearbeiten(code, host, Nachricht{A: "start"})
	warten := func() string {
		select {
		case s := <-gesucht:
			return s
		case <-time.After(2 * time.Second):
			t.Fatal("nichts gesucht")
			return ""
		}
	}
	warten()
	vorab := warten()
	m.Bearbeiten(code, host, Nachricht{A: "aufloesen"})
	m.Bearbeiten(code, host, Nachricht{A: "weiter"})
	e := m.hole(code)
	e.mu.Lock()
	defer e.mu.Unlock()
	if ist := e.r.Songs[e.r.Runde.Song].T; ist != vorab {
		t.Errorf("vorgeladen %s, gespielt %s", vorab, ist)
	}
}

func TestTitelKorrigieren(t *testing.T) {
	var schluessel string
	var texte bool
	m := NeuerManager(&memSpeicher{m: map[string][]byte{}}, Hooks{Korrektur: func(_ string, s modell.Song, _ int, tx bool) {
		schluessel, texte = s.Schluessel(), tx
	}})
	songs := testSongs(20)
	for i := range songs {
		songs[i].URI = ""
	}
	code, _ := m.Erstellen("h", Einstellungen{}, songs, false)
	pid, _, _ := m.Beitreten(code, "Anna", "")
	host := &Client{Rolle: "host"}
	m.Bearbeiten(code, host, Nachricht{A: "start"})
	r := m.hole(code).r
	s := r.Songs[r.Runde.Song]
	alt := s.Schluessel()
	k := Nachricht{A: "korrektur", Jahr: s.Y, Titel: "Bohemian Rhapsody", Interpret: ""}
	if m.Bearbeiten(code, host, k) == nil {
		t.Fatal("Korrektur vor dem Auflösen")
	}
	m.Bearbeiten(code, &Client{Rolle: "spieler", SpielerID: pid}, Nachricht{A: "tipp", Jahr: s.Y, Titel: "bohemian rhapsody"})
	p := r.SpielerMitID(pid)
	vorher := p.Punkte
	if m.Bearbeiten(code, &Client{Rolle: "spieler", SpielerID: pid}, k) == nil {
		t.Fatal("Spieler darf nicht korrigieren")
	}
	if err := m.Bearbeiten(code, host, k); err != nil {
		t.Fatal(err)
	}
	if p.Punkte != vorher+TitelPunkte {
		t.Errorf("Punkte %d statt %d", p.Punkte, vorher+TitelPunkte)
	}
	if neu := r.Songs[r.Runde.Song]; neu.T != "Bohemian Rhapsody" || neu.A != s.A || neu.Schluessel() != alt || schluessel != alt || !texte {
		t.Errorf("Song %+v, Schlüssel %q statt %q", neu, schluessel, alt)
	}
	k.Jahr = modell.IntP(1975)
	m.Bearbeiten(code, host, k)
	if schluessel != alt || texte {
		t.Error("zweite Korrektur nur am Jahr")
	}
}
