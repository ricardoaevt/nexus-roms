---
title: Ciclo de vida del renombrado
owner: TBD
sources:
  - internal/renamer/renamer.go
  - app.go
verified: 3d3136e
status: current
---

# Ciclo de vida del renombrado

Este documento describe **el resultado de un renombrado**: qué pasa con el fichero cuando
se intenta renombrarlo y cuál es su estado final. El estado de la fila en la base de
datos (`pending`, `hashing`, `scraping`, `found`, `not_found`, `renamed`, `error`) no
pertenece a esta feature: lo documenta
[scraping-orchestration](../scraping-orchestration/README.md).

```mermaid
stateDiagram-v2
    state "Preparado" as Preparado
    state "Renombrado en su sitio" as Renombrado
    state "Movido a duplicados" as Duplicados
    state "Contenedor ya renombrado" as YaGestionado
    state "Sin cambios" as SinCambios
    state "Error" as Error

    [*] --> Preparado : "se intenta renombrar con un nombre validado"
    Preparado --> Renombrado : "el destino está libre"
    Preparado --> Duplicados : "el destino ya existe"
    Preparado --> YaGestionado : "el contenedor ya no existe con su nombre antiguo"
    Preparado --> SinCambios : "el origen ya tenía el nombre definitivo"
    Preparado --> Error : "el renombrado falla"
    Error --> Preparado : "el usuario reintenta la fila"
    Renombrado --> [*]
    Duplicados --> [*]
    YaGestionado --> [*]
    SinCambios --> [*]
```

## Transiciones

| De | A | Disparador | Guarda | Código |
|---|---|---|---|---|
| — | Preparado | Llega una fila a renombrar | `file.NewName` es válido y no está vacío | `internal/renamer/renamer.go:179` |
| Preparado | Renombrado en su sitio | `os.Rename` sobre el destino calculado | El destino no existe (`os.Stat(newPath)` devuelve error) y el origen existe | `internal/renamer/renamer.go:235`, `:250` |
| Preparado | Movido a duplicados | El destino ya existe | `os.Stat(newPath)` no devuelve error | `internal/renamer/renamer.go:235-242` |
| Preparado | Movido a duplicados (con sufijo) | El nombre propuesto ya existe también dentro de `duplicados/` | `os.Stat` del destino en `duplicados/` no devuelve error | `internal/renamer/renamer.go:245-247` |
| Preparado | Contenedor ya renombrado | El contenedor ya no existe con su nombre antiguo, pero sí con el nuevo | `os.Stat(oldPath)` falla y `os.Stat(newPath)` tiene éxito; solo para ROMs dentro de un contenedor | `internal/renamer/renamer.go:215-232` |
| Preparado | Sin cambios | El origen ya tiene el nombre definitivo | `oldPath == newPath` | `internal/renamer/renamer.go:204-213` |
| Preparado | Error | La fila no tiene nombre nuevo validado | `!file.NewName.Valid \|\| file.NewName.String == ""` | `internal/renamer/renamer.go:180-182` |
| Preparado | Error | No se pudo crear la carpeta `duplicados/` | `os.MkdirAll` devuelve error | `internal/renamer/renamer.go:237-239` |
| Preparado | Error | El sistema operativo rechazó el cambio de nombre | `os.Rename` devuelve error (fichero bloqueado, permisos u origen movido) | `internal/renamer/renamer.go:250-252` |
| Preparado | Error | No se pudo calcular la ruta relativa del resultado | `filepath.Rel` devuelve error | `internal/renamer/renamer.go:254-257` |
| Preparado | Error | No se pudo calcular la ruta relativa del contenedor | `filepath.Rel` devuelve error, en la rama de contenedor ya renombrado | `internal/renamer/renamer.go:222-225` |
| Error | Preparado | El usuario vuelve a seleccionar la fila y aplicar el renombrado | La fila está en `error` o en `found` | `app.go:373-382` |
| Renombrado / Movido a duplicados / Contenedor ya renombrado / Sin cambios | — | Fin del renombrado | La fila queda en `renamed` y con las rutas nuevas | `app.go:460-468` |

