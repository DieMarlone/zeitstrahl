package musik

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"testing"
	"time"

	"zeitstrahl/internal/modell"
	"zeitstrahl/internal/spotify"
	"zeitstrahl/internal/store"
)

type antworten func(*http.Request) (int, string)

func (f antworten) RoundTrip(r *http.Request) (*http.Response, error) {
	st, b := f(r)
	return &http.Response{StatusCode: st, Header: http.Header{}, Body: io.NopCloser(bytes.NewBufferString(b)), Request: r}, nil
}

func TestCover(t *testing.T) {
	st, err := store.Oeffnen(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Schliessen()
	st.HostSpeichern(store.Host{ID: "sp:x"})
	st.TokenSpeichern("sp:x", spotify.Token{Access: "a", Refresh: "r", Ablauf: time.Now().Add(time.Hour)})
	bildHost, geladen := "i.scdn.co", ""
	anfragen := 0
	c := &http.Client{Transport: antworten(func(r *http.Request) (int, string) {
		anfragen++
		if r.URL.Host == "api.spotify.com" {
			return 200, `{"album":{"images":[{"url":"https://` + bildHost + `/640","width":640},{"url":"https://` + bildHost + `/300","width":300},{"url":"https://` + bildHost + `/64","width":64}]}}`
		}
		geladen = r.URL.String()
		return 200, "\xff\xd8\xff\xe0bild"
	})}
	sp := spotify.Neu(func() string { return "x" }, st)
	sp.HTTP = c
	d := &Dienst{Store: st, Spotify: sp, http: c}

	for range 2 {
		b, err := d.Cover(context.Background(), "sp:x", modell.Song{URI: "spotify:track:abcdefghij1"})
		if err != nil || b.Typ != "image/jpeg" {
			t.Fatalf("%v %v", b, err)
		}
	}
	if geladen != "https://i.scdn.co/300" || anfragen != 2 {
		t.Errorf("geladen %s, %d Anfragen", geladen, anfragen)
	}
	bildHost, geladen = "boese.example", ""
	if _, err := d.Cover(context.Background(), "sp:x", modell.Song{URI: "spotify:track:abcdefghij2"}); err == nil || geladen != "" {
		t.Error("fremde Adresse geladen")
	}
	if _, err := d.Cover(context.Background(), "sp:x", modell.Song{URI: "spotify:track:../me"}); err == nil {
		t.Error("kaputte URI angenommen")
	}
}
