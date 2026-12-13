---
title: Flujos de la orquestación del escaneo
owner: TBD
sources:
  - internal/orchestrator/orchestrator.go
  - internal/db/sessions.go
  - app.go
  - internal/scraper/retry.go
  - internal/scraper/scraper.go
  - frontend/src/App.svelte
verified: 1dbbfdf9ae26b4a8e705d3bea67bb6ada5e41f51
status: current
---

# Flujos

Los seis flujos críticos de la feature y el ciclo de un fichero, que es el que se repite
por cada ROM de la colección. Los estados que aparecen en los diagramas están definidos en
[Estados](states.md) y las columnas que se escriben, en [Datos](data.md).

## 1. Arranque de una sesión nueva

```mermaid
sequenceDiagram
    actor U as Usuario
    participant F as Frontend Svelte
    participant A as App (Wails)
    participant O as Orchestrator
    participant D as SQLite
    participant S as files.ScanDirectory
    U->>F: Pulsa el botón Iniciar
    F->>A: CheckPreviousSession(rootPath)
    A->>D: GetLatestSession()
    D-->>A: Session o sql.ErrNoRows
    A-->>F: SessionInfo{found, status, total_files}
    F->>F: Muestra el modal de reanudación
    U->>F: Elige empezar de cero
    F->>A: StartScraping(rootPath, true)
    A->>D: GetCredentials(screenscraper)
    A->>D: GetCredentials(thegamesdb)
    D-->>A: credenciales de los proveedores
    A->>O: NewOrchestrator(db, scrapers, callback)
    A->>O: Template y MaxWorkers
    A->>O: Start(rootPath)
    O->>D: GetLatestSession()
    alt no hay sesión reanudable para la ruta
        O->>D: CreateSession(rootPath)
        D-->>O: sessionID
        O->>S: ScanDirectory(rootPath)
        S-->>O: ficheros escaneados
        loop por cada fichero
            O->>D: AddFile(status = pending)
        end
    end
    O->>D: GetPendingFiles(sessionID)
    D-->>O: ficheros pendientes
    O->>O: workerLoop: workers, limitador y saturados
```

**Rutas de fallo**

- Si no hay ningún proveedor activo, `StartScraping` falla antes de crear nada:
  `no hay ningun proveedor de scraping activo. Configura al menos uno en Settings`
  (`app.go:206-208`).
- Si el escaneo falla pero devuelve ficheros, la ejecución continúa con los que sí se
  leyeron; si no devuelve ninguno, `Start` devuelve `scan directory %q: %w`
  (`internal/orchestrator/orchestrator.go:325-332`).
- Si `GetPendingFiles` falla, `workerLoop` marca la sesión como `error` y emite
  `progress{status: "error"}` (`internal/orchestrator/orchestrator.go:419-435`).
- Un contenedor ilegible no aborta el escaneo: su error se acumula y se informa junto con
  los ficheros sanos (`internal/files/scanner.go:43-87`).

## 2. Reanudación de una sesión existente

```mermaid
sequenceDiagram
    actor U as Usuario
    participant F as Frontend Svelte
    participant A as App (Wails)
    participant O as Orchestrator
    participant D as SQLite
    U->>F: Pulsa el botón Iniciar
    F->>A: CheckPreviousSession(rootPath)
    A->>D: GetLatestSession()
    D-->>A: Session{status, root_path}
    A->>D: GetSessionProgress(sessionID)
    D-->>A: total, done, failed
    A-->>F: SessionInfo
    F->>F: Modal: reanudar o empezar de cero
    U->>F: Elige reanudar
    F->>A: StartScraping(rootPath, false)
    A->>O: Start(rootPath)
    O->>D: GetLatestSession()
    alt la sesión más reciente es de la misma ruta y está running, paused o stopped
        O->>D: UpdateSessionStatus(sessionID, running)
    else no es reanudable
        O->>D: CreateSession(rootPath)
    end
    O->>D: GetPendingFiles(sessionID)
    Note over D: excluye found y renamed<br/>y los ficheros con attempts >= max_attempts
    D-->>O: ficheros pendientes
    O->>O: workerLoop
```

**Rutas de fallo**

- La reanudación solo mira la **sesión más reciente** (`GetLatestSession`, orden por `id`
  descendente, `internal/db/sessions.go:59-72`): si entre medias se escaneó otra carpeta, la
  sesión anterior de esta ruta no se reutiliza y se crea una nueva.
- Un fichero que falló más de `max_attempts` veces queda fuera de la selección y no se
  reprocesa (`internal/db/sessions.go:240-243`); su contador se consulta en cada
  `GetPendingFiles` (`internal/db/sessions.go:145-167`).
- El modal aparece también cuando la sesión anterior está `completed`, porque
  `CheckPreviousSession` solo compara la ruta (`app.go:132-135`).

## 3. Pausa y reanudación

