package auth

import (
	"context"
	"errors"
	"time"

	appcrypto "github.com/nayaccr/nyasub/internal/crypto"
	"github.com/nayaccr/nyasub/internal/database"
)

type User struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Role     string `json:"role"`
	Status   string `json:"status"`
}
type Session struct {
	User      User
	CSRFToken string
	ExpiresAt time.Time
}
type Sessions struct {
	DB  *database.DB
	Box *appcrypto.Box
	TTL time.Duration
}

func (s *Sessions) Login(ctx context.Context, username, password string) (cookie string, session Session, err error) {
	var passwordHash string
	err = s.DB.QueryRow(ctx, `SELECT id,username,password_hash,role,status FROM users WHERE username=$1`, username).Scan(&session.User.ID, &session.User.Username, &passwordHash, &session.User.Role, &session.User.Status)
	if err != nil || session.User.Status != "active" || !VerifyPassword(passwordHash, password) {
		return "", Session{}, errors.New("invalid username or password")
	}
	cookie, err = appcrypto.RandomToken(32)
	if err != nil {
		return "", Session{}, err
	}
	session.CSRFToken, err = appcrypto.RandomToken(24)
	if err != nil {
		return "", Session{}, err
	}
	if s.TTL == 0 {
		s.TTL = 7 * 24 * time.Hour
	}
	session.ExpiresAt = time.Now().Add(s.TTL)
	_, err = s.DB.Exec(ctx, `INSERT INTO sessions(user_id,token_hash,csrf_hash,expires_at) VALUES($1,$2,$3,$4)`, session.User.ID, s.Box.Digest([]byte(cookie)), s.Box.Digest([]byte(session.CSRFToken)), session.ExpiresAt)
	return cookie, session, err
}

func (s *Sessions) Resolve(ctx context.Context, cookie string) (Session, error) {
	if cookie == "" {
		return Session{}, errors.New("session is missing")
	}
	var result Session
	var csrfHash []byte
	err := s.DB.QueryRow(ctx, `SELECT u.id,u.username,u.role,u.status,se.csrf_hash,se.expires_at FROM sessions se JOIN users u ON u.id=se.user_id WHERE se.token_hash=$1 AND se.expires_at>now() AND u.status='active'`, s.Box.Digest([]byte(cookie))).Scan(&result.User.ID, &result.User.Username, &result.User.Role, &result.User.Status, &csrfHash, &result.ExpiresAt)
	if errors.Is(err, database.ErrNoRows) {
		return Session{}, errors.New("session is invalid or expired")
	}
	if err == nil {
		_, _ = s.DB.Exec(ctx, `UPDATE sessions SET last_seen_at=now() WHERE token_hash=$1 AND last_seen_at<now()-interval '5 minutes'`, s.Box.Digest([]byte(cookie)))
	}
	return result, err
}

func (s *Sessions) CheckSessionCSRF(ctx context.Context, cookie, csrf string) bool {
	var exists bool
	err := s.DB.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM sessions WHERE token_hash=$1 AND csrf_hash=$2 AND expires_at>now())`, s.Box.Digest([]byte(cookie)), s.Box.Digest([]byte(csrf))).Scan(&exists)
	return err == nil && exists
}

func (s *Sessions) Logout(ctx context.Context, cookie string) {
	if cookie != "" {
		_, _ = s.DB.Exec(ctx, `DELETE FROM sessions WHERE token_hash=$1`, s.Box.Digest([]byte(cookie)))
	}
}

func (s *Sessions) RevokeUserSessions(ctx context.Context, userID, exceptCookie string) error {
	if exceptCookie != "" && s.Box != nil {
		_, err := s.DB.Exec(ctx, `DELETE FROM sessions WHERE user_id=$1 AND token_hash<>$2`, userID, s.Box.Digest([]byte(exceptCookie)))
		return err
	}
	_, err := s.DB.Exec(ctx, `DELETE FROM sessions WHERE user_id=$1`, userID)
	return err
}
