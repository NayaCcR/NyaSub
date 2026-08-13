package api

import (
	"net/http"
	"time"
)

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	if !s.validOrigin(r) {
		problem(w, http.StatusForbidden, "request origin is not allowed")
		return
	}
	if !s.validOrigin(r) {
		problem(w, http.StatusForbidden, "request origin is not allowed")
		return
	}
	if !s.loginLimiter.Allow(clientIP(r)) {
		w.Header().Set("Retry-After", "900")
		problem(w, http.StatusTooManyRequests, "too many login attempts")
		return
	}
	var input struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	cookieValue, session, err := s.Sessions.Login(r.Context(), input.Username, input.Password)
	if err != nil {
		problem(w, http.StatusUnauthorized, "invalid username or password")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: cookieValue, Path: "/", Expires: session.ExpiresAt, MaxAge: int(time.Until(session.ExpiresAt).Seconds()), HttpOnly: true, Secure: s.SecureCookies, SameSite: http.SameSiteLaxMode})
	http.SetCookie(w, &http.Cookie{Name: csrfCookie, Value: session.CSRFToken, Path: "/", Expires: session.ExpiresAt, MaxAge: int(time.Until(session.ExpiresAt).Seconds()), HttpOnly: false, Secure: s.SecureCookies, SameSite: http.SameSiteLaxMode})
	writeJSON(w, http.StatusOK, map[string]any{"user": session.User, "csrf_token": session.CSRFToken})
}

func (s *Server) session(w http.ResponseWriter, r *http.Request) {
	csrf, _ := r.Cookie(csrfCookie)
	token := ""
	if csrf != nil {
		token = csrf.Value
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": currentUser(r), "csrf_token": token})
}
func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	cookie, _ := r.Cookie(sessionCookie)
	if cookie != nil {
		s.Sessions.Logout(r.Context(), cookie.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Path: "/", MaxAge: -1, HttpOnly: true, Secure: s.SecureCookies, SameSite: http.SameSiteLaxMode})
	http.SetCookie(w, &http.Cookie{Name: csrfCookie, Path: "/", MaxAge: -1, Secure: s.SecureCookies, SameSite: http.SameSiteLaxMode})
	w.WriteHeader(http.StatusNoContent)
}
