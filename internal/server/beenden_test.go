package server

import (
	"testing"

	"zeitstrahl/internal/raum"
)

// spielStarten eröffnet am Handy einen Raum mit laufendem Spiel und offenem Spielbrett
func spielStarten(t *testing.T, handy *geraet) (code string, brettZu func()) {
	t.Helper()
	var neu struct{ Code string }
	if c := handy.ruf("POST", "/api/raum", `{"decks":["d1"],"einst":{"modus":"alle"}}`, &neu); c != 200 {
		t.Fatalf("Raum: %d", c)
	}
	for _, n := range []string{"Anna", "Ben"} {
		if _, _, err := handy.rm.Beitreten(neu.Code, n, ""); err != nil {
			t.Fatal(err)
		}
	}
	brett := &raum.Client{Rolle: "host", Senden: make(chan []byte, 64)}
	zu, _ := handy.rm.Verbinden(neu.Code, brett)
	// Ein Mitspieler hat die Seite die ganze Zeit offen
	handy.rm.Verbinden(neu.Code, &raum.Client{Rolle: "spieler", Senden: make(chan []byte, 64)})
	if err := handy.rm.Bearbeiten(neu.Code, brett, raum.Nachricht{A: "start"}); err != nil {
		t.Fatal(err)
	}
	return neu.Code, zu
}

func beendbar(g *geraet) bool {
	var ich struct{ Laufend *struct{ Beendbar bool } }
	g.ruf("GET", "/api/ich", "", &ich)
	return ich.Laufend != nil && ich.Laufend.Beendbar
}

func TestSpielVonAussenBeenden(t *testing.T) {
	pc, handy, gast := aufbau(t, "portable")
	code, brettZu := spielStarten(t, handy)
	pfad := "/api/raum/" + code + "/beenden"

	if !beendbar(pc) || !beendbar(handy) || beendbar(gast) {
		t.Fatal("bei offenem Spielbrett dürfen nur Server-Rechner und eröffnendes Gerät beenden")
	}
	gast.kopf = "beenden"
	if c := gast.ruf("POST", pfad, "", nil); c != 403 {
		t.Fatalf("Gast bricht laufendes Spiel ab: %d", c)
	}
	brettZu()
	if !beendbar(gast) {
		t.Fatal("ohne Spielbrett muss jeder beenden können")
	}
	gast.kopf = ""
	if c := gast.ruf("POST", pfad, "", nil); c != 403 {
		t.Fatalf("ohne eigenen Header: %d", c)
	}
	gast.kopf = "beenden"
	if c := gast.ruf("POST", pfad, "", nil); c != 200 {
		t.Fatalf("Beenden: %d", c)
	}
	if _, _, ok := gast.rm.Laufend(); ok {
		t.Fatal("Spiel blockiert noch")
	}
	if c := gast.ruf("POST", "/api/raum", `{"decks":["d1"],"einst":{"modus":"alle"}}`, nil); c != 200 {
		t.Fatalf("neues Spiel: %d", c)
	}
}

func TestServerRechnerBeendetImmer(t *testing.T) {
	pc, handy, _ := aufbau(t, "portable")
	code, _ := spielStarten(t, handy)
	pc.kopf = "beenden"
	if c := pc.ruf("POST", "/api/raum/"+code+"/beenden", "", nil); c != 200 {
		t.Fatalf("Beenden: %d", c)
	}
	if _, _, ok := pc.rm.Laufend(); ok {
		t.Fatal("Spiel blockiert noch")
	}
}

func TestBeendenServerModusBrauchtAnmeldung(t *testing.T) {
	pc, handy, gast := aufbau(t, "server")
	handy.cookie = pc.cookie
	code, brettZu := spielStarten(t, handy)
	brettZu()
	gast.kopf = "beenden"
	if c := gast.ruf("POST", "/api/raum/"+code+"/beenden", "", nil); c != 403 {
		t.Fatalf("ohne Passwort: %d", c)
	}
}
