package server

import (
	"context"
	"log"
	"net/http"
	"time"

	"zeitstrahl/internal/update"
)

// UpdateSetzen: neustart wird nach einem erfolgreichen Update aufgerufen und startet die neue Binary
func (s *Server) UpdateSetzen(d *update.Dienst, neustart func()) {
	s.update = d
	s.neustart = neustart
}

// Updates sieht nur, wer am Server-Rechner sitzt oder im server-Modus als Spielleitung angemeldet ist
func (s *Server) darfUpdaten(w http.ResponseWriter, r *http.Request) bool {
	if s.lokal(r) {
		return true
	}
	return !s.cfg.Portable() && s.host(w, r, false) != ""
}

func (s *Server) versionAntwort(w http.ResponseWriter, r *http.Request) {
	jsonAntwort(w, 200, map[string]string{"name": "zeitstrahl", "version": s.version})
}

func (s *Server) updateInfo(w http.ResponseWriter, r *http.Request) {
	if s.update == nil || !s.darfUpdaten(w, r) {
		jsonAntwort(w, 200, update.Info{Aktuell: s.version})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	info := s.update.Pruefen(ctx, r.URL.Query().Get("neu") == "1")
	info.Erlaubt = true
	jsonAntwort(w, 200, info)
}

func (s *Server) updateInstallieren(w http.ResponseWriter, r *http.Request) {
	if s.update == nil || !s.darfUpdaten(w, r) {
		fehler(w, 403, "Updates gehen nur am Server-Rechner.")
		return
	}
	// eigener Header: fremde Seiten können ihn ohne CORS-Freigabe nicht mitschicken
	if r.Header.Get("X-Zeitstrahl") != "update" {
		fehler(w, 403, "Anfrage abgelehnt.")
		return
	}
	if l, _, ok := s.raeume.Laufend(); ok {
		fehler(w, 409, "Es läuft gerade ein Spiel (Raum "+l.Code+"). Beende es zuerst.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	if err := s.update.Installieren(ctx); err != nil {
		log.Printf("Update fehlgeschlagen: %v", err)
		fehler(w, 502, "Update fehlgeschlagen: "+err.Error())
		return
	}
	log.Println("Update installiert, starte neu")
	jsonAntwort(w, 200, map[string]bool{"ok": true})
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
	if s.neustart != nil {
		go func() {
			time.Sleep(300 * time.Millisecond)
			s.neustart()
		}()
	}
}
