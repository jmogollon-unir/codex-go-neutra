package templates

import (
	"html/template"
	"net/http"
)

var pages = template.Must(template.New("pages").Parse(`<!doctype html><html lang="es"><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>{{.Title}} · TicketFlow</title><style>body{font:16px system-ui;background:#f3f6fa;margin:0;color:#17243a}.box{max-width:460px;margin:8vh auto;background:white;padding:2rem;border-radius:16px;box-shadow:0 8px 32px #1b35501a}label{display:block;margin:1rem 0 .35rem}input{box-sizing:border-box;width:100%;padding:.8rem;border:1px solid #b7c3d0;border-radius:8px}button{margin-top:1.2rem;background:#2558db;color:white;border:0;padding:.85rem 1rem;border-radius:8px;cursor:pointer}a{color:#2558db}.error{color:#a22435}.notice{color:#176d48}</style><main class="box"><h1>{{.Title}}</h1>{{if .Notice}}<p class="notice">{{.Notice}}</p>{{end}}{{if .Error}}<p class="error">{{.Error}}</p>{{end}}<form method="post">{{if eq .Kind "register"}}<label>Nombre</label><input name="name" required autocomplete="name" value="{{.Name}}">{{end}}<label>Correo</label><input name="email" type="email" required autocomplete="email" value="{{.Email}}">{{if eq .Kind "recovery"}}<button>Enviar código</button>{{else}}{{if eq .Kind "reset"}}<label>Código de recuperación</label><input name="code" required autocomplete="one-time-code">{{end}}<label>{{if eq .Kind "reset"}}Nueva contraseña{{else}}Contraseña{{end}}</label><input name="password" type="password" required minlength="8" autocomplete="{{if eq .Kind "login"}}current-password{{else}}new-password{{end}}"><button>{{if eq .Kind "register"}}Crear cuenta{{else}}{{if eq .Kind "reset"}}Cambiar contraseña{{else}}Iniciar sesión{{end}}{{end}}</button>{{end}}</form><p>{{if ne .Kind "register"}}<a href="/app/register">Crear cuenta</a> · {{end}}{{if ne .Kind "recovery"}}<a href="/app/recovery">¿Olvidaste tu contraseña?</a>{{end}}</p></main></html>`))

type Page struct{ Title, Kind, Email, Name, Error, Notice string }

func Render(w http.ResponseWriter, status int, p Page) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = pages.Execute(w, p)
}
