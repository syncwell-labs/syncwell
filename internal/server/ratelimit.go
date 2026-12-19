package server

import (
	"bufio"
	"fmt"
	"math"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// tokenLimiter is a per-IP token bucket with an optional failure lockout. It
// is intentionally small and in-process: it protects a single node's admin and
// cluster endpoints, not a distributed edge.
type tokenLimiter struct {
	mu       sync.Mutex
	limit    int
	rate     float64 // tokens per second
	burst    float64
	maxFails int
	lockout  time.Duration
	states   map[string]*ipState
	now      func() time.Time
}

type ipState struct {
	tokens       float64
	last         time.Time
	failures     int
	blockedUntil time.Time
}

func newTokenLimiter(perMinute, burst, maxFails int, lockout time.Duration) *tokenLimiter {
	if perMinute < 0 {
		return nil
	}
	if perMinute == 0 {
		perMinute = 120
	}
	if burst <= 0 {
		burst = 30
	}
	if burst > perMinute {
		burst = perMinute
	}
	if maxFails <= 0 {
		maxFails = 10
	}
	if lockout <= 0 {
		lockout = 5 * time.Minute
	}
	return &tokenLimiter{
		limit:    perMinute,
		rate:     float64(perMinute) / 60,
		burst:    float64(burst),
		maxFails: maxFails,
		lockout:  lockout,
		states:   make(map[string]*ipState),
		now:      time.Now,
	}
}

type rateLimitResult struct {
	allowed      bool
	limit        int
	remaining    int
	resetSeconds int
	wait         time.Duration
}

// allowWithInfo consumes one token for ip and returns quota metadata for
// RateLimit-* response headers.
func (l *tokenLimiter) allowWithInfo(ip string) rateLimitResult {
	if l == nil {
		return rateLimitResult{allowed: true}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if s := l.blockedLocked(ip, now); s != nil {
		wait := s.blockedUntil.Sub(now)
		return rateLimitResult{
			allowed:      false,
			limit:        l.limit,
			remaining:    0,
			resetSeconds: ceilingSeconds(wait),
			wait:         wait,
		}
	}
	st := l.stateLocked(ip, now)
	if st.tokens >= 1 {
		st.tokens--
		rem := int(math.Floor(st.tokens))
		if rem < 0 {
			rem = 0
		}
		var reset int
		if st.tokens < l.burst {
			reset = ceilingSeconds(time.Duration((l.burst - st.tokens) / l.rate * float64(time.Second)))
		}
		return rateLimitResult{
			allowed:      true,
			limit:        l.limit,
			remaining:    rem,
			resetSeconds: reset,
		}
	}
	missing := 1 - st.tokens
	wait := time.Duration(missing / l.rate * float64(time.Second))
	return rateLimitResult{
		allowed:      false,
		limit:        l.limit,
		remaining:    0,
		resetSeconds: ceilingSeconds(wait),
		wait:         wait,
	}
}

// allow consumes one token for ip. It returns false and a suggested retry
// delay when the bucket is empty.
func (l *tokenLimiter) allow(ip string) (bool, time.Duration) {
	res := l.allowWithInfo(ip)
	return res.allowed, res.wait
}

func (l *tokenLimiter) blocked(ip string) (time.Duration, bool) {
	if l == nil {
		return 0, false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if s := l.blockedLocked(ip, now); s != nil {
		return s.blockedUntil.Sub(now), true
	}
	return 0, false
}

func (l *tokenLimiter) blockedLocked(ip string, now time.Time) *ipState {
	st := l.states[ip]
	if st == nil || st.blockedUntil.IsZero() || !now.Before(st.blockedUntil) {
		return nil
	}
	return st
}

// fail records an authentication failure and starts a lockout once the
// threshold is reached.
func (l *tokenLimiter) fail(ip string) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	st := l.stateLocked(ip, now)
	st.failures++
	if st.failures >= l.maxFails {
		st.blockedUntil = now.Add(l.lockout)
		st.failures = 0
	}
}

func (l *tokenLimiter) succeed(ip string) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if st := l.states[ip]; st != nil {
		st.failures = 0
	}
}

func (l *tokenLimiter) stateLocked(ip string, now time.Time) *ipState {
	st := l.states[ip]
	if st == nil {
		st = &ipState{tokens: l.burst, last: now}
		l.states[ip] = st
		l.maybePruneLocked(now)
		return st
	}
	elapsed := now.Sub(st.last).Seconds()
	if elapsed > 0 {
		st.tokens = math.Min(l.burst, st.tokens+elapsed*l.rate)
		st.last = now
	}
	return st
}

const (
	limiterPruneThreshold = 4096
	limiterMaxStates      = 16384
)

func (l *tokenLimiter) maybePruneLocked(now time.Time) {
	if len(l.states) < limiterPruneThreshold {
		return
	}
	cutoff := now.Add(-10 * time.Minute)
	for ip, st := range l.states {
		if st.last.Before(cutoff) && !st.blockedUntil.After(now) {
			delete(l.states, ip)
		}
	}
	// Under a spoofed-IP flood, expired entries may still be too numerous.
	// Bound the map hard; map iteration order is randomized, so this evicts
	// arbitrary (including new) entries rather than growing without limit.
	for len(l.states) >= limiterMaxStates {
		for ip := range l.states {
			delete(l.states, ip)
			break
		}
	}
}

// clientIP extracts the peer address. Forwarded headers are used only when the
// operator opts in, since an untrusted client can set them.
//
// X-Forwarded-For is parsed right-to-left: the rightmost entries were appended
// by the trusted proxies closest to us, so the client-controlled prefix on the
// left can never be trusted. proxyHops says how many trusted hops sit between
// us and the first untrusted address (1 for a single reverse proxy). A
// leftmost parse would let any client spoof its way past rate limits, lockouts,
// and CIDR allow-lists behind an appending proxy such as nginx's default
// $proxy_add_x_forwarded_for.
func (h *Hub) clientIP(r *http.Request) string {
	if h.cfg.TrustProxyHeaders {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			hops := h.cfg.ProxyHops
			if hops <= 0 {
				hops = 1
			}
			parts := strings.Split(xff, ",")
			// The rightmost `hops` entries were appended by the trusted proxies
			// closest to us; the first untrusted address (and thus the client)
			// is at len(parts)-hops. A leftmost parse would trust the
			// client-controlled prefix and let anyone spoof past rate limits,
			// lockouts, and CIDR allow-lists behind an appending proxy such as
			// nginx's default $proxy_add_x_forwarded_for.
			idx := len(parts) - hops
			if idx < 0 {
				idx = 0
			}
			if ip := strings.TrimSpace(parts[idx]); ip != "" {
				return ip
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func parseCIDRs(values []string) ([]*net.IPNet, error) {
	var nets []*net.IPNet
	for _, raw := range values {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		_, network, err := net.ParseCIDR(raw)
		if err != nil {
			return nil, err
		}
		nets = append(nets, network)
	}
	return nets, nil
}

func ipAllowed(ip string, allow []*net.IPNet) bool {
	if len(allow) == 0 {
		return true
	}
	parsed := net.ParseIP(ip)
	if parsed == nil {
		return false
	}
	for _, network := range allow {
		if network.Contains(parsed) {
			return true
		}
	}
	return false
}

func splitCSV(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

// Unwrap exposes the underlying writer to http.ResponseController.
func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// Hijack is required for websocket upgrades through middleware wrappers.
func (s *statusRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	h, ok := s.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, fmt.Errorf("response writer does not support hijacking")
	}
	return h.Hijack()
}

func (s *statusRecorder) Flush() {
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func setRateLimitHeaders(w http.ResponseWriter, res rateLimitResult) {
	if res.limit <= 0 {
		return
	}
	w.Header().Set("RateLimit-Limit", strconv.Itoa(res.limit))
	w.Header().Set("RateLimit-Remaining", strconv.Itoa(res.remaining))
	w.Header().Set("RateLimit-Reset", strconv.Itoa(res.resetSeconds))
}

func (h *Hub) enforceRateLimit(w http.ResponseWriter, r *http.Request, limiter *tokenLimiter, nets []*net.IPNet) (string, bool) {
	ip := h.clientIP(r)
	if !ipAllowed(ip, nets) {
		writeProblem(w, r, http.StatusForbidden, "Forbidden", "client IP is not in allowlist")
		return ip, false
	}
	res := limiter.allowWithInfo(ip)
	setRateLimitHeaders(w, res)
	if !res.allowed {
		w.Header().Set("Retry-After", retrySeconds(res.wait))
		writeProblem(w, r, http.StatusTooManyRequests, "Too Many Requests", "rate limit exceeded")
		return ip, false
	}
	return ip, true
}

// AdminHandler wraps an admin endpoint with allow-listing, per-IP rate
// limiting, and failure lockout.
func (h *Hub) AdminHandler(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip, ok := h.enforceRateLimit(w, r, h.adminLimiter, h.adminNets)
		if !ok {
			return
		}
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next(rec, r)
		switch {
		case rec.status == http.StatusUnauthorized:
			h.auditAdminFailure(r, ip)
			h.adminLimiter.fail(ip)
		case rec.status < http.StatusBadRequest:
			h.adminLimiter.succeed(ip)
		}
	})
}

// ClusterHandler wraps the node-to-node relay endpoint with allow-listing and
// rate limiting. The handler itself enforces the admin token (see
// ServeClusterEvent); this wrapper only adds transport-level guards.
func (h *Hub) ClusterHandler(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip, ok := h.enforceRateLimit(w, r, h.clusterLimiter, h.clusterNets)
		if !ok {
			return
		}
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next(rec, r)
		switch {
		case rec.status == http.StatusUnauthorized:
			h.clusterLimiter.fail(ip)
		case rec.status < http.StatusBadRequest:
			h.clusterLimiter.succeed(ip)
		}
	})
}

// WSHandler wraps the websocket upgrade path with a per-IP connection-attempt
// limiter. Without it, unlimited upgrade attempts translate into unlimited
// goroutine pairs and HMAC verifications before any per-client message limit
// can apply. Lockout is deliberately not used here: the failure signal is an
// HTTP status the handler may legitimately return, not an auth failure.
func (h *Hub) WSHandler(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := h.enforceRateLimit(w, r, h.wsLimiter, h.wsNets); !ok {
			return
		}
		next(w, r)
	})
}

func ceilingSeconds(wait time.Duration) int {
	secs := int(math.Ceil(wait.Seconds()))
	if secs < 1 {
		secs = 1
	}
	return secs
}

func retrySeconds(wait time.Duration) string {
	return strconv.Itoa(ceilingSeconds(wait))
}
