// iTunes als Ausweichquelle, wenn MusicBrainz überlastet ist. Kein Schlüssel nötig,
// aber Apple erlaubt nur etwa 20 Anfragen pro Minute.
package musik

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"zeitstrahl/internal/modell"
)

const itunesAbstand = 3100 * time.Millisecond

type ITunesTreffer struct {
	ArtistName  string `json:"artistName"`
	TrackName   string `json:"trackName"`
	ReleaseDate string `json:"releaseDate"`
}

// ITunesJahr: frühestes Jahr unter den Treffern mit gleichem Titel und passendem Künstler.
// Gleicher Titel nach dem Bereinigen, damit Remaster und Radio Edits mitzählen, andere Songs aber nicht.
func ITunesJahr(treffer []ITunesTreffer, s modell.Song) *int {
	titel := Normal(BereinigeTitel(s.T))
	k := Normal(ErsterKuenstler(s.A))
	var m *int
	for _, t := range treffer {
		if titel == "" || Normal(BereinigeTitel(t.TrackName)) != titel {
			continue
		}
		n := Normal(t.ArtistName)
		if k != "" && (n == "" || !(strings.Contains(n, k) || strings.Contains(k, n))) {
			continue
		}
		if y := JahrAus(t.ReleaseDate); y != nil && (m == nil || *y < *m) {
			m = y
		}
	}
	return m
}

func (d *Dienst) itunesHolen(s modell.Song) (*int, error) {
	d.itMu.Lock()
	if w := time.Until(d.itLetzte.Add(itunesAbstand)); w > 0 {
		time.Sleep(w)
	}
	d.itLetzte = time.Now()
	d.itMu.Unlock()
	// Deutscher Store: hat die internationalen Songs und die deutschen
	q := url.Values{"term": {ErsterKuenstler(s.A) + " " + BereinigeTitel(s.T)}, "entity": {"song"}, "limit": {"50"}, "country": {"DE"}}
	req, _ := http.NewRequest("GET", "https://itunes.apple.com/search?"+q.Encode(), nil)
	req.Header.Set("User-Agent", d.UserAgent)
	res, err := d.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("iTunes %d", res.StatusCode)
	}
	var r struct {
		Results []ITunesTreffer `json:"results"`
	}
	if err := json.NewDecoder(res.Body).Decode(&r); err != nil {
		return nil, errors.New("iTunes: Antwort nicht lesbar")
	}
	return ITunesJahr(r.Results, s), nil
}

// ITunesJahrFuer mit Cache. Eigener Schlüsselraum, damit ein iTunes-Jahr nie als MusicBrainz-Jahr erscheint.
func (d *Dienst) ITunesJahrFuer(s modell.Song) (*int, error) {
	key := "itunes:" + cacheSchluessel(s)
	if y, ok := d.Store.MBCache(key); ok {
		return y, nil
	}
	y, err := d.itunesHolen(s)
	if err != nil {
		return nil, err
	}
	d.Store.MBCacheSetzen(key, y)
	return y, nil
}
