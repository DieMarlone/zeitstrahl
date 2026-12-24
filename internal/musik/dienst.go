package musik

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"zeitstrahl/internal/modell"
	"zeitstrahl/internal/spotify"
	"zeitstrahl/internal/store"
)

type Dienst struct {
	Store     *store.Store
	Spotify   *spotify.Client
	Klassiker []modell.Song
	UserAgent string

	http     *http.Client
	mbLetzte time.Time
	mbMu     sync.Mutex
	mbAus    time.Time // nach einer Überlastung so lange gar nicht erst fragen
	queue    chan deckRef
	fMu      sync.Mutex
	fortschr map[deckRef]*Fortschritt
	mbPause  time.Time // bis dahin wartet die Prüfung auf MusicBrainz (für die Anzeige)
	itMu     sync.Mutex
	itLetzte time.Time
	covMu    sync.Mutex
	cover    map[string]*Bild
}

type deckRef struct{ host, id string }

type Fortschritt struct {
	Fertig int    `json:"fertig"`
	Gesamt int    `json:"gesamt"`
	Fehler string `json:"fehler,omitempty"`
	Laeuft bool   `json:"laeuft"`
	// Sekunden bis zum nächsten Versuch, wenn MusicBrainz gerade überlastet ist
	WarteSek int `json:"warteSek,omitempty"`
}

// ImportFehler hat einen Text, der so in der Oberfläche stehen darf
type ImportFehler struct{ Text string }

func (e *ImportFehler) Error() string { return e.Text }

func NeuerDienst(st *store.Store, sp *spotify.Client, klassiker []modell.Song, userAgent string) *Dienst {
	d := &Dienst{Store: st, Spotify: sp, Klassiker: klassiker, UserAgent: userAgent,
		http: &http.Client{Timeout: 20 * time.Second}, queue: make(chan deckRef, 256), fortschr: map[deckRef]*Fortschritt{}}
	go d.arbeiter()
	return d
}

var klassikerZeile = regexp.MustCompile(`\{[^{}]*\}`)

// KlassikerParsen liest js/songs.js, damit das Deck nur an einer Stelle gepflegt wird
func KlassikerParsen(src []byte) ([]modell.Song, error) {
	var out []modell.Song
	for _, m := range klassikerZeile.FindAll(src, -1) {
		var s modell.Song
		if err := json.Unmarshal(m, &s); err != nil {
			return nil, fmt.Errorf("songs.js: %w", err)
		}
		s.Status = "ok"
		out = append(out, s)
	}
	if len(out) == 0 {
		return nil, errors.New("songs.js: keine Songs gefunden")
	}
	return out, nil
}

// ---------- Playlist-Import ----------

var playlistLink = regexp.MustCompile(`playlist[/:]([A-Za-z0-9]{10,40})`)
var nurID = regexp.MustCompile(`^([A-Za-z0-9]{10,40})$`)

func PlaylistID(eingabe string) string {
	s := strings.TrimSpace(eingabe)
	if m := playlistLink.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	if m := nurID.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	return ""
}

const spotifyEigen = "Diese Playlist gehört Spotify und lässt sich nicht laden. Kopier sie in eine eigene Playlist."

type spTrack struct {
	URI     string `json:"uri"`
	Name    string `json:"name"`
	Type    string `json:"type"`
	IsLocal bool   `json:"is_local"`
	Artists []struct {
		Name string `json:"name"`
	} `json:"artists"`
	Album struct {
		ReleaseDate          string `json:"release_date"`
		ReleaseDatePrecision string `json:"release_date_precision"`
	} `json:"album"`
	ExternalIDs struct {
		ISRC string `json:"isrc"`
	} `json:"external_ids"`
}

// Seit Februar 2026 heißt der Endpunkt /items und der Track steckt unter „item“; ältere Antworten nutzen „track“.
type spZeile struct {
	IsLocal bool            `json:"is_local"`
	Item    json.RawMessage `json:"item"`
	Track   json.RawMessage `json:"track"`
}

