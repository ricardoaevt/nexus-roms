---
title: Operaciones sobre el sistema de archivos
owner: TBD
sources:
  - internal/files/scanner.go
  - internal/files/hashing.go
  - internal/renamer/renamer.go
  - internal/orchestrator/orchestrator.go
  - app.go
verified: 1dbbfdf9ae26b4a8e705d3bea67bb6ada5e41f51
status: current
---

# Operaciones sobre el sistema de archivos

## Qué hace

Esta feature cubre las tres operaciones que tocan el disco: **descubrir** las ROMs de
una carpeta, **medir** cada una con sus huellas y **renombrarla** en disco con el nombre
propuesto. Vive en dos paquetes de `internal/` y no expone ninguna función propia al
frontend: sus tres puntos de entrada son `files.ScanDirectory`, `files.HashFile` /
`files.HashCompressedFile` y `renamer.FormatName` / `renamer.RenameFileWithResult`.

- `internal/files/scanner.go` — recorre el árbol de directorios, clasifica cada entrada
  por extensión, abre los contenedores comprimidos para listar sus miembros y descarta
  las recopilaciones que no son un juego.
- `internal/files/hashing.go` — calcula MD5, SHA1 y CRC32 en una sola lectura del
  fichero, tanto si el ROM está suelto como si es un miembro de un contenedor.
- `internal/renamer/renamer.go` — construye el nombre nuevo a partir de la plantilla y
  los metadatos, sanea los caracteres no válidos y renombra en disco resolviendo las
  colisiones con la carpeta `duplicados/`.

## Para quién

- **Para el coleccionista de ROMs**, que señala una carpeta y espera que sus ficheros
  queden con el nombre del juego, su región y su año, sin que se pierda nada y sin que
  se sobrescriba lo que ya existía.
- **Para el resto del sistema**: el orquestador consume el escaneo y el hash, y la capa
  de aplicación (`app.go:ApplyRenaming`) consume el renombrado. Ninguna de las dos
  capas implementa lógica de disco propia.

> Inferred: la separación en dos paquetes (`files` para leer, `renamer` para escribir)
> sigue la frontera leer/escribir del sistema de archivos; el código no la declara en
> ningún comentario de paquete.

## Casos de uso

1. **Recorrer una carpeta**: obtener la lista unificada de ROMs sueltas y de miembros de
   contenedores, con su ruta relativa (`internal/files/scanner.go:42`).
2. **Descartar una recopilación**: dejar fuera un contenedor que mezcla juegos sin
   relación y conservar, en cambio, uno con varios discos o DLCs del mismo título
   (`internal/files/scanner.go:98`).
3. **Medir una ROM**: obtener sus tres huellas en una sola lectura del disco, sin
   extraer el ROM del contenedor (`internal/files/hashing.go:26`, `:36`, `:55`).
4. **Proponer un nombre**: construir el nombre nuevo con la plantilla configurada y los
   metadatos del proveedor, sin dejar grupos vacíos ni caracteres que el sistema
   operativo rechace (`internal/renamer/renamer.go:93`).
5. **Renombrar sin perder nada**: renombrar el fichero o el contenedor y, si el destino
   ya existe, mover el resultado a `duplicados/` conservando la jerarquía original
   (`internal/renamer/renamer.go:243`).

## Componentes (C4 nivel 3)

```mermaid
flowchart LR
    orch["Orquestador<br/><i>internal/orchestrator</i>"]
    app["Aplicación<br/><i>app.go ApplyRenaming</i>"]
    subgraph fs["Operaciones sobre el sistema de archivos"]
        scan["Escáner<br/><i>internal/files/scanner.go</i>"]
        hash["Calculador de hash<br/><i>internal/files/hashing.go</i>"]
        ren["Renombrador<br/><i>internal/renamer/renamer.go</i>"]
    end
    db[("session_files<br/><i>SQLite</i>")]
    disk[("Colección de ROMs<br/><i>disco local</i>")]

    orch -->|"ScanDirectory"| scan
    orch -->|"HashFile, HashCompressedFile"| hash
    orch -->|"FormatName"| ren
    app -->|"RenameFileWithResult"| ren
    scan -->|"lee"| disk
    hash -->|"lee"| disk
    ren -->|"renombra"| disk
    scan -->|"ScannedFile"| orch
    hash -->|"FileHashes"| orch
    ren -->|"RenameResult"| app
    orch -->|"inserta filas"| db
    app -->|"actualiza rutas y estado"| db
```

