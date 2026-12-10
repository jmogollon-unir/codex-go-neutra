package exports

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"io"
	"strings"
	"testing"
	"time"

	"ticketflow/internal/models"
)

func sampleTickets() []models.Ticket {
	return []models.Ticket{{ID: 7, OrganizationID: 2, Title: "Correo no disponible", Description: "No puedo abrir el buzón", Priority: models.PriorityUrgent, Status: models.StatusInProgress, Category: "email", Tags: []string{"mail", "help"}, CreatedBy: 11, CreatedAt: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC), UpdatedAt: time.Date(2026, 12, 2, 11, 0, 0, 0, time.UTC)}}
}
func TestCSVContainsCompleteTicketRows(t *testing.T) {
	data, err := CSV(sampleTickets())
	if err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(bytes.NewReader(data)).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[1][2] != "Correo no disponible" || rows[1][5] != "en_progreso" || rows[1][7] != "mail;help" {
		t.Fatalf("unexpected CSV rows: %#v", rows)
	}
}
func TestPDFAndZIPExports(t *testing.T) {
	tickets := sampleTickets()
	pdf, err := PDF(tickets)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(pdf, []byte("%PDF-")) {
		t.Fatalf("invalid PDF header: %q", pdf[:min(10, len(pdf))])
	}
	archive, err := ZIP(tickets)
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		t.Fatal(err)
	}
	if len(zr.File) != 2 {
		t.Fatalf("ZIP files=%d", len(zr.File))
	}
	found := map[string]bool{}
	for _, f := range zr.File {
		found[f.Name] = true
		reader, e := f.Open()
		if e != nil {
			t.Fatal(e)
		}
		data, e := io.ReadAll(reader)
		reader.Close()
		if e != nil {
			t.Fatal(e)
		}
		if f.Name == "tickets.pdf" && !bytes.HasPrefix(data, []byte("%PDF-")) {
			t.Fatal("ZIP PDF member is invalid")
		}
		if f.Name == "tickets.csv" && !strings.Contains(string(data), "Correo no disponible") {
			t.Fatal("ZIP CSV member missing ticket")
		}
	}
	if !found["tickets.csv"] || !found["tickets.pdf"] {
		t.Fatalf("unexpected ZIP members: %v", found)
	}
}
func TestMonthlyCSV(t *testing.T) {
	agent := int64(5)
	data, err := MonthlyCSV([]models.MonthlyAgentReport{{Month: "2026-12", OrganizationID: 2, AgentID: &agent, AgentName: "Alex", Opened: 3, Closed: 1}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "2026-12,2,5,Alex,3,1") {
		t.Fatalf("monthly CSV=%s", data)
	}
}
