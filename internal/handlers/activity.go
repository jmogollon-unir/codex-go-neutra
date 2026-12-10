package handlers

import (
	"errors"
	"net/http"

	"ticketflow/internal/models"
	"ticketflow/internal/services"
	"ticketflow/internal/templates"
)

func (h *Handler) registerActivityRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/v1/audit", h.auditAPI)
	m.HandleFunc("GET /api/v1/notifications", h.notificationsAPI)
	m.HandleFunc("GET /app/audit", h.auditPage)
}
func (h *Handler) activityActor(w http.ResponseWriter, r *http.Request) (models.User, bool) {
	u, err := h.auth.Authenticate(r.Context(), token(r))
	if err != nil {
		jsonOut(w, http.StatusUnauthorized, map[string]string{"error": "no autenticado"})
		return models.User{}, false
	}
	return u, true
}
func (h *Handler) auditAPI(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.activityActor(w, r)
	if !ok {
		return
	}
	items, total, err := h.activity.ListAudit(r.Context(), actor, r.URL.Query())
	if err != nil {
		h.activityError(w, err)
		return
	}
	jsonOut(w, http.StatusOK, map[string]any{"items": items, "total": total})
}
func (h *Handler) notificationsAPI(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.activityActor(w, r)
	if !ok {
		return
	}
	items, err := h.activity.ListNotifications(r.Context(), actor)
	if err != nil {
		jsonOut(w, http.StatusInternalServerError, map[string]string{"error": "no se pudieron consultar las notificaciones"})
		return
	}
	jsonOut(w, http.StatusOK, items)
}
func (h *Handler) activityError(w http.ResponseWriter, err error) {
	status := http.StatusBadRequest
	if errors.Is(err, services.ErrAdminOnly) {
		status = http.StatusForbidden
	}
	jsonOut(w, status, map[string]string{"error": err.Error()})
}
func (h *Handler) auditPage(w http.ResponseWriter, r *http.Request) {
	actor, err := h.auth.Authenticate(r.Context(), cookieValue(r, "ticketflow_token"))
	if err != nil {
		http.Redirect(w, r, "/app/login", http.StatusSeeOther)
		return
	}
	items, _, err := h.activity.ListAudit(r.Context(), actor, r.URL.Query())
	if err != nil {
		if errors.Is(err, services.ErrAdminOnly) {
			http.Error(w, "Acceso denegado", http.StatusForbidden)
		} else {
			http.Error(w, "No se pudo cargar la auditoría", http.StatusBadRequest)
		}
		return
	}
	templates.RenderAudit(w, http.StatusOK, items)
}
