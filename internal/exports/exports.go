package exports

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"codeberg.org/go-pdf/fpdf"
	"ticketflow/internal/models"
)

var pdfMu sync.Mutex

func CSV(tickets []models.Ticket) ([]byte, error) {
	var b bytes.Buffer
	w := csv.NewWriter(&b)
	if err := w.Write([]string{"id", "organization_id", "title", "description", "priority", "status", "category", "tags", "created_by", "assigned_agent_id", "created_at", "updated_at"}); err != nil {
		return nil, err
	}
	for _, t := range tickets {
		agent := ""
		if t.AssignedAgentID != nil {
			agent = strconv.FormatInt(*t.AssignedAgentID, 10)
		}
		row := []string{strconv.FormatInt(t.ID, 10), strconv.FormatInt(t.OrganizationID, 10), safeCSV(t.Title), safeCSV(t.Description), string(t.Priority), string(t.Status), safeCSV(t.Category), strings.Join(t.Tags, ";"), strconv.FormatInt(t.CreatedBy, 10), agent, t.CreatedAt.UTC().Format("2006-01-02T15:04:05Z07:00"), t.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z07:00")}
		if err := w.Write(row); err != nil {
			return nil, err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
func safeCSV(s string) string {
	leading := strings.TrimLeft(s, " \t\r\n")
	if leading != "" && strings.ContainsRune("=+-@", rune(leading[0])) {
		return "'" + s
	}
	return s
}

func PDF(tickets []models.Ticket) ([]byte, error) {
	pdfMu.Lock()
	defer pdfMu.Unlock()
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(12, 12, 12)
	pdf.SetAutoPageBreak(true, 14)
	pdf.AddPage()
	pdf.SetFont("Arial", "B", 15)
	pdf.CellFormat(0, 10, "TicketFlow - Resumen de tickets", "", 1, "L", false, 0, "")
	pdf.SetFont("Arial", "", 9)
	pdf.CellFormat(0, 7, fmt.Sprintf("Tickets incluidos: %d", len(tickets)), "", 1, "L", false, 0, "")
	pdf.Ln(2)
	for _, t := range tickets {
		line := fmt.Sprintf("#%d  %s | Estado: %s | Prioridad: %s | Fecha: %s", t.ID, t.Title, t.Status, t.Priority, t.CreatedAt.UTC().Format("2006-01-02 15:04 UTC"))
		pdf.MultiCell(0, 6, pdfText(line), "", "L", false)
		pdf.Ln(1)
	}
	var b bytes.Buffer
	if err := pdf.Output(&b); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
func pdfText(s string) string {
	data := make([]byte, 0, len(s))
	for _, r := range s {
		if r < 0x20 && r != '\n' && r != '\t' {
			data = append(data, ' ')
			continue
		}
		if r <= 0xff {
			data = append(data, byte(r))
			continue
		}
		switch r {
		case '€':
			data = append(data, 0x80)
		case '–', '—':
			data = append(data, '-')
		case '’', '‘':
			data = append(data, '\'')
		case '“', '”':
			data = append(data, '"')
		case '…':
			data = append(data, '.')
		default:
			data = append(data, '?')
		}
	}
	return string(data)
}

func ZIP(tickets []models.Ticket) ([]byte, error) {
	csvBytes, err := CSV(tickets)
	if err != nil {
		return nil, err
	}
	pdfBytes, err := PDF(tickets)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for _, file := range []struct {
		name string
		data []byte
	}{{"tickets.csv", csvBytes}, {"tickets.pdf", pdfBytes}} {
		w, e := zw.Create(file.name)
		if e != nil {
			return nil, e
		}
		if _, e = w.Write(file.data); e != nil {
			return nil, e
		}
	}
	if err = zw.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func MonthlyCSV(rows []models.MonthlyAgentReport) ([]byte, error) {
	var b bytes.Buffer
	w := csv.NewWriter(&b)
	if err := w.Write([]string{"month", "organization_id", "agent_id", "agent_name", "opened", "closed"}); err != nil {
		return nil, err
	}
	for _, row := range rows {
		agent := ""
		if row.AgentID != nil {
			agent = strconv.FormatInt(*row.AgentID, 10)
		}
		if err := w.Write([]string{row.Month, strconv.FormatInt(row.OrganizationID, 10), agent, safeCSV(row.AgentName), strconv.Itoa(row.Opened), strconv.Itoa(row.Closed)}); err != nil {
			return nil, err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
