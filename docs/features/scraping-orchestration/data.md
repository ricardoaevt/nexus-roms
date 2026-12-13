---
title: Datos de la orquestación del escaneo
owner: TBD
sources:
  - internal/db/migrations/001_initial_schema.sql
  - internal/db/migrations/002_attempts.sql
  - internal/db/sessions.go
  - internal/db/db.go
  - internal/orchestrator/orchestrator.go
  - app.go
verified: 1dbbfdf9ae26b4a8e705d3bea67bb6ada5e41f51
status: current
---

# Datos

El modelo de la feature son dos tablas: `sessions` (la [sesión](../../glossary.md)) y
`session_files` (los [ficheros de sesión](../../glossary.md)). El esquema es el de las
migraciones embebidas en el binario (`internal/db/db.go:11-17`), no una copia: la base de
datos local se crea y se actualiza con esos ficheros.

```mermaid
erDiagram
    SESSIONS ||--o{ SESSION_FILES : "contiene"
    SESSIONS {
        INTEGER id PK "AUTOINCREMENT"
        TEXT root_path "directorio raíz del escaneo"
        TEXT status "máquina de estados de la sesión"
        DATETIME created_at "CURRENT_TIMESTAMP"
        DATETIME updated_at "CURRENT_TIMESTAMP"
    }
    SESSION_FILES {
        INTEGER id PK "AUTOINCREMENT"
        INTEGER session_id FK "sessions.id, ON DELETE CASCADE"
        TEXT relative_path "ruta del miembro dentro del contenedor"
        TEXT filename "nombre base del fichero"
        TEXT container_path "ruta del archivo comprimido, NULL si no está dentro"
        TEXT hash_md5 "huella MD5"
        TEXT hash_sha1 "huella SHA1"
        TEXT hash_crc32 "huella CRC32"
        TEXT name_metadata "nombre del juego"
        TEXT region_metadata "región"
        TEXT year_metadata "año"
        TEXT company_metadata "compañía"
        TEXT new_name "nombre propuesto por la plantilla"
        TEXT status "máquina de estados del fichero"
        TEXT error_message "motivo del fallo"
        INTEGER attempts "intentos de procesado"
    }
```

> Inferred: la relación es `1:N` y no `N:1` con borrado en cascada: `session_files.session_id`
> declara `FOREIGN KEY (session_id) REFERENCES sessions(id) ON DELETE CASCADE`
> (`internal/db/migrations/001_initial_schema.sql:34`). La cascada no se ejecuta en el código
> de la aplicación, porque ninguna sentencia borra sesiones.

## Tabla `sessions`

| Campo | Tipo | Significado | Valores válidos | Quién lo escribe |
|---|---|---|---|---|
| `id` | `INTEGER` | Identificador de la sesión; correlativo y monotono | Entero positivo | SQLite (`AUTOINCREMENT`, `internal/db/migrations/001_initial_schema.sql:9`); lo devuelve `CreateSession` (`internal/db/sessions.go:50-57`) |
| `root_path` | `TEXT` | Directorio raíz del escaneo, tal y como lo pasó el usuario | Ruta absoluta del sistema de ficheros | `CreateSession` (`internal/db/sessions.go:50-57`), llamado desde `internal/orchestrator/orchestrator.go:318` |
| `status` | `TEXT` | Estado de la sesión en la [máquina de estados](states.md) | `running`, `paused`, `completed`, `stopped`, `error` (ver [Estados](states.md)) | `UpdateSessionStatus` (`internal/db/sessions.go:87-91`), invocado desde `internal/orchestrator/orchestrator.go:313` (reanudación), `:393` (`setRunStatus`, con la pausa y la reanudación) y `:414` (`finishRun`, al terminar la ejecución), y desde `app.go:179` |
| `created_at` | `DATETIME` | Momento de la creación de la sesión | Marca de tiempo | SQLite, por defecto `CURRENT_TIMESTAMP` (`internal/db/migrations/001_initial_schema.sql:11`) |
| `updated_at` | `DATETIME` | Momento del último cambio de estado | Marca de tiempo | SQLite, por defecto `CURRENT_TIMESTAMP`; `UpdateSessionStatus` lo reescribe con `CURRENT_TIMESTAMP` (`internal/db/sessions.go:88`) |

## Tabla `session_files`