```mermaid
sequenceDiagram
    actor U as Usuario
    participant F as Frontend Svelte
    participant A as App (Wails)
    participant O as Orchestrator
    participant W as Worker
    participant P as Proveedores
    U->>F: Pulsa "Pausar"
    F->>A: PauseScraping()
    A->>O: Pause()
    O->>O: isPaused = 1 (comparación atómica)
    O->>D: UpdateSessionStatus(sesión en curso, paused)
    O-->>F: progress{status: paused}
    Note over W: termina el fichero que tiene en curso<br/>y se detiene en la cola
    U->>F: Pulsa "Reanudar"
    F->>A: ResumeScraping()
    A->>O: Resume()
    O->>O: isPaused = 0 y close(resumeChan)
    O->>D: UpdateSessionStatus(sesión en curso, running)
    O-->>W: el canal cerrado despierta al worker
    O-->>F: progress{status: running}
    W->>P: SearchByHash(ctx, query)
```

**Rutas de fallo**

- La pausa no interrumpe un fichero: el worker termina el que tiene en curso y solo se
  detiene al pedir el siguiente (`internal/orchestrator/orchestrator.go:479-511`).
- El worker relee la bandera de pausa mientras sostiene el mutex, para que una reanudación
  ocurrida entre la comprobación y la espera no lo deje bloqueado en un canal que nadie
  va a cerrar (`internal/orchestrator/orchestrator.go:492-503`).
