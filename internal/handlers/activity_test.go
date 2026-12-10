package handlers

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"
	"ticketflow/internal/mail"
	"ticketflow/internal/repositories"
	"ticketflow/internal/services"
)

func TestAuditIsAdminOnlyAndNotificationsAreAuthenticated(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err = repositories.Init(db); err != nil {
		t.Fatal(err)
	}
	sender := mail.NewMemory()
	activity := services.NewActivity(repositories.NewActivity(db), sender, slog.New(slog.NewJSONHandler(io.Discard, nil)))
	auth := services.NewAuth(repositories.NewAuth(db), sender, time.Hour, time.Hour, activity)
	if err = auth.BootstrapGlobalAdmin(context.Background(), "admin@example.com", "Admin", "long-admin-password"); err != nil {
		t.Fatal(err)
	}
	admin, err := auth.Login(context.Background(), "admin@example.com", "long-admin-password")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = auth.Register(context.Background(), "client@example.com", "Client", "client-password"); err != nil {
		t.Fatal(err)
	}
	client, err := auth.Login(context.Background(), "client@example.com", "client-password")
	if err != nil {
		t.Fatal(err)
	}
	h := NewWithModules(auth, nil, nil, activity)
	adminAudit := httptest.NewRequest("GET", "/api/v1/audit", nil)
	adminAudit.Header.Set("Authorization", "Bearer "+admin.Token)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, adminAudit)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "auth.login") {
		t.Fatalf("admin audit status=%d body=%s", w.Code, w.Body)
	}
	clientAudit := httptest.NewRequest("GET", "/api/v1/audit", nil)
	clientAudit.Header.Set("Authorization", "Bearer "+client.Token)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, clientAudit)
	if w.Code != http.StatusForbidden {
		t.Fatalf("client audit status=%d body=%s", w.Code, w.Body)
	}
	clientNotifications := httptest.NewRequest("GET", "/api/v1/notifications", nil)
	clientNotifications.Header.Set("Authorization", "Bearer "+client.Token)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, clientNotifications)
	if w.Code != 200 || strings.TrimSpace(w.Body.String()) != "[]" {
		t.Fatalf("notifications status=%d body=%s", w.Code, w.Body)
	}
	page := httptest.NewRequest("GET", "/app/audit", nil)
	page.AddCookie(&http.Cookie{Name: "ticketflow_token", Value: admin.Token})
	w = httptest.NewRecorder()
	h.ServeHTTP(w, page)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Registro de auditoría") {
		t.Fatalf("admin audit page status=%d", w.Code)
	}
}
