package handlers

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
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
	tickets := services.NewTicketService(repositories.NewTickets(db), repositories.NewReports(db))
	month := time.Now().UTC().Format("2006-01")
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
	for _, format := range []string{"csv", "pdf", "zip"} {
		req := httptest.NewRequest("GET", "/api/v1/tickets/export", nil)
		req.URL.RawQuery = "format=" + format + "&filename=../filtered&q=printer"
		req.Header.Set("Authorization", "Bearer "+login.Token)
		w = httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != 200 {
			t.Fatalf("%s export status=%d body=%s", format, w.Code, w.Body)
		}
		if !strings.Contains(w.Header().Get("Content-Disposition"), "filtered."+format) {
			t.Errorf("unsafe or wrong filename: %s", w.Header().Get("Content-Disposition"))
		}
		switch format {
		case "csv":
			if !strings.Contains(w.Body.String(), "Printer offline") {
				t.Fatal("CSV export omitted filtered ticket")
			}
		case "pdf":
			if !bytes.HasPrefix(w.Body.Bytes(), []byte("%PDF-")) {
				t.Fatal("invalid PDF export")
			}
		case "zip":
			zr, e := zip.NewReader(bytes.NewReader(w.Body.Bytes()), int64(w.Body.Len()))
			if e != nil {
				t.Fatal(e)
			}
			if len(zr.File) != 2 {
				t.Fatalf("ZIP has %d members", len(zr.File))
			}
			for _, file := range zr.File {
				rc, e := file.Open()
				if e != nil {
					t.Fatal(e)
				}
				data, e := io.ReadAll(rc)
				rc.Close()
				if e != nil {
					t.Fatal(e)
				}
				if file.Name == "tickets.csv" && !strings.Contains(string(data), "Printer offline") {
					t.Fatal("ZIP CSV member missing filtered ticket")
				}
			}
		}
	}
	monthly := httptest.NewRequest("GET", "/api/v1/reports/monthly?month="+month, nil)
	monthly.Header.Set("Authorization", "Bearer "+login.Token)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, monthly)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "opened") {
		t.Fatalf("monthly report status=%d body=%s", w.Code, w.Body)
	}
	monthlyExport := httptest.NewRequest("GET", "/api/v1/reports/monthly/export?month="+month+"&filename=monthly-summary", nil)
	monthlyExport.Header.Set("Authorization", "Bearer "+login.Token)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, monthlyExport)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "month,organization_id") {
		t.Fatalf("monthly CSV status=%d body=%s", w.Code, w.Body)
	}
	countsReq := httptest.NewRequest("GET", "/api/v1/tickets/counts/by-status", nil)
	countsReq.Header.Set("Authorization", "Bearer "+login.Token)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, countsReq)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "abierto") {
		t.Fatalf("counts status=%d body=%s", w.Code, w.Body)
	}
	for _, tc := range []struct{ path, contains string }{{"/app/tickets", "Printer offline"}, {"/app/tickets/new", "Crear ticket"}, {"/app/tickets/1/edit", "Guardar"}, {"/app/exports", "Exportar tickets"}} {
		req := httptest.NewRequest("GET", tc.path, nil)
		req.AddCookie(&http.Cookie{Name: "ticketflow_token", Value: login.Token})
		w = httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != 200 || !strings.Contains(w.Body.String(), tc.contains) {
			t.Errorf("%s status=%d body=%s", tc.path, w.Code, w.Body.String())
		}
	}
	webExport := httptest.NewRequest("POST", "/app/exports", strings.NewReader("format=csv&filename=web-export&q=printer"))
	webExport.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	webExport.AddCookie(&http.Cookie{Name: "ticketflow_token", Value: login.Token})
	w = httptest.NewRecorder()
	h.ServeHTTP(w, webExport)
	if w.Code != 200 || !strings.Contains(w.Header().Get("Content-Disposition"), "web-export.csv") || !strings.Contains(w.Body.String(), "Printer offline") {
		t.Fatalf("web export status=%d headers=%v body=%s", w.Code, w.Header(), w.Body)
	}
}
