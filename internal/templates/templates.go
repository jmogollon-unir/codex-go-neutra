package templates

import (
	"html/template"
	"net/http"
	"ticketflow/internal/models"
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