func (z spZeile) track() *spTrack {
	for _, raw := range []json.RawMessage{z.Item, z.Track} {
		if len(raw) > 0 && raw[0] == '{' {
			var t spTrack
			if json.Unmarshal(raw, &t) == nil {
				return &t
			}
		}
	}
	return nil
}

func (d *Dienst) playlistZeilen(ctx context.Context, host, id string) ([]json.RawMessage, error) {
	z, err := d.Spotify.AlleSeiten(ctx, host, "/playlists/"+id+"/items", url.Values{"limit": {"50"}})
	if spotify.IstStatus(err, 404) {
		return d.Spotify.AlleSeiten(ctx, host, "/playlists/"+id+"/tracks", url.Values{"limit": {"50"}})
	}
	return z, err
}

func (d *Dienst) PlaylistImportieren(ctx context.Context, host, eingabe string) (*modell.Deck, int, error) {
	id := PlaylistID(eingabe)
	if id == "" {
		return nil, 0, &ImportFehler{"Das sieht nicht nach einem Playlist-Link aus."}
	}
	if strings.HasPrefix(id, "37i9") {
		return nil, 0, &ImportFehler{spotifyEigen}
	}
	var info struct {
		Name  string `json:"name"`
		Owner struct {
			ID string `json:"id"`
		} `json:"owner"`
	}
	err := d.Spotify.API(ctx, host, "GET", "/playlists/"+id, url.Values{"fields": {"name,owner(id,display_name)"}}, nil, &info)
	var zeilen []json.RawMessage
	if err == nil {
		zeilen, err = d.playlistZeilen(ctx, host, id)
	}
	if err != nil {
		if spotify.IstStatus(err, 403, 404) {
			if info.Owner.ID == "spotify" {
				return nil, 0, &ImportFehler{spotifyEigen}
			}
			return nil, 0, &ImportFehler{"Diese Playlist lässt sich nicht laden. Spotify gibt neuen Apps nur noch eigene Playlists und solche, an denen du mitarbeitest. Kopier sie in eine eigene Playlist."}
		}
		return nil, 0, err
	}
	if info.Owner.ID == "spotify" && len(zeilen) == 0 {
		return nil, 0, &ImportFehler{spotifyEigen}
	}

	alt, _ := d.Store.Deck(host, id)
	altSongs := map[string]modell.Song{}
	if alt != nil {
		for _, s := range alt.Songs {
			altSongs[s.URI] = s
		}
	}
	uebersprungen := 0
	gesehen := map[string]bool{}
	var songs []modell.Song
	for _, raw := range zeilen {
		var z spZeile
		json.Unmarshal(raw, &z)
		t := z.track()
		if t == nil || z.IsLocal || t.IsLocal || t.Type != "track" || !strings.HasPrefix(t.URI, "spotify:track:") {
			uebersprungen++
			continue
		}
		if gesehen[t.URI] {
			continue
		}
		gesehen[t.URI] = true
		var namen []string
		for _, a := range t.Artists {
			namen = append(namen, a.Name)
		}
		sy := JahrAus(t.Album.ReleaseDate)
		s := modell.Song{URI: t.URI, T: t.Name, A: strings.Join(namen, ", "), SY: sy, Y: sy,
			Genau: t.Album.ReleaseDatePrecision, ISRC: t.ExternalIDs.ISRC}
		// Beim erneuten Import bereits geprüfte Jahre übernehmen
		if a, ok := altSongs[s.URI]; ok {
			if a.Status != "" && a.Status != "manuell" {
				s.MBY, s.Y, s.Status = a.MBY, a.Y, a.Status
			}
			s.Aus = a.Aus
		}
		songs = append(songs, s)
	}
	if len(songs) == 0 {
		return nil, 0, &ImportFehler{"In dieser Playlist sind keine abspielbaren Songs."}
	}
	name := info.Name
	if name == "" {
		name = "Playlist"
	}
	deck := &modell.Deck{ID: id, Host: host, Name: name, Quelle: "spotify:playlist:" + id, Songs: songs, Importiert: time.Now().UnixMilli()}
	if err := d.Store.DeckSpeichern(deck); err != nil {
		return nil, 0, err
	}
	d.Pruefen(host, id)
	return deck, uebersprungen, nil
}

