---
title: Datos — Operaciones sobre el sistema de archivos
owner: TBD
sources:
  - internal/files/scanner.go
  - internal/files/hashing.go
  - internal/renamer/renamer.go
  - internal/db/sessions.go
  - internal/db/migrations/001_initial_schema.sql
  - internal/orchestrator/orchestrator.go
  - app.go
verified: 1dbbfdf9ae26b4a8e705d3bea67bb6ada5e41f51
status: current
---

# Datos

## Modelo

La feature no tiene tablas propias: escribe en las columnas de `session_files` que
guardan **dónde está el fichero**, **qué huellas tiene** y **qué nombre se le propone**.
Las columnas de estado (`status`, `error_message`) y las de metadatos
(`name_metadata`, `region_metadata`, `year_metadata`, `company_metadata`) no pertenecen a
esta feature: las documenta [scraping-orchestration](../scraping-orchestration/README.md).

```mermaid
erDiagram
    SESSION_FILES {
        int id PK "Clave primaria de la tabla"
        int session_id FK "Sesión propietaria (scraping-orchestration)"
        text relative_path "Ruta del ROM relativa a la raíz de la sesión"
        text filename "Nombre base del fichero o del miembro del contenedor"
        text container_path "Contenedor .zip .rar .7z; NULL si el ROM va suelto"
        text hash_md5 "Hexadecimal minúscula; NULL hasta que se calcula"
        text hash_sha1 "Hexadecimal minúscula; NULL hasta que se calcula"
        text hash_crc32 "Hexadecimal minúscula; NULL hasta que se calcula"
        text new_name "Nombre propuesto sin extensión; NULL hasta que se propone"
    }
    SCANNED_FILE {
        text relative_path "Ruta del miembro dentro del contenedor"
        text filename "Nombre base del fichero"
        text container_path "Contenedor; vacío si el ROM va suelto"
    }
    FILE_HASHES {
        text md5 "Hexadecimal minúscula"
        text sha1 "Hexadecimal minúscula"
        text crc32 "Hexadecimal minúscula"
    }
    RENAME_RESULT {
        text relative_path "Ruta nueva; vacía si el ROM va en un contenedor"
        text container_path "Ruta nueva del contenedor; vacía si el ROM va suelto"
        bool already_handled "El contenedor ya estaba renombrado"
    }

    SCANNED_FILE }o--|| SESSION_FILES : "cada fichero escaneado inserta una fila"
    SCANNED_FILE ||--|| FILE_HASHES : "se hashea en una sola lectura"
    SESSION_FILES ||--o| RENAME_RESULT : "el renombrado devuelve el resultado"
```

`SESSION_FILES` es la única entidad persistida: existe como tabla
`session_files` (`internal/db/migrations/001_initial_schema.sql:18-35`). `SCANNED_FILE`,
`FILE_HASHES` y `RENAME_RESULT` son **estructuras en memoria** que existen solo durante
una llamada: `files.ScannedFile` (`internal/files/scanner.go:32`),
`files.FileHashes` (`internal/files/hashing.go:19`) y `renamer.RenameResult`
(`internal/renamer/renamer.go:157`). `renamer.TemplateData`
(`internal/renamer/renamer.go:13`) es la entrada de la plantilla y no aparece en el
diagrama por no tener salida persistida.

## Diccionario de datos

Columnas de `session_files` que la feature posee. El tipo es el declarado en la
migración (`internal/db/migrations/001_initial_schema.sql:18-35`); en Go todas se leen
como `sql.NullString` en `db.SessionFile` (`internal/db/sessions.go:28`).

