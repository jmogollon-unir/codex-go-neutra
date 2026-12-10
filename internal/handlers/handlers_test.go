package handlers

import (
	"database/sql"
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

func TestAuthAPIAndWebPages(t *testing.T) {
	db, e := sql.Open("sqlite", ":memory:")
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if e = repositories.Init(db); e != nil {
		t.Fatal(e)
	}
	auth := services.NewAuth(repositories.NewAuth(db), mail.NewMemory(), time.Hour, time.Hour)
	h := New(auth)
	request := httptest.NewRequest("POST", "/api/v1/auth/register", strings.NewReader(`{"email":"a@example.com","name":"Ada","password":"correct-horse"}`))
	request.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, request)
	if w.Code != http.StatusCreated {
		t.Fatalf("register status=%d body=%s", w.Code, w.Body)
	}
	for _, path := range []string{"/app/register", "/app/login", "/app/recovery"} {
		w = httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 || !strings.Contains(w.Header().Get("Content-Type"), "text/html") {
			t.Errorf("%s status=%d content type=%s", path, w.Code, w.Header().Get("Content-Type"))
		}
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/auth/me", nil))
	if w.Code != 401 {
		t.Fatalf("unauthenticated me status=%d", w.Code)
	}
}