| Campo | Tipo | Significado | Valores válidos | Quién lo escribe |
|---|---|---|---|---|
| `id` | `INTEGER` | Identificador del fichero de sesión; es el `file_id` que viaja en el evento `progress` y en los errores de renombrado | Entero positivo | SQLite (`AUTOINCREMENT`, `internal/db/migrations/001_initial_schema.sql:19`); lo devuelve `AddFile` (`internal/db/sessions.go:93-108`) |
| `session_id` | `INTEGER` | Sesión propietaria del fichero | `sessions.id` | `AddFile` (`internal/db/sessions.go:93-108`), desde `internal/orchestrator/orchestrator.go:291-298` |
| `relative_path` | `TEXT` | Ruta del fichero respecto a la raíz de la sesión; dentro de un contenedor es la ruta del **miembro** | Ruta relativa no vacía | `AddFile` (`internal/db/sessions.go:93-108`); después de un renombrado, `UpdateFilePaths` (`internal/db/sessions.go:133-143`) |
| `filename` | `TEXT` | Nombre base del fichero o del miembro | Nombre de fichero | `AddFile` (`internal/db/sessions.go:93-108`); después de un renombrado, `UpdateFilePaths` (`internal/db/sessions.go:133-143`) |
| `container_path` | `TEXT` | Ruta del [contenedor](../../glossary.md) respecto a la raíz de la sesión; `NULL` si el fichero no vive dentro de uno | Ruta relativa o `NULL` | `AddFile` (`internal/db/sessions.go:93-108`); después de un renombrado, `UpdateFilePaths` (`internal/db/sessions.go:133-143`) |
| `hash_md5` | `TEXT` | Huella MD5 del contenido | Hexadecimal de 32 caracteres o `NULL` | El orquestador, en `processFile` (`internal/orchestrator/orchestrator.go:454`), persistido por `UpdateFileMetadata` (`internal/db/sessions.go:110-131`) |
| `hash_sha1` | `TEXT` | Huella SHA1 del contenido | Hexadecimal de 40 caracteres o `NULL` | El orquestador, en `processFile` (`internal/orchestrator/orchestrator.go:455`) |
| `hash_crc32` | `TEXT` | Huella CRC32 del contenido | Hexadecimal de 8 caracteres o `NULL` | El orquestador, en `processFile` (`internal/orchestrator/orchestrator.go:456`) |
| `name_metadata` | `TEXT` | Nombre del juego que devuelve el proveedor | Texto libre o `NULL` | `applyMetadata` (`internal/orchestrator/orchestrator.go:589`) |
| `region_metadata` | `TEXT` | Región del juego | Texto libre o `NULL` | `applyMetadata` (`internal/orchestrator/orchestrator.go:590`) |
| `year_metadata` | `TEXT` | Año del juego | Texto libre o `NULL` | `applyMetadata` (`internal/orchestrator/orchestrator.go:591`) |
| `company_metadata` | `TEXT` | Compañía del juego | Texto libre o `NULL` | `applyMetadata` (`internal/orchestrator/orchestrator.go:592`) |
| `new_name` | `TEXT` | Nombre propuesto para el fichero, sin extensión | Texto libre o `NULL` | `applyMetadata` (`internal/orchestrator/orchestrator.go:598-612`), con `renamer.FormatName` |
| `status` | `TEXT` | Estado del fichero en la [máquina de estados](states.md) | `pending`, `hashing`, `scraping`, `found`, `not_found`, `renamed`, `error` (ver [Estados](states.md)) | El orquestador (`internal/orchestrator/orchestrator.go:528`, `:552`, `:561`, `:659`, `:665`, `:718`) y la feature de renombrado (`app.go:421`, `app.go:463`) |
| `error_message` | `TEXT` | Motivo por el que el fichero no llegó a identificarse | Texto libre o `NULL` | El orquestador, con el error de la huella (`internal/orchestrator/orchestrator.go:553`), con el motivo del fallo del proveedor (`:660-663`) o con la explicación del límite mensual (`:670-674`); la feature de renombrado, con el fallo del renombrado (`app.go:421`) |
| `attempts` | `INTEGER` | Número de veces que se ha procesado el fichero | Entero ≥ 0 | `IncrementFileAttempts` (`internal/db/sessions.go:169-188`), invocado desde `internal/orchestrator/orchestrator.go:519`; la columna se añadió con `internal/db/migrations/002_attempts.sql` |

## Notas sobre el modelo

- **Las columnas las posee la feature, no el esquema**: `status`, `attempts`, `root_path`,
  `error_message`, las huellas y los metadatos son los datos que esta feature escribe; el
  resto de las tablas de la base de datos (`config`, `api_credentials`) pertenecen a otras
  features ([Gestión de proveedores](../api-management/README.md)).
- **`attempts` es una migración idempotente**: `migrateAttempts` comprueba
  `PRAGMA table_info(session_files)` antes de ejecutar `ALTER TABLE`
  (`internal/db/db.go:61-75`), de modo que abrir una base de datos ya migrada no falla.
- **El contador de intentos es el único límite de reintento**: `GetPendingFiles` deja fuera
  los ficheros con `attempts >= max_attempts` (`internal/db/sessions.go:236`, `:240-243`); `0` en
  `max_attempts` significa sin límite, igual que en el limitador de tasa.
- **`GetPendingFiles` y `GetFileByID` cargan las mismas columnas que `UpdateFileMetadata`
  escribe**: las dos consultas usan la lista compartida `sessionFileColumns` y el mismo
  lector `scanSessionFile`, así que un fichero releído llega con sus huellas, sus
  metadatos, su nombre propuesto y su mensaje de error, y el siguiente guardado no los
  borra (`internal/db/sessions.go:190-217`, `:229-265`, `:272-281`).
  > Corregido en `e4eeb1f`: antes, las dos consultas seleccionaban solo `id`,
  > `session_id`, `relative_path`, `filename`, `container_path`, `status` y `attempts`, y
  > `GetFileByID` además `new_name`, mientras que `UpdateFileMetadata` escribía todas las
  > columnas de datos: un fichero re-encolado perdía sus huellas y sus metadatos, y un
  > renombrado los borraba.
- **Los datos de la tabla no se cifran**: solo las credenciales se cifran; ver
  [Clasificación de datos](../../security/data-classification.md).
- **No hay política de borrado**: ninguna sentencia del repositorio borra sesiones ni
  ficheros de sesión. `TBD (owner: mantenedor del repositorio)`.

## Ver también

- [Estados](states.md)
- [Flujos](flows.md)
- [Orquestación del escaneo](README.md)
- [Clasificación de datos](../../security/data-classification.md)
- [Configuración](../../operations/config.md)