| Componente | Responsabilidad | Código |
|---|---|---|
| Escáner | Recorre el árbol de directorios, salta la carpeta `duplicados`, clasifica por extensión y devuelve los ficheros encontrados junto con los errores de los contenedores que no se pudieron listar | `internal/files/scanner.go:43` (`ScanDirectory`) |
| Listador de contenedores | Abre un `.zip`, `.rar` o `.7z` y devuelve sus miembros con extensión de ROM, con la ruta del contenedor | `internal/files/scanner.go:170` (`listArchiveContents`), `:183`, `:202`, `:232` |
| Filtro de romsets | Decide si los miembros de un contenedor forman un conjunto relacionado o una recopilación que hay que descartar: con diez miembros o menos, por el prefijo común; con más de diez, por el nombre base normalizado que comparten | `internal/files/scanner.go:98` (`isValidArchiveCollection`), `:157` (`longestCommonPrefix`), `:138` (`shareSingleBaseName`) |
| Calculador de hash | Calcula MD5, SHA1 y CRC32 en una sola lectura, con un `io.MultiWriter` sobre los tres resúmenes | `internal/files/hashing.go:36` (`calculateHashes`), `:26` (`HashFile`), `:55` (`HashCompressedFile`) |
| Motor de plantillas | Sustituye los tokens de la plantilla, elimina los grupos vacíos que dejan y normaliza los separadores sobrantes | `internal/renamer/renamer.go:94` (`FormatName`), `:44` (`removeEmptyGroups`), `:55` (`removeEmptyGroupOnce`) |
| Saneador de nombres | Sustituye por `-` los caracteres que no son válidos en un nombre de fichero y recorta los espacios de los extremos | `internal/renamer/renamer.go:32` (`invalidFileNameChars`), `:35` (`sanitizeName`) |
| Identidad de un ROM | Define el nombre que identifica a un ROM en la interfaz (el contenedor si lo hay) y el nombre original que se usa como reserva | `internal/renamer/renamer.go:141` (`DisplayName`), `:151` (`OriginalName`) |
| Renombrador en disco | Renombra el fichero o el contenedor, resuelve la colisión con `duplicados/` y devuelve dónde acabó cada cosa | `internal/renamer/renamer.go:157` (`RenameResult`), `:243` (`RenameFileWithResult`) |

## Reglas que fija el código

