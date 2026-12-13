# fix-defectos-documentados

Corrección de los ocho defectos que la documentación de arquitectura dejó registrados
(`docs/` y `odd/tasks/architecture-docs.md`, entrada E8). No es una tarea de
documentación: es código, con test primero.

Rama: `feat/robustez-roms`. Ningún cambio puede tocar ficheros fuera de las superficies
declaradas por cada tarea.

## Specs

- **S1**: "arreglar los defectos" — petición del usuario, 2026-12-12.
- **S2** (alcance, decisión del usuario): "Los 5 del informe + los 3 graves de datos
  (recomendado)". Quedan fuera de alcance los hallazgos menores documentados (insignia de
  versión, estilo del tipo `warning`, `toggleAll`, contador de cuota que se incrementa
  antes de la llamada, `getAPICounts` que ignora `Period`, el 429 que no satura al
  proveedor, `max="16"` del campo de workers, `lang="en"` del index). No se tocan.
- **S3** (sufijo de duplicados): `internal/renamer/renamer.go:245-247` — el sufijo único
  es `fmt.Sprintf("%x", time.Now().UnixNano()%0xFFF)` (4096 valores distintos) y **el
  destino no se vuelve a comprobar** antes de `os.Rename`, que en Unix sobrescribe: un
  tercer fichero con el mismo nombre puede machacar al anterior dentro de `duplicados/`.
- **S4** (comprobación de colisión): `internal/renamer/renamer.go:235` —
  `if _, err := os.Stat(newPath); err == nil` trata **cualquier** error (por ejemplo
  `EACCES`) como "destino libre": el renombrado continúa y sobrescribe el fichero
  existente.
