---
title: "Feature user-interface-wails: modelos de datos"
owner: TBD
sources:
  - frontend/wailsjs/go/models.ts
  - frontend/wailsjs/go/main/App.d.ts
  - app.go
  - internal/orchestrator/orchestrator.go
  - internal/db/credentials.go
  - frontend/src/App.svelte
verified: 1dbbfdf9ae26b4a8e705d3bea67bb6ada5e41f51
status: current
---

# Modelos de datos de la interfaz

Tres grupos de datos en la interfaz:

1. Los **modelos que cruzan el puente** de Wails: los que el backend devuelve como
   respuesta de un método vinculado y los que viajan en el evento `progress`.
2. Los **modelos locales** que la interfaz deriva de esos datos y mantiene en sus
   variables reactivas.
3. Las **claves de configuración** que la interfaz lee y escribe, cuyo catálogo está en
   [Configuración](../../operations/config.md).

## Modelos que cruzan el puente

Los cuatro modelos siguientes son cargas útiles JSON, no tablas: no tienen claves foráneas
entre sí. Las relaciones del diagrama expresan **qué produce o habilita qué**, no
integridad referencial.

```mermaid
erDiagram
    APICredentials {
        string Provider
        string Username
        string Password
        string APIKey
        string BaseURL
        boolean IsActive
        boolean SearchByHash
        boolean SearchByName
    }
    SessionInfo {
        boolean found
        string status
        string root_path
        int total_files
        int done_files
        int failed_files
    }
    ErrorResult {
        int file_id
        string filename
        string reason
    }
    Progress {
        int id
        int total
        int processed
        string current_file
        string proposed_name
        string status
        string message
        map api_counts
    }
    APICredentials ||--o{ Progress : habilita
    SessionInfo ||--o{ ErrorResult : origina
```

- `APICredentials` **habilita** `Progress`: solo los proveedores con `IsActive` a `true`
  entran en el orquestador (`app.go:195`, `app.go:204`), y es el orquestador quien emite el
  evento (`app.go:226-234`).
- `SessionInfo` **origina** `ErrorResult`: el renombrado resuelve la sesión propietaria de
  cada fila (`app.go:391-398`) y cada fallo se devuelve con la identidad de esa fila.

> Inferred: la relación `APICredentials → Progress` no está en el código como una
> referencia; es la lectura de que un evento `progress` solo existe si había al menos un
> proveedor activo que habilitó la ejecución.

### `main.SessionInfo`

Respuesta de `CheckPreviousSession(rootPath)`. Modelo Go: `app.go:92-104`. Modelo TypeScript:
`frontend/wailsjs/go/models.ts:50-71`. **Viaja en `snake_case`** (etiquetas `json` en
`app.go:92-104`).

| Campo | Tipo | Significado | Valores válidos | Quién lo escribe |
|---|---|---|---|---|
| `found` | `boolean` | Si existe una sesión anterior **para la ruta indicada** | `true`, `false` | El backend, en `CheckPreviousSession` (`app.go:108-141`); `false` si la base de datos no está inicializada (`app.go:109-111`) |
| `status` | `string` | Estado de esa sesión anterior | `running`, `paused`, `completed`, `stopped` (`internal/db/migrations/001_initial_schema.sql:12`), `error` (`internal/orchestrator/orchestrator.go:427`) | El backend, al cerrar la ejecución |
| `root_path` | `string` | Ruta raíz de la sesión | Ruta absoluta del directorio escaneado | El backend |
| `total_files` | `int` | Ficheros de la sesión | ≥ 0 | El backend, con `GetSessionProgress` (`app.go:127`) |
| `done_files` | `int` | Ficheros con resultado correcto (`found` o `renamed`) | 0 ≤ valor ≤ `total_files` | El backend (`app.go:98-100`) |
| `failed_files` | `int` | Ficheros terminados sin resultado correcto | ≥ 0 | El backend (`app.go:101-104`) |

### `main.ErrorResult`

Respuesta de `ApplyRenaming(ids)`: la lista de fallos del renombrado, **vacía si todo fue
bien**. Modelo Go: `app.go:334-338`. Modelo TypeScript:
`frontend/wailsjs/go/models.ts:34-49`. **Viaja en `snake_case`**.

