---
title: Contenedores (C4 nivel 2)
owner: TBD
sources:
  - main.go
  - app.go
  - internal/db/db.go
  - internal/orchestrator/orchestrator.go
  - internal/scraper/scraper.go
verified: 1dbbfdf9ae26b4a8e705d3bea67bb6ada5e41f51
status: current
---

# Contenedores

La aplicación se distribuye como **un único binario de escritorio**. No hay servidor, ni
API HTTP, ni cola, ni despliegue en la nube: el "backend" es el mismo proceso que
muestra la ventana.

```mermaid
flowchart LR
    user(["Coleccionista"])
    subgraph app["Proceso de escritorio (binario único)"]
        ui["Interfaz Svelte<br/><i>build embebido</i>"]
        backend["Backend Go<br/><i>wails.App + App</i>"]
        orch["Orquestador<br/><i>workers + limitador de tasa</i>"]
        db[("SQLite local<br/><i>roms_renamer.db</i>")]
        ui -->|"enlaces de Wails"| backend
        backend --> orch
        orch --> db
        backend --> db
    end
    ss["ScreenScraper<br/>(externo)"]
    tgdb["TheGamesDB<br/>(externo)"]
    user -->|"interactúa"| ui
    orch -->|"HTTPS, metadatos"| ss
    orch -->|"HTTPS, metadatos"| tgdb
```

| Contenedor | Tecnología | Responsabilidad | Código | Se despliega como |
|---|---|---|---|---|
| Interfaz de escritorio | Svelte 5 + Vite | Panel de control: selección de carpeta, tabla de coincidencias, registro en vivo, ajustes | `frontend/src/App.svelte` | Build embebido en el binario (`main.go:15-16`, `//go:embed all:frontend/dist`) |
| Backend Go | Go 1.24, Wails v2 | Métodos vinculados, ciclo de vida de la base de datos, configuración, renombrado | `app.go`, `main.go:44-60` | Mismo proceso que la interfaz |
| Orquestador | Go, goroutines | Pool de workers, cola de ficheros, control de pausa/reanudación, límite de tasa, cuotas | `internal/orchestrator/orchestrator.go` | Hilo del proceso de escritorio |
| Base de datos local | SQLite (`modernc.org/sqlite`, Go puro) | Sesiones, ficheros, credenciales cifradas, configuración y contadores de uso | `internal/db/` | Fichero `roms_renamer.db` en el directorio de trabajo (`app.go:74-78`) |
| Proveedores de metadatos | ScreenScraper, TheGamesDB | Metadatos del juego: nombre, región, año, compañía, comentario | `internal/scraper/screenscraper.go`, `internal/scraper/thegamesdb.go` | Servicio externo (no lo despliega este repositorio) |

## Notas

- **El frontend es un recurso embebido**: `main.go:15-16` incrusta `frontend/dist` con
  `//go:embed` y `assetserver.Options` lo sirve al webview (`main.go:49-51`). No hay
  servidor de estáticos aparte.
- **La base de datos no es un servicio**: es un fichero SQLite abierto con `sql.Open`
  (`internal/db/db.go:38-41`) cuyo DSN fija `busy_timeout(5000)` y `foreign_keys(1)` para
  que las pragmas se apliquen a cada conexión del pool (`internal/db/db.go:37`).
- **El pool de conexiones no está acotado**: `sql.Open` usa el pool por defecto de
  `database/sql`; no hay `SetMaxOpenConns` en el repositorio.

## Ver también

- [Contexto del sistema](c4-context.md)
- [Despliegue](deployment.md)
- [Contrato de la API](../api/wails-bindings.md)
- [Operaciones sobre el sistema de archivos](../features/filesystem-operations/README.md)
