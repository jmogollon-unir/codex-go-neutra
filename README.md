# TicketFlow · Módulo 1: autenticación y sesiones

Aplicación web de gestión de incidencias, desarrollada por módulos. Este primer módulo incorpora registro, inicio y cierre de sesión, consulta de identidad y recuperación de contraseña con código de un solo uso.

## Requisitos y dependencias

- Go 1.27.5 o superior, usando `net/http`, `html/template`, `database/sql` y `testing` de la biblioteca estándar.
- `modernc.org/sqlite`: driver SQLite puro Go para una base en memoria sin CGO. No se usan otros servicios externos ni dependencias de autenticación.
- El hash de contraseñas usa PBKDF2-HMAC-SHA256 implementado con la biblioteca estándar.

## Ejecutar

```sh
go run ./cmd/ticketflow
```

Configuración opcional por entorno: `HTTP_ADDR` (por defecto `:8080`), `PORT`, `TOKEN_TTL` (por defecto `24h`) y `RECOVERY_CODE_TTL` (por defecto `30m`). La base de datos se crea nueva en memoria en cada arranque.

## API

- `POST /api/v1/auth/register`: JSON `{ "email", "name", "password" }`, devuelve el usuario sin datos secretos.
- `POST /api/v1/auth/login`: JSON `{ "email", "password" }`, devuelve `access_token`, `token_type`, `expires_at` y usuario.
- `POST /api/v1/auth/logout`: requiere `Authorization: Bearer <token>`; revoca el token.
- `GET /api/v1/auth/me`: requiere bearer token vigente.
- `POST /api/v1/auth/recovery`: JSON `{ "email" }`; solicita un código y no revela si la cuenta existe.
- `POST /api/v1/auth/reset`: JSON `{ "email", "code", "password" }`; consume el código una sola vez y revoca las sesiones activas.

Las páginas del panel se sirven en `/app/register`, `/app/login` y `/app/recovery`; después de pedir recuperación se muestra el formulario `/app/reset`. Los códigos de correo se capturan mediante `mail.Memory` para uso en pruebas.

## Pruebas

```sh
go test ./...
```
