package musik

import (
	"testing"

	"zeitstrahl/internal/modell"
	"zeitstrahl/internal/store"
)

func TestAuswahlUndSpielSongs(t *testing.T) {
	st, err := store.Oeffnen(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Schliessen()
	d := &Dienst{Store: st}
	y := modell.IntP(1990)
	st.DeckSpeichern(&modell.Deck{ID: "p1", Host: "sp:x", Name: "Test", Songs: []modell.Song{
		{URI: "spotify:track:a", T: "A", A: "X", Y: y, Status: "ok"},
		{URI: "spotify:track:b", T: "B", A: "X", Y: y, Status: "ok"},
		{URI: "spotify:track:c", T: "C", A: "X", Y: y, Status: "ok"},
	}})
	zaehlen := func() int { return len(d.SpielSongs("sp:x", map[string]bool{}, []string{"p1"})) }
	if zaehlen() != 3 {
		t.Fatal("alle drei")
	}
	d.Auswahl("sp:x", "p1", "spotify:track:b", false)
	if zaehlen() != 2 {
		t.Fatal("b abgewählt")
	}
	d.Auswahl("sp:x", "p1", "", false)
	if zaehlen() != 0 {
		t.Fatal("alle abgewählt")
	}
	d.Auswahl("sp:x", "p1", "", true)
	if zaehlen() != 3 {
		t.Fatal("alle wieder an")
	}
	if d.Auswahl("sp:x", "gibtsnicht", "", true) == nil {
		t.Fatal("unbekanntes Deck")
	}
}

func TestSpielSongsOhneDoppelteFassungen(t *testing.T) {
	st, err := store.Oeffnen(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Schliessen()
	d := &Dienst{Store: st, Klassiker: []modell.Song{{T: "Bohemian Rhapsody", A: "Queen", Y: modell.IntP(1975), L: "en"}}}
	st.DeckSpeichern(&modell.Deck{ID: "p1", Host: "sp:x", Songs: []modell.Song{
		{URI: "spotify:track:1", T: "Bohemian Rhapsody - Remastered 2011", A: "Queen", Y: modell.IntP(2011)},
		{URI: "spotify:track:2", T: "Hello", A: "Adele", Y: modell.IntP(2016)},
		{URI: "spotify:track:3", T: "Hello", A: "Lionel Richie", Y: modell.IntP(1984)},
		{URI: "spotify:track:4", T: "夜に駆ける", A: "YOASOBI", Y: modell.IntP(2019)},
		{URI: "spotify:track:5", T: "群青", A: "YOASOBI", Y: modell.IntP(2020)},
	}})
	st.DeckSpeichern(&modell.Deck{ID: "p2", Host: "sp:x", Songs: []modell.Song{
		{URI: "spotify:track:6", T: "Hello (Radio Edit)", A: "Adele", Y: modell.IntP(2015)},
		{URI: "spotify:track:7", T: "HELLO", A: "Lionel Richie, Gast", Y: modell.IntP(1980)},
	}})
	st.KorrekturSetzen("spotify:track:3", modell.IntP(1983), false)

	jahre := map[string]int{}
	songs := d.SpielSongs("sp:x", map[string]bool{"en": true}, []string{"p1", "p2"})
	for _, s := range songs {
		jahre[s.A+"|"+s.T] = *s.Y
	}
	soll := map[string]int{"Queen|Bohemian Rhapsody": 1975, "Adele|Hello": 2015, "Lionel Richie|Hello": 1983,
		"YOASOBI|夜に駆ける": 2019, "YOASOBI|群青": 2020}
	if len(songs) != len(soll) {
		t.Errorf("%d Songs statt %d: %v", len(songs), len(soll), jahre)
	}
	for k, y := range soll {
		if jahre[k] != y {
			t.Errorf("%s: %d statt %d", k, jahre[k], y)
		}
	}
}
