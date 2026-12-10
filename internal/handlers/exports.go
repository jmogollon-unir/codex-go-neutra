package handlers

import (
	"mime"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"unicode"

	"ticketflow/internal/exports"
	"ticketflow/internal/models"
	"ticketflow/internal/templates"
)

func (h *Handler) registerExportRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/v1/tickets/export", h.exportTickets)
	m.HandleFunc("GET /api/v1/reports/monthly", h.monthlyReport)
	m.HandleFunc("GET /api/v1/reports/monthly/export", h.exportMonthlyReport)
}
func (h *Handler) exportTickets(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.ticketActor(w, r)
	if !ok {
		return
	}
	h.writeTicketExport(w, r, actor, r.URL.Query())
}
func (h *Handler) writeTicketExport(w http.ResponseWriter, r *http.Request, actor models.User, values url.Values) {
	format := strings.ToLower(strings.TrimSpace(values.Get("format")))
	if format == "" {
		format = "csv"
	}
	if format != "csv" && format != "pdf" && format != "zip" {
		jsonOut(w, 400, map[string]string{"error": "formato no válido; usa csv, pdf o zip"})
		return
	}
	tickets, err := h.tickets.ExportTickets(r.Context(), actor, values)
	if err != nil {
		h.ticketError(w, err)
		return
	}
	var data []byte
	contentType, ext := "", ""
	switch format {
	case "csv":
		data, err = exports.CSV(tickets)
		contentType, ext = "text/csv; charset=utf-8", "csv"
	case "pdf":
		data, err = exports.PDF(tickets)
		contentType, ext = "application/pdf", "pdf"
	case "zip":
		data, err = exports.ZIP(tickets)
		contentType, ext = "application/zip", "zip"
	default:
		jsonOut(w, 400, map[string]string{"error": "formato no válido; usa csv, pdf o zip"})
		return
	}
	if err != nil {
		h.ticketError(w, err)
		return
	}
	if err = h.tickets.RecordExport(r.Context(), actor, format, values, len(tickets)); err != nil {
		h.ticketError(w, err)
		return
	}
	name := downloadFilename(values.Get("filename"), "tickets", ext)
	writeDownload(w, http.StatusOK, contentType, name, data)
}
func (h *Handler) monthlyReport(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.ticketActor(w, r)
	if !ok {
		return
	}
	rows, err := h.tickets.MonthlyReport(r.Context(), actor, r.URL.Query().Get("month"))
	if err != nil {
		h.ticketError(w, err)
		return
	}
	jsonOut(w, http.StatusOK, rows)
}
func (h *Handler) exportMonthlyReport(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.ticketActor(w, r)
	if !ok {
		return
	}
	month := r.URL.Query().Get("month")
	rows, err := h.tickets.MonthlyReport(r.Context(), actor, month)
	if err != nil {
		h.ticketError(w, err)
		return
	}
	data, err := exports.MonthlyCSV(rows)
	if err != nil {
		h.ticketError(w, err)
		return
	}
	if err = h.tickets.RecordMonthlyExport(r.Context(), actor, month, len(rows)); err != nil {
		h.ticketError(w, err)
		return
	}
	name := downloadFilename(r.URL.Query().Get("filename"), "monthly-report-"+month, "csv")
	writeDownload(w, http.StatusOK, "text/csv; charset=utf-8", name, data)
}
func (h *Handler) exportPage(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.webTicketActor(w, r); !ok {
		return
	}
	templates.RenderExportPage(w, 200, "")
}
func (h *Handler) exportWeb(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.webTicketActor(w, r)
	if !ok {
		return
	}
	if !form(w, r) {
		http.Error(w, "Formulario inválido", 400)
		return
	}
	h.writeTicketExport(w, r, actor, r.Form)
}
func writeDownload(w http.ResponseWriter, status int, contentType, name string, data []byte) {
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(status)
	_, _ = w.Write(data)
}
func downloadFilename(raw, defaultBase, extension string) string {
	raw = strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/"))
	if raw == "" {
		raw = defaultBase
	}
	base := path.Base(raw)
	base = strings.TrimSuffix(base, path.Ext(base))
	base = strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_' || r == '.' {
			return r
		}
		return '_'
	}, base)
	base = strings.Trim(base, "._-")
	if base == "" {
		base = defaultBase
	}
	if chars := []rune(base); len(chars) > 100 {
		base = string(chars[:100])
	}
	return base + "." + extension
}
