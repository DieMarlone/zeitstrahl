package installation

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
)

func TestICO(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 512, 512))
	for i := range img.Pix {
		img.Pix[i] = 200
	}
	img.SetNRGBA(0, 0, color.NRGBA{255, 0, 0, 255})
	var buf bytes.Buffer
	png.Encode(&buf, img)
	ico, err := ICO(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if binary.LittleEndian.Uint16(ico[2:]) != 1 {
		t.Fatal("kein ICO-Typ")
	}
	n := int(binary.LittleEndian.Uint16(ico[4:]))
	if n != 6 {
		t.Fatalf("%d Einträge, will 6", n)
	}
	for i := 0; i < n; i++ {
		e := ico[6+16*i:]
		groesse := int(binary.LittleEndian.Uint32(e[8:]))
		versatz := int(binary.LittleEndian.Uint32(e[12:]))
		bild, err := png.Decode(bytes.NewReader(ico[versatz : versatz+groesse]))
		if err != nil {
			t.Fatalf("Eintrag %d: %v", i, err)
		}
		w := int(e[0])
		if w == 0 {
			w = 256
		}
		if bild.Bounds().Dx() != w {
			t.Fatalf("Eintrag %d: %d px, Kopf sagt %d", i, bild.Bounds().Dx(), w)
		}
	}
}

func TestDesktopEintrag(t *testing.T) {
	d := desktopEintrag("/home/max mustermann/.local/share/zeitstrahl/zeitstrahl", "/x/zeitstrahl.png")
	for _, soll := range []string{"[Desktop Entry]", `Exec="/home/max mustermann/.local/share/zeitstrahl/zeitstrahl"`, "Terminal=true", "Icon=/x/zeitstrahl.png"} {
		if !strings.Contains(d, soll) {
			t.Errorf("fehlt: %s", soll)
		}
	}
}
