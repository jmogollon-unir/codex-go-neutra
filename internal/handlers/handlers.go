package handlers

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"ticketflow/internal/models"
	"ticketflow/internal/services"
	"ticketflow/internal/templates"
)

type authService interface {
	Register(context.Context, string, string, string) (models.User, error)
	Login(context.Context, string, string) (services.LoginResult, error)
	Authenticate(context.Context, string) (models.User, error)
	Logout(context.Context, string) error
	RequestRecovery(context.Context, string) error
	ResetPassword(context.Context, string, string, string) error
}
type organizationService interface {
	Create(models.User, string) (models.Organization, error)
	List(models.User) ([]models.Organization, error)
	Get(models.User, int64) (models.Organization, error)
	DeactivateOrganization(models.User, int64) error
	ListUsers(context.Context, models.User, int64) ([]models.User, error)
	Invite(context.Context, models.User, int64, string, models.Role, string) error
	AcceptInvitation(context.Context, string, string, string) (models.User, error)
	ChangeRole(context.Context, models.User, int64, int64, models.Role) error
	SetUserActive(context.Context, models.User, int64, int64, bool) error
}
type ticketService interface {
	Create(context.Context, models.User, int64, string, string, models.TicketPriority, string, []string) (models.Ticket, error)
	Get(context.Context, models.User, int64) (models.Ticket, error)
	List(context.Context, models.User, url.Values) (services.TicketList, error)
	Update(context.Context, models.User, int64, string, string, models.TicketPriority, string, []string) error
	ChangeStatus(context.Context, models.User, int64, models.TicketStatus) error
	Assign(context.Context, models.User, int64, *int64) error
	Delete(context.Context, models.User, int64) error
	Counts(context.Context, models.User) (map[models.TicketStatus]int, error)
	ExportTickets(context.Context, models.User, url.Values) ([]models.Ticket, error)
	MonthlyReport(context.Context, models.User, string) ([]models.MonthlyAgentReport, error)
	RecordExport(context.Context, models.User, string, url.Values, int) error
	RecordMonthlyExport(context.Context, models.User, string, int) error
}
type activityService interface {
	ListAudit(context.Context, models.User, url.Values) ([]models.AuditEntry, int, error)
	ListNotifications(context.Context, models.User) ([]models.Notification, error)
}
type Handler struct {
	auth     authService
	orgs     organizationService
	tickets  ticketService
	activity activityService
}

