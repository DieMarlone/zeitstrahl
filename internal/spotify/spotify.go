// Spotify serverseitig: PKCE-Login für den Host, Token speichern und erneuern, Web-API-Aufrufe.
// Kein Client Secret: PKCE funktioniert mit der öffentlichen Client-ID allein.
package spotify

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	API      = "https://api.spotify.com/v1"
	Accounts = "https://accounts.spotify.com"
	Scopes   = "streaming user-read-email user-read-private user-read-playback-state user-modify-playback-state playlist-read-private playlist-read-collaborative"
)

type Fehler struct {
	Status int
	Reason string
	Text   string
	Warte  int // Sekunden, bei 429
}

func (e *Fehler) Error() string { return fmt.Sprintf("Spotify %d %s %s", e.Status, e.Reason, e.Text) }

func IstStatus(err error, status ...int) bool {
	var f *Fehler
	if !errors.As(err, &f) {
		return false
	}
	for _, s := range status {
		if f.Status == s {
			return true
		}
	}
	return false
}

type Token struct {
	Access  string    `json:"access"`
	Refresh string    `json:"refresh"`
	Ablauf  time.Time `json:"ablauf"`
}

// Speicher für Token pro Host (der Store, verschlüsselt)
type TokenSpeicher interface {
	TokenSpeichern(host string, t any) error
	Token(host string, ziel any) bool
}

type Client struct {
	ClientID func() string
	Speicher TokenSpeicher
	HTTP     *http.Client

	mu        sync.Mutex
	laufend   map[string]*pkce
	erneuern  map[string]*sync.Mutex
	erneuerMu sync.Mutex
}

type pkce struct {
	verifier, redirect, sitzung string
	ablauf                      time.Time
}

func Neu(clientID func() string, sp TokenSpeicher) *Client {
	return &Client{ClientID: clientID, Speicher: sp, HTTP: &http.Client{Timeout: 20 * time.Second},
		laufend: map[string]*pkce{}, erneuern: map[string]*sync.Mutex{}}
}

func zufall(n int) string {
	const z = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-._~"
	b := make([]byte, n)
	rand.Read(b)
	for i := range b {
		b[i] = z[int(b[i])%len(z)]
	}
	return string(b)
}

// LoginURL baut die Adresse für accounts.spotify.com und merkt sich Verifier und Sitzung
func (c *Client) LoginURL(redirect, sitzung string) string {
	verifier, state := zufall(64), zufall(20)
	sum := sha256.Sum256([]byte(verifier))
	c.mu.Lock()
	now := time.Now()
	for k, v := range c.laufend {
		if now.After(v.ablauf) {
			delete(c.laufend, k)
		}
	}
	c.laufend[state] = &pkce{verifier: verifier, redirect: redirect, sitzung: sitzung, ablauf: now.Add(10 * time.Minute)}
	c.mu.Unlock()
	q := url.Values{
		"client_id": {c.ClientID()}, "response_type": {"code"}, "redirect_uri": {redirect},
		"code_challenge_method": {"S256"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])},
		"scope": {Scopes}, "state": {state},
	}
	return Accounts + "/authorize?" + q.Encode()
}

// Callback tauscht den Code. Gibt das Token und die Sitzung zurück, die den Login gestartet hat.
func (c *Client) Callback(ctx context.Context, state, code string) (*Token, string, error) {
	c.mu.Lock()
	p := c.laufend[state]
	delete(c.laufend, state)
	c.mu.Unlock()
	if p == nil || time.Now().After(p.ablauf) {
		return nil, "", errors.New("Anmeldung abgelaufen, bitte nochmal")
	}
	t, err := c.tokenAnfrage(ctx, url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {p.redirect}, "code_verifier": {p.verifier}}, "")
	return t, p.sitzung, err
}

func (c *Client) tokenAnfrage(ctx context.Context, form url.Values, alterRefresh string) (*Token, error) {
	form.Set("client_id", c.ClientID())
	req, _ := http.NewRequestWithContext(ctx, "POST", Accounts+"/api/token", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var d struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int    `json:"expires_in"`
		Error        string `json:"error"`
		Desc         string `json:"error_description"`
	}
	json.NewDecoder(res.Body).Decode(&d)
	if res.StatusCode != 200 {
		return nil, &Fehler{Status: res.StatusCode, Reason: d.Error, Text: d.Desc}
	}
	if d.ExpiresIn == 0 {
		d.ExpiresIn = 3600
	}
	t := &Token{Access: d.AccessToken, Refresh: d.RefreshToken, Ablauf: time.Now().Add(time.Duration(d.ExpiresIn) * time.Second)}
	// Spotify schickt beim Erneuern nicht immer einen neuen Refresh-Token mit
	if t.Refresh == "" {
		t.Refresh = alterRefresh
	}
	return t, nil
}

