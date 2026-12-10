package templates

import (
	"html/template"
	"net/http"
	"net/url"
	"strings"
	"ticketflow/internal/models"
	"ticketflow/internal/services"
)

var pages = template.Must(template.New("pages").Parse(`<!doctype html><html lang="es"><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>{{.Title}} · TicketFlow</title><style>body{font:16px system-ui;background:#f3f6fa;margin:0;color:#17243a}.box{max-width:460px;margin:8vh auto;background:white;padding:2rem;border-radius:16px;box-shadow:0 8px 32px #1b35501a}label{display:block;margin:1rem 0 .35rem}input{box-sizing:border-box;width:100%;padding:.8rem;border:1px solid #b7c3d0;border-radius:8px}button{margin-top:1.2rem;background:#2558db;color:white;border:0;padding:.85rem 1rem;border-radius:8px;cursor:pointer}a{color:#2558db}.error{color:#a22435}.notice{color:#176d48}</style><main class="box"><h1>{{.Title}}</h1>{{if .Notice}}<p class="notice">{{.Notice}}</p>{{end}}{{if .Error}}<p class="error">{{.Error}}</p>{{end}}<form method="post">{{if eq .Kind "register"}}<label>Nombre</label><input name="name" required autocomplete="name" value="{{.Name}}">{{end}}<label>Correo</label><input name="email" type="email" required autocomplete="email" value="{{.Email}}">{{if eq .Kind "recovery"}}<button>Enviar código</button>{{else}}{{if eq .Kind "reset"}}<label>Código de recuperación</label><input name="code" required autocomplete="one-time-code">{{end}}<label>{{if eq .Kind "reset"}}Nueva contraseña{{else}}Contraseña{{end}}</label><input name="password" type="password" required minlength="8" autocomplete="{{if eq .Kind "login"}}current-password{{else}}new-password{{end}}"><button>{{if eq .Kind "register"}}Crear cuenta{{else}}{{if eq .Kind "reset"}}Cambiar contraseña{{else}}Iniciar sesión{{end}}{{end}}</button>{{end}}</form><p>{{if ne .Kind "register"}}<a href="/app/register">Crear cuenta</a> · {{end}}{{if ne .Kind "recovery"}}<a href="/app/recovery">¿Olvidaste tu contraseña?</a>{{end}}</p></main></html>`))

type Page struct{ Title, Kind, Email, Name, Error, Notice string }

func Render(w http.ResponseWriter, status int, p Page) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = pages.Execute(w, p)
}

var userList = template.Must(template.New("users").Parse(`<!doctype html><html lang="es"><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>Usuarios · TicketFlow</title><style>body{font:16px system-ui;background:#f3f6fa;color:#17243a;margin:2rem}main{max-width:900px;margin:auto;background:#fff;padding:2rem;border-radius:16px}table{width:100%;border-collapse:collapse}th,td{text-align:left;padding:.7rem;border-bottom:1px solid #ddd}input,select{padding:.6rem}button{padding:.65rem;background:#2558db;color:white;border:0;border-radius:6px}</style><main><h1>Usuarios de la organización {{.OrgID}}</h1>{{if .Notice}}<p>{{.Notice}}</p>{{end}}<table><thead><tr><th>Nombre</th><th>Correo</th><th>Rol</th><th>Estado</th></tr></thead><tbody>{{range .Users}}<tr><td>{{.Name}}</td><td>{{.Email}}</td><td>{{.Role}}</td><td>{{if .Active}}Activo{{else}}Desactivado{{end}}</td></tr>{{else}}<tr><td colspan="4">Todavía no hay usuarios en esta organización.</td></tr>{{end}}</tbody></table><h2>Invitar usuario</h2><form method="post" action="/app/invitations"><input type="hidden" name="organization_id" value="{{.OrgID}}"><label>Correo <input type="email" name="email" required></label> <label>Rol <select name="role"><option value="client">Cliente</option><option value="agent">Agente</option><option value="org_admin">Administrador de organización</option></select></label> <button>Enviar invitación</button></form><p><a href="/app/">Volver</a></p></main></html>`))

type UsersPage struct {
	OrgID  int64
	Users  []models.User
	Notice string
}

func RenderUsers(w http.ResponseWriter, status int, data UsersPage) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = userList.Execute(w, data)
}

