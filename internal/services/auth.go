package services

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	netmail "net/mail"
	"strings"
	"time"

	"ticketflow/internal/mail"
	"ticketflow/internal/models"
	"ticketflow/internal/repositories"
)

var ErrEmailTaken = errors.New("email already registered")
var ErrCredentials = errors.New("invalid email or password")
var ErrUnauthenticated = errors.New("unauthenticated")
var ErrReset = errors.New("invalid or expired recovery code")

type Auth struct {
	repo              *repositories.Auth
	mail              mail.Sender
	activity          *Activity
	tokenTTL, codeTTL time.Duration
	now               func() time.Time
}
type LoginResult struct {
	Token     string      `json:"access_token"`
	TokenType string      `json:"token_type"`
	ExpiresAt time.Time   `json:"expires_at"`
	User      models.User `json:"user"`
}

func NewAuth(r *repositories.Auth, m mail.Sender, tokenTTL, codeTTL time.Duration, activity ...*Activity) *Auth {
	a := &Auth{repo: r, mail: m, tokenTTL: tokenTTL, codeTTL: codeTTL, now: time.Now}
	if len(activity) > 0 {
		a.activity = activity[0]
	}
	return a
}
func (a *Auth) Register(ctx context.Context, email, name, password string) (models.User, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	name = strings.TrimSpace(name)
	parsed, emailErr := netmail.ParseAddress(email)
	if emailErr != nil || parsed.Address != email || name == "" || len(password) < 8 {
		return models.User{}, errors.New("correo, nombre o contraseña no válidos (mínimo 8 caracteres)")
	}
	hash := passwordHash(password)
	u, err := a.repo.CreateUser(ctx, email, name, hash, a.now())
	if err != nil {
		if errors.Is(err, repositories.ErrDuplicate) {
			return models.User{}, ErrEmailTaken
		}
		return models.User{}, err
	}
	return u, nil
}
func (a *Auth) Login(ctx context.Context, email, password string) (LoginResult, error) {
	u, hash, err := a.repo.UserByEmail(ctx, strings.ToLower(strings.TrimSpace(email)))
	if err != nil || !u.Active || !passwordVerify(hash, password) {
		return LoginResult{}, ErrCredentials
	}
	raw := make([]byte, 32)
	if _, err = rand.Read(raw); err != nil {
		return LoginResult{}, err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	exp := a.now().Add(a.tokenTTL)
	if err = a.repo.CreateSession(ctx, models.Session{TokenHash: digest(token), UserID: u.ID, ExpiresAt: exp}); err != nil {
		return LoginResult{}, err
	}
	if a.activity != nil {
		if err = a.activity.Record(ctx, u, "auth.login", map[string]any{"email": u.Email}); err != nil {
			_ = a.repo.DeleteSession(ctx, digest(token))
			return LoginResult{}, err
		}
	}
	return LoginResult{token, "Bearer", exp, u}, nil
}

// BootstrapGlobalAdmin provisions the first global administrator from explicit startup configuration.
func (a *Auth) BootstrapGlobalAdmin(ctx context.Context, email, name, password string) error {
	user, _, err := a.repo.UserByEmail(ctx, strings.ToLower(strings.TrimSpace(email)))
	if err == nil {
		if user.Role == models.RoleGlobalAdmin {
			return nil
		}
		return errors.New("el correo del administrador inicial ya pertenece a otro usuario")
	}
	if !errors.Is(err, repositories.ErrNotFound) {
		return err
	}
	parsed, e := netmail.ParseAddress(email)
	if e != nil || parsed.Address != strings.ToLower(strings.TrimSpace(email)) || strings.TrimSpace(name) == "" || len(password) < 12 {
		return errors.New("configuración de administrador global inválida")
	}
	return a.repo.CreateGlobalAdmin(ctx, strings.ToLower(strings.TrimSpace(email)), strings.TrimSpace(name), passwordHash(password), a.now())
}
func (a *Auth) Authenticate(ctx context.Context, token string) (models.User, error) {
	if token == "" {
		return models.User{}, ErrUnauthenticated
	}
	u, err := a.repo.SessionUser(ctx, digest(token), a.now())
	if err != nil {
		return models.User{}, ErrUnauthenticated
	}
	return u, nil
}
func (a *Auth) Logout(ctx context.Context, token string) error {
	if token == "" {
		return nil
	}
	hash := digest(token)
	if a.activity != nil {
		if u, err := a.repo.SessionUser(ctx, hash, a.now()); err == nil {
			if err = a.activity.Record(ctx, u, "auth.logout", map[string]any{}); err != nil {
				return err
			}
		}
	}
	return a.repo.DeleteSession(ctx, hash)
}
func (a *Auth) RequestRecovery(ctx context.Context, email string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	u, _, err := a.repo.UserByEmail(ctx, email)
	if errors.Is(err, repositories.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	codeBytes := make([]byte, 24)
	if _, err = rand.Read(codeBytes); err != nil {
		return err
	}
	code := base64.RawURLEncoding.EncodeToString(codeBytes)
	if err = a.repo.SaveReset(ctx, u.ID, digest(code), a.now().Add(a.codeTTL)); err != nil {
		return err
	}
	return a.mail.Send(ctx, mail.Message{To: email, Subject: "Recuperación de contraseña de TicketFlow", Body: fmt.Sprintf("Código de recuperación: %s", code), CreatedAt: a.now()})
}
func (a *Auth) ResetPassword(ctx context.Context, email, code, password string) error {
	if len(password) < 8 {
		return errors.New("la contraseña debe tener al menos 8 caracteres")
	}
	err := a.repo.ConsumeReset(ctx, strings.ToLower(strings.TrimSpace(email)), digest(strings.TrimSpace(code)), passwordHash(password), a.now())
	if errors.Is(err, repositories.ErrNotFound) {
		return ErrReset
	}
	return err
}
func digest(s string) string {
	h := sha256.Sum256([]byte(s))
	return base64.RawURLEncoding.EncodeToString(h[:])
}

// passwordHash uses PBKDF2-HMAC-SHA256, keeping password derivation dependency-free.
func passwordHash(password string) string {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		panic(err)
	}
	const iterations = 120000
	dk := pbkdf2([]byte(password), salt, iterations, 32)
	return fmt.Sprintf("pbkdf2$%d$%s$%s", iterations, base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(dk))
}
func passwordVerify(encoded, password string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2" {
		return false
	}
	var iter int
	if _, err := fmt.Sscanf(parts[1], "%d", &iter); err != nil || iter < 1 {
		return false
	}
	saltText, keyText := parts[2], parts[3]
	salt, e1 := base64.RawStdEncoding.DecodeString(saltText)
	want, e2 := base64.RawStdEncoding.DecodeString(keyText)
	if e1 != nil || e2 != nil {
		return false
	}
	got := pbkdf2([]byte(password), salt, iter, len(want))
	return subtle.ConstantTimeCompare(got, want) == 1
}
func pbkdf2(password, salt []byte, iterations, length int) []byte {
	out := make([]byte, 0, length)
	for block := uint32(1); len(out) < length; block++ {
		mac := hmac.New(sha256.New, password)
		mac.Write(salt)
		mac.Write([]byte{byte(block >> 24), byte(block >> 16), byte(block >> 8), byte(block)})
		u := mac.Sum(nil)
		t := append([]byte(nil), u...)
		for i := 1; i < iterations; i++ {
			mac = hmac.New(sha256.New, password)
			mac.Write(u)
			u = mac.Sum(nil)
			for j := range t {
				t[j] ^= u[j]
			}
		}
		out = append(out, t...)
	}
	return out[:length]
}