| Campo | Tipo | Significado | Valores válidos | Quién lo escribe |
|---|---|---|---|---|
| `file_id` | `number` (`int64`) | Identidad estable de la fila a la que pertenece el fallo | `0` = el fallo es de la operación, no de un fichero; `> 0` = id del fichero de sesión | El backend, en `ApplyRenaming` (`app.go:341-458`) |
| `filename` | `string` | Nombre mostrado del fichero fallido | `System` si `file_id` es 0 (`app.go:347`); `ID: <n>` si la fila no se pudo leer (`app.go:363`); el nombre del fichero en los demás casos (`app.go:378`, `app.go:395`) | El backend |
| `reason` | `string` | Causa del fallo, en texto libre | Cualquiera: es el mensaje del error original | El backend |

El contrato de este modelo, incluida la convención de `file_id == 0`, está en el
[catálogo de errores](../../operations/errors.md) y en el
[glosario](../../glossary.md) ("Error de renombrado").

### `db.APICredentials`

Respuesta de `GetAPICredentials(provider)`. Modelo Go: `internal/db/credentials.go:8-17`.
Modelo TypeScript: `frontend/wailsjs/go/models.ts:3-28`. **Viaja en `PascalCase`**: el tipo no
tiene etiquetas `json`, así que viajan los nombres de los campos de Go.

| Campo | Tipo | Significado | Valores válidos | Quién lo escribe |
|---|---|---|---|---|
| `Provider` | `string` | Identificador del proveedor | `screenscraper`, `thegamesdb` (los dos que la interfaz usa, `frontend/src/App.svelte:192-193`) | La interfaz, con `SaveAPICredentials` |
| `Username` | `string` | Id de desarrollador de ScreenScraper | Texto libre | La interfaz |
| `Password` | `string` | Token de ScreenScraper, **en claro**: el backend lo descifra antes de devolverlo | Texto libre | La interfaz; se cifra al guardar (`internal/db/credentials.go:25-32`) |
| `APIKey` | `string` | Clave de TheGamesDB, en claro por el mismo motivo | Texto libre | La interfaz; se cifra al guardar (`internal/db/credentials.go:34-41`) |
| `BaseURL` | `string` | URL base del proveedor | La interfaz la envía tal y como la leyó con las credenciales (`frontend/src/App.svelte:94`, `:103`, `:203-204`) | La interfaz |
| `IsActive` | `boolean` | Si el proveedor participa en el escaneo | `true`, `false` | La interfaz |
| `SearchByHash` | `boolean` | Si ese proveedor se consulta por hash | `true`, `false` | La interfaz |
| `SearchByName` | `boolean` | Si ese proveedor se consulta por nombre | `true`, `false` | La interfaz |

El cifrado de la contraseña y de la clave de API, y la clave con la que se cifra, están
documentados en [Autenticación y autorización](../../security/auth.md) y en el
[ADR 0001](../../adr/0001-clave-de-cifrado-en-el-codigo.md).

### `orchestrator.Progress`

Carga útil del evento `progress`, el único que el backend emite hacia la interfaz
(`app.go:227`). Modelo Go: `internal/orchestrator/orchestrator.go:27-36`.

| Campo | Tipo | Significado | Valores válidos | Quién lo escribe |
|---|---|---|---|---|
| `id` | `number` (`int64`, `json:"id,omitempty"`) | Id del fichero de sesión al que corresponde el evento | Se omite del JSON cuando es 0 | El orquestador (`internal/orchestrator/orchestrator.go:681-688`, `:751-762`) |
| `total` | `number` (`int32`) | Ficheros que forman la cola de la ejecución | ≥ 0 | El orquestador |
| `processed` | `number` (`int32`) | Ficheros ya procesados | ≥ 0 | El orquestador |
| `current_file` | `string` | Nombre del fichero en curso | Nombre del contenedor si el ROM está dentro de un contenedor (`internal/renamer/renamer.go:141-146`) | El orquestador |
| `proposed_name` | `string` | Nombre nuevo propuesto para el fichero | Vacío mientras no hay propuesta; es lo que dispara la creación de una fila en la tabla | El orquestador (`internal/orchestrator/orchestrator.go:757`) |
| `status` | `string` | Estado de la ejecución | `running`, `paused`, `completed`, `stopped`, `error` | El orquestador (`internal/orchestrator/orchestrator.go:429`, `:472`, `:566`, `:772`, `:791`) |
| `message` | `string` | Mensaje legible para el usuario | Se omite del JSON cuando está vacío | El orquestador |
| `api_counts` | `map` (`map[string]int`, `json:"api_counts,omitempty"`) | Peticiones del mes en curso por proveedor | `{"screenscraper": <n>, "thegamesdb": <n>}`; se omite cuando está vacío | El orquestador (`internal/orchestrator/orchestrator.go:269-284`) |