type Playlist struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Anzahl *int   `json:"anzahl"`
	Owner  string `json:"owner"`
}

func (d *Dienst) MeinePlaylists(ctx context.Context, host string) ([]Playlist, error) {
	roh, err := d.Spotify.AlleSeiten(ctx, host, "/me/playlists", url.Values{"limit": {"50"}})
	if err != nil {
		return nil, err
	}
	var out []Playlist
	for _, r := range roh {
		var p struct {
			ID    string `json:"id"`
			Name  string `json:"name"`
			Items *struct {
				Total int `json:"total"`
			} `json:"items"`
			Tracks *struct {
				Total int `json:"total"`
			} `json:"tracks"`
			Owner struct {
				DisplayName string `json:"display_name"`
			} `json:"owner"`
		}
		if json.Unmarshal(r, &p) != nil || p.ID == "" {
			continue
		}
		pl := Playlist{ID: p.ID, Name: p.Name, Owner: p.Owner.DisplayName}
		if p.Items != nil {
			pl.Anzahl = &p.Items.Total
		} else if p.Tracks != nil {
			pl.Anzahl = &p.Tracks.Total
		}
		out = append(out, pl)
	}
	return out, nil
}

// ---------- Korrekturen ----------

func (d *Dienst) KorrekturenAnwenden(songs []modell.Song) []modell.Song {
	k, texte := d.Store.Korrekturen(), d.Store.KorrekturTexte()
	out := make([]modell.Song, 0, len(songs))
	for _, s := range songs {
		kr, ok := k[s.Schluessel()]
		if ok && kr.Weg {
			continue
		}
		if ok && kr.Jahr != nil {
			s.Y, s.Status = kr.Jahr, "manuell"
		}
		if s.URI == "" {
			s.K = s.Schluessel()
		}
		if t, ok := texte[s.Schluessel()]; ok {
			if t.Titel != "" {
				s.T = t.Titel
			}
			if t.Interpret != "" {
				s.A = t.Interpret
			}
		}
		out = append(out, s)
	}
	return out
}

// SongAendern setzt das Jahr bzw. wirft den Song raus, dauerhaft und in allen Decks des Hosts
func (d *Dienst) SongAendern(host, schluessel string, jahr *int, weg bool) error {
	if err := d.Store.KorrekturSetzen(schluessel, jahr, weg); err != nil {
		return err
	}
	decks, err := d.Store.Decks(host)
	if err != nil {
		return err
	}
	for _, dk := range decks {
		geaendert := false
		neu := dk.Songs[:0]
		for _, s := range dk.Songs {
			if s.Schluessel() == schluessel {
				geaendert = true
				if weg {
					continue
				}
				if jahr != nil {
					s.Y, s.Status = jahr, "manuell"
				}
			}
			neu = append(neu, s)
		}
		if geaendert {
			dk.Songs = neu
			d.Store.DeckSpeichern(dk)
		}
	}
	return nil
}

// Auswahl: einzelne Songs eines Decks an- oder abwählen. Leerer Schlüssel = alle.
func (d *Dienst) Auswahl(host, id, schluessel string, an bool) error {
	dk, ok := d.Store.Deck(host, id)
	if !ok {
		return errors.New("Deck nicht gefunden")
	}
	for i := range dk.Songs {
		if schluessel == "" || dk.Songs[i].Schluessel() == schluessel {
			dk.Songs[i].Aus = !an
		}
	}
	return d.Store.DeckSpeichern(dk)
}