func New(a authService, orgs ...organizationService) http.Handler {
	var o organizationService
	if len(orgs) > 0 {
		o = orgs[0]
	}
	return NewWithModules(a, o, nil)
}
func NewWithModules(a authService, orgs organizationService, tickets ticketService, activities ...activityService) http.Handler {
	h := &Handler{auth: a, orgs: orgs, tickets: tickets}
	if len(activities) > 0 {
		h.activity = activities[0]
	}
	m := http.NewServeMux()
	m.HandleFunc("POST /api/v1/auth/register", h.register)
	m.HandleFunc("POST /api/v1/auth/login", h.login)
	m.HandleFunc("POST /api/v1/auth/logout", h.logout)
	m.HandleFunc("GET /api/v1/auth/me", h.me)
	m.HandleFunc("POST /api/v1/auth/recovery", h.recovery)
	m.HandleFunc("POST /api/v1/auth/reset", h.reset)
	if h.orgs != nil {
		h.registerOrganizationRoutes(m)
	}
	if h.tickets != nil {
		h.registerTicketRoutes(m)
	}
	if h.activity != nil {
		h.registerActivityRoutes(m)
	}
	m.HandleFunc("GET /app/register", h.registerPage)
	m.HandleFunc("POST /app/register", h.registerWeb)
	m.HandleFunc("GET /app/login", h.loginPage)
	m.HandleFunc("POST /app/login", h.loginWeb)
	m.HandleFunc("GET /app/recovery", h.recoveryPage)
	m.HandleFunc("POST /app/recovery", h.recoveryWeb)
	m.HandleFunc("GET /app/reset", h.resetPage)
	m.HandleFunc("POST /app/reset", h.resetWeb)
	return requestLogging(m)
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	if w.status != 0 {
		return
	}
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}
func (w *statusWriter) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(p)
}
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func requestLogging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w}
		next.ServeHTTP(sw, r)
		status := sw.status
		if status == 0 {
			status = http.StatusOK
		}
		slog.InfoContext(r.Context(), "http request", "method", r.Method, "path", r.URL.Path, "status", status, "duration_ms", time.Since(start).Milliseconds())
	})
}
func jsonOut(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		jsonOut(w, 400, map[string]string{"error": "JSON no válido"})
		return false
	}
	return true
}
func token(r *http.Request) string {
	v := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(v, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(v, "Bearer "))
	}
	return ""
}
func (h *Handler) register(w http.ResponseWriter, r *http.Request) {
	var v struct{ Email, Name, Password string }
	if !decode(w, r, &v) {
		return
	}
	u, e := h.auth.Register(r.Context(), v.Email, v.Name, v.Password)
	if e != nil {
		jsonOut(w, 422, map[string]string{"error": e.Error()})
		return
	}
	jsonOut(w, 201, u)
}
func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var v struct{ Email, Password string }
	if !decode(w, r, &v) {
		return
	}
	out, e := h.auth.Login(r.Context(), v.Email, v.Password)
	if e != nil {
		jsonOut(w, 401, map[string]string{"error": "correo o contraseña incorrectos"})
		return
	}
	jsonOut(w, 200, out)
}
func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	if err := h.auth.Logout(r.Context(), token(r)); err != nil {
		jsonOut(w, http.StatusInternalServerError, map[string]string{"error": "no se pudo cerrar la sesión"})
		return
	}
	jsonOut(w, 204, nil)
}
func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	u, e := h.auth.Authenticate(r.Context(), token(r))
	if e != nil {
		jsonOut(w, 401, map[string]string{"error": "no autenticado"})
		return
	}
	jsonOut(w, 200, u)
}
func (h *Handler) recovery(w http.ResponseWriter, r *http.Request) {
	var v struct{ Email string }
	if !decode(w, r, &v) {
		return
	}
	if e := h.auth.RequestRecovery(r.Context(), v.Email); e != nil {
		jsonOut(w, 400, map[string]string{"error": "no se pudo procesar la solicitud"})
		return
	}
	jsonOut(w, 202, map[string]string{"message": "Si el correo está registrado, recibirás un código."})
}
func (h *Handler) reset(w http.ResponseWriter, r *http.Request) {
	var v struct{ Email, Code, Password string }
	if !decode(w, r, &v) {
		return
	}
	if e := h.auth.ResetPassword(r.Context(), v.Email, v.Code, v.Password); e != nil {
		jsonOut(w, 400, map[string]string{"error": "código inválido o expirado, o contraseña no válida"})
		return
	}
	jsonOut(w, 204, nil)
}
func render(w http.ResponseWriter, status int, kind, title string, p templates.Page) {
	p.Kind = kind
	p.Title = title
	templates.Render(w, status, p)
}
func form(w http.ResponseWriter, r *http.Request) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	return r.ParseForm() == nil
}
func (h *Handler) registerPage(w http.ResponseWriter, _ *http.Request) {
	render(w, 200, "register", "Crear cuenta", templates.Page{})
}
func (h *Handler) registerWeb(w http.ResponseWriter, r *http.Request) {
	if !form(w, r) {
		http.Error(w, "Formulario inválido", 400)
		return
	}
	email, name := r.FormValue("email"), r.FormValue("name")
	_, e := h.auth.Register(r.Context(), email, name, r.FormValue("password"))
	if e != nil {
		render(w, 422, "register", "Crear cuenta", templates.Page{Email: email, Name: name, Error: e.Error()})
		return
	}
	http.Redirect(w, r, "/app/login?registered=1", http.StatusSeeOther)
}
func (h *Handler) loginPage(w http.ResponseWriter, r *http.Request) {
	note := ""
	if r.URL.Query().Has("registered") {
		note = "Cuenta creada. Ya puedes iniciar sesión."
	}
	render(w, 200, "login", "Iniciar sesión", templates.Page{Notice: note})
}
func (h *Handler) loginWeb(w http.ResponseWriter, r *http.Request) {
	if !form(w, r) {
		http.Error(w, "Formulario inválido", 400)
		return
	}
	out, e := h.auth.Login(r.Context(), r.FormValue("email"), r.FormValue("password"))
	if e != nil {
		render(w, 401, "login", "Iniciar sesión", templates.Page{Email: r.FormValue("email"), Error: "Correo o contraseña incorrectos."})
		return
	}
	http.SetCookie(w, &http.Cookie{Name: "ticketflow_token", Value: out.Token, Path: "/app", Expires: out.ExpiresAt, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	http.Redirect(w, r, "/app/", http.StatusSeeOther)
}
func (h *Handler) recoveryPage(w http.ResponseWriter, _ *http.Request) {
	render(w, 200, "recovery", "Recuperar contraseña", templates.Page{})
}
func (h *Handler) recoveryWeb(w http.ResponseWriter, r *http.Request) {
	if !form(w, r) {
		http.Error(w, "Formulario inválido", 400)
		return
	}
	email := r.FormValue("email")
	if e := h.auth.RequestRecovery(r.Context(), email); e != nil {
		render(w, 400, "recovery", "Recuperar contraseña", templates.Page{Email: email, Error: "No se pudo procesar la solicitud."})
		return
	}
	http.Redirect(w, r, "/app/reset", http.StatusSeeOther)
}
func (h *Handler) resetPage(w http.ResponseWriter, r *http.Request) {
	render(w, 200, "reset", "Cambiar contraseña", templates.Page{Email: r.URL.Query().Get("email")})
}
func (h *Handler) resetWeb(w http.ResponseWriter, r *http.Request) {
	if !form(w, r) {
		http.Error(w, "Formulario inválido", 400)
		return
	}
	email := r.FormValue("email")
	if e := h.auth.ResetPassword(r.Context(), email, r.FormValue("code"), r.FormValue("password")); e != nil {
		render(w, 400, "reset", "Cambiar contraseña", templates.Page{Email: email, Error: "Código inválido o expirado, o contraseña no válida."})
		return
	}
	http.Redirect(w, r, "/app/login?reset=1", http.StatusSeeOther)
}
