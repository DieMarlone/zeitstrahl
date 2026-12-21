package musik

import (
	"encoding/json"
	"testing"

	"zeitstrahl/internal/modell"
)

func TestBereinigeTitel(t *testing.T) {
	faelle := map[string]string{
		"Bohemian Rhapsody - Remastered 2011":       "Bohemian Rhapsody",
		"Africa (Radio Edit)":                       "Africa",
		"Wonderwall - Remastered":                   "Wonderwall",
		"Uptown Funk (feat. Bruno Mars)":            "Uptown Funk",
		"Major Tom (völlig losgelöst)":              "Major Tom (völlig losgelöst)",
		"Smells Like Teen Spirit - Live at Reading": "Smells Like Teen Spirit",
		"Die da!?!": "Die da!?!",
	}
	for ein, soll := range faelle {
		if ist := BereinigeTitel(ein); ist != soll {
			t.Errorf("%q → %q, erwartet %q", ein, ist, soll)
		}
	}
}

func TestErsterKuenstler(t *testing.T) {
	for ein, soll := range map[string]string{"Mark Ronson, Bruno Mars": "Mark Ronson", "Lady Gaga & Bruno Mars": "Lady Gaga", "Simon & Garfunkel": "Simon"} {
		if ist := ErsterKuenstler(ein); ist != soll {
			t.Errorf("%q → %q", ein, ist)
		}
	}
}

func j(p *int) int {
	if p == nil {
		return -1
	}
	return *p
}

func TestJahrAus(t *testing.T) {
	if j(JahrAus("1975-10-31")) != 1975 || j(JahrAus("1975")) != 1975 || JahrAus("") != nil {
		t.Fail()
	}
}

func TestEntscheide(t *testing.T) {
	p := func(n int) *int { return &n }
	faelle := []struct {
		s, m   *int
		y      int
		status string
	}{
		{p(2011), p(1975), 1975, "unsicher"},
		{p(1976), p(1975), 1975, "ok"},
		{p(1975), p(1975), 1975, "ok"},
		{p(1999), nil, 1999, "unbekannt"},
	}
	for _, f := range faelle {
		y, st := Entscheide(f.s, f.m)
		if j(y) != f.y || st != f.status {
			t.Errorf("%v/%v → %d %s", j(f.s), j(f.m), j(y), st)
		}
	}
}

func recs(t *testing.T, s string) []Recording {
	var r []Recording
	if err := json.Unmarshal([]byte(s), &r); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestFruehestesJahr(t *testing.T) {
	r := recs(t, `[{"first-release-date":"2011-09-05"},{"first-release-date":"1975-10-31","releases":[{"date":"1976"}]},{"releases":[{"date":""}]}]`)
	if j(FruehestesJahr(r)) != 1975 || FruehestesJahr(nil) != nil {
		t.Fail()
	}
}

func TestPassendeTreffer(t *testing.T) {
	r := recs(t, `[{"score":100,"first-release-date":"1984","artist-credit":[{"name":"a-ha"}]},
		{"score":100,"first-release-date":"1980","artist-credit":[{"name":"Cover Band"}]},
		{"score":60,"first-release-date":"1970","artist-credit":[{"name":"a‐ha"}]}]`)
	tr := PassendeTreffer(r, "a-ha")
	if len(tr) != 1 || j(FruehestesJahr(tr)) != 1984 {
		t.Fatalf("%d Treffer", len(tr))
	}
}

func TestKlassikerParsen(t *testing.T) {
	src := []byte("export const KLASSIKER = [\n  {\"a\": \"Queen\", \"t\": \"Bohemian Rhapsody\", \"y\": 1975, \"l\": \"en\"},\n  {\"a\": \"Nena\", \"t\": \"99 Luftballons\", \"y\": 1983, \"l\": \"de\"}\n];")
	k, err := KlassikerParsen(src)
	if err != nil || len(k) != 2 || *k[1].Y != 1983 || k[1].L != "de" {
		t.Fatal(err, k)
	}
}

func TestITunesJahr(t *testing.T) {
	treffer := []ITunesTreffer{
		{ArtistName: "Queen", TrackName: "Bohemian Rhapsody (Remastered 2011)", ReleaseDate: "1975-10-31T08:00:00Z"},
		{ArtistName: "Queen", TrackName: "Bohemian Rhapsody (Live Aid)", ReleaseDate: "2018-10-19T07:00:00Z"},
		{ArtistName: "Panic! At the Disco", TrackName: "Bohemian Rhapsody", ReleaseDate: "2004-01-01T08:00:00Z"},
		{ArtistName: "Queen", TrackName: "Bohemian Rhapsody Karaoke Medley", ReleaseDate: "1970-01-01T08:00:00Z"},
		{ArtistName: "Queen", TrackName: "Killer Queen", ReleaseDate: "1974-10-11T07:00:00Z"},
	}
	y := ITunesJahr(treffer, modell.Song{T: "Bohemian Rhapsody - Remastered 2011", A: "Queen"})
	if y == nil || *y != 1975 {
		t.Fatalf("Jahr %v, erwartet 1975 (Cover, anderer Titel und Medley zählen nicht)", y)
	}
	if y := ITunesJahr(treffer, modell.Song{T: "Somebody to Love", A: "Queen"}); y != nil {
		t.Fatalf("ohne passenden Titel kein Jahr, war %d", *y)
	}
}
