// Update: neueste Version bei den GitHub-Releases nachsehen, Datei laden, prüfen und die eigene Binary ersetzen.
package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Info struct {
	Aktuell  string `json:"aktuell"`
	Neu      string `json:"neu,omitempty"`
	Notizen  string `json:"notizen,omitempty"`
	Fehler   string `json:"fehler,omitempty"`
	Moeglich bool   `json:"moeglich"`
	Laeuft   bool   `json:"laeuft"`
	Erlaubt  bool   `json:"erlaubt"`
}

type Dienst struct {
	quelle  string
	version string
	exe     string
	client  *http.Client

	mu       sync.Mutex
	geprueft time.Time
	info     Info
	datei    string
	summen   string
}

func Neu(quelle, version string) *Dienst {
	exe, _ := os.Executable()
	if p, err := filepath.EvalSymlinks(exe); err == nil {
		exe = p
	}
	return &Dienst{quelle: quelle, version: version, exe: exe,
		client: &http.Client{Timeout: 2 * time.Minute}, info: Info{Aktuell: version}}
}

// Aufraeumen entfernt die alte Binary, die unter Windows beim Ersetzen liegen bleibt
func (d *Dienst) Aufraeumen() {
	if d.exe != "" {
		os.Remove(d.exe + ".alt")
		os.Remove(d.exe + ".neu")
	}
}

func Dateiname(goos, goarch string) string {
	n := "zeitstrahl-" + goos + "-" + goarch
	if goos == "windows" {
		n += ".exe"
	}
	return n
}

// Neuer: true, wenn b eine spätere Version als a ist (Format 2026.12.21 oder 2026.12.21.2, optional mit v davor)
func Neuer(a, b string) bool {
	pa, okA := teile(a)
	pb, okB := teile(b)
	if !okA || !okB {
		return false
	}
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y int
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		if x != y {
			return y > x
		}
	}
	return false
}

func teile(v string) ([]int, bool) {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if v == "" {
		return nil, false
	}
	var out []int
	for _, s := range strings.Split(v, ".") {
		n, err := strconv.Atoi(s)
		if err != nil {
			return nil, false
		}
		out = append(out, n)
	}
	return out, true
}

type release struct {
	Tag    string `json:"tag_name"`
	Body   string `json:"body"`
	Assets []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

func (d *Dienst) aktiv() bool {
	return d.quelle != "" && d.quelle != "aus" && d.version != "dev"
}

// Pruefen fragt höchstens alle 6 Stunden nach, außer neu ist gesetzt
func (d *Dienst) Pruefen(ctx context.Context, neu bool) Info {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.aktiv() || d.info.Laeuft || (!neu && time.Since(d.geprueft) < 6*time.Hour) {
		return d.info
	}
	d.geprueft = time.Now()
	info := Info{Aktuell: d.version}
	r, err := d.holen(ctx)
	if err != nil {
		info.Fehler = err.Error()
		d.info = info
		return info
	}
	d.datei, d.summen = "", ""
	name := Dateiname(runtime.GOOS, runtime.GOARCH)
	for _, a := range r.Assets {
		switch a.Name {
		case name:
			d.datei = a.URL
		case "SHA256SUMS":
			d.summen = a.URL
		}
	}
	if Neuer(d.version, r.Tag) {
		info.Neu = strings.TrimPrefix(r.Tag, "v")
		info.Notizen = r.Body
		info.Moeglich = d.datei != "" && d.summen != "" && schreibbar(filepath.Dir(d.exe))
		if d.datei == "" {
			info.Fehler = "Für dieses System gibt es in der neuen Version keine Datei."
		}
	}
	d.info = info
	return info
}

func (d *Dienst) holen(ctx context.Context) (*release, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", d.quelle, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Zeitstrahl/"+d.version)
	c := &http.Client{Timeout: 15 * time.Second}
	res, err := c.Do(req)
	if err != nil {
		return nil, errors.New("Update-Server nicht erreichbar")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("Update-Server antwortet mit %d", res.StatusCode)
	}
	var r release
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&r); err != nil {
		return nil, errors.New("Antwort vom Update-Server nicht lesbar")
	}
	return &r, nil
}

func schreibbar(ordner string) bool {
	f, err := os.CreateTemp(ordner, ".zeitstrahl-test-*")
	if err != nil {
		return false
	}
	f.Close()
	os.Remove(f.Name())
	return true
}

// Installieren lädt die neue Binary, prüft die Prüfsumme und tauscht sie gegen die laufende aus
func (d *Dienst) Installieren(ctx context.Context) error {
	d.mu.Lock()
	if !d.info.Moeglich || d.info.Neu == "" {
		d.mu.Unlock()
		return errors.New("kein Update verfügbar")
	}
	if d.info.Laeuft {
		d.mu.Unlock()
		return errors.New("Update läuft schon")
	}
	d.info.Laeuft = true
	datei, summen := d.datei, d.summen
	d.mu.Unlock()

	err := d.tauschen(ctx, datei, summen)
	d.mu.Lock()
	d.info.Laeuft = false
	if err != nil {
		d.info.Fehler = err.Error()
	}
	d.mu.Unlock()
	return err
}

func (d *Dienst) tauschen(ctx context.Context, datei, summen string) error {
	soll, err := d.summeFuer(ctx, summen, filepath.Base(datei))
	if err != nil {
		return err
	}
	neu := d.exe + ".neu"
	if err := d.laden(ctx, datei, neu, soll); err != nil {
		os.Remove(neu)
		return err
	}
	return Ersetzen(d.exe, neu)
}

// Ersetzen setzt neu an die Stelle von exe. Unter Windows lässt sich eine laufende .exe nicht überschreiben, aber umbenennen.
func Ersetzen(exe, neu string) error {
	if runtime.GOOS == "windows" {
		os.Remove(exe + ".alt")
		alt := false
		if _, err := os.Stat(exe); err == nil {
			if err := os.Rename(exe, exe+".alt"); err != nil {
				return fmt.Errorf("alte Datei nicht umbenennbar: %w", err)
			}
			alt = true
		}
		if err := os.Rename(neu, exe); err != nil {
			if alt {
				os.Rename(exe+".alt", exe)
			}
			return fmt.Errorf("neue Datei nicht einsetzbar: %w", err)
		}
		return nil
	}
	if err := os.Rename(neu, exe); err != nil {
		return fmt.Errorf("neue Datei nicht einsetzbar: %w", err)
	}
	return nil
}

func (d *Dienst) summeFuer(ctx context.Context, url, name string) (string, error) {
	b, err := d.get(ctx, url, 1<<16)
	if err != nil {
		return "", fmt.Errorf("Prüfsummen: %w", err)
	}
	for _, z := range strings.Split(string(b), "\n") {
		f := strings.Fields(z)
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == name {
			return strings.ToLower(f[0]), nil
		}
	}
	return "", errors.New("keine Prüfsumme für " + name)
}

func (d *Dienst) get(ctx context.Context, url string, max int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Zeitstrahl/"+d.version)
	res, err := d.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("HTTP %d", res.StatusCode)
	}
	return io.ReadAll(io.LimitReader(res.Body, max))
}

func (d *Dienst) laden(ctx context.Context, url, ziel, soll string) error {
	b, err := d.get(ctx, url, 200<<20)
	if err != nil {
		return fmt.Errorf("Download: %w", err)
	}
	h := sha256.Sum256(b)
	if hex.EncodeToString(h[:]) != soll {
		return errors.New("Download beschädigt (Prüfsumme passt nicht)")
	}
	return os.WriteFile(ziel, b, 0o755)
}