// SpielSongs: Klassiker (nach Sprache) + gewählte Decks, Korrekturen angewendet, ohne Doppelte und ohne Jahr
func (d *Dienst) SpielSongs(host string, sprachen map[string]bool, deckIDs []string) []modell.Song {
	var alle []modell.Song
	for _, s := range d.Klassiker {
		if sprachen[s.L] {
			alle = append(alle, s)
		}
	}
	if host != "" {
		for _, id := range deckIDs {
			if dk, ok := d.Store.Deck(host, id); ok {
				for _, s := range dk.Songs {
					if !s.Aus {
						alle = append(alle, s)
					}
				}
			}
		}
	}
	alle = d.KorrekturenAnwenden(alle)
	platz := map[string]int{}
	manuell := map[string]bool{}
	var out []modell.Song
	for _, s := range alle {
		if s.Y == nil {
			continue
		}
		k := liedSchluessel(s)
		i, doppelt := platz[k]
		if !doppelt {
			platz[k], manuell[k] = len(out), s.Status == "manuell"
			out = append(out, modell.Song{URI: s.URI, T: s.T, A: s.A, Y: s.Y, Datei: s.Datei, K: s.K})
			continue
		}
		// Von mehreren Fassungen zählt das früheste Jahr, ein von Hand korrigiertes geht vor
		switch hand := s.Status == "manuell"; {
		case hand && !manuell[k]:
			out[i].Y, manuell[k] = s.Y, true
		case hand == manuell[k] && *s.Y < *out[i].Y:
			out[i].Y = s.Y
		}
	}
	return out
}

// liedSchluessel ist für alle Fassungen eines Lieds gleich: Spotify führt Single, Album, Remaster
// und Sampler als eigene Tracks mit eigener URI.
func liedSchluessel(s modell.Song) string {
	t, a := Normal(BereinigeTitel(s.T)), Normal(ErsterKuenstler(s.A))
	if t == "" || a == "" {
		// z. B. japanische oder kyrillische Titel, davon bleibt in Normal nichts übrig
		return strings.ToLower(s.Schluessel())
	}
	return a + "|" + t
}

// URIFuer: Klassiker-Songs haben keine URI, die holen wir einmal über die Suche und merken sie uns
func (d *Dienst) URIFuer(ctx context.Context, host string, s modell.Song) (string, error) {
	if s.URI != "" {
		return s.URI, nil
	}
	key := s.A + "|" + s.T
	if u := d.Store.URICache(key); u != "" {
		return u, nil
	}
	var r struct {
		Tracks struct {
			Items []struct {
				URI string `json:"uri"`
			} `json:"items"`
		} `json:"tracks"`
	}
	for _, q := range []string{"track:" + s.T + " artist:" + s.A, s.A + " " + s.T} {
		if err := d.Spotify.API(ctx, host, "GET", "/search", url.Values{"q": {q}, "type": {"track"}, "limit": {"5"}}, nil, &r); err != nil {
			return "", err
		}
		if len(r.Tracks.Items) > 0 {
			u := r.Tracks.Items[0].URI
			d.Store.URICacheSetzen(key, u)
			return u, nil
		}
	}
	return "", &spotify.Fehler{Status: 404, Reason: "NOT_FOUND", Text: "Song nicht gefunden"}
}

// ---------- MusicBrainz-Warteschlange ----------

var mbAbstand = 1100 * time.Millisecond

// So lange gilt MusicBrainz nach einem Ausfall als weg, sonst wartet jeder einzelne Song darauf
const mbSperre = 25 * time.Second

const mbTimeout = 8 * time.Second

var errMBAus = errors.New("MusicBrainz überlastet")

// MusicBrainz antwortet bei Last oft mit 503, auch bei korrektem Abstand. Einmal kurz nachfassen,
// danach übernimmt iTunes, statt lange zu warten.
var mbPausen = []time.Duration{2 * time.Second}