func (c *Client) sperre(host string) *sync.Mutex {
	c.erneuerMu.Lock()
	defer c.erneuerMu.Unlock()
	m := c.erneuern[host]
	if m == nil {
		m = &sync.Mutex{}
		c.erneuern[host] = m
	}
	return m
}

var ErrNichtAngemeldet = &Fehler{Status: 401, Reason: "login", Text: "Nicht bei Spotify angemeldet"}

// AccessToken liefert ein gültiges Token für den Host und erneuert es bei Bedarf
func (c *Client) AccessToken(ctx context.Context, host string, erzwingen bool) (*Token, error) {
	m := c.sperre(host)
	m.Lock()
	defer m.Unlock()
	var t Token
	if !c.Speicher.Token(host, &t) || t.Refresh == "" {
		return nil, ErrNichtAngemeldet
	}
	if !erzwingen && t.Access != "" && time.Until(t.Ablauf) > time.Minute {
		return &t, nil
	}
	neu, err := c.tokenAnfrage(ctx, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {t.Refresh}}, t.Refresh)
	if err != nil {
		if IstStatus(err, 400) {
			c.Speicher.TokenSpeichern(host, nil)
			return nil, ErrNichtAngemeldet
		}
		return nil, err
	}
	c.Speicher.TokenSpeichern(host, neu)
	return neu, nil
}

// API ruft die Web-API im Namen des Hosts auf. pfad ist relativ zu /v1 oder eine volle URL (next-Links).
func (c *Client) API(ctx context.Context, host, methode, pfad string, query url.Values, body any, ziel any) error {
	u := pfad
	if !strings.HasPrefix(u, "http") {
		u = API + pfad
	}
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	var raw []byte
	if body != nil {
		raw, _ = json.Marshal(body)
	}
	for versuch := 0; versuch < 4; versuch++ {
		t, err := c.AccessToken(ctx, host, false)
		if err != nil {
			return err
		}
		var rd io.Reader
		if raw != nil {
			rd = strings.NewReader(string(raw))
		}
		req, _ := http.NewRequestWithContext(ctx, methode, u, rd)
		req.Header.Set("Authorization", "Bearer "+t.Access)
		if raw != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		res, err := c.HTTP.Do(req)
		if err != nil {
			return err
		}
		b, _ := io.ReadAll(io.LimitReader(res.Body, 8<<20))
		res.Body.Close()
		switch {
		case res.StatusCode == 401 && versuch == 0:
			c.AccessToken(ctx, host, true)
			continue
		case res.StatusCode == 429:
			s, _ := strconv.Atoi(res.Header.Get("Retry-After"))
			// Nach vielen Anfragen sperrt Spotify auch mal für Stunden, darauf zu warten bringt nichts
			if s > 10 {
				return &Fehler{Status: 429, Reason: "rate", Text: "Spotify bremst gerade", Warte: s}
			}
			s = max(s, 2)
			select {
			case <-time.After(time.Duration(s) * time.Second):
			case <-ctx.Done():
				return ctx.Err()
			}
			continue
		case res.StatusCode >= 400:
			var e struct {
				Error struct {
					Message string `json:"message"`
					Reason  string `json:"reason"`
				} `json:"error"`
			}
			json.Unmarshal(b, &e)
			return &Fehler{Status: res.StatusCode, Reason: e.Error.Reason, Text: e.Error.Message}
		}
		if ziel != nil && len(b) > 0 {
			return json.Unmarshal(b, ziel)
		}
		return nil
	}
	return &Fehler{Status: 429, Reason: "rate", Text: "Spotify bremst gerade"}
}

// AlleSeiten holt eine paginierte Liste komplett
func (c *Client) AlleSeiten(ctx context.Context, host, pfad string, query url.Values) ([]json.RawMessage, error) {
	var out []json.RawMessage
	var seite struct {
		Items []json.RawMessage `json:"items"`
		Next  string            `json:"next"`
	}
	if err := c.API(ctx, host, "GET", pfad, query, nil, &seite); err != nil {
		return nil, err
	}
	for {
		out = append(out, seite.Items...)
		if seite.Next == "" || len(out) > 10000 {
			return out, nil
		}
		next := seite.Next
		seite.Items, seite.Next = nil, ""
		if err := c.API(ctx, host, "GET", next, nil, nil, &seite); err != nil {
			return nil, err
		}
	}
}

type Ich struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
	Product     string `json:"product"`
}

func (c *Client) IchMitToken(ctx context.Context, access string) (*Ich, error) {
	req, _ := http.NewRequestWithContext(ctx, "GET", API+"/me", nil)
	req.Header.Set("Authorization", "Bearer "+access)
	res, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		// 403 heißt im Development Mode meist: Account nicht unter „User Management“ freigeschaltet
		return nil, &Fehler{Status: res.StatusCode, Reason: "me"}
	}
	var i Ich
	return &i, json.NewDecoder(res.Body).Decode(&i)
}
