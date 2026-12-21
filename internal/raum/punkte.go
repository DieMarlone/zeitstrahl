package raum

import (
	"regexp"
	"strings"

	"zeitstrahl/internal/musik"
)

// JahrPunkte: exakt 10, ±1 7, ±2 5, ±3–5 3, ±6–10 1, sonst 0
func JahrPunkte(abw int) int {
	if abw < 0 {
		abw = -abw
	}
	switch {
	case abw == 0:
		return 10
	case abw == 1:
		return 7
	case abw == 2:
		return 5
	case abw <= 5:
		return 3
	case abw <= 10:
		return 1
	}
	return 0
}

const (
	TitelPunkte     = 3
	InterpretPunkte = 3
)

// Zeitbonus: bis zu 3 Punkte für schnelle Abgabe, nur wenn das Jahr überhaupt Punkte bringt
func Zeitbonus(ms, limitMs int64) int {
	if limitMs <= 0 {
		limitMs = 30000
	}
	if ms < 0 || ms >= limitMs {
		return 0
	}
	return int(3 * (limitMs - ms) / limitMs)
}

var artikel = regexp.MustCompile(`^(the|die|der|das|a|an|le|la|les|el|los)\s+`)

func vergleichsform(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = artikel.ReplaceAllString(s, "")
	return musik.Normal(s)
}

// Toleranter Abgleich: Groß/Klein, Akzente, Satzzeichen, Artikel, Klammerzusätze, kleine Tippfehler
func TitelPasst(tipp, titel string) bool {
	t := vergleichsform(tipp)
	if len(t) < 2 {
		return false
	}
	kandidaten := []string{vergleichsform(musik.BereinigeTitel(titel)), vergleichsform(titel)}
	// „Bohemian Rhapsody (Live)“ → auch ohne jede Klammer vergleichen
	ohne := regexp.MustCompile(`\s*[(\[].*?[)\]]`).ReplaceAllString(titel, "")
	kandidaten = append(kandidaten, vergleichsform(ohne))
	for _, k := range kandidaten {
		if k != "" && aehnlich(t, k) {
			return true
		}
	}
	return false
}

func InterpretPasst(tipp, interpret string) bool {
	t := vergleichsform(tipp)
	if len(t) < 2 {
		return false
	}
	if aehnlich(t, vergleichsform(interpret)) {
		return true
	}
	for _, k := range musik.AlleKuenstler(interpret) {
		if aehnlich(t, vergleichsform(k)) {
			return true
		}
	}
	return false
}

func aehnlich(a, b string) bool {
	if a == b {
		return true
	}
	n := max(len([]rune(a)), len([]rune(b)))
	erlaubt := n / 6
	if n >= 4 && erlaubt < 1 {
		erlaubt = 1
	}
	return levenshtein(a, b) <= erlaubt
}

func levenshtein(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			kosten := 1
			if ra[i-1] == rb[j-1] {
				kosten = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+kosten)
		}
		prev, cur = cur, prev
	}
	return prev[len(rb)]
}
