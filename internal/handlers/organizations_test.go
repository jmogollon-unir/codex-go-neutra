package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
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

func TestOrganizationAPIRequiresGlobalRoleAndInvites(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err = repositories.Init(db); err != nil {
		t.Fatal(err)
	}
	mailer := mail.NewMemory()
	auth := services.NewAuth(repositories.NewAuth(db), mailer, time.Hour, time.Hour)
	if err = auth.BootstrapGlobalAdmin(context.Background(), "root@example.com", "Root Admin", "very-secure-password"); err != nil {
		t.Fatal(err)
	}
	orgs := services.NewOrganizationService(repositories.NewOrganizations(db), mailer, time.Hour)
	h := New(auth, orgs)
	login := httptest.NewRecorder()
	h.ServeHTTP(login, httptest.NewRequest("POST", "/api/v1/auth/login", strings.NewReader(`{"email":"root@example.com","password":"very-secure-password"}`)))
	if login.Code != 200 {
		t.Fatalf("admin login=%d %s", login.Code, login.Body)
	}
	var session struct {
		Token string `json:"access_token"`
	}
	if err = json.Unmarshal(login.Body.Bytes(), &session); err != nil {
		t.Fatal(err)
	}
	create := httptest.NewRequest("POST", "/api/v1/organizations", strings.NewReader(`{"name":"Example"}`))
	create.Header.Set("Authorization", "Bearer "+session.Token)
	create.Header.Set("Content-Type", "application/json")
	created := httptest.NewRecorder()
	h.ServeHTTP(created, create)
	if created.Code != http.StatusCreated {
		t.Fatalf("create org=%d %s", created.Code, created.Body)
	}
	client := httptest.NewRecorder()
	h.ServeHTTP(client, httptest.NewRequest("POST", "/api/v1/auth/register", strings.NewReader(`{"email":"client@example.com","name":"Client","password":"client-password"}`)))
	if client.Code != 201 {
		t.Fatalf("register client=%d", client.Code)
	}
	clogin := httptest.NewRecorder()
	h.ServeHTTP(clogin, httptest.NewRequest("POST", "/api/v1/auth/login", strings.NewReader(`{"email":"client@example.com","password":"client-password"}`)))
	var cs struct {
		Token string `json:"access_token"`
	}
	if err = json.Unmarshal(clogin.Body.Bytes(), &cs); err != nil {
		t.Fatal(err)
	}
	denied := httptest.NewRequest("POST", "/api/v1/organizations", strings.NewReader(`{"name":"Nope"}`))
	denied.Header.Set("Authorization", "Bearer "+cs.Token)
	denied.Header.Set("Content-Type", "application/json")
	dw := httptest.NewRecorder()
	h.ServeHTTP(dw, denied)
	if dw.Code != http.StatusForbidden {
		t.Fatalf("client create status=%d", dw.Code)
	}
}