- El estado de pausa **se guarda en la base de datos**: la pausa persiste `paused` y la
  reanudación `running` en la sesión de la ejecución en curso, bajo el mismo mutex que
  ordena las llamadas de control
  (`internal/orchestrator/orchestrator.go:765-794`). Ver los
  [hallazgos](states.md#hallazgos).

## 4. Parada

```mermaid
sequenceDiagram
    actor U as Usuario
    participant F as Frontend Svelte
    participant A as App (Wails)
    participant O as Orchestrator
    participant W as Worker
    participant P as Proveedores
    participant D as SQLite
    U->>F: Pulsa "Detener"
    F->>A: StopScraping()
    A->>O: Stop()
    O->>O: cancel() del contexto
    O->>D: UpdateSessionStatus(sesión en curso, stopped)
    O->>O: Resume() para liberar a los workers en pausa
    O-->>F: progress{status: running}
    Note over P: la petición en curso se cancela<br/>por el contexto
    P-->>W: error de contexto
    W-->>O: el worker abandona el fichero
    Note over W: el fichero se queda en hashing o scraping
    O->>D: UpdateSessionStatus(sessionID, stopped)
    O-->>F: progress{status: stopped, api_counts}
```

**Rutas de fallo**

- El estado final `stopped` se decide por el contexto, no por una llamada explícita:
  `ctx.Err() != nil` (`internal/orchestrator/orchestrator.go:463-466`).
- Un fichero a medias conserva su estado transitorio en la base de datos
  (`internal/orchestrator/orchestrator.go:591-593`, `:629-631`). Ver los
  [hallazgos](states.md#hallazgos).
- `Stop` reanuda a los workers en pausa para que no esperen al canal
  (`internal/orchestrator/orchestrator.go:806`), y marca la sesión como `stopped` antes de
  liberarlos: el estado persistido no puede volver a `running`
  (`internal/orchestrator/orchestrator.go:802-805`).

## 5. Agotamiento de la cuota de un proveedor

```mermaid
sequenceDiagram
    participant W as Worker
    participant O as Orchestrator
    participant L as RateLimiter
    participant P as Proveedor
    participant D as SQLite
    participant F as Frontend Svelte
    W->>O: processFile(fichero)
    W->>L: Wait(ctx)
    L-->>W: token disponible
    W->>P: SearchByHash(ctx, query)
    P->>D: consumeQuota: incrementa el contador del proveedor
    D-->>P: el contador alcanza el límite mensual
    P-->>W: ErrQuotaLimitReached
    W->>O: capped.add(proveedor)
    O-->>F: progress{message: límite mensual alcanzado}
    Note over W: el proveedor se omite<br/>para el resto de la ejecución
    W->>P: consulta al siguiente proveedor
    P-->>W: metadatos
    W->>O: applyMetadata
```

**Rutas de fallo**

- La cuota se comprueba **antes** de salir a la red: al alcanzarla, la llamada se rechaza
  con `ErrQuotaLimitReached` y no se envía ninguna petición
  (`internal/scraper/scraper.go:225-245`).
- El proveedor saturado no vuelve a recibir peticiones en el resto de la ejecución
  (`internal/orchestrator/orchestrator.go:585`, `:623`), pero los ficheros que no pudieron
  buscarse terminan en `not_found` con el motivo en `error_message`
  (`internal/orchestrator/orchestrator.go:664-676`).
- Un fallo permanente del proveedor (401, 403 o 429) es otra cosa: el fichero termina en
  `error` con el motivo del fallo en `error_message`, y `not_found` queda para el juego que
  ningún proveedor conoce (`internal/orchestrator/orchestrator.go:655-663`).
- El mismo fichero se queda sin buscar si todos los proveedores están saturados; el
  siguiente intento del fichero lo reintenta en la siguiente ejecución, hasta
  `max_attempts` (`internal/db/sessions.go:240-243`).
- La guía de operación de este caso está en
  [Cuota de proveedor agotada](../../operations/runbooks/cuota-de-proveedor-agotada.md).

## 6. Fin de la ejecución

```mermaid
sequenceDiagram
    participant W as Último worker
    participant O as Orchestrator
    participant D as SQLite
    participant F as Frontend Svelte
    W->>O: el último fichero termina
    O->>O: wg.Wait()
    alt ctx.Err() == nil
        O->>D: UpdateSessionStatus(sessionID, completed)
    else la ejecución fue cancelada
        O->>D: UpdateSessionStatus(sessionID, stopped)
    end
    O->>D: GetConfigWithError de los contadores de cuota
    O-->>F: progress{status, api_counts}
```

**Rutas de fallo**

- El estado final se escribe **antes** del último evento: el frontend que lo recibe ya
  puede leer el estado de la sesión (`internal/orchestrator/orchestrator.go:462-473`).
- Si la escritura del estado falla, el fallo se queda en el registro y el evento final se
  emite igualmente (`internal/orchestrator/orchestrator.go:467-473`).
- `app.go` libera la bandera de ejecución cuando el estado es `completed`, `stopped` o
  `error` (`app.go:226-233`), de modo que la interfaz puede volver a iniciar un escaneo.

## 7. Ciclo de un fichero

```mermaid
sequenceDiagram
    participant W as Worker
    participant O as Orchestrator
    participant H as internal/files
    participant R as RetryScraper
    participant P as Cliente del proveedor
    participant D as SQLite
    W->>O: processFile(fichero)
    O->>D: IncrementFileAttempts(id)
    D-->>O: attempts
    O->>D: UpdateFileMetadata(status = hashing)
    O->>H: HashFile o HashCompressedFile
    alt la huella falla
        H-->>O: error
        O->>D: UpdateFileMetadata(status = error, error_message)
    else la huella es correcta
        H-->>O: md5, sha1, crc32
        O->>D: UpdateFileMetadata(status = scraping, hashes)
        O->>R: SearchByHash(ctx, query)
        alt fallo transitorio
            P-->>R: error de red o respuesta 5xx
            R->>P: reintenta hasta 3 veces, retardo base 2 s
        else error permanente
            P-->>R: respuesta 401, 403 o 429
            R-->>O: no se reintenta
            O->>O: guarda el motivo del fallo del proveedor
        else el proveedor responde
            P-->>R: metadatos
            R-->>O: metadatos
            O->>D: UpdateFileMetadata(status = found, new_name)
        end
    end
    alt ningún proveedor identificó el fichero y alguno falló
        O->>D: UpdateFileMetadata(status = error, error_message con el motivo)
    else ningún proveedor falló
        O->>D: UpdateFileMetadata(status = not_found)
    end
```

**Rutas de fallo y reintentos**

- El contador de intentos se incrementa **antes** de procesar, incluso si el fichero va a
  fallar (`internal/orchestrator/orchestrator.go:519-526`): es el que impide que una sesión
  reanudada reprocese un fichero indefinidamente.
- La huella se calcula en streaming, sin extraer el contenedor a disco
  (`internal/files/hashing.go:36-52`, `internal/files/hashing.go:68-86`); un contenedor ilegible produce `error` en el fichero
  (`internal/orchestrator/orchestrator.go:551-556`).
- Si la búsqueda por hash no devuelve nada, se prueba la búsqueda por nombre
  (`internal/orchestrator/orchestrator.go:618-653`): son dos peticiones por fichero.
- Un fallo permanente del proveedor deja el fichero en `error` con el motivo en
  `error_message`; `not_found` queda para el juego que ningún proveedor conoce
  (`internal/orchestrator/orchestrator.go:655-676`).
- Los reintentos los hace la envoltura `RetryScraper`, no el orquestador: hasta 3 reintentos
  con retardo base de 2 s y duplicación exponencial (`app.go:195`, `app.go:204`,
  `internal/scraper/retry.go:112-159`). Los errores permanentes (401, 403 y 429) no se
  reintentan (`internal/scraper/scraper.go:63-74`, `internal/scraper/scraper.go:90-104`).
- El limitador de tasa se consulta **antes de cada llamada** al proveedor
  (`internal/orchestrator/orchestrator.go:591`, `:629`): un único depósito de tokens para
  toda la ejecución, así que la cadencia no crece con el número de workers
  (`internal/orchestrator/orchestrator.go:450-452`).

## Ver también

- [Estados](states.md)
- [Datos](data.md)
- [Orquestación del escaneo](README.md)
- [Contrato de la API](../../api/wails-bindings.md)
- [Catálogo de errores](../../operations/errors.md)