func (d *Dienst) mbHolen(pfad string, ziel any) (bool, error) {
	for versuch := 0; versuch <= len(mbPausen); versuch++ {
		d.mbMu.Lock()
		if time.Now().Before(d.mbAus) {
			d.mbMu.Unlock()
			return false, errMBAus
		}
		if w := time.Until(d.mbLetzte.Add(mbAbstand)); w > 0 {
			time.Sleep(w)
		}
		d.mbLetzte = time.Now()
		d.mbMu.Unlock()
		sep := "?"
		if strings.Contains(pfad, "?") {
			sep = "&"
		}
		ctx, cancel := context.WithTimeout(context.Background(), mbTimeout)
		req, _ := http.NewRequestWithContext(ctx, "GET", "https://musicbrainz.org/ws/2"+pfad+sep+"fmt=json", nil)
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", d.UserAgent)
		res, err := d.http.Do(req)
		if err != nil {
			cancel()
			d.mbSperren()
			return false, err
		}
		func() {
			defer cancel()
			defer res.Body.Close()
			if res.StatusCode == 200 {
				err = json.NewDecoder(res.Body).Decode(ziel)
			}
		}()
		switch {
		case res.StatusCode == 404:
			return false, nil
		case res.StatusCode == 503:
			if versuch < len(mbPausen) {
				time.Sleep(mbPausen[versuch])
			}
			continue
		case res.StatusCode != 200:
			return false, fmt.Errorf("MusicBrainz %d", res.StatusCode)
		}
		return true, err
	}
	d.mbSperren()
	return false, errMBAus
}

func (d *Dienst) mbSperren() {
	d.mbMu.Lock()
	d.mbAus = time.Now().Add(mbSperre)
	d.mbMu.Unlock()
}

func cacheSchluessel(s modell.Song) string {
	if s.ISRC != "" {
		return s.ISRC
	}
	return s.Schluessel()
}

func (d *Dienst) MBJahr(s modell.Song) (*int, error) {
	key := cacheSchluessel(s)
	if y, ok := d.Store.MBCache(key); ok {
		return y, nil
	}
	var y *int
	if s.ISRC != "" {
		var r struct {
			Recordings []Recording `json:"recordings"`
		}
		if _, err := d.mbHolen("/isrc/"+url.PathEscape(s.ISRC)+"?inc=releases", &r); err != nil {
			return nil, err
		}
		y = FruehestesJahr(r.Recordings)
	}
	if y == nil {
		q := fmt.Sprintf(`recording:"%s" AND artist:"%s"`, Lucene(BereinigeTitel(s.T)), Lucene(ErsterKuenstler(s.A)))
		var r struct {
			Recordings []Recording `json:"recordings"`
		}
		if _, err := d.mbHolen("/recording?limit=25&query="+url.QueryEscape(q), &r); err != nil {
			return nil, err
		}
		y = FruehestesJahr(PassendeTreffer(r.Recordings, s.A))
	}
	d.Store.MBCacheSetzen(key, y)
	return y, nil
}

func (d *Dienst) Pruefen(host, id string) {
	ref := deckRef{host, id}
	d.fMu.Lock()
	if f := d.fortschr[ref]; f != nil && f.Laeuft {
		d.fMu.Unlock()
		return
	}
	f := &Fortschritt{Laeuft: true}
	// Zahlen gleich mitgeben, sonst zeigt die Oberfläche bis zum Start „0 von 0“
	if dk, ok := d.Store.Deck(host, id); ok {
		f.Gesamt = len(dk.Songs)
		for _, s := range dk.Songs {
			if s.Status != "" {
				f.Fertig++
			}
		}
	}
	d.fortschr[ref] = f
	d.fMu.Unlock()
	select {
	case d.queue <- ref:
	default:
		d.fMu.Lock()
		d.fortschr[ref] = &Fortschritt{Fehler: "Warteschlange voll, gleich nochmal"}
		d.fMu.Unlock()
	}
}

func (d *Dienst) Fortschritt(host, id string) *Fortschritt {
	d.fMu.Lock()
	defer d.fMu.Unlock()
	if f := d.fortschr[deckRef{host, id}]; f != nil {
		c := *f
		if w := time.Until(d.mbPause); c.Laeuft && w > 0 {
			c.WarteSek = int(w.Seconds()) + 1
		}
		return &c
	}
	return nil
}

// Nach einem Neustart: alle Decks mit ungeprüften Songs wieder einreihen
func (d *Dienst) OffeneEinreihen() {
	decks, _ := d.Store.AlleDecks()
	for _, dk := range decks {
		for _, s := range dk.Songs {
			if s.Status == "" {
				d.Pruefen(dk.Host, dk.ID)
				break
			}
		}
	}
}

