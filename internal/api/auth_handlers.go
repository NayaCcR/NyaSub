package api

import (
	"net/http"
	"time"

	"github.com/nayaccr/nyasub/internal/auth"
)

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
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

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) {
	var input struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if input.CurrentPassword == "" || input.NewPassword == "" {
		problem(w, http.StatusBadRequest, "current password and new password are required")
		return
	}
	user := currentUser(r)
	var currentHash string
	if err := s.DB.QueryRow(r.Context(), `SELECT password_hash FROM users WHERE id=$1 AND status='active'`, user.ID).Scan(&currentHash); err != nil {
		problem(w, http.StatusUnauthorized, "account is unavailable")
		return
	}
	if !auth.VerifyPassword(currentHash, input.CurrentPassword) {
		problem(w, http.StatusBadRequest, "current password is incorrect")
		return
	}
	newHash, err := auth.HashPassword(input.NewPassword)
	if err != nil {
		problem(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, err := s.DB.Exec(r.Context(), `UPDATE users SET password_hash=$2,updated_at=now() WHERE id=$1`, user.ID, newHash); err != nil {
		problem(w, http.StatusInternalServerError, "could not update password")
		return
	}
	if s.Sessions != nil {
		cookieVal := ""
		if c, err := r.Cookie(sessionCookie); err == nil {
			cookieVal = c.Value
		}
		_ = s.Sessions.RevokeUserSessions(r.Context(), user.ID, cookieVal)
	}
	s.audit(r, "auth.password.change", "user", user.ID, nil)
	w.WriteHeader(http.StatusNoContent)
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
