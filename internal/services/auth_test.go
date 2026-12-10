package services

import (
	"context"
	"database/sql"
	"fmt"
	"testing"
	"time"

	_ "modernc.org/sqlite"
	"ticketflow/internal/mail"
	"ticketflow/internal/repositories"
)

func testAuth(t *testing.T) (*Auth, *mail.Memory) {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	if err = repositories.Init(db); err != nil {
		t.Fatal(err)
	}
	m := mail.NewMemory()
	a := NewAuth(repositories.NewAuth(db), m, time.Hour, time.Hour)
	t.Cleanup(func() { db.Close() })
	return a, m
}
func TestRegisterLoginAuthenticateLogout(t *testing.T) {
	ctx := context.Background()
	a, _ := testAuth(t)
	u, err := a.Register(ctx, " User@Example.com ", "Ada", "correct-horse")
	if err != nil {
		t.Fatal(err)
	}
	if u.Email != "user@example.com" {
		t.Fatalf("email normalized: %s", u.Email)
	}
	if _, err = a.Login(ctx, u.Email, "bad-password"); err == nil {
		t.Fatal("expected invalid credentials")
	}
	session, err := a.Login(ctx, u.Email, "correct-horse")
	if err != nil {
		t.Fatal(err)
	}
	got, err := a.Authenticate(ctx, session.Token)
	if err != nil || got.ID != u.ID {
		t.Fatalf("authenticate: user=%+v err=%v", got, err)
	}
	if err = a.Logout(ctx, session.Token); err != nil {
		t.Fatal(err)
	}
	if _, err = a.Authenticate(ctx, session.Token); err == nil {
		t.Fatal("token remained valid after logout")
	}
}
func TestRecoveryCodeIsOneTime(t *testing.T) {
	ctx := context.Background()
	a, m := testAuth(t)
	_, err := a.Register(ctx, "ada@example.com", "Ada", "correct-horse")
	if err != nil {
		t.Fatal(err)
	}
	if err = a.RequestRecovery(ctx, "ada@example.com"); err != nil {
		t.Fatal(err)
	}
	messages := m.Messages()
	if len(messages) != 1 {
		t.Fatalf("got %d messages", len(messages))
	}
	var code string
	if _, err = fmt.Sscanf(messages[0].Body, "Código de recuperación: %s", &code); err != nil {
		t.Fatal(err)
	}
	if err = a.ResetPassword(ctx, "ada@example.com", code, "new-password"); err != nil {
		t.Fatal(err)
	}
	if err = a.ResetPassword(ctx, "ada@example.com", code, "another-password"); err == nil {
		t.Fatal("reused recovery code")
	}
	if _, err = a.Login(ctx, "ada@example.com", "new-password"); err != nil {
		t.Fatal("new password rejected:", err)
	}
}

func TestAccessTokenExpires(t *testing.T) {
	ctx := context.Background()
	a, _ := testAuth(t)
	if _, err := a.Register(ctx, "expiry@example.com", "Expiry", "correct-horse"); err != nil {
		t.Fatal(err)
	}
	result, err := a.Login(ctx, "expiry@example.com", "correct-horse")
	if err != nil {
		t.Fatal(err)
	}
	a.now = func() time.Time { return result.ExpiresAt }
	if _, err := a.Authenticate(ctx, result.Token); err == nil {
		t.Fatal("expired token remained valid")
	}
}