| Campo | Tipo | Significado | Valores válidos | Quién lo escribe |
|---|---|---|---|---|
| `relative_path` | `TEXT NOT NULL` | Ruta del ROM relativa a la raíz de la sesión. Para un ROM suelto, la ruta del fichero; para un miembro de contenedor, la ruta **interna** del miembro | Ruta relativa con los separadores del sistema operativo. En un contenedor, la ruta del miembro tal como la guarda el archivo comprimido (`internal/files/scanner.go:193`, `:223`, `:252`) | `db.AddFile` (`internal/db/sessions.go:93`) desde el orquestador (`internal/orchestrator/orchestrator.go:334`) con `ScannedFile.RelativePath`; después de un renombrado, `db.UpdateFilePaths` (`internal/db/sessions.go:133`) desde `app.go:442` |
| `filename` | `TEXT NOT NULL` | Nombre base del fichero o del miembro del contenedor; es el nombre sin directorios | Nombre de fichero sin ruta. Para un miembro de contenedor es `filepath.Base` de la ruta interna (`internal/files/scanner.go:194`) | `db.AddFile` (`internal/db/sessions.go:93`) y `db.UpdateFilePaths` (`internal/db/sessions.go:133`, con `filepath.Base` de la ruta nueva en `app.go:439`) |
| `container_path` | `TEXT NULL` | Ruta del contenedor comprimido que guarda al ROM, relativa a la raíz de la sesión. Es `NULL` cuando el ROM va suelto | Ruta relativa de un `.zip`, `.rar` o `.7z`, o `NULL` | `db.AddFile` (`internal/db/sessions.go:93`) con `sql.NullString{Valid: f.ContainerPath != ""}` (`internal/orchestrator/orchestrator.go:334`); `db.UpdateFilePaths` (`internal/db/sessions.go:133`) tras renombrar el contenedor (`app.go:432`, `:435`) |
| `hash_md5` | `TEXT NULL` | Huella MD5 del contenido del ROM (del miembro, si está en un contenedor) | 32 caracteres hexadecimales en minúscula. `NULL` hasta que se calcula | `db.UpdateFileMetadata` (`internal/db/sessions.go:110`) con el valor de `files.FileHashes.MD5` (`internal/orchestrator/orchestrator.go:558`), que sale de `hex.EncodeToString` (`internal/files/hashing.go:48`) |
| `hash_sha1` | `TEXT NULL` | Huella SHA1 del contenido del ROM | 40 caracteres hexadecimales en minúscula. `NULL` hasta que se calcula | `db.UpdateFileMetadata` (`internal/db/sessions.go:110`) con `files.FileHashes.SHA1` (`internal/orchestrator/orchestrator.go:559`, `internal/files/hashing.go:49`) |
| `hash_crc32` | `TEXT NULL` | Huella CRC32 (IEEE) del contenido del ROM | 8 caracteres hexadecimales en minúscula. `NULL` hasta que se calcula | `db.UpdateFileMetadata` (`internal/db/sessions.go:110`) con `files.FileHashes.CRC32` (`internal/orchestrator/orchestrator.go:560`, `internal/files/hashing.go:50`) |
| `new_name` | `TEXT NULL` | Nombre propuesto para el fichero o el contenedor, **sin extensión** | Nombre ya saneado: sin `< > : " / \ | ? *`, sin grupos vacíos y sin separadores sobrantes (`internal/renamer/renamer.go:117`, `:120-121`, `:124`). `NULL` hasta que se identifica la ROM | `db.UpdateFileMetadata` (`internal/db/sessions.go:110`) con el valor que devuelve `renamer.FormatName` (`internal/orchestrator/orchestrator.go:723-737`) |

### Notas sobre el diccionario

- **El nombre nuevo no lleva extensión**: la extensión se conserva del fichero original
  en el momento del renombrado (`internal/renamer/renamer.go:260`, `:265`, `:269`).
- **`new_name` es `NULL` hasta que hay metadatos**: si la ROM no se identifica, la
  plantilla nunca se aplica y el nombre propuesto no existe
  (`internal/orchestrator/orchestrator.go:723-737`). El renombrador rechaza esa situación
  con el error `el archivo no tiene un nuevo nombre validado`
  (`internal/renamer/renamer.go:247`).
- **`container_path` distingue los dos casos**: con valor, el ROM vive dentro de un
  contenedor y lo que se renombra es el contenedor; sin valor, el ROM va suelto. La
  regla está en un único sitio: `renamer.DisplayName`
  (`internal/renamer/renamer.go:141`) y `renamer.OriginalName`
  (`internal/renamer/renamer.go:151`).
- **Las huellas no distinguen el contenedor**: se calculan sobre el contenido del ROM,
  no sobre el del archivo comprimido (`internal/files/hashing.go:68`, `:88`, `:115`).
- **`relative_path` de un miembro no cambia al renombrar su contenedor**: el miembro
  conserva su nombre interno, así que la ruta interna no cambia
  (`internal/renamer/renamer.go:343-345`).
- **El renombrado no borra las huellas ni los metadatos**: la fila se relee con
  `GetFileByID`, que carga las mismas columnas que `UpdateFileMetadata` escribe, y se
  vuelve a guardar con la misma operación
  (`internal/db/sessions.go:190-217`, `:272-281`, `app.go:359`, `:421`, `:467`).

## Clasificación

Las rutas, las huellas y el nombre nuevo son los datos que la feature escribe. Su clase
está fijada en [Clasificación de datos](../../security/data-classification.md): las rutas
son **personal**, y las huellas y el nombre propuesto son **internos**. Ninguna de las
columnas de esta feature se cifra: el fichero SQLite no está cifrado
(ver [ADR 0002](../../adr/0002-driver-sqlite-en-go-puro.md)).

## Open questions

- ¿Debería guardarse también la ruta del contenedor como columna propia separada de la
  ruta del miembro, o basta con el `container_path` actual?
  `TBD (owner: mantenedor del repositorio)`.
- ¿Qué se hace con las rutas y las huellas de las sesiones antiguas? Hoy no hay política
  de borrado: la aplicación marca la sesión anterior como `completed` pero conserva sus
  filas (`app.go:175-185`). `TBD (owner: mantenedor del repositorio)`.

## Ver también

- [Operaciones sobre el sistema de archivos](README.md)
- [Glosario](../../glossary.md)
- [Clasificación de datos](../../security/data-classification.md)
- [Orquestación del scraping](../scraping-orchestration/README.md)
- [ADR 0002 — driver SQLite en Go puro](../../adr/0002-driver-sqlite-en-go-puro.md)
