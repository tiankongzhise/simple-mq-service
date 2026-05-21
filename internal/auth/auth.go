package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

var (
	ErrInvalidInvite       = errors.New("邀请码无效")
	ErrEmailAlreadyExists  = errors.New("邮箱已注册")
	ErrInvalidCredentials  = errors.New("邮箱或密码错误")
	ErrInvalidSession      = errors.New("登录会话无效")
	ErrUnauthenticated     = errors.New("未登录")
	ErrPasswordTooShort    = errors.New("密码长度至少需要 8 位")
	ErrEmailInvalid        = errors.New("邮箱格式无效")
	ErrSessionTokenInvalid = errors.New("会话令牌无效")
)

type Service struct {
	db            *sql.DB
	inviteCode    string
	sessionSecret []byte
	now           func() time.Time
}

type User struct {
	ID        string    `json:"id"`
	TenantID  string    `json:"tenant_id"`
	Email     string    `json:"email"`
	CreatedAt time.Time `json:"created_at"`
}

type Session struct {
	ID        string
	User      User
	ExpiresAt time.Time
}

func NewService(db *sql.DB, inviteCode, sessionSecret string) *Service {
	return &Service{
		db:            db,
		inviteCode:    inviteCode,
		sessionSecret: []byte(sessionSecret),
		now:           time.Now,
	}
}

func (s *Service) Register(ctx context.Context, email, password, inviteCode string) (User, error) {
	email = normalizeEmail(email)
	if !strings.Contains(email, "@") {
		return User{}, ErrEmailInvalid
	}
	if len(password) < 8 {
		return User{}, ErrPasswordTooShort
	}
	if inviteCode == "" || !hmac.Equal([]byte(inviteCode), []byte(s.inviteCode)) {
		return User{}, ErrInvalidInvite
	}

	passwordHash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return User{}, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return User{}, err
	}
	defer rollback(tx)

	var tenantID string
	if err := tx.QueryRowContext(ctx, `INSERT INTO tenants (name) VALUES ($1) RETURNING id`, email).Scan(&tenantID); err != nil {
		return User{}, err
	}

	var user User
	err = tx.QueryRowContext(ctx, `
		INSERT INTO users (tenant_id, email, password_hash)
		VALUES ($1, $2, $3)
		RETURNING id, tenant_id, email, created_at
	`, tenantID, email, string(passwordHash)).Scan(&user.ID, &user.TenantID, &user.Email, &user.CreatedAt)
	if err != nil {
		if isUniqueViolation(err) {
			return User{}, ErrEmailAlreadyExists
		}
		return User{}, err
	}

	if err := tx.Commit(); err != nil {
		return User{}, err
	}
	return user, nil
}

func (s *Service) Login(ctx context.Context, email, password string) (Session, string, error) {
	email = normalizeEmail(email)

	var user User
	var passwordHash string
	err := s.db.QueryRowContext(ctx, `
		SELECT id, tenant_id, email, password_hash, created_at
		FROM users
		WHERE email = $1
	`, email).Scan(&user.ID, &user.TenantID, &user.Email, &passwordHash, &user.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Session{}, "", ErrInvalidCredentials
	}
	if err != nil {
		return Session{}, "", err
	}
	if err := bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(password)); err != nil {
		return Session{}, "", ErrInvalidCredentials
	}

	expiresAt := s.now().Add(24 * time.Hour)
	var sessionID string
	if err := s.db.QueryRowContext(ctx, `
		INSERT INTO sessions (user_id, expires_at)
		VALUES ($1, $2)
		RETURNING id
	`, user.ID, expiresAt).Scan(&sessionID); err != nil {
		return Session{}, "", err
	}

	token := s.SignSessionID(sessionID)
	return Session{ID: sessionID, User: user, ExpiresAt: expiresAt}, token, nil
}

func (s *Service) Authenticate(ctx context.Context, token string) (Session, error) {
	sessionID, err := s.VerifySessionToken(token)
	if err != nil {
		return Session{}, err
	}

	var session Session
	err = s.db.QueryRowContext(ctx, `
		SELECT s.id, s.expires_at, u.id, u.tenant_id, u.email, u.created_at
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.id = $1 AND s.expires_at > now()
	`, sessionID).Scan(
		&session.ID,
		&session.ExpiresAt,
		&session.User.ID,
		&session.User.TenantID,
		&session.User.Email,
		&session.User.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Session{}, ErrInvalidSession
	}
	if err != nil {
		return Session{}, err
	}
	return session, nil
}

func (s *Service) Logout(ctx context.Context, token string) error {
	sessionID, err := s.VerifySessionToken(token)
	if err != nil {
		return nil
	}
	_, err = s.db.ExecContext(ctx, `DELETE FROM sessions WHERE id = $1`, sessionID)
	return err
}

func (s *Service) SignSessionID(sessionID string) string {
	mac := hmac.New(sha256.New, s.sessionSecret)
	_, _ = mac.Write([]byte(sessionID))
	signature := mac.Sum(nil)
	raw := sessionID + "." + base64.RawURLEncoding.EncodeToString(signature)
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

func (s *Service) VerifySessionToken(token string) (string, error) {
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return "", ErrSessionTokenInvalid
	}
	sessionID, signature, ok := strings.Cut(string(raw), ".")
	if !ok || sessionID == "" || signature == "" {
		return "", ErrSessionTokenInvalid
	}

	expected := s.SignSessionID(sessionID)
	if !hmac.Equal([]byte(token), []byte(expected)) {
		return "", ErrSessionTokenInvalid
	}
	return sessionID, nil
}

func (s *Service) UserByID(ctx context.Context, userID string) (User, error) {
	var user User
	err := s.db.QueryRowContext(ctx, `
		SELECT id, tenant_id, email, created_at
		FROM users
		WHERE id = $1
	`, userID).Scan(&user.ID, &user.TenantID, &user.Email, &user.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrUnauthenticated
	}
	if err != nil {
		return User{}, err
	}
	return user, nil
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func rollback(tx *sql.Tx) {
	_ = tx.Rollback()
}

func isUniqueViolation(err error) bool {
	return strings.Contains(err.Error(), "SQLSTATE 23505")
}

func ErrorCode(err error) string {
	switch {
	case errors.Is(err, ErrInvalidInvite):
		return "invalid_invite"
	case errors.Is(err, ErrEmailAlreadyExists):
		return "email_exists"
	case errors.Is(err, ErrInvalidCredentials):
		return "invalid_credentials"
	case errors.Is(err, ErrUnauthenticated), errors.Is(err, ErrInvalidSession), errors.Is(err, ErrSessionTokenInvalid):
		return "unauthenticated"
	case errors.Is(err, ErrPasswordTooShort), errors.Is(err, ErrEmailInvalid):
		return "invalid_request"
	default:
		return "internal_error"
	}
}

func PublicMessage(err error) string {
	switch {
	case errors.Is(err, ErrInvalidInvite),
		errors.Is(err, ErrEmailAlreadyExists),
		errors.Is(err, ErrInvalidCredentials),
		errors.Is(err, ErrUnauthenticated),
		errors.Is(err, ErrInvalidSession),
		errors.Is(err, ErrPasswordTooShort),
		errors.Is(err, ErrEmailInvalid):
		return err.Error()
	default:
		return "内部错误"
	}
}
