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
	d := &Dienst{Store: st, fortschr: map[deckRef]*Fortschritt{}}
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
	d.deckAbarbeiten(deckRef{"h", "d"})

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
