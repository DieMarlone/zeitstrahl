package server

import (
	"net"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

// LANAdressen: IPv4-Adressen, unter denen Handys im selben Netz den Server erreichen.
// Docker- und VPN-Brücken fliegen raus, private Heimnetze stehen vorn.
func LANAdressen() []string {
	ifs, err := net.Interfaces()
	if err != nil {
		return nil
	}
	type kand struct {
		ip   string
		rang int
	}
	var out []kand
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		n := strings.ToLower(i.Name)
		if strings.HasPrefix(n, "docker") || strings.HasPrefix(n, "br-") || strings.HasPrefix(n, "veth") ||
			strings.HasPrefix(n, "virbr") || strings.HasPrefix(n, "vethernet") || strings.Contains(n, "vmware") ||
			strings.Contains(n, "virtualbox") || strings.HasPrefix(n, "tailscale") || strings.HasPrefix(n, "wg") || strings.HasPrefix(n, "zt") {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok || ipn.IP.To4() == nil || ipn.IP.IsLinkLocalUnicast() {
				continue
			}
			ip := ipn.IP.To4()
			rang := 3
			switch {
			case ip[0] == 192 && ip[1] == 168:
				rang = 0
			case ip[0] == 10:
				rang = 1
			case ip[0] == 172 && ip[1]&0xf0 == 16:
				rang = 2
			}
			out = append(out, kand{ip.String(), rang})
		}
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].rang < out[b].rang })
	var ips []string
	for _, k := range out {
		ips = append(ips, k.ip)
	}
	return ips
}

func (s *Server) clientIP(r *http.Request) string {
	if s.cfg.TrustedProxy {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			return strings.TrimSpace(strings.Split(xff, ",")[0])
		}
		if xr := r.Header.Get("X-Real-IP"); xr != "" {
			return xr
		}
	}
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return h
}

// Lokal: Anfrage kommt direkt vom selben Rechner. Hinter einem Proxy zählt das nur mit trusted-proxy,
// sonst wäre jeder Besucher aus dem Internet „lokal“.
func (s *Server) lokal(r *http.Request) bool {
	if !s.cfg.TrustedProxy && (r.Header.Get("X-Forwarded-For") != "" || r.Header.Get("X-Real-IP") != "") {
		return false
	}
	ip := net.ParseIP(s.clientIP(r))
	return ip != nil && ip.IsLoopback()
}

func (s *Server) https(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return s.cfg.TrustedProxy && strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func (s *Server) origin(r *http.Request) string {
	if s.cfg.PublicURL != "" {
		return s.cfg.PublicURL
	}
	host := r.Host
	if s.cfg.TrustedProxy && r.Header.Get("X-Forwarded-Host") != "" {
		host = r.Header.Get("X-Forwarded-Host")
	}
	if s.https(r) {
		return "https://" + host
	}
	return "http://" + host
}

// Spotify erlaubt als Redirect nur HTTPS oder http://127.0.0.1
func loginMoeglich(origin string) bool {
	return strings.HasPrefix(origin, "https://") || strings.HasPrefix(origin, "http://127.0.0.1:") || origin == "http://127.0.0.1"
}

// Beitrittsadresse für den QR-Code: vom Laptop (127.0.0.1) aus muss das Handy die LAN-Adresse bekommen
func (s *Server) beitrittsBasis(r *http.Request) string {
	o := s.origin(r)
	if s.cfg.PublicURL != "" {
		return o
	}
	h, port, err := net.SplitHostPort(r.Host)
	if err != nil {
		h, port = r.Host, ""
	}
	ip := net.ParseIP(h)
	if h == "localhost" || (ip != nil && ip.IsLoopback()) {
		if lan := LANAdressen(); len(lan) > 0 {
			if port != "" {
				return "http://" + net.JoinHostPort(lan[0], port)
			}
			return "http://" + lan[0]
		}
	}
	return o
}

// Einfaches Rate-Limit pro IP und Zweck
type begrenzer struct {
	mu      sync.Mutex
	max     int
	fenster time.Duration
	z       map[string]*zaehler
}

type zaehler struct {
	n     int
	start time.Time
}

func neuerBegrenzer(max int, fenster time.Duration) *begrenzer {
	return &begrenzer{max: max, fenster: fenster, z: map[string]*zaehler{}}
}

func (b *begrenzer) erlaubt(key string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := time.Now()
	if len(b.z) > 10000 {
		for k, v := range b.z {
			if now.Sub(v.start) > b.fenster {
				delete(b.z, k)
			}
		}
	}
	z := b.z[key]
	if z == nil || now.Sub(z.start) > b.fenster {
		b.z[key] = &zaehler{n: 1, start: now}
		return true
	}
	z.n++
	return z.n <= b.max
}
