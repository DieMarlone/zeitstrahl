package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestNeuer(t *testing.T) {
	faelle := []struct {
		a, b string
		neu  bool
	}{
		{"2026.12.21", "v2026.12.22", true},
		{"2026.12.21", "2026.12.21", false},
		{"2026.12.21", "2026.12.21.2", true},
		{"2026.12.21.2", "2026.12.21", false},
		{"2026.12.21", "2026.2.1", false},
		{"2026.9.30", "2026.10.1", true},
		{"dev", "2026.12.21", false},
		{"2026.12.21", "kaputt", false},
	}
	for _, f := range faelle {
		if got := Neuer(f.a, f.b); got != f.neu {
			t.Errorf("Neuer(%q, %q) = %v, will %v", f.a, f.b, got, f.neu)
		}
	}
}

func fakeRelease(t *testing.T, tag string, inhalt []byte, summeKaputt bool) *httptest.Server {
	t.Helper()
	name := Dateiname(runtime.GOOS, runtime.GOARCH)
	h := sha256.Sum256(inhalt)
	summe := hex.EncodeToString(h[:])
	if summeKaputt {
		summe = "00" + summe[2:]
	}
	mux := http.NewServeMux()
	var srv *httptest.Server
	mux.HandleFunc("/latest", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{
			"tag_name": tag, "body": "- Neu: etwas",
			"assets": []map[string]string{
				{"name": name, "browser_download_url": srv.URL + "/dl/" + name},
				{"name": "SHA256SUMS", "browser_download_url": srv.URL + "/dl/SHA256SUMS"},
			},
		})
	})
	mux.HandleFunc("/dl/"+name, func(w http.ResponseWriter, r *http.Request) { w.Write(inhalt) })
	mux.HandleFunc("/dl/SHA256SUMS", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "%s  zeitstrahl-andere-datei\n%s  %s\n", summe, summe, name)
	})
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func testDienst(t *testing.T, quelle string) *Dienst {
	d := Neu(quelle, "2026.12.21")
	d.exe = filepath.Join(t.TempDir(), "zeitstrahl")
	if err := os.WriteFile(d.exe, []byte("alt"), 0o755); err != nil {
		t.Fatal(err)
	}
	return d
}

func TestUpdateInstallieren(t *testing.T) {
	srv := fakeRelease(t, "v2026.12.24", []byte("neue binary"), false)
	d := testDienst(t, srv.URL+"/latest")
	info := d.Pruefen(context.Background(), true)
	if info.Neu != "2026.12.24" || !info.Moeglich || info.Notizen == "" {
		t.Fatalf("Info: %+v", info)
	}
	if err := d.Installieren(context.Background()); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(d.exe)
	if string(b) != "neue binary" {
		t.Fatalf("Binary nicht ersetzt: %q", b)
	}
	if fi, _ := os.Stat(d.exe); runtime.GOOS != "windows" && fi.Mode()&0o100 == 0 {
		t.Fatal("neue Binary nicht ausführbar")
	}
}

func TestUpdatePruefsummeFalsch(t *testing.T) {
	srv := fakeRelease(t, "v2026.12.24", []byte("manipuliert"), true)
	d := testDienst(t, srv.URL+"/latest")
	d.Pruefen(context.Background(), true)
	if err := d.Installieren(context.Background()); err == nil {
		t.Fatal("kaputte Prüfsumme wurde akzeptiert")
	}
	b, _ := os.ReadFile(d.exe)
	if string(b) != "alt" {
		t.Fatalf("alte Binary verändert: %q", b)
	}
	if _, err := os.Stat(d.exe + ".neu"); err == nil {
		t.Fatal(".neu liegt noch herum")
	}
}

func TestKeinUpdate(t *testing.T) {
	srv := fakeRelease(t, "v2026.12.21", []byte("x"), false)
	d := testDienst(t, srv.URL+"/latest")
	if info := d.Pruefen(context.Background(), true); info.Neu != "" {
		t.Fatalf("gleiche Version als Update gemeldet: %+v", info)
	}
	if err := d.Installieren(context.Background()); err == nil {
		t.Fatal("Installieren ohne Update sollte scheitern")
	}
	aus := Neu("aus", "2026.12.21")
	if info := aus.Pruefen(context.Background(), true); info.Neu != "" || info.Fehler != "" {
		t.Fatalf("abgeschaltete Suche hat gefragt: %+v", info)
	}
}

func TestErsetzenOhneAlteDatei(t *testing.T) {
	ordner := t.TempDir()
	exe, neu := filepath.Join(ordner, "zeitstrahl"), filepath.Join(ordner, "zeitstrahl.neu")
	os.WriteFile(neu, []byte("x"), 0o755)
	if err := Ersetzen(exe, neu); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "x" {
		t.Fatal("nicht eingesetzt")
	}
}
