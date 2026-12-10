# TicketFlow · Módulos 1 a 5

Aplicación web de gestión de incidencias, desarrollada por módulos. Incluye autenticación y sesiones, organizaciones y usuarios con control por roles, tickets, exportaciones, auditoría, registros estructurados y notificaciones.

## Requisitos y dependencias

- Go 1.27.5 o superior, usando `net/http`, `html/template`, `database/sql` y `testing` de la biblioteca estándar.
- `modernc.org/sqlite`: driver SQLite puro Go para una base en memoria sin CGO.
- `codeberg.org/go-pdf/fpdf`: generación de resúmenes PDF dentro del proceso con fuentes estándar, sin binarios ni servicios externos.
- No se usan otros servicios externos ni dependencias de autenticación.
- El hash de contraseñas usa PBKDF2-HMAC-SHA256 implementado con la biblioteca estándar.

## Instalación y ejecución

Se necesita Go 1.27.5. Desde la raíz del repositorio descarga las dependencias declaradas en `go.mod`:

```sh
go mod download
```

La base SQLite se crea en memoria al iniciar la aplicación. Configuración opcional: `HTTP_ADDR` (por defecto `:8080`), `PORT`, `TOKEN_TTL` (por defecto `24h`), `RECOVERY_CODE_TTL` (por defecto `30m`) e `INVITATION_TTL` (por defecto `72h`). Para aprovisionar el primer administrador global, define `BOOTSTRAP_ADMIN_EMAIL`, `BOOTSTRAP_ADMIN_NAME` y `BOOTSTRAP_ADMIN_PASSWORD`; la contraseña debe tener al menos 12 caracteres.

Arranca la aplicación con:

```sh
go run ./cmd/ticketflow
```

Los mensajes enviados por correo se guardan en memoria en esta aplicación y desaparecen al reiniciar.

## API

- `POST /api/v1/auth/register`: JSON `{ "email", "name", "password" }`, devuelve el usuario sin datos secretos.
- `POST /api/v1/auth/login`: JSON `{ "email", "password" }`, devuelve `access_token`, `token_type`, `expires_at` y usuario.
- `POST /api/v1/auth/logout`: requiere `Authorization: Bearer <token>`; revoca el token.
- `GET /api/v1/auth/me`: requiere bearer token vigente.
- `POST /api/v1/auth/recovery`: JSON `{ "email" }`; solicita un código y no revela si la cuenta existe.
- `POST /api/v1/auth/reset`: JSON `{ "email", "code", "password" }`; consume el código una sola vez y revoca las sesiones activas.

Las páginas del panel se sirven en `/app/register`, `/app/login` y `/app/recovery`; después de pedir recuperación se muestra el formulario `/app/reset`. Los códigos de recuperación e invitación se guardan mediante `mail.Memory` para uso en pruebas.

## Organizaciones y roles

Los roles son `global_admin`, `org_admin`, `agent` y `client`. El registro público asigna `client`; el primer `global_admin` se aprovisiona con las variables de arranque. El administrador global puede crear, consultar, listar y desactivar organizaciones. Al desactivar una organización se desactivan sus miembros y se invalidan sus sesiones al autenticar.

- `POST /api/v1/organizations` y `GET /api/v1/organizations`: crear y listar organizaciones (administrador global).
- `GET /api/v1/organizations/{organizationID}` y `DELETE /api/v1/organizations/{organizationID}`: consultar y desactivar (administrador global).
- `GET /api/v1/organizations/{organizationID}/users`: listar usuarios. El administrador de organización solo accede a su organización; el global puede acceder a cualquiera.
- `POST /api/v1/organizations/{organizationID}/invitations`: invita por `{ "email", "role" }`. El correo contiene un enlace de aceptación de un solo uso.
- `POST /api/v1/invitations/accept`: consume `{ "token", "name", "password" }` y crea la cuenta con el rol y organización invitados.
- `PATCH /api/v1/organizations/{organizationID}/users/{userID}/role` con `{ "role" }`: cambiar rol.
- `POST /api/v1/organizations/{organizationID}/users/{userID}/deactivate` y `/reactivate`: cambiar el estado. Las cuentas desactivadas no pueden iniciar sesión y se revocan sus sesiones.

La gestión web de usuarios está en `/app/users`; un administrador de organización entra directamente a su organización y el administrador global indica `?organization_id={id}`. La aceptación de invitaciones se sirve en `/app/accept-invitation`.

## Tickets

