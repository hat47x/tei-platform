// Package vmfence protects the private OIDC edge. Plain Gate requires an
// external lifecycle controller. Guarded also checks a live generation
// outside the snapshot on every exchange, including the callback.
package vmfence

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"sync"
	"time"
)

type binding struct {
	name, value, generation string
	expires                 time.Time
}

// Gate starts closed. Each public cookie is a handle known only to this
// incarnation. Even pending authorization code exchanges are fenced.
type Gate struct {
	generation func(context.Context) string
	lifecycle  sync.RWMutex
	next       http.Handler
	mu         sync.Mutex
	handles    map[string]binding
}

// Guarded requires a fresh authoritative read. Empty means unavailable.
// Return only the handler so callers cannot accidentally re-admit it unguarded.
func Guarded(next http.Handler, read func(context.Context) string) http.Handler {
	g := &Gate{generation: read}
	if read != nil {
		g.Admit(next)
	}
	return g
}

func (g *Gate) current(ctx context.Context) string {
	if g.generation == nil {
		return "controlled"
	}
	return g.generation(ctx)
}

// Fence waits for admitted exchanges to finish before the controller
// touches guest state. On timeout the controller must keep it isolated.
func (g *Gate) Fence() {
	g.lifecycle.Lock()
	defer g.lifecycle.Unlock()
	g.next = nil
	g.handles = nil
}

// Admit installs the private transport with an empty set of handles.
// The transport must preserve the public Host and never retry mutations.
func (g *Gate) Admit(next http.Handler) {
	g.lifecycle.Lock()
	defer g.lifecycle.Unlock()
	g.handles = make(map[string]binding)
	g.next = next
}

func protected(name string) bool { return name == "tei_session" || name == "tei_login" }

func refuse(w http.ResponseWriter, status int) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(`{"status":"rejected","code":"HOST_REFUSED"}`))
}

func (g *Gate) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	g.lifecycle.RLock()
	defer g.lifecycle.RUnlock()
	if g.next == nil {
		refuse(w, 503)
		return
	}
	generation := g.current(r.Context())
	if generation == "" {
		refuse(w, 503)
		return
	}
	req := r.Clone(r.Context())
	req.Header.Del("Cookie")
	seen := map[string]bool{}
	for _, c := range r.Cookies() {
		if !protected(c.Name) {
			continue
		}
		if seen[c.Name] {
			refuse(w, 401)
			return
		}
		seen[c.Name] = true
		g.mu.Lock()
		b := g.handles[c.Value]
		g.mu.Unlock()
		if b.name == c.Name && b.generation == generation && time.Now().Before(b.expires) {
			req.AddCookie(&http.Cookie{Name: c.Name, Value: b.value})
		}
	}
	if (r.Method == "POST" && reqCookie(req, "tei_session") == "") || (r.URL.Path == "/callback" && reqCookie(req, "tei_login") == "") {
		refuse(w, 401)
		return
	}
	out := &response{ResponseWriter: w, g: g, ctx: r.Context(), generation: generation}
	g.next.ServeHTTP(out, req)
	if !out.sent {
		out.WriteHeader(200)
	}
}

func reqCookie(r *http.Request, key string) string {
	c, err := r.Cookie(key)
	if err != nil {
		return ""
	}
	return c.Value
}

// Never expose the guest's own cookie, even if rewriting fails.
type response struct {
	ctx        context.Context
	generation string
	http.ResponseWriter
	g            *Gate
	sent, failed bool
}

func (w *response) WriteHeader(code int) {
	if w.sent {
		return
	}
	w.sent = true
	h := w.Header()
	// The caller may already have committed. Do not report a known refusal.
	if w.g.current(w.ctx) != w.generation {
		clear(h)
		w.failed = true
		h.Set("Cache-Control", "no-store")
		w.ResponseWriter.WriteHeader(502)
		return
	}
	values := h.Values("Set-Cookie")
	h.Del("Set-Cookie")
	if len(values) > 0 {
		if !w.g.issue(h, values, w.generation) {
			clear(h)
			w.failed = true
			refuse(w.ResponseWriter, 503)
			return
		}
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *response) Write(p []byte) (int, error) {
	if !w.sent {
		w.WriteHeader(200)
	}
	if w.failed {
		return len(p), nil
	}
	return w.ResponseWriter.Write(p)
}
func (g *Gate) issue(h http.Header, values []string, generation string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := time.Now()
	for k, b := range g.handles {
		if !now.Before(b.expires) {
			delete(g.handles, k)
		}
	}
	for _, v := range values {
		c, err := http.ParseSetCookie(v)
		if err != nil || !protected(c.Name) {
			return false
		}
		if c.Value != "" {
			if len(g.handles) >= 8192 || !c.Expires.After(now) {
				return false
			}
			var nonce [32]byte
			rand.Read(nonce[:])
			handle := base64.RawURLEncoding.EncodeToString(nonce[:])
			g.handles[handle] = binding{c.Name, c.Value, generation, c.Expires}
			c.Value = handle
		}
		h.Add("Set-Cookie", c.String())
	}
	return true
}