Los valores de `status` **son** los estados que la interfaz usa; su ciclo de vida está en
[states.md](states.md).

## Modelos locales de la interfaz

La interfaz no guarda los modelos del backend tal cual: los copia a variables reactivas y
añade los campos que necesita para pintar. Estos son los modelos que existen solo en el
frontend.

```mermaid
classDiagram
    class ProgressView {
        number total
        number processed
        string current_file
        string proposed_name
        string status
    }
    class MatchRow {
        number id
        string original
        string proposed
        boolean selected
        string status
        string error
    }
    class LogEntry {
        string msg
        string type
        string time
    }
    class ApiCount {
        number Count
    }
    ProgressView "1" --> "0..50" MatchRow : inserta
    ProgressView ..> ApiCount : actualiza
```

### `progress` (espejo de `Progress`)

Variable `progress` (`frontend/src/App.svelte:19`). Es **el mismo objeto** que el backend
envía: el manejador del evento hace `progress = data` (`frontend/src/App.svelte:58`), sin
fusionar con el valor anterior.

| Campo | Tipo | Significado | Valores válidos | Quién lo escribe |
|---|---|---|---|---|
| `total` | `number` | Cola de ficheros, para el porcentaje y el contador `Queue` | ≥ 0 | El backend, vía el evento `progress` |
| `processed` | `number` | Ficheros procesados, para el porcentaje y el contador `Processed` | ≥ 0 | El backend, vía el evento `progress` |
| `current_file` | `string` | Texto de la línea `Live Stream` | `""` o el nombre del fichero | El backend, vía el evento `progress` |
| `proposed_name` | `string` | No se pinta directamente: su presencia crea una fila de la tabla | `""` o el nombre propuesto | El backend, vía el evento `progress` |
| `status` | `string` | Estado de la ejecución que decide qué botones se muestran | `idle` (solo el valor inicial, `frontend/src/App.svelte:19`), `running`, `paused`, `completed`, `stopped`, `error` | El backend, vía el evento `progress` |

### `matchedFiles` (filas de la tabla)

Variable `matchedFiles` (`frontend/src/App.svelte:22`). Cada elemento es una fila de la
tabla de coincidencias.

| Campo | Tipo | Significado | Valores válidos | Quién lo escribe |
|---|---|---|---|---|
| `id` | `number` | Id del fichero de sesión, copiado de `data.id`; es la clave con la que el backend devuelve los fallos | Id de fichero | La interfaz, al crear la fila (`frontend/src/App.svelte:68`) |
| `original` | `string` | Nombre original, copiado de `data.current_file` | Texto | La interfaz (`frontend/src/App.svelte:68`) |
| `proposed` | `string` | Nombre propuesto, copiado de `data.proposed_name` | Texto | La interfaz (`frontend/src/App.svelte:68`) |
| `selected` | `boolean` | Si la fila está marcada para renombrar | `true`, `false` | El usuario (casilla de la fila, `frontend/src/App.svelte:430`; casilla de cabecera, `frontend/src/App.svelte:420` → `toggleAll`, `frontend/src/App.svelte:245-247`) |
| `status` | `string` | Estado visual de la fila | Sin valor (pendiente), `renamed`, `error` | La interfaz, al resolver `ApplyRenaming` (`frontend/src/App.svelte:282`, `:287`, `:289`) |
| `error` | `string` | Motivo del fallo, pintado bajo el nombre propuesto | Texto | La interfaz (`frontend/src/App.svelte:282`, `:287`) |

La lista está **acotada a 50 filas**: cada evento con `proposed_name` antepone una fila y
recorta el resto (`frontend/src/App.svelte:68-69`, `matchedFiles.slice(0, 49)`).

### `logs` (consola de salida)

Variable `logs` (`frontend/src/App.svelte:20`).

| Campo | Tipo | Significado | Valores válidos | Quién lo escribe |
|---|---|---|---|---|
| `msg` | `string` | Texto del mensaje | Texto | La interfaz, con `addLog` (`frontend/src/App.svelte:126-128`) |
| `type` | `string` | Clase visual del mensaje | `info`, `success`, `error`, `warning` | Quien llama a `addLog` |
| `time` | `string` | Hora local de la anotación | `new Date().toLocaleTimeString()` (`frontend/src/App.svelte:127`) | La interfaz |

La lista conserva los **100 últimos** mensajes (`frontend/src/App.svelte:127`,
`logs.slice(0, 99)`).

