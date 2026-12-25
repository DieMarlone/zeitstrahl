package musik

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"zeitstrahl/internal/modell"
	"zeitstrahl/internal/store"
)

func TestPruefenBeiUeberlastetemMusicBrainz(t *testing.T) {
	a, b, c, e := mbAbstand, itunesAbstand, mbPausen, mbRunden
	mbAbstand, itunesAbstand, mbPausen, mbRunden = 0, 0, []time.Duration{0}, []time.Duration{0}
	defer func() { mbAbstand, itunesAbstand, mbPausen, mbRunden = a, b, c, e }()

	st, err := store.Oeffnen(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Schliessen()
	mb := 0
	d := &Dienst{Store: st, laeufe: map[deckRef]*lauf{}}
	d.http = &http.Client{Transport: antworten(func(r *http.Request) (int, string) {
		if r.URL.Host == "musicbrainz.org" {
			mb++
			return 503, ""
		}
		if r.URL.Query().Get("term") == "Band Lied 0" {
			return 200, `{"results":[]}`
		}
		var n int
		fmt.Sscanf(r.URL.Query().Get("term"), "Band Lied %d", &n)
		return 200, fmt.Sprintf(`{"results":[{"trackName":"Lied %d","artistName":"Band","releaseDate":"1985-01-01T00:00:00Z"}]}`, n)
	})}
	var songs []modell.Song
	for i := range 20 {
		songs = append(songs, modell.Song{URI: fmt.Sprint("spotify:track:", i), T: fmt.Sprint("Lied ", i), A: "Band", SY: modell.IntP(2000), Y: modell.IntP(2000)})
	}
	st.DeckSpeichern(&modell.Deck{Host: "h", ID: "d", Songs: songs})
	d.Pruefen("h", "d")
	fertigWarten(t, d, "d")

	dk, _ := st.Deck("h", "d")
	for i, s := range dk.Songs {
		if i == 0 && s.Status != "" {
			t.Error("Song ohne Treffer muss offen bleiben")
		}
		if i > 0 && (s.PQ != "itunes" || *s.Y != 1985) {
			t.Errorf("Song %d: %+v", i, s)
		}
	}
	if mb > 2 {
		t.Errorf("%d Anfragen an das überlastete MusicBrainz, erwartet 2", mb)
	}
	if f := d.Fortschritt("h", "d"); f.Laeuft || f.Fertig != 19 || f.Fehler == "" {
		t.Errorf("Fortschritt %+v", f)
	}
}

func fertigWarten(t *testing.T, d *Dienst, id string) {
	t.Helper()
	for ende := time.Now().Add(5 * time.Second); time.Now().Before(ende); time.Sleep(5 * time.Millisecond) {
		if f := d.Fortschritt("h", id); f != nil && !f.Laeuft {
			return
		}
	}
	t.Fatalf("Prüfung von %s hängt: %+v", id, d.Fortschritt("h", id))
}

func pruefDienst(t *testing.T, antwort func(*http.Request) (int, string)) *Dienst {
	a, b, c, e := mbAbstand, itunesAbstand, mbPausen, mbRunden
	mbAbstand, itunesAbstand, mbPausen, mbRunden = 0, 0, nil, []time.Duration{time.Hour}
	st, err := store.Oeffnen(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		st.Schliessen()
		mbAbstand, itunesAbstand, mbPausen, mbRunden = a, b, c, e
	})
	return &Dienst{Store: st, laeufe: map[deckRef]*lauf{}, http: &http.Client{Transport: antworten(antwort)}}
}

func testDeck(id string, titel ...string) *modell.Deck {
	d := &modell.Deck{Host: "h", ID: id, Name: id}
	for _, x := range titel {
		d.Songs = append(d.Songs, modell.Song{URI: "spotify:track:" + x, T: x, A: "Band", SY: modell.IntP(2000), Y: modell.IntP(2000)})
	}
	return d
}

// Ein Deck wartet eine Stunde auf MusicBrainz, das andere muss trotzdem fertig werden
func TestWartendesDeckHaeltAnderesNichtAuf(t *testing.T) {
	d := pruefDienst(t, func(r *http.Request) (int, string) {
		if r.URL.Host == "musicbrainz.org" {
			return 503, ""
		}
		if r.URL.Query().Get("term") == "Band Fehlt" {
			return 200, `{"results":[]}`
		}
		return 200, `{"results":[{"trackName":"Da","artistName":"Band","releaseDate":"1985-01-01T00:00:00Z"}]}`
	})
	d.Store.DeckSpeichern(testDeck("eins", "Fehlt"))
	d.Store.DeckSpeichern(testDeck("zwei", "Da"))
	d.Pruefen("h", "eins")
	for d.Fortschritt("h", "eins").WarteSek == 0 {
		time.Sleep(time.Millisecond)
	}
	d.Pruefen("h", "zwei")
	fertigWarten(t, d, "zwei")

	// Löschen beendet die wartende Prüfung sofort und das Deck bleibt weg
	d.DeckLoeschen("h", "eins")
	fertigWarten(t, d, "eins")
	if _, ok := d.Store.Deck("h", "eins"); ok {
		t.Error("gelöschtes Deck ist wieder da")
	}
}

// Änderungen und neue Songs während der Prüfung dürfen nicht verloren gehen
func TestAendernWaehrendPruefung(t *testing.T) {
	var d *Dienst
	einmal := false
	d = pruefDienst(t, func(r *http.Request) (int, string) {
		if !einmal {
			einmal = true
			d.Auswahl("h", "x", "spotify:track:A", false)
			d.SongAendern("h", "spotify:track:B", modell.IntP(1977), false)
			neu, _ := d.Store.Deck("h", "x")
			neu.Songs = append(neu.Songs, testDeck("", "C").Songs...)
			d.Store.DeckSpeichern(neu)
			d.Pruefen("h", "x")
		}
		return 200, `{"recordings":[]}`
	})
	d.Store.DeckSpeichern(testDeck("x", "A", "B"))
	d.Pruefen("h", "x")
	fertigWarten(t, d, "x")
	dk, _ := d.Store.Deck("h", "x")
	if len(dk.Songs) != 3 || !dk.Songs[0].Aus || *dk.Songs[1].Y != 1977 || dk.Songs[1].Status != "manuell" {
		t.Fatalf("Änderung verloren: %+v", dk.Songs)
	}
	for _, s := range dk.Songs {
		if s.Status == "" {
			t.Errorf("%s nicht geprüft", s.T)
		}
	}
}
