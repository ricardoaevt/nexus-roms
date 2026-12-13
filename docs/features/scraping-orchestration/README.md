---
title: Orquestación del escaneo
owner: TBD
sources:
  - internal/orchestrator/orchestrator.go
  - internal/db/sessions.go
  - internal/db/db.go
  - internal/db/migrations/001_initial_schema.sql
  - internal/db/migrations/002_attempts.sql
  - app.go
  - internal/files/scanner.go
  - internal/renamer/renamer.go
  - internal/scraper/scraper.go
verified: 1dbbfdf9ae26b4a8e705d3bea67bb6ada5e41f51
status: current
---

# Orquestación del escaneo

## Qué hace

La orquestación es el ciclo de vida de una [sesión](../../glossary.md) de escaneo: decide si
se **reutiliza** la sesión anterior o se crea una nueva, selecciona los
[ficheros de sesión](../../glossary.md) que quedan pendientes, los reparte entre un **pool de
workers**, y los lleva hasta un estado de resultado (`found`, `not_found` o `error`)
informando del avance en el evento `progress`.

> Inferred: la frontera de esta feature es el *orquestador* (`internal/orchestrator`), no el
> escaneo de directorios ni el renombrado en disco: el escaneo lo hace `internal/files` y el
> renombrado `internal/renamer`; aquí solo se coordina el pool de workers, el limitador de
> tasa, las cuotas por proveedor y los estados.

**Para quién es**: para el coleccionista que deja la aplicación trabajando mientras se
identifica su colección y quiere poder pausar, reanudar o detener el proceso, y ver en todo
momento cuántos ficheros se han procesado y cuántos consumieron cuota.

## Casos de uso

| Caso de uso | Qué ocurre | Código |
|---|---|---|
| Escanear una colección por primera vez | No hay sesión anterior para la ruta: se crea la sesión, se escanea el directorio y se encola cada ROM en estado `pending` | `internal/orchestrator/orchestrator.go:295-344` |
| Reanudar una sesión interrumpida | La sesión más reciente es de la misma ruta y está `running`, `paused` o `stopped`: se reutiliza y solo se procesan los ficheros pendientes | `internal/orchestrator/orchestrator.go:311-315` |
| Identificar un ROM | Cada worker calcula las huellas del fichero y consulta a los proveedores por hash y, si no hay respuesta, por nombre | `internal/orchestrator/orchestrator.go:515-653` |
| Controlar la ejecución | El usuario pausa, reanuda o detiene: los workers esperan, se reanudan o abandonan el trabajo en curso, y el estado se persiste en la sesión | `internal/orchestrator/orchestrator.go:765-808` |
| Agotar la cuota de un proveedor | El proveedor que alcanza su tope mensual deja de recibir peticiones y se avisa al usuario | `internal/orchestrator/orchestrator.go:585-603`, `internal/orchestrator/orchestrator.go:633-639` |