## Qué decide cada estado

- **Renombrado en su sitio**: el fichero (o el contenedor) pasa a llamarse
  `<new_name><ext>` en el mismo directorio en el que estaba
  (`internal/renamer/renamer.go:202`). Es el camino normal.
- **Movido a duplicados**: el destino estaba ocupado, así que el fichero no se
  sobrescribe: va a `<root>/duplicados/<directorio relativo>/<new_name><ext>`, que
  reproduce su jerarquía original (`internal/renamer/renamer.go:236`). Si el nombre
  también está ocupado dentro de `duplicados/`, se añade el sufijo `_sep_<hex>`
  (`internal/renamer/renamer.go:246`).
- **Contenedor ya renombrado**: los miembros de un mismo contenedor comparten el
  contenedor, así que el segundo miembro no tiene nada que renombrar. El renombrador lo
  detecta mirando el disco (`internal/renamer/renamer.go:215-232`) y la capa de
  aplicación lo detecta antes, con el mapa `renamedContainers`
  (`app.go:356`, `:404-411`).
- **Sin cambios**: el fichero ya se llamaba así; no se toca el disco y se devuelven sus
  rutas actuales (`internal/renamer/renamer.go:204-213`).
- **Error**: el renombrado no ocurrió. El motivo se propaga al llamador
  (`internal/renamer/renamer.go:251`) y la capa de aplicación lo guarda en la fila y lo
  devuelve en el `ErrorResult` (`app.go:415-425`).

## Dónde se decide el nombre

El nombre que se intenta aplicar se decide antes, en `renamer.FormatName`
(`internal/renamer/renamer.go:93`). Sus reglas, en orden:

| Paso | Regla | Código |
|---|---|---|
| Plantilla por defecto | Si la plantilla está vacía se usa `{Name} ({Region})` | `internal/renamer/renamer.go:94-96` |
| Sustitución de tokens | `{Name}`, `{Region}`, `{Languages}`, `{Year}`, `{Company}`, `{Developer}`, `{Genre}`, `{Players}`, `{Rating}`, `{RomType}`, `{Hash}` | `internal/renamer/renamer.go:101-113` |
| Grupos vacíos | Se elimina el grupo que deja un token vacío (`"Game ()"` → `"Game"`) | `internal/renamer/renamer.go:116` |
| Separadores sobrantes | Se normalizan los espacios y se recortan los separadores de los extremos | `internal/renamer/renamer.go:119-120` |
| Caracteres no válidos | `<`, `>`, `:`, `"`, `/`, `\`, `|`, `?` y `*` pasan a ser `-` | `internal/renamer/renamer.go:123` |
| Reserva | Si falta `{Name}` o el resultado queda vacío, se usa el nombre original del fichero | `internal/renamer/renamer.go:125-128` |

## Open questions

- El sufijo `_sep_<hex>` se calcula con `time.Now().UnixNano()%0xFFF`
  (`internal/renamer/renamer.go:246`): el resto módulo 4095 solo da 4095 valores
  distintos y, tras aplicarlo, no se vuelve a comprobar si el destino existe. ¿Debe
  generarse un sufijo realmente único y comprobar la existencia antes de renombrar?
  `TBD (owner: mantenedor del repositorio)`.
- La detección de "el contenedor ya está renombrado" está implementada dos veces: en la
  capa de aplicación (`app.go:404-411`) y en el renombrador
  (`internal/renamer/renamer.go:215-232`). ¿Debe quedar en un solo sitio?
  `TBD (owner: mantenedor del repositorio)`.

## Ver también

- [Operaciones sobre el sistema de archivos](README.md)
- [Datos](data.md)
- [Flujos](flows.md)
- [Catálogo de errores](../../operations/errors.md)
- [Guía: fallos de renombrado](../../operations/runbooks/fallos-de-renombrado.md)
- [Orquestación del scraping](../scraping-orchestration/README.md)
