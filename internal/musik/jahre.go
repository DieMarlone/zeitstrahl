// Erscheinungsjahre über MusicBrainz. Spotify liefert oft das Jahr von Remaster oder Sampler,
// MusicBrainz kennt die Erstveröffentlichung.
package musik

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

const MinScore = 90

// Zusätze, die nichts mit dem Original zu tun haben: „- Remastered 2011“, „(Radio Edit)“, „[Live]“, „(feat. X)“
var zusatz = regexp.MustCompile(`(?i)remaster|version|edit|mix|live|mono|stereo|deluxe|anniversary|bonus|demo|single|album|acoustic|re-?record|taylor'?s|feat\.|ft\.|from |aus |soundtrack|instrumental|explicit|clean`)
var klammer = regexp.MustCompile(`\s*[(\[][^)\]]*[)\]]`)
var bindestrich = regexp.MustCompile(`\s+-\s+`)

func BereinigeTitel(t string) string {
	s := klammer.ReplaceAllStringFunc(t, func(m string) string {
		if zusatz.MatchString(m) {
			return ""
		}
		return m
	})
	teile := bindestrich.Split(s, -1)
	for len(teile) > 1 && zusatz.MatchString(teile[len(teile)-1]) {
		teile = teile[:len(teile)-1]
	}
	if r := strings.TrimSpace(strings.Join(teile, " - ")); r != "" {
		return r
	}
	return strings.TrimSpace(t)
}

var kuenstlerTrenner = regexp.MustCompile(`(?i),\s*|\s+(?:&|feat\.?|ft\.?|x|und|and)\s+`)

func ErsterKuenstler(a string) string {
	return strings.TrimSpace(kuenstlerTrenner.Split(a, 2)[0])
}

func AlleKuenstler(a string) []string {
	var out []string
	for _, k := range kuenstlerTrenner.Split(a, -1) {
		if k = strings.TrimSpace(k); k != "" {
			out = append(out, k)
		}
	}
	return out
}

func JahrAus(datum string) *int {
	if len(datum) < 4 {
		return nil
	}
	y, err := strconv.Atoi(datum[:4])
	if err != nil || y <= 1800 || y >= 2100 {
		return nil
	}
	return &y
}

var luceneZeichen = regexp.MustCompile(`([+\-!(){}\[\]^"~*?:\\/]|&&|\|\|)`)

func Lucene(s string) string { return luceneZeichen.ReplaceAllString(s, `\$1`) }

// Entscheide: Jahr = Minimum aus Spotify und MusicBrainz; mehr als 1 Jahr Abstand → unsicher.
// Ohne MusicBrainz-Treffer bleibt das Spotify-Jahr, aber ungeprüft.
func Entscheide(spotify, mb *int) (*int, string) {
	if mb == nil {
		return spotify, "unbekannt"
	}
	if spotify == nil {
		return mb, "ok"
	}
	y := min(*spotify, *mb)
	if abs(*spotify-*mb) > 1 {
		return &y, "unsicher"
	}
	return &y, "ok"
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

type Recording struct {
	Score            *int   `json:"score"`
	FirstReleaseDate string `json:"first-release-date"`
	Releases         []struct {
		Date string `json:"date"`
	} `json:"releases"`
	ArtistCredit []struct {
		Name   string `json:"name"`
		Artist struct {
			Name string `json:"name"`
		} `json:"artist"`
	} `json:"artist-credit"`
}

func FruehestesJahr(recs []Recording) *int {
	var m *int
	for _, r := range recs {
		kand := []string{r.FirstReleaseDate}
		for _, x := range r.Releases {
			kand = append(kand, x.Date)
		}
		for _, d := range kand {
			if y := JahrAus(d); y != nil && (m == nil || *y < *m) {
				m = y
			}
		}
	}
	return m
}

// Normal: klein, ohne Akzente, nur a-z0-9
func Normal(s string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(s)) {
		switch {
		case unicode.Is(unicode.Mn, r):
		case r == 'ß':
			b.WriteString("ss")
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		}
	}
	return b.String()
}

// PassendeTreffer: nur hoher Score und passender Künstler (sonst greifen Cover-Versionen)
func PassendeTreffer(recs []Recording, kuenstler string) []Recording {
	k := Normal(ErsterKuenstler(kuenstler))
	var out []Recording
	for _, r := range recs {
		if r.Score != nil && *r.Score < MinScore {
			continue
		}
		if k == "" {
			out = append(out, r)
			continue
		}
		for _, c := range r.ArtistCredit {
			n := c.Name
			if n == "" {
				n = c.Artist.Name
			}
			n = Normal(n)
			if n != "" && (strings.Contains(n, k) || strings.Contains(k, n)) {
				out = append(out, r)
				break
			}
		}
	}
	return out
}
