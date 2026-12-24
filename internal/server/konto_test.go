package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"zeitstrahl/internal/config"
	"zeitstrahl/internal/modell"
	"zeitstrahl/internal/musik"
	"zeitstrahl/internal/raum"
	"zeitstrahl/internal/spotify"
	"zeitstrahl/internal/store"
)

type geraet struct {
	t      *testing.T
	h      http.Handler
	ip     string
	cookie *http.Cookie
}

func (g *geraet) ruf(methode, pfad, body string, ziel any) int {
	g.t.Helper()
	r := httptest.NewRequest(methode, pfad, strings.NewReader(body))
	r.RemoteAddr = g.ip + ":5000"
	r.Host = "192.168.1.20:8080"
	if g.cookie != nil {
		r.AddCookie(g.cookie)
	}
	w := httptest.NewRecorder()
	g.h.ServeHTTP(w, r)
	for _, c := range w.Result().Cookies() {
		g.cookie = c
	}
	if ziel != nil {
		if err := json.Unmarshal(w.Body.Bytes(), ziel); err != nil {
			g.t.Fatalf("%s: %v (%s)", pfad, err, w.Body)
		}
	}
	return w.Code
}

type ichAntwort struct {
	Spotify *struct{ Verbunden, Abmelden bool }
}

func aufbau(t *testing.T, modus string) (pc, handy, gast *geraet) {
	t.Helper()
	st, err := store.Oeffnen(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Schliessen() })
	j := 1980
	songs := []modell.Song{}
	for _, n := range strings.Split("abcdefghijklmnopqrstuvwxyz", "") {
		songs = append(songs, modell.Song{T: n, A: n, Y: &j})
	}
	st.HostSpeichern(store.Host{ID: "sp:test", Name: "Test", Produkt: "premium"})
	st.TokenSpeichern("sp:test", spotify.Token{Access: "a", Refresh: "r", Ablauf: time.Now().Add(time.Hour)})
	st.DeckSpeichern(&modell.Deck{Host: "sp:test", ID: "d1", Name: "Deck", Songs: songs})
	id, _ := st.SitzungNeu("sp:test")

	sp := spotify.Neu(func() string { return "x" }, st)
	md := musik.NeuerDienst(st, sp, nil, "test")
	rm := raum.NeuerManager(st, raum.Hooks{URIFuer: func(context.Context, string, modell.Song) (string, error) { return "", nil }})
	h := Neu(&config.Config{Modus: modus, Passwort: "geheim"}, st, sp, md, rm, fstest.MapFS{}, "test").Handler()
	return &geraet{t: t, h: h, ip: "127.0.0.1", cookie: &http.Cookie{Name: sitzungsCookie, Value: id}},
		&geraet{t: t, h: h, ip: "192.168.1.30"}, &geraet{t: t, h: h, ip: "192.168.1.31"}
}

func TestAnmeldungGiltFuerAlleGeraete(t *testing.T) {
	pc, handy, gast := aufbau(t, "portable")

	var ich ichAntwort
	handy.ruf("GET", "/api/ich", "", &ich)
	if ich.Spotify == nil || !ich.Spotify.Verbunden || ich.Spotify.Abmelden {
		t.Fatalf("Handy: %+v", ich.Spotify)
	}
	var decks []deckInfo
	if handy.ruf("GET", "/api/decks", "", &decks); len(decks) != 1 {
		t.Fatalf("Decks am Handy: %v", decks)
	}
	if c := handy.ruf("GET", "/api/spotify/token", "", nil); c != 200 {
		t.Fatalf("Token am Handy: %d", c)
	}

	var neu struct{ Code string }
	if c := handy.ruf("POST", "/api/raum", `{"decks":["d1"],"einst":{"modus":"raten"}}`, &neu); c != 200 {
		t.Fatalf("Raum: %d", c)
	}
	gast.ruf("GET", "/api/ich", "", nil)
	for _, f := range []struct {
		name string
		g    *geraet
		host bool
	}{{"Handy", handy, true}, {"Gast", gast, false}, {"PC", pc, false}} {
		var info struct{ Host bool }
		if f.g.ruf("GET", "/api/raum/"+neu.Code, "", &info); info.Host != f.host {
			t.Errorf("%s: host=%v, erwartet %v", f.name, info.Host, f.host)
		}
	}
	if c := gast.ruf("GET", "/ws/"+neu.Code, "", nil); c != 403 {
		t.Errorf("Gast kommt in die Host-Ansicht: %d", c)
	}
}

func TestAbmelden(t *testing.T) {
	pc, handy, _ := aufbau(t, "portable")
	handy.ruf("GET", "/api/ich", "", nil)
	handy.ruf("POST", "/api/abmelden", "", nil)
	handy.cookie = nil
	var ich ichAntwort
	if handy.ruf("GET", "/api/ich", "", &ich); ich.Spotify == nil {
		t.Fatal("Handy darf das gemeinsame Konto nicht abmelden")
	}
	pc.ruf("POST", "/api/abmelden", "", nil)
	pc.cookie = nil
	for _, g := range []*geraet{pc, handy} {
		var nach ichAntwort
		if g.ruf("GET", "/api/ich", "", &nach); nach.Spotify != nil {
			t.Errorf("%s ist noch angemeldet", g.ip)
		}
	}
}

func TestServerModusTeiltNicht(t *testing.T) {
	_, handy, _ := aufbau(t, "server")
	var ich ichAntwort
	handy.ruf("GET", "/api/ich", "", &ich)
	handy.ruf("POST", "/api/login", `{"passwort":"geheim"}`, nil)
	var nach ichAntwort
	if handy.ruf("GET", "/api/ich", "", &nach); ich.Spotify != nil || nach.Spotify != nil {
		t.Error("Konto darf im server-Modus nicht geteilt werden")
	}
}
