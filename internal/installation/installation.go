// Installation für den eigenen Benutzer, ohne Admin-Rechte: Programm kopieren, Desktop-Symbol und Startmenü anlegen.
package installation

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"zeitstrahl/internal/update"
)

type Ergebnis struct {
	Ordner   string
	Exe      string
	Desktop  bool
	Menue    bool
	Hinweise []string
}

// IstSetup: die Datei heißt z. B. Zeitstrahl-Setup.exe, dann installiert sie sich beim Start selbst
func IstSetup() bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	return strings.Contains(strings.ToLower(filepath.Base(exe)), "setup")
}

// Ordner, in den installiert wird
func Ordner() (string, error) {
	switch runtime.GOOS {
	case "windows":
		basis := os.Getenv("LOCALAPPDATA")
		if basis == "" {
			return "", errors.New("LOCALAPPDATA nicht gesetzt")
		}
		return filepath.Join(basis, "Programs", "Zeitstrahl"), nil
	case "linux":
		basis := os.Getenv("XDG_DATA_HOME")
		if basis == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return "", err
			}
			basis = filepath.Join(home, ".local", "share")
		}
		return filepath.Join(basis, "zeitstrahl"), nil
	}
	return "", fmt.Errorf("Installieren geht nur unter Windows und Linux, nicht unter %s", runtime.GOOS)
}

func exeName() string {
	if runtime.GOOS == "windows" {
		return "zeitstrahl.exe"
	}
	return "zeitstrahl"
}

// Installiert gibt den Pfad der installierten Binary zurück, falls es eine gibt
func Installiert() (string, bool) {
	o, err := Ordner()
	if err != nil {
		return "", false
	}
	p := filepath.Join(o, exeName())
	_, err = os.Stat(p)
	return p, err == nil
}

func Installieren(icon512 []byte, version string) (*Ergebnis, error) {
	ordner, err := Ordner()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(ordner, 0o755); err != nil {
		return nil, err
	}
	quelle, err := os.Executable()
	if err != nil {
		return nil, err
	}
	if p, err := filepath.EvalSymlinks(quelle); err == nil {
		quelle = p
	}
	ziel := filepath.Join(ordner, exeName())
	e := &Ergebnis{Ordner: ordner, Exe: ziel}
	if !gleicheDatei(quelle, ziel) {
		if err := kopieren(quelle, ziel+".neu"); err != nil {
			return nil, fmt.Errorf("Programm kopieren: %w", err)
		}
		if err := update.Ersetzen(ziel, ziel+".neu"); err != nil {
			return nil, err
		}
	}
	switch runtime.GOOS {
	case "linux":
		err = linuxEinrichten(e, icon512)
	case "windows":
		err = windowsEinrichten(e, icon512, version)
	}
	return e, err
}

func gleicheDatei(a, b string) bool {
	sa, err1 := os.Stat(a)
	sb, err2 := os.Stat(b)
	return err1 == nil && err2 == nil && os.SameFile(sa, sb)
}

func kopieren(von, nach string) error {
	q, err := os.Open(von)
	if err != nil {
		return err
	}
	defer q.Close()
	z, err := os.OpenFile(nach, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(z, q); err != nil {
		z.Close()
		return err
	}
	return z.Close()
}

// Deinstallieren entfernt Programm, Symbole und Einträge. Die Spieldaten nur, wenn daten gesetzt ist.
func Deinstallieren(daten bool) error {
	ordner, err := Ordner()
	if err != nil {
		return err
	}
	switch runtime.GOOS {
	case "linux":
		return linuxEntfernen(ordner, daten)
	case "windows":
		return windowsEntfernen(ordner, daten)
	}
	return nil
}

// ICO aus dem PNG-Icon: Einträge in mehreren Größen, jeweils als PNG eingebettet (geht ab Windows Vista)
func ICO(icon512 []byte) ([]byte, error) {
	img, err := png.Decode(bytes.NewReader(icon512))
	if err != nil {
		return nil, err
	}
	var bilder [][]byte
	var groessen []int
	aktuell := img
	for _, g := range []int{256, 128, 64, 48, 32, 16} {
		for aktuell.Bounds().Dx() >= 2*g {
			aktuell = halbieren(aktuell)
		}
		b := aktuell
		if b.Bounds().Dx() != g {
			b = skalieren(aktuell, g)
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, b); err != nil {
			return nil, err
		}
		bilder = append(bilder, buf.Bytes())
		groessen = append(groessen, g)
	}
	var out bytes.Buffer
	le16 := func(v int) { out.WriteByte(byte(v)); out.WriteByte(byte(v >> 8)) }
	le32 := func(v int) { le16(v & 0xffff); le16(v >> 16) }
	le16(0)
	le16(1)
	le16(len(bilder))
	versatz := 6 + 16*len(bilder)
	for i, b := range bilder {
		g := groessen[i]
		if g >= 256 {
			g = 0
		}
		out.WriteByte(byte(g))
		out.WriteByte(byte(g))
		out.WriteByte(0)
		out.WriteByte(0)
		le16(1)
		le16(32)
		le32(len(b))
		le32(versatz)
		versatz += len(b)
	}
	for _, b := range bilder {
		out.Write(b)
	}
	return out.Bytes(), nil
}

func halbieren(src image.Image) image.Image {
	r := src.Bounds()
	w, h := r.Dx()/2, r.Dy()/2
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var sr, sg, sb, sa uint32
			for _, d := range [][2]int{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
				c := color.NRGBAModel.Convert(src.At(r.Min.X+2*x+d[0], r.Min.Y+2*y+d[1])).(color.NRGBA)
				a := uint32(c.A)
				sr += uint32(c.R) * a
				sg += uint32(c.G) * a
				sb += uint32(c.B) * a
				sa += a
			}
			if sa == 0 {
				continue
			}
			dst.SetNRGBA(x, y, color.NRGBA{uint8(sr / sa), uint8(sg / sa), uint8(sb / sa), uint8(sa / 4)})
		}
	}
	return dst
}

// skalieren: nächster Nachbar, nur für den kleinen Schritt auf 48 px
func skalieren(src image.Image, g int) image.Image {
	r := src.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, g, g))
	for y := 0; y < g; y++ {
		for x := 0; x < g; x++ {
			dst.Set(x, y, src.At(r.Min.X+x*r.Dx()/g, r.Min.Y+y*r.Dy()/g))
		}
	}
	return dst
}
