---
title: Guía de operación — fallos de renombrado
owner: TBD
sources:
  - app.go
  - internal/renamer/renamer.go
  - internal/files/scanner.go
verified: 3d3136e
status: current
---

# Fallos de renombrado

**Síntomas:** tras pulsar "Renombrar", la tabla de resultados muestra filas con un
motivo; el nombre del fichero en disco no cambió. En la interfaz, esas filas quedan
marcadas como error y no como renombradas.

**Impacto:** los ficheros que fallaron conservan su nombre original. Los que sí
funcionaron, ya renombrados.

## Comprobar

1. Leer el motivo exacto de cada fila: la razón viene en el `ErrorResult` que devuelve
   `ApplyRenaming` (`app.go:341-475`), con `file_id`, `filename` y `reason`
   (`app.go:335-339`).
2. Cruzar los motivos con el [catálogo de errores](../errors.md):

   | Motivo | Qué ocurrió | Dónde |
   |---|---|---|
   | `error al renombrar (posible bloqueo u origen faltante): …` | El sistema operativo rechazó la operación: fichero en uso, permisos o origen movido | `internal/renamer/renamer.go:251` |
   | `error al crear directorio de duplicados: …` | No se pudo crear `duplicados/` | `internal/renamer/renamer.go:238` |
   | `el archivo no tiene un nuevo nombre validado` | La fila no tiene `new_name`: se intentó renombrar un fichero sin identificar | `internal/renamer/renamer.go:180` |
   | `el archivo no está listo para renombrarse (estado: …)` | La fila no está en `found` ni en `error` | `app.go:376-380` |
   | `could not persist the new paths: …` / `could not persist the rename result: …` | El fichero **sí** se renombró en disco, pero la base de datos no se actualizó | `app.go:465,468` |
   | `no se encontró la sesión de la fila: …` | La sesión propietaria de la fila ya no existe | `app.go:396` |

3. Si el motivo es un bloqueo del sistema operativo: cerrar el programa que tiene el
   fichero abierto (un emulador, un explorador de archivos) y reintentar. El lote nunca se
   detiene por un fallo individual: cada error se registra y el siguiente fichero continúa
   (`app.go:414-424`).

## Resolver

1. Corregir la causa (desbloquear el fichero, permisos, renombrar primero la fila mal
   identificada).
2. Volver a seleccionar esas filas y aplicar el renombrado de nuevo: los ficheros ya
   renombrados se saltan (`app.go:367-371`) y los que están en `error` sí se reintentan.
3. Si el nombre destino ya existía, el fichero no se sobrescribe: está en
   `duplicados/` conservando su jerarquía original
   (`internal/renamer/renamer.go:234-248`). Revisa esa carpeta antes de repetir el
   renombrado.

## Nota sobre los contenedores

Un archivo comprimido se renombra como una unidad; sus miembros conservan su nombre
interno. Si el contenedor ya fue renombrado en la misma ejecución, el segundo miembro se
marca como ya gestionado y no se intenta renombrar otra vez
(`app.go:404-412`, `internal/renamer/renamer.go:215-232`).

## Escalar

- Si los fallos afectan a contenedores completos, comprobar la detección de romsets: un
  contenedor con más de 10 miembros o sin prefijo común se considera una recopilación y
  se descarta durante el escaneo (`internal/files/scanner.go:92-126`).

## Ver también

- [Catálogo de errores](../errors.md)
- [Operaciones sobre el sistema de archivos](../../features/filesystem-operations/README.md)
