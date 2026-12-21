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
