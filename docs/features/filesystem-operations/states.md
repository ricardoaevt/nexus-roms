---
title: Ciclo de vida del renombrado
owner: TBD
sources:
  - internal/renamer/renamer.go
  - app.go
verified: 1dbbfdf9ae26b4a8e705d3bea67bb6ada5e41f51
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
    Preparado --> Error : "el renombrado falla o el destino no se puede comprobar"
    Error --> Preparado : "el usuario reintenta la fila"
    Renombrado --> [*]
    Duplicados --> [*]
    YaGestionado --> [*]
    SinCambios --> [*]
```

## Transiciones

| De | A | Disparador | Guarda | Código |
|---|---|---|---|---|
| — | Preparado | Llega una fila a renombrar | `file.NewName` es válido y no está vacío | `internal/renamer/renamer.go:246-248` |
| Preparado | Renombrado en su sitio | `os.Rename` sobre el destino calculado | El destino no existe (`destinoExiste` dice que está libre) y el origen existe | `internal/renamer/renamer.go:306-309`, `:334` |
| Preparado | Movido a duplicados | El destino ya existe | `destinoExiste(newPath)` dice que el destino está ocupado | `internal/renamer/renamer.go:310-317` |
| Preparado | Movido a duplicados (con sufijo) | El nombre propuesto ya existe también dentro de `duplicados/` | `destinoExiste` del destino en `duplicados/` dice que está ocupado | `internal/renamer/renamer.go:322-331` |
| Preparado | Movido a duplicados (nombre libre) | El nombre con sufijo tampoco está libre | `rutaDuplicadaLibre` encuentra un destino libre en alguno de los 100 intentos | `internal/renamer/renamer.go:215-235` |
| Preparado | Contenedor ya renombrado | El contenedor ya no existe con su nombre antiguo, pero sí con el nuevo | `os.Stat(oldPath)` falla y `os.Stat(newPath)` tiene éxito; solo para ROMs dentro de un contenedor | `internal/renamer/renamer.go:282-299` |
| Preparado | Sin cambios | El origen ya tiene el nombre definitivo | `oldPath == newPath` | `internal/renamer/renamer.go:271-280` |
| Preparado | Error | La fila no tiene nombre nuevo validado | `!file.NewName.Valid \|\| file.NewName.String == ""` | `internal/renamer/renamer.go:246-248` |
| Preparado | Error | No se pudo crear la carpeta `duplicados/` | `os.MkdirAll` devuelve error | `internal/renamer/renamer.go:312-314` |
| Preparado | Error | No se pudo comprobar el destino | `os.Stat` devuelve un error distinto de "no existe": solo "no existe" significa destino libre | `internal/renamer/renamer.go:205-213`, `:306-309` |
| Preparado | Error | No se encontró ningún nombre libre para el duplicado | Los 100 intentos de `rutaDuplicadaLibre` se agotan sin encontrar un destino libre | `internal/renamer/renamer.go:233-234` |
| Preparado | Error | El sistema operativo rechazó el cambio de nombre | `os.Rename` devuelve error (fichero bloqueado, permisos u origen movido) | `internal/renamer/renamer.go:334-336` |
| Preparado | Error | No se pudo calcular la ruta relativa del resultado | `filepath.Rel` devuelve error | `internal/renamer/renamer.go:338-341` |
| Preparado | Error | No se pudo calcular la ruta relativa del contenedor | `filepath.Rel` devuelve error, en la rama de contenedor ya renombrado | `internal/renamer/renamer.go:289-292` |
| Error | Preparado | El usuario vuelve a seleccionar la fila y aplicar el renombrado | La fila está en `error` o en `found` | `app.go:373-382` |
| Renombrado / Movido a duplicados / Contenedor ya renombrado / Sin cambios | — | Fin del renombrado | La fila queda en `renamed` y con las rutas nuevas | `app.go:460-468` |

## Qué decide cada estado

- **Renombrado en su sitio**: el fichero (o el contenedor) pasa a llamarse
  `<new_name><ext>` en el mismo directorio en el que estaba
  (`internal/renamer/renamer.go:202`). Es el camino normal.
- **Movido a duplicados**: el destino estaba ocupado, así que el fichero no se
  sobrescribe: va a `<root>/duplicados/<directorio relativo>/<new_name><ext>`, que
  reproduce su jerarquía original (`internal/renamer/renamer.go:311-317`). Si el nombre
  también está ocupado dentro de `duplicados/`, se busca un nombre libre con el sufijo
  `_sep_<hex>`: el sufijo son los nanosecondos completos en hexadecimal y nunca se
  repite, y el destino se comprueba antes de cada intento
  (`internal/renamer/renamer.go:182-199`, `:215-235`).
- **Contenedor ya renombrado**: los miembros de un mismo contenedor comparten el
  contenedor, así que el segundo miembro no tiene nada que renombrar. El renombrador lo
  detecta mirando el disco (`internal/renamer/renamer.go:282-299`) y la capa de
  aplicación lo detecta antes, con el mapa `renamedContainers`
  (`app.go:356`, `:404-411`).
- **Sin cambios**: el fichero ya se llamaba así; no se toca el disco y se devuelven sus
  rutas actuales (`internal/renamer/renamer.go:271-280`).
- **Error**: el renombrado no ocurrió. El motivo se propaga al llamador
  (`internal/renamer/renamer.go:335`) y la capa de aplicación lo guarda en la fila y lo
  devuelve en el `ErrorResult` (`app.go:415-425`).

> Corregido en `64cfb99`: antes, el sufijo `_sep_<hex>` era el nanosecondo módulo 4096
> (4096 valores distintos) y el destino final no se volvía a comprobar antes de
> `os.Rename`, que en Unix sobrescribe; además, un `EACCES` al comprobar el destino se
> interpretaba como "destino libre". Ahora el sufijo no se repite, el destino se
> comprueba antes de cada intento y cualquier error distinto de "no existe" aborta el
> renombrado (`internal/renamer/renamer.go:182-235`).

## Dónde se decide el nombre

El nombre que se intenta aplicar se decide antes, en `renamer.FormatName`
(`internal/renamer/renamer.go:93`). Sus reglas, en orden:

| Paso | Regla | Código |
|---|---|---|
| Plantilla por defecto | Si la plantilla está vacía se usa `{Name} ({Region})` | `internal/renamer/renamer.go:95-97` |
| Sustitución de tokens | `{Name}`, `{Region}`, `{Languages}`, `{Year}`, `{Company}`, `{Developer}`, `{Genre}`, `{Players}`, `{Rating}`, `{RomType}`, `{Hash}` | `internal/renamer/renamer.go:104-114` |
| Grupos vacíos | Se elimina el grupo que deja un token vacío (`"Game ()"` → `"Game"`) | `internal/renamer/renamer.go:117` |
| Separadores sobrantes | Se normalizan los espacios y se recortan los separadores de los extremos | `internal/renamer/renamer.go:120-121` |
| Caracteres no válidos | `<`, `>`, `:`, `"`, `/`, `\`, `|`, `?` y `*` pasan a ser `-` | `internal/renamer/renamer.go:124` |
| Reserva | Si falta `{Name}` o el resultado queda vacío, se usa el nombre original del fichero | `internal/renamer/renamer.go:126-129` |

## Open questions

- La detección de "el contenedor ya está renombrado" está implementada dos veces: en la
  capa de aplicación (`app.go:404-411`) y en el renombrador
  (`internal/renamer/renamer.go:282-299`). ¿Debe quedar en un solo sitio?
  `TBD (owner: mantenedor del repositorio)`.

## Ver también

- [Operaciones sobre el sistema de archivos](README.md)
- [Datos](data.md)
- [Flujos](flows.md)
- [Catálogo de errores](../../operations/errors.md)
- [Guía: fallos de renombrado](../../operations/runbooks/fallos-de-renombrado.md)
- [Orquestación del scraping](../scraping-orchestration/README.md)