| Regla | Detalle | Código |
|---|---|---|
| Extensiones de ROM reconocidas | `.nes`, `.sfc`, `.smc`, `.gb`, `.gbc`, `.gba`, `.n64`, `.z64`, `.v64`, `.md`, `.gen`, `.sms`, `.gg`, `.pce`, `.cue`, `.bin`, `.iso`, `.chd` | `internal/files/scanner.go:17` |
| Contenedores reconocidos | `.zip`, `.rar`, `.7z` | `internal/files/scanner.go:23` |
| La carpeta `duplicados` no se escanea | Cualquier directorio llamado exactamente `duplicados` se salta, a cualquier profundidad | `internal/files/scanner.go:52` |
| El escaneo no extrae nada | Los contenedores se abren en solo lectura; ningún miembro se escribe en el disco | `internal/files/scanner.go:183`, `:202`, `:232` |
| Un contenedor ilegible no se ignora en silencio | El error se acumula y se devuelve junto con los ficheros escaneados | `internal/files/scanner.go:43`, `:72-73`, `:87` |
| Un contenedor de más de diez miembros se conserva si es un único título | Todos sus miembros comparten el nombre base normalizado: sin extensión y sin el marcador final de disco, revisión o parte | `internal/files/scanner.go:105-109`, `:136-155` |
| Las tres huellas salen de una sola lectura | Un `io.MultiWriter` alimenta MD5, SHA1 y CRC32 a la vez | `internal/files/hashing.go:36` |
| Caracteres no válidos en un nombre | `<`, `>`, `:`, `"`, `/`, `\`, `|`, `?` y `*` se sustituyen por `-` | `internal/renamer/renamer.go:32` |
| Un token vacío no deja rastro | El grupo vacío que deja (`"Game ()"`) se elimina con sus corchetes | `internal/renamer/renamer.go:44` |
| Sin nombre utilizable se conserva el original | Si falta `{Name}` o el resultado queda vacío, se usa el nombre original del fichero | `internal/renamer/renamer.go:126-129` |
| Lo que se renombra es el contenedor | El contenedor se renombra como una unidad; el miembro conserva su nombre dentro | `internal/renamer/renamer.go:256-266` |
| Nunca se sobrescribe un fichero | Si el destino existe, el fichero va a `duplicados/` con su jerarquía relativa | `internal/renamer/renamer.go:306-332` |
| El destino se comprueba antes de renombrar | Solo "no existe" significa destino libre; cualquier otro error aborta el renombrado | `internal/renamer/renamer.go:205-213` |
| El sufijo del duplicado no se repite | Los nanosecondos completos en hexadecimal, con el destino comprobado antes de cada intento | `internal/renamer/renamer.go:182-199`, `:215-235` |

## Dependencias

**Internas (dentro del repositorio).**

| Dependencia | Uso | Código |
|---|---|---|
| `internal/db` | Tipos `db.SessionFile` que el renombrador recibe y devuelve; la tabla `session_files` guarda rutas, huellas y nombre nuevo | `internal/renamer/renamer.go:7`, `internal/db/sessions.go:28` |
| `internal/orchestrator` | Único llamante del escaneo, del hash y de la plantilla | `internal/orchestrator/orchestrator.go:280`, `:439`, `:444`, `:598` |
| `app.go` | Único llamante del renombrado en disco; persiste las rutas nuevas | `app.go:414`, `:442` |

**Biblioteca estándar de Go.** `archive/zip` (contenedores ZIP y hash de sus miembros),
`crypto/md5`, `crypto/sha1`, `hash/crc32` (las tres huellas), `io` (lectura en streaming
con `io.MultiWriter`), `os`, `path/filepath` (recorrido y rutas), `strings`, `errors`
(`errors.Join` para acumular los fallos del escaneo), `fmt`.

**Módulos externos.** `github.com/nwaples/rardecode v1.1.3` para leer RAR
(`internal/files/scanner.go:173`, `internal/files/hashing.go:88`) y
`github.com/saracen/go7z` para leer 7Z (`internal/files/scanner.go:203`,
`internal/files/hashing.go:115`). El ZIP no necesita módulo externo: lo aporta
`archive/zip` de la biblioteca estándar. Versiones en `go.mod`.

**Sistema operativo.** Solo el sistema de archivos local: la feature lee el árbol de
directorios y renombra ficheros. No hace red, ni escribe fuera de la raíz de la sesión
(`internal/renamer/renamer.go:191`, `:196`).

## Documentos de la feature

| Documento | Contenido |
|---|---|
| [Datos](data.md) | Entidades y diccionario de datos de lo que la feature posee en `session_files` |
| [Ciclo de vida del renombrado](states.md) | Estados del resultado de un renombrado: destino libre, destino ocupado, error |
| [Flujos](flows.md) | Escaneo, descarte de romsets, colisión, renombrado de un contenedor y propuesta del nombre |

## Open questions

- ¿Debe el escaneo avisar de los contenedores descartados como romsets? Hoy el descarte
  es silencioso: `isValidArchiveCollection` solo devuelve un booleano y el motivo no
  llega a ninguna parte (`internal/files/scanner.go:75`).
  `TBD (owner: mantenedor del repositorio)`.
- ¿Los umbrales del filtro de romsets (el prefijo común de 4 caracteres, el 30 % del nombre
  más corto y la marca de disco, revisión o parte que se normaliza) deben ser
  configurables? Hoy son constantes escritas en el código, sin nombre ni configurable
  (`internal/files/scanner.go:93`, `:118`, `:129`).
  `TBD (owner: mantenedor del repositorio)`.
- ¿El salto de la carpeta `duplicados` debe aplicar solo a la carpeta que crea el propio
  renombrador? Hoy el escaneo salta cualquier directorio llamado `duplicados`, a
  cualquier profundidad y aunque no lo haya creado la aplicación
  (`internal/files/scanner.go:51`).
  `TBD (owner: mantenedor del repositorio)`.

## Ver también

- [Especificación de la feature](../../../openspec/specs/filesystem-operations/spec.md)
- [Glosario](../../glossary.md)
- [Contexto del sistema (C4 nivel 1)](../../architecture/c4-context.md)
- [Contenedores (C4 nivel 2)](../../architecture/c4-containers.md)
- [Configuración](../../operations/config.md) — la clave `naming_template` que usa el motor de plantillas
- [Catálogo de errores](../../operations/errors.md)
- [Clasificación de datos](../../security/data-classification.md)
- [Contrato de la API](../../api/wails-bindings.md)
- [Orquestación del scraping](../scraping-orchestration/README.md)
- [Gestión de APIs](../api-management/README.md)
- [Interfaz de escritorio](../user-interface-wails/README.md)
