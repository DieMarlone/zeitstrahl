// Gemeinsame Datentypen. JSON-Namen wie im Frontend.
package modell

type Song struct {
	URI    string `json:"uri,omitempty"`
	T      string `json:"t"`
	A      string `json:"a"`
	Y      *int   `json:"y"`
	SY     *int   `json:"sy,omitempty"`
	MBY    *int   `json:"mby,omitempty"`
	PQ     string `json:"pq,omitempty"` // woher MBY stammt: "" = MusicBrainz, "itunes"
	Genau  string `json:"genau,omitempty"`
	ISRC   string `json:"isrc,omitempty"`
	Status string `json:"status,omitempty"` // "" = ungeprüft, ok, unsicher, unbekannt, manuell
	L      string `json:"l,omitempty"`      // Sprache im Klassiker-Deck
	Datei  string `json:"datei,omitempty"`  // später: lokale Musikdatei
	K      string `json:"k,omitempty"`      // Schlüssel von vor einer Korrektur an Titel oder Interpret
	Aus    bool   `json:"aus,omitempty"`    // im Deck abgewählt, spielt nicht mit
}

type Deck struct {
	ID         string `json:"id"`
	Host       string `json:"-"`
	Name       string `json:"name"`
	Quelle     string `json:"quelle"`
	Songs      []Song `json:"songs"`
	Importiert int64  `json:"importiert"`
}

func IntP(n int) *int { return &n }

// Schlüssel, unter dem Korrekturen und Duplikate erkannt werden
func (s Song) Schluessel() string {
	if s.URI != "" {
		return s.URI
	}
	if s.K != "" {
		return s.K
	}
	return s.A + "|" + s.T
}