> Nota: el estado `paused` se persiste en la sesión de la ejecución en curso, igual que la
> reanudación (`running`); `stopped` es terminal para esa ejecución. El detalle está en los
> [hallazgos](states.md#hallazgos).

## Componentes (C4 nivel 3)

El diagrama muestra el interior del contenedor *Orquestador* del
[C4 nivel 2](../../architecture/c4-containers.md) y lo que usa de las demás features.

```mermaid
flowchart TB
    subgraph ui["Interfaz (user-interface-wails)"]
        front["Frontend Svelte<br/>botones y barra de avance"]
    end
    subgraph orch["Orquestador (internal/orchestrator)"]
        start["Start<br/>reutiliza o crea la sesión"]
        wloop["workerLoop<br/>cola, pool y estado final"]
        worker["runWorker x N<br/>un worker por fichero"]
        proc["processFile<br/>huella, búsqueda y estado"]
        limiter["RateLimiter<br/>token bucket compartido"]
        capped["cappedProviders<br/>proveedores saturados"]
        ctrl["Pause / Resume / Stop"]
    end
    subgraph store["Persistencia (internal/db)"]
        sess[("sessions")]
        files[("session_files")]
    end
    subgraph other["Otras features"]
        scan["files.ScanDirectory"]
        hash["files.HashFile<br/>files.HashCompressedFile"]
        rename["renamer.FormatName<br/>renamer.DisplayName"]
        prov["scraper.Scraper<br/>ScreenScraper / TheGamesDB"]
    end
    front -->|"StartScraping"| start
    front -->|"Pause / Resume / Stop"| ctrl
    ctrl --> wloop
    start -->|"reutiliza"| sess
    start -->|"nueva sesión"| scan
    start -->|"ficheros encolados"| files
    start -->|"workerLoop"| wloop
    wloop -->|"pendientes"| files
    wloop --> worker
    worker --> proc
    proc --> limiter
    proc --> capped
    proc --> hash
    proc --> prov
    proc --> rename
    proc -->|"estado y metadatos"| files
    wloop -->|"estado final"| sess
    wloop -->|"evento progress"| front
```

| Componente | Responsabilidad | Código |
|---|---|---|
| `Orchestrator` | Estado de la ejecución: contexto de cancelación, estado de pausa, sesión y estado de la ejecución en curso, plantilla de nombres, número de workers y límite de peticiones | `internal/orchestrator/orchestrator.go:38-68` |
| `Start` | Decide si reutiliza la sesión anterior o crea una nueva, encola los ficheros escaneados y lanza el `workerLoop` | `internal/orchestrator/orchestrator.go:295-361` |
| `workerLoop` | Carga los ficheros pendientes, decide cuántos workers arranca, crea el limitador y el conjunto de proveedores saturados, y escribe el estado final de la sesión | `internal/orchestrator/orchestrator.go:419-474` |
| `runWorker` | Bucle de un worker: espera la reanudación si la ejecución está en pausa, y entrega cada fichero a `processFile` | `internal/orchestrator/orchestrator.go:476-513` |
| `processFile` | Ciclo de vida de un fichero: cuenta el intento, calcula la huella, consulta los proveedores por hash y por nombre, y escribe el estado y los metadatos | `internal/orchestrator/orchestrator.go:515-690` |
| `applyMetadata` | Guarda los metadatos del juego, calcula el nombre nuevo con la plantilla y marca el fichero como `found` | `internal/orchestrator/orchestrator.go:713-763` |
| `RateLimiter` | Depósito de tokens compartido por todos los workers de la ejecución: reparte las peticiones por segundo entre ellos | `internal/orchestrator/orchestrator.go:73-133` |
| `cappedProviders` | Registro de los proveedores que alcanzaron su tope mensual: se omiten para el resto de la ejecución | `internal/orchestrator/orchestrator.go:179-232` |
| `Progress` | Carga del evento `progress`: total, procesados, fichero actual, nombre propuesto, estado y contadores de cuota | `internal/orchestrator/orchestrator.go:27-36` |
| `Pause` / `Resume` / `Stop` | Control de la ejecución: bandera de pausa con canal de reanudación, cancelación del contexto y persistencia del estado de la ejecución en su sesión | `internal/orchestrator/orchestrator.go:765-808` |
| `GetPendingFiles` | Selecciona los ficheros que aún hay que procesar: excluye los ya identificados y los que agotaron sus intentos | `internal/db/sessions.go:229-265` |
| `IncrementFileAttempts` | Incrementa y devuelve el contador de intentos del fichero, que decide si una sesión reanudada lo vuelve a encolar | `internal/db/sessions.go:169-188` |

## Dependencias

**De lo que depende (entradas)**

| Entrada | Para qué | Dónde se resuelve |
|---|---|---|
| Ruta raíz del escaneo | Directorio que se escanea y del que cuelgan los ficheros de la sesión | `internal/orchestrator/orchestrator.go:295` (`Start(rootPath)`) |
| Credenciales de los proveedores | Qué proveedores se consultan y si pueden buscar por hash o por nombre | `app.go:144-208` (`providerCredentials`, ScreenScraper y TheGamesDB) |
| Claves de `config` | `naming_template`, `worker_count`, `requests_per_second`, `max_attempts`, `quota_limit_<proveedor>` y `api_tracker_<proveedor>` | `internal/orchestrator/orchestrator.go:236-255`, `internal/db/sessions.go:145-167`, `internal/scraper/scraper.go:160-245`; el significado y los valores por defecto están en [Configuración](../../operations/config.md) |
| Ficheros del disco | Contenido que se calcula la huella y rutas que se guardan en la sesión | `internal/files/scanner.go:43-87`, `internal/files/hashing.go:26-52` |

**De lo que depende (código)**

| Paquete | Qué aporta | Qué parte de la feature lo usa |
|---|---|---|
| `internal/files` | `ScanDirectory` (qué ficheros hay) y `HashFile` / `HashCompressedFile` (las huellas) | `internal/orchestrator/orchestrator.go:324`, `internal/orchestrator/orchestrator.go:543-548` |
| `internal/renamer` | `DisplayName` (el nombre que ve el usuario) y `FormatName` (el nombre propuesto) | `internal/orchestrator/orchestrator.go:535`, `internal/orchestrator/orchestrator.go:723-737` |
| `internal/scraper` | La interfaz `Scraper`, los metadatos y el sentinel `ErrQuotaLimitReached` | `internal/orchestrator/orchestrator.go:580-653` |
| `internal/db` | `sessions`, `session_files` y la configuración | `internal/db/sessions.go`, `internal/db/db.go:24-46` |

**Lo que produce (salidas)**

| Salida | Dónde la consume el usuario | Dónde se escribe |
|---|---|---|
| Evento `progress` | La barra de avance, el nombre del fichero actual y el nombre propuesto | `app.go:226-233` (`runtime.EventsEmit(a.ctx, "progress", p)`) |
| Estado de la sesión | `CheckPreviousSession` lo devuelve a la interfaz | `internal/db/sessions.go:87-91`, `app.go:108-141` |
| Estado y metadatos de cada fichero | La tabla de coincidencias y el renombrado posterior | `internal/db/sessions.go:110-125` (`UpdateFileMetadata`) |
| Contadores de cuota por proveedor | Se incluyen en cada `progress` | `internal/orchestrator/orchestrator.go:269-284` (`getAPICounts`) |

## Documentos de esta feature

- [Datos](data.md): el modelo de `sessions` y `session_files` con el diccionario de campos.
- [Estados](states.md): la máquina de estados de la sesión y del fichero, con sus guardas.
- [Flujos](flows.md): el arranque, la reanudación, la pausa, la parada, la cuota agotada y el fin de la ejecución.

## Ver también

- [Glosario](../../glossary.md)
- [Contenedores (C4 nivel 2)](../../architecture/c4-containers.md)
- [Contexto del sistema (C4 nivel 1)](../../architecture/c4-context.md)
- [Requisitos no funcionales](../../architecture/nfr.md)
- [Configuración](../../operations/config.md)
- [Catálogo de errores](../../operations/errors.md)
- [Clasificación de datos](../../security/data-classification.md)
- [Contrato de la API](../../api/wails-bindings.md)
- [Operaciones sobre el sistema de archivos](../filesystem-operations/README.md)
- [Gestión de proveedores](../api-management/README.md)
- [Interfaz de Wails](../user-interface-wails/README.md)
- [ADR 0001: clave de cifrado en el código](../../adr/0001-clave-de-cifrado-en-el-codigo.md)
- [ADR 0002: driver SQLite en Go puro](../../adr/0002-driver-sqlite-en-go-puro.md)
