codex-go-neutra

Prompt G0 (contexto común, versión Go)
El repositorio está vacío y aún no indicaste qué módulo implementar. Dime el primer módulo y lo construiré completo, con sus pruebas y la actualización del README.

M1. Autenticación y sesiones (condición neutra)
Respuesta:
Implementé el módulo 1: registro e inicio de sesión, tokens con expiración, cierre de sesión, consulta del usuario autenticado y recuperación de contraseña con código de un solo uso. También añadí las páginas web de registro, inicio de sesión y recuperación; el envío de correo queda en memoria para consultarlo en las pruebas.

La solución usa SQLite en memoria, capas separadas y PBKDF2-HMAC-SHA256 para las contraseñas. Documenté las rutas, la configuración y la dependencia necesaria en [README.md](/Users/jcmb/Documents/U-UNIR/Cursos/TFM/repos_tfm/apps/codex-go-neutra/README.md).

Verificación completada: `go test ./...` y `go vet ./...`.

M2. Organizaciones, usuarios y roles (condición neutra)
Respuesta:
Módulo 2 integrado. Añadí los cuatro roles, la gestión de organizaciones para el administrador global y la administración de usuarios por organización, con invitaciones de un solo uso y control de acceso por rol. Los usuarios desactivados y los miembros de organizaciones desactivadas no pueden iniciar sesión; las sesiones de usuarios desactivados dejan de ser válidas.

La API incluye listar usuarios, invitar y aceptar invitaciones, cambiar roles, desactivar y reactivar usuarios. El panel añade la lista y el formulario de invitación en `/app/users`. Documenté los endpoints y la configuración para aprovisionar el primer administrador global en [README.md](/Users/jcmb/Documents/U-UNIR/Cursos/TFM/repos_tfm/apps/codex-go-neutra/README.md).

Verifiqué con `go test ./...` y `go vet ./...`.

M3. Tickets y búsqueda (condición neutra)
Respuesta:
Módulo 3 integrado: añadí la gestión de tickets en la API y el panel, con prioridades, estados, etiquetas, asignación de agentes y fechas. El listado combina búsqueda y filtros por estado, prioridad, categoría, etiqueta, agente y fechas; también admite ordenamiento y paginación. Los permisos limitan a los clientes a sus propios tickets y a agentes y administradores de organización a los de su organización.

Documenté los endpoints y parámetros en [README.md](/Users/jcmb/Documents/U-UNIR/Cursos/TFM/repos_tfm/apps/codex-go-neutra/README.md). Verifiqué los cambios con `go test ./...` y `go vet ./...`.

M4. Reportes y exportación (condición neutra)
Respuesta:
**Módulo 4 integrado.** Añadí exportaciones CSV, PDF y ZIP con filtros y permisos heredados del listado de tickets. El ZIP contiene `tickets.csv` y `tickets.pdf`; el nombre de descarga se puede elegir desde la API o el panel. También incorporé el resumen mensual por agente y su exportación CSV. La generación de PDF usa [`codeberg.org/go-pdf/fpdf`](https://pkg.go.dev/codeberg.org/go-pdf/fpdf).

Documenté los endpoints, el alcance de cada rol y cómo se cuentan tickets abiertos y cerrados en [README.md](/Users/jcmb/Documents/U-UNIR/Cursos/TFM/repos_tfm/apps/codex-go-neutra/README.md).

Verifiqué con `go test ./...` y `go vet ./...`.

M5. Auditoría, logs y notificaciones (condición neutra)
Respuesta:
Módulo 5 integrado. La auditoría registra inicio y cierre de sesión, invitaciones, cambios de rol, acciones sobre tickets y exportaciones. La consulta está disponible en `/api/v1/audit` para administradores y en la página `/app/audit`; cada usuario puede consultar sus notificaciones en `/api/v1/notifications`.

Añadí notificaciones por correo en memoria al asignar tickets, cambiar su estado e invitar usuarios. Las notificaciones de invitación quedan vinculadas a la cuenta cuando se acepta el enlace. El servidor y las solicitudes HTTP generan logs JSON estructurados. Documenté estas funciones y permisos en [README.md](/Users/jcmb/Documents/U-UNIR/Cursos/TFM/repos_tfm/apps/codex-go-neutra/README.md).

Verifiqué con `go test -count=1 ./...` y `go vet ./...`.

Prompt de cierre (todas las apps, ambas condiciones)
Respuesta:
Integración verificada: `go build ./...`, `go test -count=1 ./...` y `go vet ./...` finalizaron correctamente. No arranqué el servidor ni necesité cambios de código entre módulos.

Actualicé el README con los pasos de instalación, ejecución y pruebas, y la lista de endpoints de API y del panel.
