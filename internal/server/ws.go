package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/coder/websocket"

	"zeitstrahl/internal/raum"
)

func (s *Server) ws(w http.ResponseWriter, r *http.Request) {
	code := strings.ToUpper(r.PathValue("code"))
	c := &raum.Client{Senden: make(chan []byte, 16)}
	if tok := r.URL.Query().Get("token"); tok != "" {
		id, ok := s.raeume.SpielerZuToken(code, tok)
		if !ok {
			http.Error(w, "unbekannt", http.StatusForbidden)
			return
		}
		c.Rolle, c.SpielerID = "spieler", id
	} else if s.raeume.IstHost(code, s.host(w, r, false)) {
		c.Rolle = "host"
	} else {
		http.Error(w, "kein Zugang", http.StatusForbidden)
		return
	}

	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer conn.CloseNow()
	conn.SetReadLimit(4096)

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	trennen, err := s.raeume.Verbinden(code, c)
	if err != nil {
		conn.Close(websocket.StatusPolicyViolation, "raum")
		return
	}
	defer trennen()

	go func() {
		defer cancel()
		ping := time.NewTicker(25 * time.Second)
		defer ping.Stop()
		for {
			select {
			case b := <-c.Senden:
				wctx, wc := context.WithTimeout(ctx, 10*time.Second)
				err := conn.Write(wctx, websocket.MessageText, b)
				wc()
				if err != nil {
					return
				}
				var typ struct {
					Typ string `json:"typ"`
				}
				if json.Unmarshal(b, &typ) == nil && typ.Typ == "geschlossen" {
					conn.Close(websocket.StatusNormalClosure, "geschlossen")
					return
				}
			case <-ping.C:
				pctx, pc := context.WithTimeout(ctx, 10*time.Second)
				err := conn.Ping(pctx)
				pc()
				if err != nil {
					return
				}
			case <-ctx.Done():
				return
			}
		}
	}()

	// Höchstens 10 Nachrichten pro Sekunde
	fenster, anzahl := time.Now(), 0
	for {
		_, b, err := conn.Read(ctx)
		if err != nil {
			return
		}
		if time.Since(fenster) > time.Second {
			fenster, anzahl = time.Now(), 0
		}
		if anzahl++; anzahl > 10 {
			continue
		}
		var n raum.Nachricht
		if json.Unmarshal(b, &n) != nil {
			continue
		}
		if err := s.raeume.Bearbeiten(code, c, n); err != nil {
			txt := "Das geht gerade nicht."
			if errors.Is(err, raum.ErrKeinRaum) {
				txt = err.Error()
			}
			fb, _ := json.Marshal(map[string]string{"typ": "fehler", "text": txt})
			select {
			case c.Senden <- fb:
			default:
			}
		}
	}
}
