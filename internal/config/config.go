// Konfiguration: Standardwerte → zeitstrahl.toml neben der Binary → ZEITSTRAHL_* → Kommandozeile.
package config

import (
	"crypto/rand"
	"encoding/hex"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
)

type Config struct {
	Modus           string `toml:"modus"` // portable | server
	Port            int    `toml:"port"`
	Bind            string `toml:"bind"`
	Daten           string `toml:"daten"`
	PublicURL       string `toml:"public_url"`
	SpotifyClientID string `toml:"spotify_client_id"`
	Passwort        string `toml:"passwort"`
	TrustedProxy    bool   `toml:"trusted_proxy"`
	KeinBrowser     bool   `toml:"kein_browser"`
	WebDir          string `toml:"web_dir"`
	MBKontakt       string `toml:"musicbrainz_kontakt"`
	StatistikTage   int    `toml:"statistik_tage"`
	UpdateQuelle    string `toml:"update_quelle"`

	PasswortErzeugt bool `toml:"-"`
}

// flagName → Feld, damit Datei, Umgebung und Flags dieselben Namen benutzen
var felder = []struct{ flag, env, hilfe string }{
	{"modus", "MODUS", "portable oder server"},
	{"port", "PORT", "TCP-Port"},
	{"bind", "BIND", "Adresse, an die gebunden wird (leer = alle)"},
	{"daten", "DATEN", "Datenordner"},
	{"public-url", "PUBLIC_URL", "öffentliche Adresse hinter einem Proxy, z. B. https://kino.example.de"},
	{"spotify-client-id", "SPOTIFY_CLIENT_ID", "Client-ID der eigenen Spotify-App"},
	{"passwort", "PASSWORT", "Passwort für Spielleitung/Admin (server-Modus)"},
	{"trusted-proxy", "TRUSTED_PROXY", "X-Forwarded-* vom Proxy auswerten"},
	{"kein-browser", "KEIN_BROWSER", "im portable-Modus keinen Browser öffnen"},
	{"web-dir", "WEB_DIR", "Web-Dateien von der Platte statt aus der Binary (Entwicklung)"},
	{"musicbrainz-kontakt", "MUSICBRAINZ_KONTAKT", "Kontakt (URL/Mail) im User-Agent für MusicBrainz"},
	{"statistik-tage", "STATISTIK_TAGE", "Statistiken nach so vielen Tagen löschen (0 = nie)"},
	{"update-quelle", "UPDATE_QUELLE", "Adresse der Release-Info (GitHub-API), \"aus\" schaltet die Update-Suche ab"},
}

func feld(c *Config, flagName string) reflect.Value {
	v := reflect.ValueOf(c).Elem()
	t := v.Type()
	key := strings.ReplaceAll(flagName, "-", "_")
	for i := 0; i < t.NumField(); i++ {
		if t.Field(i).Tag.Get("toml") == key {
			return v.Field(i)
		}
	}
	panic("unbekanntes Feld " + flagName)
}

func setzen(f reflect.Value, s string) error {
	switch f.Kind() {
	case reflect.String:
		f.SetString(s)
	case reflect.Int:
		n, err := strconv.Atoi(s)
		if err != nil {
			return err
		}
		f.SetInt(int64(n))
	case reflect.Bool:
		b, err := strconv.ParseBool(s)
		if err != nil {
			return err
		}
		f.SetBool(b)
	}
	return nil
}

func BinaryOrdner() string {
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	if p, err := filepath.EvalSymlinks(exe); err == nil {
		exe = p
	}
	// go run baut in einen Temp-Ordner, dann lieber das Arbeitsverzeichnis
	if strings.Contains(exe, "go-build") {
		wd, _ := os.Getwd()
		return wd
	}
	return filepath.Dir(exe)
}

func Laden(args []string) (*Config, error) {
	ordner := BinaryOrdner()
	c := &Config{Modus: "portable", Port: 8080, Daten: filepath.Join(ordner, "zeitstrahl-daten"), StatistikTage: 0, UpdateQuelle: StandardUpdateQuelle}

	datei := filepath.Join(ordner, "zeitstrahl.toml")
	if _, err := os.Stat(datei); err == nil {
		if _, err := toml.DecodeFile(datei, c); err != nil {
			return nil, fmt.Errorf("%s: %w", datei, err)
		}
	}

	for _, f := range felder {
		if v, ok := os.LookupEnv("ZEITSTRAHL_" + f.env); ok {
			if err := setzen(feld(c, f.flag), v); err != nil {
				return nil, fmt.Errorf("ZEITSTRAHL_%s: %w", f.env, err)
			}
		}
	}

	fs := flag.NewFlagSet("zeitstrahl", flag.ContinueOnError)
	for _, f := range felder {
		v := feld(c, f.flag)
		switch v.Kind() {
		case reflect.String:
			fs.StringVar(v.Addr().Interface().(*string), f.flag, v.String(), f.hilfe)
		case reflect.Int:
			fs.IntVar(v.Addr().Interface().(*int), f.flag, int(v.Int()), f.hilfe)
		case reflect.Bool:
			fs.BoolVar(v.Addr().Interface().(*bool), f.flag, v.Bool(), f.hilfe)
		}
	}
	if err := fs.Parse(args); err != nil {
		return nil, err
	}

	if c.Modus != "portable" && c.Modus != "server" {
		return nil, fmt.Errorf("modus muss portable oder server sein, nicht %q", c.Modus)
	}
	c.PublicURL = strings.TrimRight(c.PublicURL, "/")
	if abs, err := filepath.Abs(c.Daten); err == nil {
		c.Daten = abs
	}
	if c.Modus == "server" && c.Passwort == "" {
		b := make([]byte, 6)
		rand.Read(b)
		c.Passwort = hex.EncodeToString(b)
		c.PasswortErzeugt = true
	}
	return c, nil
}

const StandardUpdateQuelle = "https://api.github.com/repos/DieMarlone/zeitstrahl/releases/latest"

func (c *Config) Portable() bool { return c.Modus == "portable" }