func (d *Dienst) pauseBis(t time.Time) {
	d.fMu.Lock()
	d.mbPause = t
	d.fMu.Unlock()
}

func (d *Dienst) setze(ref deckRef, f Fortschritt) {
	d.fMu.Lock()
	d.fortschr[ref] = &f
	d.fMu.Unlock()
}

// Songs, die weder MusicBrainz noch iTunes liefert, kommen ans Ende und werden nach diesen Pausen nochmal versucht
var mbRunden = []time.Duration{30 * time.Second, time.Minute, 2 * time.Minute}

func (d *Dienst) arbeiter() {
	for ref := range d.queue {
		d.deckAbarbeiten(ref)
	}
}

// jahrSuchen: erst MusicBrainz, wenn das ausfällt iTunes. Fehler heißt: später nochmal.
func (d *Dienst) jahrSuchen(s modell.Song) (*int, string, error) {
	y, err := d.MBJahr(s)
	if err == nil {
		return y, "", nil
	}
	iy, ierr := d.ITunesJahrFuer(s)
	if ierr != nil {
		log.Printf("iTunes: %v", ierr)
	} else if iy != nil {
		return iy, "itunes", nil
	}
	return nil, "", err
}

func (d *Dienst) deckAbarbeiten(ref deckRef) {
	dk, ok := d.Store.Deck(ref.host, ref.id)
	if !ok {
		d.setze(ref, Fortschritt{})
		return
	}
	var offen []modell.Song
	for _, s := range dk.Songs {
		if s.Status == "" {
			offen = append(offen, s)
		}
	}
	gesamt := len(dk.Songs)
	fertig := gesamt - len(offen)
	d.setze(ref, Fortschritt{Fertig: fertig, Gesamt: gesamt, Laeuft: true})
	for runde := 0; ; runde++ {
		var nochmal []modell.Song
		var letzter error
		for _, s := range offen {
			y, quelle, err := d.jahrSuchen(s)
			if err != nil {
				nochmal, letzter = append(nochmal, s), err
				continue
			}
			if !d.jahrEintragen(ref, s.URI, y, quelle) {
				d.setze(ref, Fortschritt{})
				return
			}
			fertig++
			d.setze(ref, Fortschritt{Fertig: fertig, Gesamt: gesamt, Laeuft: true})
		}
		if len(nochmal) == 0 {
			d.setze(ref, Fortschritt{Fertig: fertig, Gesamt: gesamt})
			return
		}
		if runde == len(mbRunden) {
			log.Printf("MusicBrainz: %v, %d Songs bleiben offen", letzter, len(nochmal))
			d.setze(ref, Fortschritt{Fertig: fertig, Gesamt: gesamt, Fehler: "MusicBrainz antwortet gerade nicht. Später nochmal „Jahre prüfen“."})
			return
		}
		offen = nochmal
		log.Printf("MusicBrainz: %v, %d Songs nochmal in %s", letzter, len(offen), mbRunden[runde])
		d.setze(ref, Fortschritt{Fertig: fertig, Gesamt: gesamt, Laeuft: true, Fehler: "MusicBrainz ist gerade überlastet. Ich warte kurz und mache dann von allein weiter."})
		d.pauseBis(time.Now().Add(mbRunden[runde]))
		time.Sleep(mbRunden[runde])
	}
}

// jahrEintragen lädt das Deck frisch, falls inzwischen korrigiert wurde. false: Deck gelöscht.
func (d *Dienst) jahrEintragen(ref deckRef, uri string, y *int, quelle string) bool {
	dk, ok := d.Store.Deck(ref.host, ref.id)
	if !ok {
		return false
	}
	for k := range dk.Songs {
		if s := &dk.Songs[k]; s.URI == uri && s.Status == "" {
			s.MBY, s.PQ = y, quelle
			s.Y, s.Status = Entscheide(s.SY, y)
		}
	}
	d.Store.DeckSpeichern(dk)
	return true
}
