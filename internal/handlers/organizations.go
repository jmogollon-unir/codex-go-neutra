package handlers

import (
	"errors"
	"net/http"
	"strconv"

	"ticketflow/internal/models"
	"ticketflow/internal/repositories"
	"ticketflow/internal/services"
	"ticketflow/internal/templates"
)

func (h *Handler) registerOrganizationRoutes(m *http.ServeMux) {
	m.HandleFunc("POST /api/v1/organizations", h.createOrganization)
	m.HandleFunc("GET /api/v1/organizations", h.listOrganizations)
	m.HandleFunc("GET /api/v1/organizations/{organizationID}", h.getOrganization)
	m.HandleFunc("DELETE /api/v1/organizations/{organizationID}", h.deactivateOrganization)
	m.HandleFunc("GET /api/v1/organizations/{organizationID}/users", h.listUsers)
	m.HandleFunc("POST /api/v1/organizations/{organizationID}/invitations", h.inviteUser)
	m.HandleFunc("PATCH /api/v1/organizations/{organizationID}/users/{userID}/role", h.changeRole)
	m.HandleFunc("POST /api/v1/organizations/{organizationID}/users/{userID}/deactivate", h.deactivateUser)
	m.HandleFunc("POST /api/v1/organizations/{organizationID}/users/{userID}/reactivate", h.reactivateUser)
	m.HandleFunc("POST /api/v1/invitations/accept", h.acceptInvitation)
	m.HandleFunc("GET /app/users", h.usersPage)
	m.HandleFunc("POST /app/invitations", h.inviteUserWeb)
	m.HandleFunc("GET /app/accept-invitation", h.acceptInvitationPage)
	m.HandleFunc("POST /app/accept-invitation", h.acceptInvitationWeb)
}
func (h *Handler) actor(w http.ResponseWriter, r *http.Request) (models.User, bool) {
	u, err := h.auth.Authenticate(r.Context(), token(r))
	if err != nil {
		jsonOut(w, 401, map[string]string{"error": "no autenticado"})
		return models.User{}, false
	}
	return u, true
}
func pathID(r *http.Request, key string) (int64, error) {
	return strconv.ParseInt(r.PathValue(key), 10, 64)
}
func (h *Handler) orgError(w http.ResponseWriter, err error) {
	status := 400
	switch {
	case errors.Is(err, services.ErrForbidden):
		status = 403
	case errors.Is(err, services.ErrOrganization), errors.Is(err, services.ErrInvitation), errors.Is(err, repositories.ErrNotFound):
		status = 404
	case errors.Is(err, services.ErrEmailTaken):
		status = 409
	}
	jsonOut(w, status, map[string]string{"error": err.Error()})
}
func (h *Handler) createOrganization(w http.ResponseWriter, r *http.Request) {
	a, ok := h.actor(w, r)
	if !ok {
		return
	}
	var v struct {
		Name string `json:"name"`
	}
	if !decode(w, r, &v) {
		return
	}
	o, e := h.orgs.Create(a, v.Name)
	if e != nil {
		h.orgError(w, e)
		return
	}
	jsonOut(w, 201, o)
}
func (h *Handler) listOrganizations(w http.ResponseWriter, r *http.Request) {
	a, ok := h.actor(w, r)
	if !ok {
		return
	}
	v, e := h.orgs.List(a)
	if e != nil {
		h.orgError(w, e)
		return
	}
	jsonOut(w, 200, v)
}
func (h *Handler) getOrganization(w http.ResponseWriter, r *http.Request) {
	a, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, e := pathID(r, "organizationID")
	if e != nil {
		jsonOut(w, 400, map[string]string{"error": "identificador inválido"})
		return
	}
	v, e := h.orgs.Get(a, id)
	if e != nil {
		h.orgError(w, e)
		return
	}
	jsonOut(w, 200, v)
}
func (h *Handler) deactivateOrganization(w http.ResponseWriter, r *http.Request) {
	a, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, e := pathID(r, "organizationID")
	if e != nil {
		jsonOut(w, 400, map[string]string{"error": "identificador inválido"})
		return
	}
	if e = h.orgs.DeactivateOrganization(a, id); e != nil {
		h.orgError(w, e)
		return
	}
	jsonOut(w, 204, nil)
}
func (h *Handler) listUsers(w http.ResponseWriter, r *http.Request) {
	a, ok := h.actor(w, r)
	if !ok {
		return
	}
	orgID, e := pathID(r, "organizationID")
	if e != nil {
		jsonOut(w, 400, map[string]string{"error": "identificador inválido"})
		return
	}
	users, e := h.orgs.ListUsers(r.Context(), a, orgID)
	if e != nil {
		h.orgError(w, e)
		return
	}
	jsonOut(w, 200, users)
}
func (h *Handler) inviteUser(w http.ResponseWriter, r *http.Request) {
	a, ok := h.actor(w, r)
	if !ok {
		return
	}
	orgID, e := pathID(r, "organizationID")
	if e != nil {
		jsonOut(w, 400, map[string]string{"error": "identificador inválido"})
		return
	}
	var v struct {
		Email string      `json:"email"`
		Role  models.Role `json:"role"`
	}
	if !decode(w, r, &v) {
		return
	}
	if e = h.orgs.Invite(r.Context(), a, orgID, v.Email, v.Role, requestBase(r)); e != nil {
		h.orgError(w, e)
		return
	}
	jsonOut(w, 202, map[string]string{"message": "Si la invitación se envió correctamente, la persona recibirá el enlace."})
}
func requestBase(r *http.Request) string {
	scheme := "https"
	if r.TLS == nil {
		scheme = "http"
	}
	return scheme + "://" + r.Host
}
func (h *Handler) changeRole(w http.ResponseWriter, r *http.Request) {
	a, ok := h.actor(w, r)
	if !ok {
		return
	}
	orgID, e1 := pathID(r, "organizationID")
	userID, e2 := pathID(r, "userID")
	if e1 != nil || e2 != nil {
		jsonOut(w, 400, map[string]string{"error": "identificador inválido"})
		return
	}
	var v struct {
		Role models.Role `json:"role"`
	}
	if !decode(w, r, &v) {
		return
	}
	if e := h.orgs.ChangeRole(r.Context(), a, orgID, userID, v.Role); e != nil {
		h.orgError(w, e)
		return
	}
	jsonOut(w, 204, nil)
}
func (h *Handler) deactivateUser(w http.ResponseWriter, r *http.Request) {
	h.setUserActive(w, r, false)
}
func (h *Handler) reactivateUser(w http.ResponseWriter, r *http.Request) { h.setUserActive(w, r, true) }
func (h *Handler) setUserActive(w http.ResponseWriter, r *http.Request, active bool) {
	a, ok := h.actor(w, r)
	if !ok {
		return
	}
	orgID, e1 := pathID(r, "organizationID")
	userID, e2 := pathID(r, "userID")
	if e1 != nil || e2 != nil {
		jsonOut(w, 400, map[string]string{"error": "identificador inválido"})
		return
	}
	if e := h.orgs.SetUserActive(r.Context(), a, orgID, userID, active); e != nil {
		h.orgError(w, e)
		return
	}
	jsonOut(w, 204, nil)
}
func (h *Handler) acceptInvitation(w http.ResponseWriter, r *http.Request) {
	var v struct {
		Token    string `json:"token"`
		Name     string `json:"name"`
		Password string `json:"password"`
	}
	if !decode(w, r, &v) {
		return
	}
	u, e := h.orgs.AcceptInvitation(r.Context(), v.Token, v.Name, v.Password)
	if e != nil {
		h.orgError(w, e)
		return
	}
	jsonOut(w, 201, u)
}
func (h *Handler) usersPage(w http.ResponseWriter, r *http.Request) {
	u, e := h.auth.Authenticate(r.Context(), cookieValue(r, "ticketflow_token"))
	if e != nil {
		http.Redirect(w, r, "/app/login", http.StatusSeeOther)
		return
	}
	orgID := int64(0)
	if u.OrganizationID != nil {
		orgID = *u.OrganizationID
	}
	if u.Role == models.RoleGlobalAdmin {
		orgID, _ = strconv.ParseInt(r.URL.Query().Get("organization_id"), 10, 64)
	}
	if orgID == 0 || u.Role != models.RoleGlobalAdmin && u.Role != models.RoleOrgAdmin {
		http.Error(w, "Acceso denegado", 403)
		return
	}
	users, e := h.orgs.ListUsers(r.Context(), u, orgID)
	if e != nil {
		http.Error(w, "No se pudo cargar usuarios", 403)
		return
	}
	renderUsers(w, users, orgID, "")
}
func cookieValue(r *http.Request, name string) string {
	c, e := r.Cookie(name)
	if e != nil {
		return ""
	}
	return c.Value
}
func renderUsers(w http.ResponseWriter, users []models.User, orgID int64, notice string) {
	templates.RenderUsers(w, 200, templates.UsersPage{Users: users, OrgID: orgID, Notice: notice})
}
func renderUsersStatus(w http.ResponseWriter, status int, users []models.User, orgID int64, notice string) {
	templates.RenderUsers(w, status, templates.UsersPage{Users: users, OrgID: orgID, Notice: notice})
}
func (h *Handler) inviteUserWeb(w http.ResponseWriter, r *http.Request) {
	u, e := h.auth.Authenticate(r.Context(), cookieValue(r, "ticketflow_token"))
	if e != nil {
		http.Redirect(w, r, "/app/login", http.StatusSeeOther)
		return
	}
	if !form(w, r) {
		http.Error(w, "Formulario inválido", 400)
		return
	}
	orgID := int64(0)
	if u.OrganizationID != nil {
		orgID = *u.OrganizationID
	}
	if u.Role == models.RoleGlobalAdmin {
		orgID, _ = strconv.ParseInt(r.FormValue("organization_id"), 10, 64)
	}
	role := models.Role(r.FormValue("role"))
	err := h.orgs.Invite(r.Context(), u, orgID, r.FormValue("email"), role, requestBase(r))
	status := 200
	notice := "Invitación enviada si el correo es válido."
	if err != nil {
		status = 400
		notice = "No se pudo enviar la invitación."
	}
	users, _ := h.orgs.ListUsers(r.Context(), u, orgID)
	renderUsersStatus(w, status, users, orgID, notice)
}
func (h *Handler) acceptInvitationPage(w http.ResponseWriter, r *http.Request) {
	templates.RenderAccept(w, r.URL.Query().Get("token"), "")
}
func (h *Handler) acceptInvitationWeb(w http.ResponseWriter, r *http.Request) {
	if !form(w, r) {
		http.Error(w, "Formulario inválido", 400)
		return
	}
	_, err := h.orgs.AcceptInvitation(r.Context(), r.FormValue("token"), r.FormValue("name"), r.FormValue("password"))
	if err != nil {
		templates.RenderAccept(w, r.FormValue("token"), "El enlace no es válido o ha caducado.")
		return
	}
	http.Redirect(w, r, "/app/login?invited=1", http.StatusSeeOther)
}
