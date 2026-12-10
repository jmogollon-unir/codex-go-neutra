package handlers

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"ticketflow/internal/models"
	"ticketflow/internal/services"
	"ticketflow/internal/templates"
)

func (h *Handler) registerTicketRoutes(m *http.ServeMux) {
	h.registerExportRoutes(m)
	m.HandleFunc("POST /api/v1/tickets", h.createTicket)
	m.HandleFunc("GET /api/v1/tickets", h.listTickets)
	m.HandleFunc("GET /api/v1/tickets/counts/by-status", h.ticketCounts)
	m.HandleFunc("GET /api/v1/tickets/{ticketID}", h.getTicket)
	m.HandleFunc("PUT /api/v1/tickets/{ticketID}", h.updateTicket)
	m.HandleFunc("PATCH /api/v1/tickets/{ticketID}", h.updateTicket)
	m.HandleFunc("PATCH /api/v1/tickets/{ticketID}/status", h.setTicketStatus)
	m.HandleFunc("PATCH /api/v1/tickets/{ticketID}/assign", h.assignTicket)
	m.HandleFunc("DELETE /api/v1/tickets/{ticketID}", h.deleteTicket)
	m.HandleFunc("GET /app/tickets", h.ticketListPage)
	m.HandleFunc("GET /app/exports", h.exportPage)
	m.HandleFunc("POST /app/exports", h.exportWeb)
	m.HandleFunc("GET /app/tickets/new", h.ticketCreatePage)
	m.HandleFunc("POST /app/tickets/new", h.ticketCreateWeb)
	m.HandleFunc("GET /app/tickets/{ticketID}/edit", h.ticketEditPage)
	m.HandleFunc("POST /app/tickets/{ticketID}/edit", h.ticketEditWeb)
	m.HandleFunc("POST /app/tickets/{ticketID}/status", h.ticketStatusWeb)
	m.HandleFunc("POST /app/tickets/{ticketID}/assign", h.ticketAssignWeb)
}
func (h *Handler) ticketActor(w http.ResponseWriter, r *http.Request) (models.User, bool) {
	u, err := h.auth.Authenticate(r.Context(), token(r))
	if err != nil {
		jsonOut(w, 401, map[string]string{"error": "no autenticado"})
		return models.User{}, false
	}
	return u, true
}
func ticketID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("ticketID"), 10, 64)
	if err == nil && id <= 0 {
		err = errors.New("invalid id")
	}
	return id, err
}
func (h *Handler) ticketError(w http.ResponseWriter, err error) {
	status := 500
	switch {
	case errors.Is(err, services.ErrTicketForbidden), errors.Is(err, services.ErrForbidden):
		status = 403
	case errors.Is(err, services.ErrTicketNotFound), errors.Is(err, services.ErrOrganization):
		status = 404
	case errors.Is(err, services.ErrTicketInvalid):
		status = 422
	}
	jsonOut(w, status, map[string]string{"error": err.Error()})
}

type ticketPayload struct {
	OrganizationID int64                 `json:"organization_id"`
	Title          string                `json:"title"`
	Description    string                `json:"description"`
	Priority       models.TicketPriority `json:"priority"`
	Category       string                `json:"category"`
	Tags           []string              `json:"tags"`
}

