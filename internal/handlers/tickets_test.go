package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"
	"ticketflow/internal/mail"
	"ticketflow/internal/models"
	"ticketflow/internal/repositories"
	"ticketflow/internal/services"
)

func TestTicketAPIAndPanel(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err = repositories.Init(db); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	mailer := mail.NewMemory()
	auth := services.NewAuth(repositories.NewAuth(db), mailer, time.Hour, time.Hour)
	orgs := services.NewOrganizationService(repositories.NewOrganizations(db), mailer, time.Hour)
	org, err := orgs.Create(models.User{Role: models.RoleGlobalAdmin}, "Example")
	if err != nil {
		t.Fatal(err)
	}
	if err = orgs.Invite(ctx, models.User{Role: models.RoleGlobalAdmin}, org.ID, "client@example.com", models.RoleClient, "https://local"); err != nil {
		t.Fatal(err)
	}
	body := mailer.Messages()[0].Body
	token := strings.TrimPrefix(body, "Acepta la invitación en este enlace: ")
	invite, err := url.Parse(token)
	if err != nil {
		t.Fatal(err)
	}
	client, err := orgs.AcceptInvitation(ctx, invite.Query().Get("token"), "Client", "client-password")
	if err != nil {
		t.Fatal(err)
	}
	login, err := auth.Login(ctx, client.Email, "client-password")
	if err != nil {
		t.Fatal(err)
	}
	tickets := services.NewTicketService(repositories.NewTickets(db))
	h := NewWithModules(auth, orgs, tickets)
	create := httptest.NewRequest("POST", "/api/v1/tickets", strings.NewReader(`{"title":"Printer offline","description":"The printer is unreachable","priority":"alta","category":"hardware","tags":["office","printer"]}`))
	create.Header.Set("Authorization", "Bearer "+login.Token)
	create.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, create)
	if w.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", w.Code, w.Body)
	}
	var ticket models.Ticket
	if err = json.Unmarshal(w.Body.Bytes(), &ticket); err != nil {
		t.Fatal(err)
	}
	listReq := httptest.NewRequest("GET", "/api/v1/tickets?q=printer&tag=office&priority=alta", nil)
	listReq.Header.Set("Authorization", "Bearer "+login.Token)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, listReq)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Printer offline") {
		t.Fatalf("list status=%d body=%s", w.Code, w.Body)
	}
	countsReq := httptest.NewRequest("GET", "/api/v1/tickets/counts/by-status", nil)
	countsReq.Header.Set("Authorization", "Bearer "+login.Token)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, countsReq)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "abierto") {
		t.Fatalf("counts status=%d body=%s", w.Code, w.Body)
	}
	for _, tc := range []struct{ path, contains string }{{"/app/tickets", "Printer offline"}, {"/app/tickets/new", "Crear ticket"}, {"/app/tickets/1/edit", "Guardar"}} {
		req := httptest.NewRequest("GET", tc.path, nil)
		req.AddCookie(&http.Cookie{Name: "ticketflow_token", Value: login.Token})
		w = httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != 200 || !strings.Contains(w.Body.String(), tc.contains) {
			t.Errorf("%s status=%d body=%s", tc.path, w.Code, w.Body.String())
		}
	}
}
