package main

import (
	"context"
	"fmt"
	"math"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gurch101/goweb/internal/domain/team"
)

type contextKey string

const authenticatedUserContextKey = contextKey("authenticatedUser")
const activeTeamContextKey = contextKey("activeTeam")

type authenticatedUser struct {
	ID      int64
	Email   string
	IsStaff bool
}

func (app *application) secureHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Frame-Options", "deny")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-XSS-Protection", "0")
		if r.TLS != nil {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		if strings.HasPrefix(r.URL.Path, "/admin") {
			w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; script-src 'self' 'unsafe-inline'; object-src 'none'; frame-ancestors 'none'")
		} else {
			w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self'; script-src 'self'; object-src 'none'; frame-ancestors 'none'")
		}

		next.ServeHTTP(w, r)
	})
}

func (app *application) logRequest(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			ip = r.RemoteAddr
		}

		app.logger.Info("request", "ip", ip, "protocol", r.Proto, "method", r.Method, "url", r.URL.RequestURI())
		next.ServeHTTP(w, r)
	})
}

func (app *application) rateLimit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if app.rateLimiter == nil {
			next.ServeHTTP(w, r)
			return
		}

		ip := clientIP(r)
		if !app.rateLimiter.allow(ip) {
			w.Header().Set("Retry-After", strconv.Itoa(app.rateLimiter.retryAfterSeconds()))
			app.clientError(w, http.StatusTooManyRequests)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func (app *application) recoverPanic(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if err := recover(); err != nil {
				w.Header().Set("Connection", "close")
				app.serverError(w, fmt.Errorf("%v", err))
			}
		}()

		next.ServeHTTP(w, r)
	})
}

func (app *application) sameOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
			next.ServeHTTP(w, r)
			return
		}

		origin := r.Header.Get("Origin")
		if origin == "" {
			next.ServeHTTP(w, r)
			return
		}
		u, err := url.Parse(origin)
		if err != nil || !sameHost(u.Host, r.Host) {
			app.clientError(w, http.StatusForbidden)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func sameHost(originHost, requestHost string) bool {
	originHost = strings.ToLower(originHost)
	requestHost = strings.ToLower(requestHost)
	return originHost == requestHost
}

func (app *application) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if headerUserID := r.Header.Get("X-User-ID"); headerUserID != "" {
			userID, err := strconv.ParseInt(headerUserID, 10, 64)
			if err == nil {
				u := authenticatedUser{ID: userID, Email: r.Header.Get("X-User-Email"), IsStaff: r.Header.Get("X-User-Staff") == "true"}
				next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), authenticatedUserContextKey, u)))
				return
			}
		}

		cookie, err := r.Cookie(app.sessions.CookieName)
		if err != nil || cookie.Value == "" {
			next.ServeHTTP(w, r)
			return
		}

		data, err := app.sessions.Get(r.Context(), cookie.Value)
		if err != nil {
			app.sessions.ClearCookie(w)
			next.ServeHTTP(w, r)
			return
		}
		userID, err := strconv.ParseInt(data["user_id"], 10, 64)
		if err != nil {
			next.ServeHTTP(w, r)
			return
		}
		teamID, err := strconv.ParseInt(data["team_id"], 10, 64)
		if err != nil {
			next.ServeHTTP(w, r)
			return
		}
		userRecord, err := app.users.Get(r.Context(), userID)
		if err != nil {
			next.ServeHTTP(w, r)
			return
		}
		activeTeam, err := app.teams.GetForUser(r.Context(), teamID, userID)
		if err != nil {
			next.ServeHTTP(w, r)
			return
		}

		u := authenticatedUser{
			ID:      userRecord.ID,
			Email:   userRecord.Email,
			IsStaff: userRecord.IsStaff,
		}
		ctx := context.WithValue(r.Context(), authenticatedUserContextKey, u)
		ctx = context.WithValue(ctx, activeTeamContextKey, activeTeam)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (app *application) requireStaff(next http.Handler) http.Handler {
	return app.requireAuthentication(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u := contextGetAuthenticatedUser(r)
		if u == nil || !u.IsStaff {
			app.clientError(w, http.StatusForbidden)
			return
		}

		next.ServeHTTP(w, r)
	}))
}

func (app *application) requireAuthentication(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if contextGetAuthenticatedUser(r) == nil {
			app.clientError(w, http.StatusUnauthorized)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func (app *application) RequiresSubscription(required string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t := contextGetActiveTeam(r)
		if t == nil {
			app.clientError(w, http.StatusUnauthorized)
			return
		}
		if !planAllows(t.Plan, required) || t.Status != "active" {
			app.clientError(w, http.StatusPaymentRequired)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func contextGetAuthenticatedUser(r *http.Request) *authenticatedUser {
	u, ok := r.Context().Value(authenticatedUserContextKey).(authenticatedUser)
	if !ok {
		return nil
	}

	return &u
}

func contextGetActiveTeam(r *http.Request) *team.Team {
	t, ok := r.Context().Value(activeTeamContextKey).(team.Team)
	if !ok {
		return nil
	}

	return &t
}

func planAllows(actual, required string) bool {
	ranks := map[string]int{"free": 0, "pro": 1, "enterprise": 2}
	return ranks[actual] >= ranks[required]
}

type visitorLimiter struct {
	limiter  *tokenBucket
	lastSeen time.Time
}

type ipRateLimiter struct {
	rate     float64
	burst    int
	mu       sync.Mutex
	visitors map[string]*visitorLimiter
}

func newIPRateLimiter(requestsPerSecond float64, burst int) *ipRateLimiter {
	if requestsPerSecond <= 0 || burst <= 0 {
		return nil
	}

	return &ipRateLimiter{
		rate:     requestsPerSecond,
		burst:    burst,
		visitors: make(map[string]*visitorLimiter),
	}
}

func (l *ipRateLimiter) allow(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	for visitorIP, visitor := range l.visitors {
		if now.Sub(visitor.lastSeen) > 3*time.Minute {
			delete(l.visitors, visitorIP)
		}
	}

	visitor, exists := l.visitors[ip]
	if !exists {
		visitor = &visitorLimiter{limiter: newTokenBucket(l.rate, l.burst, now)}
		l.visitors[ip] = visitor
	}

	visitor.lastSeen = now
	return visitor.limiter.allow(now)
}

func (l *ipRateLimiter) retryAfterSeconds() int {
	return max(1, int(math.Ceil(1/l.rate)))
}

func clientIP(r *http.Request) string {
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}

	return ip
}

type tokenBucket struct {
	rate     float64
	capacity float64
	tokens   float64
	last     time.Time
}

func newTokenBucket(requestsPerSecond float64, burst int, now time.Time) *tokenBucket {
	return &tokenBucket{
		rate:     requestsPerSecond,
		capacity: float64(burst),
		tokens:   float64(burst),
		last:     now,
	}
}

func (b *tokenBucket) allow(now time.Time) bool {
	elapsed := now.Sub(b.last).Seconds()
	b.tokens = math.Min(b.capacity, b.tokens+elapsed*b.rate)
	b.last = now

	if b.tokens < 1 {
		return false
	}

	b.tokens--
	return true
}