var acceptPage = template.Must(template.New("accept").Parse(`<!doctype html><html lang="es"><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>Aceptar invitación · TicketFlow</title><style>body{font:16px system-ui;background:#f3f6fa;color:#17243a}.box{max-width:460px;margin:8vh auto;background:#fff;padding:2rem;border-radius:16px}label{display:block;margin:1rem 0 .4rem}input{width:100%;box-sizing:border-box;padding:.8rem}button{margin-top:1rem;padding:.8rem;background:#2558db;color:white;border:0}</style><main class="box"><h1>Aceptar invitación</h1>{{if .Error}}<p>{{.Error}}</p>{{end}}<form method="post"><input type="hidden" name="token" value="{{.Token}}"><label>Nombre</label><input name="name" required><label>Contraseña (8 caracteres como mínimo)</label><input name="password" type="password" minlength="8" required><button>Crear cuenta</button></form></main></html>`))

type AcceptPage struct{ Token, Error string }

func RenderAccept(w http.ResponseWriter, token, err string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = acceptPage.Execute(w, AcceptPage{token, err})
}

var ticketList = template.Must(template.New("ticket-list").Parse(`<!doctype html><html lang="es"><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>Tickets · TicketFlow</title><style>body{font:16px system-ui;background:#f3f6fa;color:#17243a;margin:2rem}main{max-width:1100px;margin:auto;background:#fff;padding:2rem;border-radius:16px}form.filters{display:grid;grid-template-columns:repeat(auto-fit,minmax(150px,1fr));gap:.7rem;margin-bottom:1.5rem}input,select{box-sizing:border-box;width:100%;padding:.6rem}button,.button{display:inline-block;padding:.65rem;background:#2558db;color:white;border:0;border-radius:6px;text-decoration:none}table{width:100%;border-collapse:collapse}th,td{text-align:left;padding:.7rem;border-bottom:1px solid #ddd}.muted{color:#687589}</style><main><h1>Tickets de soporte</h1><p><a class="button" href="/app/tickets/new">Crear ticket</a> · <a href="/app/exports">Exportar tickets</a></p><form class="filters" method="get"><input name="q" placeholder="Buscar en título o descripción" value="{{.Q}}"><select name="status"><option value="">Todos los estados</option>{{range .Statuses}}<option value="{{.Value}}" {{if eq $.Status .Value}}selected{{end}}>{{.Label}}</option>{{end}}</select><select name="priority"><option value="">Todas las prioridades</option>{{range .Priorities}}<option value="{{.Value}}" {{if eq $.Priority .Value}}selected{{end}}>{{.Label}}</option>{{end}}</select><input name="category" placeholder="Categoría" value="{{.Category}}"><input name="tag" placeholder="Etiqueta" value="{{.Tag}}"><input name="agent_id" placeholder="ID del agente" value="{{.AgentID}}"><input name="created_from" placeholder="Desde (RFC3339)" value="{{.CreatedFrom}}"><input name="created_to" placeholder="Hasta (RFC3339)" value="{{.CreatedTo}}"><select name="sort"><option value="created_at">Creación</option><option value="updated_at" {{if eq .Sort "updated_at"}}selected{{end}}>Actualización</option><option value="title" {{if eq .Sort "title"}}selected{{end}}>Título</option><option value="priority" {{if eq .Sort "priority"}}selected{{end}}>Prioridad</option><option value="status" {{if eq .Sort "status"}}selected{{end}}>Estado</option><option value="category" {{if eq .Sort "category"}}selected{{end}}>Categoría</option></select><select name="dir"><option value="desc">Descendente</option><option value="asc" {{if eq .Dir "asc"}}selected{{end}}>Ascendente</option></select><input type="number" min="1" name="page" value="{{.Page}}"><input type="number" min="1" max="100" name="per_page" value="{{.PerPage}}"><button>Buscar y filtrar</button></form><p class="muted">{{.Total}} tickets · página {{.Page}} de {{.TotalPages}}</p><table><thead><tr><th>ID</th><th>Título</th><th>Estado</th><th>Prioridad</th><th>Categoría</th><th>Etiquetas</th><th>Agente</th><th>Actualizado</th><th>Acción</th></tr></thead><tbody>{{range .Items}}<tr><td>{{.ID}}</td><td>{{.Title}}</td><td>{{.Status}}</td><td>{{.Priority}}</td><td>{{.Category}}</td><td>{{range .Tags}}<span>{{.}}</span> {{end}}</td><td>{{if .AssignedAgentID}}{{.AssignedAgentID}}{{else}}—{{end}}</td><td>{{.UpdatedAt.Format "2006-01-02 15:04"}}</td><td><a href="/app/tickets/{{.ID}}/edit">Editar</a></td></tr>{{else}}<tr><td colspan="9">No hay tickets que coincidan con los filtros.</td></tr>{{end}}</tbody></table><p><a href="/app/tickets?page={{.Previous}}">Anterior</a> · <a href="/app/tickets?page={{.Next}}">Siguiente</a></p></main></html>`))