Los tickets pertenecen a una organización. Prioridades: `baja`, `media`, `alta`, `urgente`. Estados: `abierto`, `en_progreso`, `en_espera`, `resuelto`, `cerrado`.

- `POST /api/v1/tickets`: crea un ticket con `title`, `description`, `priority`, `category`, `tags`; el administrador global indica además `organization_id`.
- `GET /api/v1/tickets/{ticketID}` y `GET /api/v1/tickets`: consulta individual y listado.
- `PUT` o `PATCH /api/v1/tickets/{ticketID}`: actualiza título, descripción, prioridad, categoría y etiquetas.
- `PATCH /api/v1/tickets/{ticketID}/status` con `{ "status" }`: cambia estado.
- `PATCH /api/v1/tickets/{ticketID}/assign` con `{ "agent_id" }`: asigna o desasigna el agente. Solo se aceptan agentes activos de la misma organización.
- `DELETE /api/v1/tickets/{ticketID}`: elimina un ticket dentro del alcance permitido.
- `GET /api/v1/tickets/counts/by-status`: devuelve el total por cada estado, limitado a los tickets visibles para el usuario.

El listado acepta `q`, `status`, `priority`, `category`, `tag`, `agent_id`, `created_from` y `created_to` (fechas RFC3339 inclusivas), además de `sort`, `dir` (`asc` o `desc`), `page` y `per_page` (máximo 100). `sort` admite `id`, `organization_id`, `title`, `description`, `priority`, `status`, `category`, `created_at`, `updated_at`, `created_by`, `assigned_agent_id` y `tags`. Los clientes solo ven y gestionan sus tickets; los agentes y administradores de organización ven los tickets de su organización; el administrador global puede consultar todas las organizaciones o filtrar por `organization_id`.

El panel web incluye el listado con búsqueda y filtros en `/app/tickets`, creación en `/app/tickets/new` y edición en `/app/tickets/{ticketID}/edit`.

## Reportes y exportación

- `GET /api/v1/tickets/export?format=csv|pdf|zip`: exporta todos los tickets que coincidan con los mismos filtros y visibilidad que `GET /api/v1/tickets`. Acepta los parámetros de filtro documentados arriba, más `filename`; el nombre se limpia y recibe la extensión correspondiente. El ZIP contiene `tickets.csv` y `tickets.pdf`.
- El CSV incluye los campos del ticket y sus etiquetas. El PDF muestra título, estado, prioridad y fecha de creación.
- `GET /api/v1/reports/monthly?month=YYYY-MM`: devuelve el resumen JSON de tickets abiertos y cerrados por agente.
- `GET /api/v1/reports/monthly/export?month=YYYY-MM&filename=...`: exporta el resumen mensual en CSV.

En el resumen, “abiertos” significa tickets cuyo estado actual es `abierto` y que se crearon dentro del mes indicado; “cerrados” son tickets en estado actual `cerrado` cuya última actualización ocurrió en ese mes. Los tickets sin agente asignado se agrupan como “Sin asignar”. Los permisos del informe y de las descargas siguen el alcance de tickets de cada rol. El panel de exportación está en `/app/exports` e incluye formato, nombre de archivo y filtros.

## Auditoría, logs y notificaciones

- `GET /api/v1/audit`: consulta paginada de eventos. Admite `action`, `user_id`, `limit` (1–100) y `offset`. Solo acceden administradores globales y de organización; estos últimos ven únicamente los eventos de su organización.
- `GET /api/v1/notifications`: lista las notificaciones de la cuenta autenticada.
- `/app/audit`: panel web de auditoría para administradores.

Se registran inicios y cierres de sesión, invitaciones, cambios de rol, creación, actualización, asignación, cambio de estado y eliminación de tickets, además de exportaciones. Los datos del evento incluyen el usuario, fecha, organización cuando aplica, acción y detalles relevantes. El servidor y la capa HTTP escriben logs JSON estructurados.

Al asignar un ticket se notifica al agente; al cambiar de estado, al creador; al invitar, se envía el correo de invitación. Los mensajes se envían por `mail.Sender` y quedan guardados por `mail.Memory`; las notificaciones de invitación se asocian a la cuenta cuando acepta la invitación.

## Pruebas

Descarga las dependencias y ejecuta todas las pruebas automatizadas:

```sh
go mod download
go test -count=1 ./...
```

Para compilar todos los paquetes sin arrancar el servidor:

```sh
go build ./...
```