func (h *Handler) createTicket(w http.ResponseWriter, r *http.Request) {
	a, ok := h.ticketActor(w, r)
	if !ok {
		return
	}
	var v ticketPayload
	if !decode(w, r, &v) {
		return
	}
	t, err := h.tickets.Create(r.Context(), a, v.OrganizationID, v.Title, v.Description, v.Priority, v.Category, v.Tags)
	if err != nil {
		h.ticketError(w, err)
		return
	}
	jsonOut(w, 201, t)
}
func (h *Handler) listTickets(w http.ResponseWriter, r *http.Request) {
	a, ok := h.ticketActor(w, r)
	if !ok {
		return
	}
	out, err := h.tickets.List(r.Context(), a, r.URL.Query())
	if err != nil {
		h.ticketError(w, err)
		return
	}
	jsonOut(w, 200, out)
}
func (h *Handler) getTicket(w http.ResponseWriter, r *http.Request) {
	a, ok := h.ticketActor(w, r)
	if !ok {
		return
	}
	id, err := ticketID(r)
	if err != nil {
		jsonOut(w, 400, map[string]string{"error": "identificador inválido"})
		return
	}
	t, err := h.tickets.Get(r.Context(), a, id)
	if err != nil {
		h.ticketError(w, err)
		return
	}
	jsonOut(w, 200, t)
}
func (h *Handler) updateTicket(w http.ResponseWriter, r *http.Request) {
	a, ok := h.ticketActor(w, r)
	if !ok {
		return
	}
	id, err := ticketID(r)
	if err != nil {
		jsonOut(w, 400, map[string]string{"error": "identificador inválido"})
		return
	}
	var v ticketPayload
	if !decode(w, r, &v) {
		return
	}
	if err = h.tickets.Update(r.Context(), a, id, v.Title, v.Description, v.Priority, v.Category, v.Tags); err != nil {
		h.ticketError(w, err)
		return
	}
	t, err := h.tickets.Get(r.Context(), a, id)
	if err != nil {
		h.ticketError(w, err)
		return
	}
	jsonOut(w, 200, t)
}
func (h *Handler) setTicketStatus(w http.ResponseWriter, r *http.Request) {
	a, ok := h.ticketActor(w, r)
	if !ok {
		return
	}
	id, err := ticketID(r)
	if err != nil {
		jsonOut(w, 400, map[string]string{"error": "identificador inválido"})
		return
	}
	var v struct {
		Status models.TicketStatus `json:"status"`
	}
	if !decode(w, r, &v) {
		return
	}
	if err = h.tickets.ChangeStatus(r.Context(), a, id, v.Status); err != nil {
		h.ticketError(w, err)
		return
	}
	t, err := h.tickets.Get(r.Context(), a, id)
	if err != nil {
		h.ticketError(w, err)
		return
	}
	jsonOut(w, 200, t)
}
func (h *Handler) assignTicket(w http.ResponseWriter, r *http.Request) {
	a, ok := h.ticketActor(w, r)
	if !ok {
		return
	}
	id, err := ticketID(r)
	if err != nil {
		jsonOut(w, 400, map[string]string{"error": "identificador inválido"})
		return
	}
	var v struct {
		AgentID *int64 `json:"agent_id"`
	}
	if !decode(w, r, &v) {
		return
	}
	if err = h.tickets.Assign(r.Context(), a, id, v.AgentID); err != nil {
		h.ticketError(w, err)
		return
	}
	t, err := h.tickets.Get(r.Context(), a, id)
	if err != nil {
		h.ticketError(w, err)
		return
	}
	jsonOut(w, 200, t)
}
func (h *Handler) deleteTicket(w http.ResponseWriter, r *http.Request) {
	a, ok := h.ticketActor(w, r)
	if !ok {
		return
	}
	id, err := ticketID(r)
	if err != nil {
		jsonOut(w, 400, map[string]string{"error": "identificador inválido"})
		return
	}
	if err = h.tickets.Delete(r.Context(), a, id); err != nil {
		h.ticketError(w, err)
		return
	}
	jsonOut(w, 204, nil)
}
func (h *Handler) ticketCounts(w http.ResponseWriter, r *http.Request) {
	a, ok := h.ticketActor(w, r)
	if !ok {
		return
	}
	counts, err := h.tickets.Counts(r.Context(), a)
	if err != nil {
		h.ticketError(w, err)
		return
	}
	jsonOut(w, 200, counts)
}
func (h *Handler) webTicketActor(w http.ResponseWriter, r *http.Request) (models.User, bool) {
	u, err := h.auth.Authenticate(r.Context(), cookieValue(r, "ticketflow_token"))
	if err != nil {
		http.Redirect(w, r, "/app/login", http.StatusSeeOther)
		return models.User{}, false
	}
	return u, true
}
func (h *Handler) ticketListPage(w http.ResponseWriter, r *http.Request) {
	a, ok := h.webTicketActor(w, r)
	if !ok {
		return
	}
	list, err := h.tickets.List(r.Context(), a, r.URL.Query())
	if err != nil {
		http.Error(w, "No se pudieron cargar los tickets", 400)
		return
	}
	templates.RenderTicketList(w, list, r.URL.Query())
}
func (h *Handler) ticketCreatePage(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.webTicketActor(w, r); !ok {
		return
	}
	templates.RenderTicketForm(w, 0, models.Ticket{}, "", false)
}
func (h *Handler) ticketCreateWeb(w http.ResponseWriter, r *http.Request) {
	a, ok := h.webTicketActor(w, r)
	if !ok {
		return
	}
	if !form(w, r) {
		http.Error(w, "Formulario inválido", 400)
		return
	}
	orgID, _ := strconv.ParseInt(r.FormValue("organization_id"), 10, 64)
	t, err := h.tickets.Create(r.Context(), a, orgID, r.FormValue("title"), r.FormValue("description"), models.TicketPriority(r.FormValue("priority")), r.FormValue("category"), splitTags(r.FormValue("tags")))
	if err != nil {
		templates.RenderTicketForm(w, 422, t, err.Error(), a.Role != models.RoleClient)
		return
	}
	http.Redirect(w, r, "/app/tickets/"+strconv.FormatInt(t.ID, 10)+"/edit", http.StatusSeeOther)
}
func (h *Handler) ticketEditPage(w http.ResponseWriter, r *http.Request) {
	a, ok := h.webTicketActor(w, r)
	if !ok {
		return
	}
	id, err := ticketID(r)
	if err != nil {
		http.Error(w, "Ticket no encontrado", 404)
		return
	}
	t, err := h.tickets.Get(r.Context(), a, id)
	if err != nil {
		http.Error(w, "Ticket no encontrado", 404)
		return
	}
	templates.RenderTicketForm(w, id, t, "", a.Role != models.RoleClient)
}
func (h *Handler) ticketEditWeb(w http.ResponseWriter, r *http.Request) {
	a, ok := h.webTicketActor(w, r)
	if !ok {
		return
	}
	id, err := ticketID(r)
	if err != nil || !form(w, r) {
		http.Error(w, "Formulario inválido", 400)
		return
	}
	err = h.tickets.Update(r.Context(), a, id, r.FormValue("title"), r.FormValue("description"), models.TicketPriority(r.FormValue("priority")), r.FormValue("category"), splitTags(r.FormValue("tags")))
	if err != nil {
		t, _ := h.tickets.Get(r.Context(), a, id)
		templates.RenderTicketForm(w, id, t, err.Error(), a.Role != models.RoleClient)
		return
	}
	http.Redirect(w, r, "/app/tickets", http.StatusSeeOther)
}
func (h *Handler) ticketStatusWeb(w http.ResponseWriter, r *http.Request) {
	a, ok := h.webTicketActor(w, r)
	if !ok {
		return
	}
	id, err := ticketID(r)
	if err != nil || !form(w, r) {
		http.Error(w, "Formulario inválido", 400)
		return
	}
	if err = h.tickets.ChangeStatus(r.Context(), a, id, models.TicketStatus(r.FormValue("status"))); err != nil {
		http.Error(w, "No se pudo cambiar el estado", 400)
		return
	}
	http.Redirect(w, r, "/app/tickets", http.StatusSeeOther)
}

func (h *Handler) ticketAssignWeb(w http.ResponseWriter, r *http.Request) {
	a, ok := h.webTicketActor(w, r)
	if !ok {
		return
	}
	id, err := ticketID(r)
	if err != nil || !form(w, r) {
		http.Error(w, "Formulario inválido", 400)
		return
	}
	var agentID *int64
	if raw := strings.TrimSpace(r.FormValue("agent_id")); raw != "" {
		parsed, e := strconv.ParseInt(raw, 10, 64)
		if e != nil || parsed <= 0 {
			http.Error(w, "Agente no válido", 422)
			return
		}
		agentID = &parsed
	}
	if err = h.tickets.Assign(r.Context(), a, id, agentID); err != nil {
		http.Error(w, "No se pudo asignar el ticket", 400)
		return
	}
	http.Redirect(w, r, "/app/tickets/"+strconv.FormatInt(id, 10)+"/edit", http.StatusSeeOther)
}
func splitTags(raw string) []string { parts := strings.Split(raw, ","); return parts }
