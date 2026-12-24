package musik

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"zeitstrahl/internal/modell"
)

// Cover laufen über den Server: Der Browser darf nichts von fremden Adressen laden,
// und Mitspieler haben keinen Spotify-Zugang.

type Bild struct {
	Typ   string
	Daten []byte
}

const (
	maxCover     = 2 << 20
	maxCoverMerk = 100
)

var ErrKeinCover = errors.New("kein Cover")

var trackID = regexp.MustCompile(`^spotify:track:([A-Za-z0-9]{10,40})$`)

func coverHost(u string) bool {
	p, err := url.Parse(u)
	return err == nil && p.Scheme == "https" && (strings.HasSuffix(p.Hostname(), ".scdn.co") || strings.HasSuffix(p.Hostname(), ".spotifycdn.com"))
}

// Cover holt das Albumbild. Beim Auflösen fragen alle Handys gleichzeitig, darum wird es gemerkt
// und nur einmal geladen.
func (d *Dienst) Cover(ctx context.Context, host string, s modell.Song) (*Bild, error) {
	uri, err := d.URIFuer(ctx, host, s)
	if err != nil {
		return nil, err
	}
	m := trackID.FindStringSubmatch(uri)
	if m == nil {
		return nil, ErrKeinCover
	}
	d.covMu.Lock()
	defer d.covMu.Unlock()
	if b := d.cover[uri]; b != nil {
		return b, nil
	}
	var t struct {
		Album struct {
			Images []struct {
				URL   string `json:"url"`
				Width int    `json:"width"`
			} `json:"images"`
		} `json:"album"`
	}
	if err := d.Spotify.API(ctx, host, "GET", "/tracks/"+m[1], nil, nil, &t); err != nil {
		return nil, err
	}
	// Größtes zuerst; das kleinste mit mindestens 300 px reicht
	adresse := ""
	for _, b := range t.Album.Images {
		if adresse == "" || b.Width >= 300 {
			adresse = b.URL
		}
	}
	if !coverHost(adresse) {
		return nil, ErrKeinCover
	}
	b, err := d.bildLaden(ctx, adresse)
	if err != nil {
		return nil, err
	}
	if d.cover == nil || len(d.cover) >= maxCoverMerk {
		d.cover = map[string]*Bild{}
	}
	d.cover[uri] = b
	return b, nil
}

func (d *Dienst) bildLaden(ctx context.Context, adresse string) (*Bild, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", adresse, nil)
	if err != nil {
		return nil, err
	}
	res, err := d.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, maxCover+1))
	if err != nil {
		return nil, err
	}
	typ := http.DetectContentType(b)
	if res.StatusCode != 200 || len(b) > maxCover || !strings.HasPrefix(typ, "image/") {
		return nil, ErrKeinCover
	}
	return &Bild{Typ: typ, Daten: b}, nil
}
