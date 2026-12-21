package server

import (
	"fmt"
	"strings"

	"rsc.io/qr"
)

func QRSVG(text string) (string, error) {
	c, err := qr.Encode(text, qr.M)
	if err != nil {
		return "", err
	}
	rand := 4
	n := c.Size + 2*rand
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" shape-rendering="crispEdges"><rect width="%d" height="%d" fill="#fff"/><path fill="#000" d="`, n, n, n, n)
	for y := 0; y < c.Size; y++ {
		for x := 0; x < c.Size; x++ {
			if c.Black(x, y) {
				fmt.Fprintf(&b, "M%d %dh1v1h-1z", x+rand, y+rand)
			}
		}
	}
	b.WriteString(`"/></svg>`)
	return b.String(), nil
}

// QRTerminal: zwei Modulzeilen pro Textzeile mit Halbblöcken, hell auf dunkel invertiert lesbar
func QRTerminal(text string) string {
	c, err := qr.Encode(text, qr.L)
	if err != nil {
		return ""
	}
	schwarz := func(x, y int) bool {
		if x < 0 || y < 0 || x >= c.Size || y >= c.Size {
			return false
		}
		return c.Black(x, y)
	}
	var b strings.Builder
	for y := -2; y < c.Size+2; y += 2 {
		b.WriteString("  ")
		for x := -2; x < c.Size+2; x++ {
			oben, unten := !schwarz(x, y), !schwarz(x, y+1)
			switch {
			case oben && unten:
				b.WriteRune('█')
			case oben:
				b.WriteRune('▀')
			case unten:
				b.WriteRune('▄')
			default:
				b.WriteRune(' ')
			}
		}
		b.WriteByte('\n')
	}
	return b.String()
}