### `apiCounts`

Variable `apiCounts` (`frontend/src/App.svelte:50`), un objeto indexado por proveedor.

| Campo | Tipo | Significado | Valores válidos | Quién lo escribe |
|---|---|---|---|---|
| `apiCounts[proveedor].Count` | `number` | Peticiones del mes en curso a ese proveedor | ≥ 0 | El evento `progress` (`frontend/src/App.svelte:59-63`) y `refreshAPICounts` (`frontend/src/App.svelte:227-239`), que lee las claves `api_tracker_screenscraper` y `api_tracker_thegamesdb` |

## Claves de configuración que toca la interfaz

El catálogo completo de claves, sus valores por defecto y quién las escribe está en
[Configuración](../../operations/config.md); la interfaz no lo reproduce. Lo que sí hace:

- **Lee** al arrancar: `naming_template`, `worker_count`, `requests_per_second`,
  `max_attempts`, `quota_limit_screenscraper`, `quota_limit_thegamesdb`, `search_by_hash`,
  `search_by_name` (`frontend/src/App.svelte:109-116`) y los dos contadores
  `api_tracker_*` (`frontend/src/App.svelte:228`, `:233`).
- **Escribe** al pulsar `SYNC CHANGES`: `naming_template` y los cinco valores numéricos
  (`frontend/src/App.svelte:206-214`).

## Hallazgos

- **Dos convenciones de nombres conviven en el puente.** `SessionInfo` y `ErrorResult`
  viajan en `snake_case` (etiquetas `json`), y `db.APICredentials` en `PascalCase`, porque
  el tipo no lleva etiquetas. La interfaz reproduce las dos: `prev.found`
  (`frontend/src/App.svelte:134`) frente a `ssCreds.Username`
  (`frontend/src/App.svelte:83`).
- **`search_by_hash` y `search_by_name` se leen y se descartan.** La interfaz las carga al
  arrancar (`frontend/src/App.svelte:104-105`) y no las usa en ningún marcado ni las
  vuelve a guardar; el control real es el par de casillas por proveedor, que van a la
  credencial (`frontend/src/App.svelte:192-193`). El efecto de esas dos claves ya está
  recogido en [Configuración](../../operations/config.md#hallazgo-claves-que-el-frontend-lee-y-el-backend-no).
- **`BaseURL` ya no se borra en cada guardado.** *Corregido en `e6f9399`.* Antes, la interfaz la
  enviaba siempre vacía (`frontend/src/App.svelte:192-193`) y `SaveCredentials` sobrescribía
  la columna sin protección (`internal/db/credentials.go:50`, `base_url=excluded.base_url`),
  a diferencia de la contraseña y de la clave de API, que se conservan si llegan vacías
  (`internal/db/credentials.go:48-49`). Ahora una URL base vacía conserva la almacenada
  (`internal/db/credentials.go:50`) y la interfaz envía la que leyó con las credenciales
  (`frontend/src/App.svelte:94`, `:103`, `:203-204`).
- **La insignia `N MATCHES` no es el número de coincidencias.** Muestra
  `matchedFiles.length` (`frontend/src/App.svelte:400`), que está acotado a 50 filas
  (`frontend/src/App.svelte:65`).
- **El tipo de mensaje `warning` no tiene estilo.** La consola solo distingue `error`,
  `success` e `info` (`frontend/src/App.svelte:454`, `frontend/src/style.css:335-337`):
  los avisos de `saveNumberSetting` (`frontend/src/App.svelte:178`) se pintan como
  información.

## Open questions

- ¿Debe unificarse la convención de nombres de los modelos del puente (`snake_case` frente
  a `PascalCase`)? `TBD (owner: mantenedor del repositorio)`.
- ¿Debe la interfaz poder editar `BaseURL` de un proveedor? Hoy el backend ya no sobrescribe
  la columna cuando el valor llega vacío, pero la interfaz no tiene campo para editarla.
  `TBD (owner: mantenedor del repositorio)`.
- ¿El tope de 50 filas de la tabla debe ser configurable o eliminarlo? `TBD (owner:
  mantenedor del repositorio)`.

## Ver también

- [Interfaz de escritorio (Wails)](README.md)
- [Estados de la interfaz](states.md)
- [Flujos de usuario](flows.md)
- [Contrato de la API](../../api/wails-bindings.md)
- [Configuración](../../operations/config.md)
- [Catálogo de errores](../../operations/errors.md)
- [Glosario](../../glossary.md)
