package middleware

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/netip"
)

const Host = "homelabs.home.arpa:8443"
const Origin = "https://" + Host
const CSRFHeader = "X-CSRF-Token"

type Guard struct {
	key    [32]byte
	origin *http.CrossOriginProtection
}

func NewGuard() *Guard {
	g := &Guard{origin: http.NewCrossOriginProtection()}
	rand.Read(g.key[:])
	return g
}

func (g *Guard) Token(session string) string {
	mac := hmac.New(sha256.New, g.key[:])
	mac.Write([]byte(session))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (g *Guard) ValidCSRF(r *http.Request, session string) bool {
	return session != "" && len(r.Header.Values(CSRFHeader)) == 1 &&
		hmac.Equal([]byte(g.Token(session)), []byte(r.Header.Get(CSRFHeader)))
}

func (g *Guard) Peer(r *http.Request) (netip.Addr, bool) {
	ip, err := netip.ParseAddr(r.Header.Get("X-Real-IP"))
	if err != nil || !ip.IsLoopback() || ip.Zone() != "" || r.Host != Host ||
		len(r.Header.Values("X-Real-IP")) != 1 || len(r.Header.Values("X-Forwarded-Proto")) != 1 ||
		r.Header.Get("X-Forwarded-Proto") != "https" || r.URL.RawQuery != "" || r.URL.RawPath != "" ||
		g.origin.Check(r) != nil {
		return netip.Addr{}, false
	}
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
		return netip.Addr{}, false
	}
	origins := r.Header.Values("Origin")
	if r.Method != http.MethodGet || len(origins) != 0 || r.Header.Get("Upgrade") != "" {
		if len(origins) != 1 || origins[0] != Origin {
			return netip.Addr{}, false
		}
	}
	return ip, true
}

func Headers(w http.ResponseWriter) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
	h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: blob:; media-src 'self' blob:; object-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
}