// Ticket list filters mirror the public API query parameters.
type TicketListPage struct {
	Items                                                                                          []models.Ticket
	Q, Status, Priority, Category, Tag, AgentID, CreatedFrom, CreatedTo, Sort, Dir, OrganizationID string
	Page, PerPage, Total, TotalPages, Previous, Next                                               int
	Statuses, Priorities                                                                           []Option
	Dummy                                                                                          models.TicketStatus
}
type Option struct{ Value, Label string }

func RenderTicketList(w http.ResponseWriter, list services.TicketList, q url.Values) {
	p := TicketListPage{Items: list.Items, Q: q.Get("q"), Status: q.Get("status"), Priority: q.Get("priority"), Category: q.Get("category"), Tag: q.Get("tag"), AgentID: q.Get("agent_id"), CreatedFrom: q.Get("created_from"), CreatedTo: q.Get("created_to"), Sort: q.Get("sort"), Dir: q.Get("dir"), OrganizationID: q.Get("organization_id"), Page: list.Page, PerPage: list.PerPage, Total: list.Total, TotalPages: list.TotalPages, Previous: list.Page - 1, Next: list.Page + 1, Statuses: []Option{{"abierto", "Abierto"}, {"en_progreso", "En progreso"}, {"en_espera", "En espera"}, {"resuelto", "Resuelto"}, {"cerrado", "Cerrado"}}, Priorities: []Option{{"baja", "Baja"}, {"media", "Media"}, {"alta", "Alta"}, {"urgente", "Urgente"}}}
	if p.Previous < 1 {
		p.Previous = 1
	}
	if p.Next > list.TotalPages {
		p.Next = list.TotalPages
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = ticketList.Execute(w, p)
}

var ticketForm = template.Must(template.New("ticket-form").Funcs(template.FuncMap{"join": strings.Join}).Parse(`<!doctype html><html lang="es"><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>{{if .ID}}Editar ticket{{else}}Crear ticket{{end}} · TicketFlow</title><style>body{font:16px system-ui;background:#f3f6fa;color:#17243a}.box{max-width:760px;margin:3rem auto;background:#fff;padding:2rem;border-radius:16px}label{display:block;margin:1rem 0 .35rem}input,select,textarea{box-sizing:border-box;width:100%;padding:.75rem;border:1px solid #bbc5d2;border-radius:8px}textarea{min-height:180px}button{margin-top:1rem;padding:.8rem;background:#2558db;color:white;border:0;border-radius:7px}.error{color:#a22435}</style><main class="box"><h1>{{if .ID}}Editar ticket #{{.ID}}{{else}}Crear ticket{{end}}</h1>{{if .Error}}<p class="error">{{.Error}}</p>{{end}}<form method="post"><label>Organización (ID, para el administrador global)</label><input type="number" min="1" name="organization_id" value="{{.Ticket.OrganizationID}}"><label>Título</label><input name="title" maxlength="200" required value="{{.Ticket.Title}}"><label>Descripción</label><textarea name="description" maxlength="20000" required>{{.Ticket.Description}}</textarea><label>Prioridad</label><select name="priority" required>{{range .Priorities}}<option value="{{.Value}}" {{if eq $.Ticket.Priority .Value}}selected{{end}}>{{.Label}}</option>{{end}}</select><label>Categoría</label><input name="category" maxlength="100" required value="{{.Ticket.Category}}"><label>Etiquetas (separadas por coma)</label><input name="tags" value="{{join .Ticket.Tags ", "}}"><button>Guardar</button></form>{{if .ID}}<form method="post" action="/app/tickets/{{.ID}}/status"><label>Estado</label><select name="status">{{range .Statuses}}<option value="{{.Value}}" {{if eq $.Ticket.Status .Value}}selected{{end}}>{{.Label}}</option>{{end}}</select><button>Cambiar estado</button></form>{{if .CanAssign}}<form method="post" action="/app/tickets/{{.ID}}/assign"><label>ID del agente (vacío para desasignar)</label><input type="number" min="1" name="agent_id" value="{{.Ticket.AssignedAgentID}}"><button>Asignar agente</button></form>{{end}}{{end}}<p><a href="/app/tickets">Volver a tickets</a></p></main></html>`))

type TicketFormPage struct {
	ID                   int64
	Ticket               models.Ticket
	Error                string
	CanAssign            bool
	Priorities, Statuses []Option
}

func RenderTicketForm(w http.ResponseWriter, id int64, t models.Ticket, err string, canAssign bool) {
	p := TicketFormPage{ID: id, Ticket: t, Error: err, CanAssign: canAssign, Priorities: []Option{{"baja", "Baja"}, {"media", "Media"}, {"alta", "Alta"}, {"urgente", "Urgente"}}, Statuses: []Option{{"abierto", "Abierto"}, {"en_progreso", "En progreso"}, {"en_espera", "En espera"}, {"resuelto", "Resuelto"}, {"cerrado", "Cerrado"}}}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = ticketForm.Execute(w, p)
}

var exportPage = template.Must(template.New("export-page").Parse(`<!doctype html><html lang="es"><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>Exportar tickets · TicketFlow</title><style>body{font:16px system-ui;background:#f3f6fa;color:#17243a;margin:2rem}main{max-width:780px;margin:auto;background:white;padding:2rem;border-radius:16px}form{display:grid;grid-template-columns:repeat(auto-fit,minmax(210px,1fr));gap:1rem}label{display:block}input,select{box-sizing:border-box;width:100%;padding:.7rem;margin-top:.35rem}button{padding:.8rem;background:#2558db;color:white;border:0;border-radius:7px;align-self:end}.wide{grid-column:1/-1}</style><main><h1>Exportar tickets</h1><p>Se aplican los mismos permisos y filtros que al listado de tickets.</p>{{if .Error}}<p>{{.Error}}</p>{{end}}<form method="post" action="/app/exports"><label>Formato<select name="format"><option value="csv">CSV</option><option value="pdf">PDF</option><option value="zip">ZIP (CSV + PDF)</option></select></label><label>Nombre del archivo<input name="filename" value="tickets" maxlength="100"></label><label>Buscar texto<input name="q"></label><label>Estado<select name="status"><option value="">Todos</option><option value="abierto">Abierto</option><option value="en_progreso">En progreso</option><option value="en_espera">En espera</option><option value="resuelto">Resuelto</option><option value="cerrado">Cerrado</option></select></label><label>Prioridad<select name="priority"><option value="">Todas</option><option value="baja">Baja</option><option value="media">Media</option><option value="alta">Alta</option><option value="urgente">Urgente</option></select></label><label>Categoría<input name="category"></label><label>Etiqueta<input name="tag"></label><label>ID del agente<input type="number" min="1" name="agent_id"></label><label>Fecha inicial (RFC3339)<input name="created_from" placeholder="2026-01-01T00:00:00Z"></label><label>Fecha final (RFC3339)<input name="created_to" placeholder="2026-01-31T23:59:59Z"></label><label>Ordenar por<select name="sort"><option value="created_at">Fecha de creación</option><option value="updated_at">Fecha de actualización</option><option value="title">Título</option><option value="status">Estado</option><option value="priority">Prioridad</option><option value="category">Categoría</option></select></label><label>Dirección<select name="dir"><option value="desc">Descendente</option><option value="asc">Ascendente</option></select></label><label>Organización (ID; solo global)<input type="number" min="1" name="organization_id"></label><button class="wide">Descargar exportación</button></form><p><a href="/app/tickets">Volver a tickets</a></p></main></html>`))

type ExportPage struct{ Error string }

func RenderExportPage(w http.ResponseWriter, status int, err string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = exportPage.Execute(w, ExportPage{Error: err})
}

var auditPage = template.Must(template.New("audit-page").Parse(`<!doctype html><html lang="es"><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>Auditoría · TicketFlow</title><style>body{font:16px system-ui;background:#f3f6fa;color:#17243a;margin:2rem}main{max-width:1100px;margin:auto;background:#fff;padding:2rem;border-radius:16px}table{width:100%;border-collapse:collapse}th,td{text-align:left;vertical-align:top;padding:.7rem;border-bottom:1px solid #ddd}pre{white-space:pre-wrap;word-break:break-word;margin:0}</style><main><h1>Registro de auditoría</h1><p>Eventos recientes de la organización.</p><table><thead><tr><th>Fecha</th><th>Usuario</th><th>Acción</th><th>Datos</th></tr></thead><tbody>{{range .Items}}<tr><td>{{.At.Format "2006-01-02 15:04:05 UTC"}}</td><td>{{.UserID}}</td><td>{{.Action}}</td><td><pre>{{printf "%v" .Data}}</pre></td></tr>{{else}}<tr><td colspan="4">No hay eventos registrados.</td></tr>{{end}}</tbody></table><p><a href="/app/tickets">Volver al panel</a></p></main></html>`))

type AuditPage struct{ Items []models.AuditEntry }

func RenderAudit(w http.ResponseWriter, status int, items []models.AuditEntry) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = auditPage.Execute(w, AuditPage{Items: items})
}
