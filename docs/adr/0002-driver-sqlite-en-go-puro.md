---
title: "0002 — SQLite con el driver en Go puro"
owner: TBD
sources:
  - go.mod
  - internal/db/db.go
  - wails.json
verified: 3d3136e
status: current
---

# 0002. SQLite con el driver en Go puro

- **Estado:** proposed
- **Fecha:** 2026-12-12
- **Decididores:** pendiente de aceptación
- **Afecta a:** [Contenedores](../architecture/c4-containers.md),
  [Ejecución local](../operations/local-setup.md)

> Este ADR está en estado `proposed`: el repositorio usa el driver en Go puro, pero no
> hay ninguna decisión registrada sobre ello. Se documenta aquí para que quien lo revise
> la acepte, la rechace o la reescriba.

## Contexto

La aplicación guarda su estado en un fichero SQLite local: sesiones, ficheros de la
sesión, credenciales cifradas, configuración y contadores de uso
(`internal/db/migrations/001_initial_schema.sql`).

El driver elegido es `modernc.org/sqlite` (`go.mod:10`), una traducción del motor SQLite
a Go puro, en lugar de `mattn/go-sqlite3`, que usa cgo.

La decisión tiene efectos visibles para quien construye y para quien instala:

- **Con cgo**: hace falta un compilador C en la máquina de compilación y el binario
  depende de la libc del sistema.
- **Sin cgo**: `go build` funciona sin cadena de compilación nativa y el binario es
  autónomo, pero el motor puro-Go puede ser más lento que el nativo y no reproduce
  todas las extensiones de SQLite.

El README menciona un "C Compiler: Required for SQLite"
(`README.md`, *Prerequisites*), lo que ya no describe el estado real del repositorio.

## Decisión

Vamos a **mantener `modernc.org/sqlite` como driver**, y a documentar que la aplicación
**no necesita cgo ni un compilador C para la base de datos**.

La URL de conexión mantiene las pragmas en el DSN para que se apliquen a cada conexión
del pool: `?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)`
(`internal/db/db.go:37`).

## Alternativas consideradas

| Opción | Por qué no |
|---|---|
| `mattn/go-sqlite3` (cgo) | Añade la cadena de compilación nativa al proceso de publicación y limita la distribución del binario; a cambio, ofrece un motor más cercano al SQLite oficial |
| Un servidor de base de datos | La aplicación es de escritorio y de un solo usuario: no aporta nada y complica el modelo de datos y el despliegue |
| SQLite cifrado (SQLCipher) | Resolvería la exposición del fichero completo; hoy el cifrado se aplica solo a dos columnas. Ver [Clasificación de datos](../security/data-classification.md) |

## Consecuencias

- **Bueno:** `go build` y `go test` no necesitan cgo ni un compilador C; el binario
  distribuido no depende de la libc del sistema.
- **Bueno:** las pragmas viajan en el DSN, de modo que se aplican a todas las conexiones
  del pool y no solo a la primera.
- **Malo:** el README sigue pidiendo un compilador C para SQLite; hay que corregir esa
  instrucción (ver [Ejecución local](../operations/local-setup.md)).
- **Malo:** no hay `SetMaxOpenConns` sobre el pool (`internal/db/db.go:38`): con muchos
  workers, el número de conexiones concurrentes al fichero no está acotado.
- **Seguimiento:** medir el rendimiento del driver puro-Go frente al nativo con una
  colección real, antes de que la cuota de peticiones o el tamaño de la colección lo
  hagan relevante.

## Ver también

- [Contenedores](../architecture/c4-containers.md)
- [Ejecución local](../operations/local-setup.md)
- [ADR 0001](0001-clave-de-cifrado-en-el-codigo.md)
