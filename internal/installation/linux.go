package installation

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func desktopEintrag(exe, icon string) string {
	return fmt.Sprintf(`[Desktop Entry]
Type=Application
Name=Zeitstrahl
Comment=Musik-Partyspiel: Song hören, Jahr schätzen, einsortieren
Exec="%s"
Icon=%s
Terminal=true
Categories=Game;
Keywords=Musik;Party;Spiel;Spotify;
StartupNotify=false
`, exe, icon)
}

func linuxMenueDatei() string {
	basis := os.Getenv("XDG_DATA_HOME")
	if basis == "" {
		home, _ := os.UserHomeDir()
		basis = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(basis, "applications", "zeitstrahl.desktop")
}

func linuxDesktopOrdner() string {
	if out, err := exec.Command("xdg-user-dir", "DESKTOP").Output(); err == nil {
		if p := strings.TrimSpace(string(out)); p != "" {
			if fi, err := os.Stat(p); err == nil && fi.IsDir() {
				return p
			}
		}
	}
	home, _ := os.UserHomeDir()
	for _, n := range []string{"Schreibtisch", "Desktop"} {
		p := filepath.Join(home, n)
		if fi, err := os.Stat(p); err == nil && fi.IsDir() {
			return p
		}
	}
	return ""
}

func linuxBinLink() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "bin", "zeitstrahl")
}

func linuxEinrichten(e *Ergebnis, icon512 []byte) error {
	icon := filepath.Join(e.Ordner, "zeitstrahl.png")
	if err := os.WriteFile(icon, icon512, 0o644); err != nil {
		return err
	}
	inhalt := desktopEintrag(e.Exe, icon)

	menue := linuxMenueDatei()
	if err := os.MkdirAll(filepath.Dir(menue), 0o755); err == nil {
		if os.WriteFile(menue, []byte(inhalt), 0o755) == nil {
			e.Menue = true
			exec.Command("update-desktop-database", filepath.Dir(menue)).Run()
		}
	}

	if d := linuxDesktopOrdner(); d != "" {
		p := filepath.Join(d, "zeitstrahl.desktop")
		if os.WriteFile(p, []byte(inhalt), 0o755) == nil {
			e.Desktop = true
			// GNOME startet Desktop-Dateien erst, wenn sie als vertrauenswürdig markiert sind
			exec.Command("gio", "set", p, "metadata::trusted", "true").Run()
		}
	} else {
		e.Hinweise = append(e.Hinweise, "Keinen Desktop-Ordner gefunden, Zeitstrahl steht aber im Anwendungsmenü.")
	}

	link := linuxBinLink()
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err == nil {
		os.Remove(link)
		if os.Symlink(e.Exe, link) == nil && !imPfad(filepath.Dir(link)) {
			e.Hinweise = append(e.Hinweise, "Im Terminal: "+link)
		}
	}
	return nil
}

func imPfad(ordner string) bool {
	for _, p := range filepath.SplitList(os.Getenv("PATH")) {
		if p == ordner {
			return true
		}
	}
	return false
}

func linuxEntfernen(ordner string, daten bool) error {
	menue := linuxMenueDatei()
	os.Remove(menue)
	exec.Command("update-desktop-database", filepath.Dir(menue)).Run()
	if d := linuxDesktopOrdner(); d != "" {
		os.Remove(filepath.Join(d, "zeitstrahl.desktop"))
	}
	if ziel, err := os.Readlink(linuxBinLink()); err == nil && strings.HasPrefix(ziel, ordner) {
		os.Remove(linuxBinLink())
	}
	if daten {
		return os.RemoveAll(ordner)
	}
	for _, n := range []string{"zeitstrahl", "zeitstrahl.png", "zeitstrahl.alt", "zeitstrahl.neu"} {
		os.Remove(filepath.Join(ordner, n))
	}
	os.Remove(ordner) // nur, wenn leer
	return nil
}