- **S5** (filtro de romsets): `internal/files/scanner.go:99-101` —
  `if len(files) > 10 { return false }` descarta el contenedor **antes** de analizar el
  prefijo común, así que un juego legítimo de 11 o más discos o DLCs con nombre base
  común se descarta. Contradice `openspec/specs/filesystem-operations/spec.md` ("NO DEBE
  descartar los archivos que… estén relacionados a un título válido único (ej. DLCs,
  parches, expansiones)").
- **S6** (pérdida de metadatos): `internal/db/sessions.go:202` (`GetPendingFiles`) y
  `:237` (`GetFileByID`) no seleccionan `hash_md5`, `hash_sha1`, `hash_crc32`,
  `name_metadata`, `region_metadata`, `year_metadata`, `company_metadata` ni
  `error_message`, pero `UpdateFileMetadata` (`internal/db/sessions.go:110-125`) escribe
  todas esas columnas: un fichero releído pierde sus huellas y sus metadatos, y un
  renombrado los borra.
- **S7** (estado `paused` inalcanzable): `internal/orchestrator/orchestrator.go:640-645`
  (`Pause`) solo emite el evento `progress`; la fila de `sessions.status` sigue en
  `running`, de modo que la rama que acepta `paused` en `Start`
  (`internal/orchestrator/orchestrator.go:267`) nunca se cumple y `CheckPreviousSession`
  (`app.go:108-140`) informa `running` durante la pausa.
- **S8** (error del proveedor reportado como "no encontrado"):
  `internal/orchestrator/orchestrator.go:487-505` y `:523-539` registran el error del
  proveedor en el registro pero dejan el fichero en `not_found` sin `error_message`: un
  401, un 403 o un 429 son indistinguibles de "el proveedor no conoce este juego".
- **S9** (interfaz sin salida tras un error): `frontend/src/App.svelte:67-69` — el
  manejador del estado `error` no pone `isScraping = false` (a diferencia de `completed` y
  `stopped`, `:70-77`): la interfaz conserva la capa `ENGINE ACTIVE`, el botón de carpeta
  sigue deshabilitado (`:325`), desaparece `START ENGINE` (`:334`) y `launchScraping`
  aborta en `if (isScraping) return;` (`:145`). La aplicación queda sin salida y hay que
  reiniciarla.
- **S10** (`base_url` borrada en cada guardado): `internal/db/credentials.go:50`
  (`base_url=excluded.base_url`) sobrescribe siempre el valor almacenado, y la interfaz
  (`frontend/src/App.svelte:192-193`) siempre envía la cadena vacía: cada guardado de
  credenciales borra la URL base configurada a mano.
- **S11** (método): test primero. Un test RED por regla (S3 a S10), observe RED, la
  corrección, observe GREEN, y después la suite completa y el detector de carreras en
  verde. Las pruebas de sistema de archivos usan `t.TempDir()` y nunca tocan el disco del
  usuario. Cada test comprueba el efecto observable (estado persistido, ficheros en disco,
  mensaje devuelto), nunca una variable interna.
- **S12** (documentación): los documentos que describen estos defectos como hallazgos
  quedan desfasados al corregirlos. Hay que actualizarlos (sección *Hallazgos* de
  `docs/features/*/states.md`, `docs/security/*`, `docs/operations/*`) y volver a pasar
  `docs-check`.
- **S13** (límite): no se corrigen los hallazgos fuera del alcance de S2, no se cambia
  ningún contrato público (los once métodos vinculados de `app.go` y sus firmas), no se
  cambia el esquema de la base de datos y no se toca `frontend/wailsjs/` (los bindings
  generados).

## Tasks

- T1 (S3, S4, S11): renombrado seguro — sufijo de duplicados realmente único y destino
  revalidado antes de renombrar; `os.Stat` distingue "no existe" de cualquier otro error
  y un error inesperado aborta el renombrado en vez de sobrescribir. Route: worker.
  Superficie: `internal/renamer/renamer.go`, `internal/renamer/renamer_test.go`.
  Commit: unidad propia (riesgo: item 1, escritura sobre ficheros del usuario).
- T2 (S5, S11): filtro de romsets — el corte por número de miembros se sustituye por la
  comprobación de título único. Route: worker.
  Superficie: `internal/files/scanner.go`, `internal/files/files_test.go`.
  Commit: unidad propia.
- T3 (S6, S7, S8, S11): base de datos y orquestador — las consultas cargan las columnas
  que `UpdateFileMetadata` escribe; la pausa y la reanudación se persisten en
  `sessions.status`; un error permanente del proveedor deja el fichero en `error` con su
  motivo y `not_found` queda para el "no está en el proveedor". Route: worker.
  Superficie: `internal/db/sessions.go`, `internal/db/db_test.go`,
  `internal/orchestrator/orchestrator.go`, `internal/orchestrator/orchestrator_test.go`.
  Commit: unidad propia.
- T4 (S9, S10, S11): interfaz y credenciales — el estado `error` libera la interfaz y
  `base_url` se conserva cuando el valor enviado está vacío, en el backend y en el
  frontend. Route: worker.
  Superficie: `frontend/src/App.svelte`, `internal/db/credentials.go`,
  `internal/db/credentials_test.go`.
  Commit: unidad propia.
- T5 (S11): verificación de integración — `go build ./...`, `gofmt -l .`, `go vet ./...`,
  `go test ./...`, `go test -race ./...`, `npm run build` (frontend) en verde, más una
  comprobación diferencial de los once métodos vinculados (firma y comportamiento) para
  descartar cambios de contrato. Route: parent. Commit: ninguno.
- T6 (S12, S13): actualizar los documentos afectados y volver a pasar `docs-check`.
  Route: parent. Commit: unidad propia (documentación).
- T7 (S13): revisión nativa (RDD activo): `assess` sobre la unidad de código y revisión
  solo si el `assess` la marca como debida. Route: parent. Commit: ninguno.
- T8 (S11): commits de trabajo, uno por unidad, y cierre del documento de tarea.
  Route: parent.

## Log

- L1 (user): "arreglar los defectos" — 2026-12-12.
- L2 (user, alcance): elige "Los 5 del informe + los 3 graves de datos (recomendado)"
  sobre las otras dos opciones (solo los 5, o los ~20 hallazgos). Los hallazgos menores
  quedan documentados y sin corregir.
- D1 (decision, parent): la regla del filtro de romsets se cambia de forma quirúrgica:
  el corte por número de miembros (>10) solo se aplica cuando los miembros **no**
  comparten un título único. Se normaliza el nombre base de cada miembro (sin extensión y
  sin el marcador final de disco, revisión o parte: `(Disco N)`, `(Disc N)`, `(CD N)`,
  `(Rev N)`, `(Part N)`, `(Parte N)`) y, si todos los miembros comparten ese nombre base,
  el contenedor es válido con cualquier número de miembros. Con diez miembros o menos, la
  regla actual del prefijo común no cambia. `> Inferred: la normalización del nombre base
  es la forma de distinguir "varios discos del mismo juego" de "romset"; la especificación
  (`openspec/specs/filesystem-operations/spec.md`) solo dice "nombres base distintos"`.
- D2 (decision, parent): el fallo permanente del proveedor (401, 403, 429) deja el
  fichero en `error` con el motivo en `error_message`; `not_found` queda reservado para
  "ningún proveedor conoce este juego". Un 404 del proveedor sigue siendo un `not_found`
  sin error (`internal/scraper/screenscraper.go:243-246`).
- D3 (decision, parent): la pausa se persiste como `paused` y la reanudación como
  `running`, para que `Start` (`:267`) pueda reanudarla y `CheckPreviousSession`
  (`app.go:108-140`) informe del estado real.
- E1 (parent verification, T1-T4): cuatro escritores, uno por superficie, en un solo lote.
  Cada uno escribió primero el test RED, observó el fallo, corrigió y observó el GREEN.
  T1 (`64cfb99`): sufijo de duplicado con los nanosecondos completos, destino revalidado
  antes de cada intento, error explícito en lugar de sobrescribir. T2 (`3f34248`): el
  filtro de romsets acepta un contenedor de más de diez miembros si sus miembros
  comparten el nombre base normalizado; con diez o menos no cambia nada. T3 (`e4eeb1f`,
  `f2b07d4`): las consultas cargan las columnas que `UpdateFileMetadata` escribe, la
  pausa y la reanudación se persisten, y un fallo de proveedor deja el fichero en
  `error` con su motivo. T4 (`e6f9399`): los tres estados terminales liberan la interfaz
  por el mismo camino y `base_url` se conserva cuando llega vacía.
- E2 (parent verification, T5): integración en verde: `gofmt -l .` sin salida, `go vet
  ./...` limpio, `go test ./... -count=1` y `go test -race -count=1 ./...` con los siete
  paquetes en verde, `npm run build` del frontend en verde, y el contrato público
  intacto (`git diff 69fd763..HEAD -- app.go frontend/wailsjs/` vacío; los once métodos
  vinculados con su firma). El test de la migración sobre la base viva
  (`internal/db/db_test.go:761`) fallaba por el estado de la máquina (la base local ya
  estaba migrada): se ajustó para que verifique lo que sí depende del código, sin
  tocar el `.db` del usuario.
- E3 (verificador independiente, `gentle-ai-verify`): veredicto favorable sobre las ocho
  correcciones, con 15 sondas propias (RED reproducido en la base 69fd763 y GREEN en el
  candidato) y la salida de los eventos byte a byte idéntica entre base y candidato.
  Ningún hallazgo bloqueante. Cinco salvedades registradas: (1) el 404 de TheGamesDB
  llegaba como fallo — corregido en `1dbbfdf`; (2) un fichero en `error` pierde el
  motivo si se intenta renombrar, camino no alcanzable desde la interfaz; (3) el
  orquestador no es reutilizable entre ejecuciones, preexistente y no alcanzable desde
  la interfaz; (4) queda la ventana TOCTOU entre la comprobación y `os.Rename`; (5) el
  test de la migración depende del estado de la máquina.
- E4 (T7, revisión nativa con RDD activo): el `assess` devolvió riesgo alto (ítem 1, el
  renombrador escribe sobre los ficheros del usuario) y `reviewDue`. El rango completo
  (69fd763..HEAD) no entra en el presupuesto de contexto de los revisores
  (`lens_context_budget_exceeded`): el rango incluía el commit de diseño de otra sesión
  en la misma rama. Reducido al commit del renombrador en un worktree aparte
  (`/tmp/nexus-review-renamer`), el `start` llegó al consentimiento y este fue
  **rechazado** para ese candidato: no se creó autoridad de revisión, así que no hay
  nada que abandonar ni reparar. La revisión nativa queda sin hacer, no aprobada.
- E5 (T6): 30 documentos actualizados (los que describían los defectos y los que
  tienen entre sus fuentes código corregido), cada hallazgo corregido anotado con su
  commit, y `docs-check` en verde: "34 document(s), all current at 74e7164". El contrato
  de la API se regeneró con `node scripts/gen-api-docs.mjs`.
- E6 (T8): las correcciones van en seis commits de trabajo, uno por unidad y por
  comportamiento (`64cfb99`, `3f34248`, `e4eeb1f`, `f2b07d4`, `e6f9399`, `1dbbfdf`), más
  el documento de tarea (`2fb2f14`) y la documentación (`7911342`). El cambio del README
  que el usuario tenía sin confirmar sigue sin commitear, y los commits de la otra
  sesión de diseño (`89c4770`, `74e7164`) no se han tocado.
